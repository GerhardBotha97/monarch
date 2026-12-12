package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func insertArtifact(ctx context.Context, q queryer, item model.Artifact) (model.Artifact, error) {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if len(item.Content) == 0 && len(item.ContentBytes) > 0 {
		item.Content = json.RawMessage(item.ContentBytes)
	}
	if len(item.ContentBytes) == 0 {
		item.ContentBytes = []byte(item.Content)
	}
	if len(item.Content) == 0 {
		item.Content = json.RawMessage(`{}`)
		item.ContentBytes = []byte(`{}`)
	}
	if len(item.Metadata) == 0 {
		item.Metadata = json.RawMessage(`{}`)
	}
	if item.ContentType == "" {
		item.ContentType = "application/json"
	}
	if item.Kind == "" {
		item.Kind = "report"
	}
	sum := sha256.Sum256(item.ContentBytes)
	item.SHA256 = hex.EncodeToString(sum[:])
	item.SizeBytes = int64(len(item.ContentBytes))
	err := q.QueryRow(ctx, `
		INSERT INTO artifacts (
			id, workspace_id, run_id, tool_id, engagement_id, kind, name, content_type,
			size_bytes, sha256, content, content_bytes, metadata, idempotency_key, created_by, expires_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, $11::jsonb, $12, $13::jsonb, $14, $15::uuid, $16)
		RETURNING created_at`,
		item.ID, item.WorkspaceID, nullableUUID(item.RunID), nullableUUID(item.ToolID), nullableUUID(item.EngagementID),
		item.Kind, item.Name, item.ContentType, item.SizeBytes, item.SHA256, item.Content, item.ContentBytes, item.Metadata,
		item.IdempotencyKey, nullableUUID(item.CreatedBy), item.ExpiresAt,
	).Scan(&item.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.Artifact{}, fmt.Errorf("%w: a report with this idempotency key already exists", model.ErrConflict)
		}
		return model.Artifact{}, fmt.Errorf("insert artifact: %w", err)
	}
	return item, nil
}

type ReportImportInput struct {
	WorkspaceID    string
	ToolID         string
	EngagementID   *string
	RunID          *string
	ReportSchema   string
	ToolVersion    *string
	Title          string
	Content        json.RawMessage
	Metadata       json.RawMessage
	IdempotencyKey *string
	MaxSizeBytes   int64
	RetentionDays  int
	UserID         string
}

func (s *Store) ImportReport(ctx context.Context, in ReportImportInput, actor model.Actor) (model.Artifact, model.Run, error) {
	if len(in.Content) == 0 {
		return model.Artifact{}, model.Run{}, fmt.Errorf("%w: report content is required", model.ErrInvalid)
	}
	if in.MaxSizeBytes <= 0 {
		in.MaxSizeBytes = 25 * 1024 * 1024
	}
	if int64(len(in.Content)) > in.MaxSizeBytes {
		return model.Artifact{}, model.Run{}, fmt.Errorf("%w: report exceeds the maximum size", model.ErrInvalid)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var toolID, slug, schema string
	var adminState, reportSchema string
	err = tx.QueryRow(ctx, `
		SELECT id::text, slug, report_schema_version, admin_state, report_schema_version
		FROM tools WHERE workspace_id = $1::uuid AND (id::text = $2 OR slug = $2)`,
		in.WorkspaceID, in.ToolID).Scan(&toolID, &slug, &reportSchema, &adminState, &schema)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Artifact{}, model.Run{}, model.ErrNotFound
	}
	if err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	if adminState != "enabled" {
		return model.Artifact{}, model.Run{}, fmt.Errorf("%w: reporting is disabled for this tool", model.ErrInvalidTransition)
	}
	allowed, err := s.ToolAllowed(ctx, in.WorkspaceID, slug)
	if err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	if !allowed {
		return model.Artifact{}, model.Run{}, fmt.Errorf("%w: tool is not on the active tool allowlist", model.ErrForbidden)
	}
	if in.ReportSchema != "" && in.ReportSchema != schema {
		return model.Artifact{}, model.Run{}, fmt.Errorf("%w: unsupported report schema version", model.ErrInvalid)
	}
	if err := ValidateReportContent(in.Content, schema); err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	metadata := map[string]any{}
	if len(in.Metadata) > 0 {
		var decoded map[string]any
		if err := json.Unmarshal(in.Metadata, &decoded); err == nil && decoded != nil {
			metadata = decoded
		}
	}
	metadata["tool_slug"] = slug
	metadata["report_schema_version"] = schema
	if in.ToolVersion != nil && strings.TrimSpace(*in.ToolVersion) != "" {
		metadata["tool_version"] = strings.TrimSpace(*in.ToolVersion)
	}
	if encoded, err := json.Marshal(metadata); err == nil {
		in.Metadata = encoded
	}
	if in.EngagementID != nil {
		ok, err := s.EngagementUsable(ctx, in.WorkspaceID, *in.EngagementID)
		if err != nil {
			return model.Artifact{}, model.Run{}, err
		}
		if !ok {
			return model.Artifact{}, model.Run{}, fmt.Errorf("%w: engagement is not approved and currently valid", model.ErrInvalid)
		}
	}

	runID := uuid.NewString()
	if in.RunID != nil {
		var existingEngagement *string
		err = tx.QueryRow(ctx, `
			SELECT engagement_id::text FROM runs
			WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`,
			*in.RunID, in.WorkspaceID).Scan(&existingEngagement)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Artifact{}, model.Run{}, model.ErrNotFound
		}
		if err != nil {
			return model.Artifact{}, model.Run{}, err
		}
		runID = *in.RunID
		if in.EngagementID == nil {
			in.EngagementID = existingEngagement
		}
	} else {
		moduleVersion := in.ToolVersion
		_, err = tx.Exec(ctx, `
			INSERT INTO runs (id, workspace_id, engagement_id, type, module_id, module_version, status,
				created_by, started_at, completed_at, duration_ms, exit_reason, artifact_count, metadata)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'imported_assessment', $4, $5, 'completed', $6::uuid,
				now(), now(), 0, 'report_imported', 0, $7::jsonb)`,
			runID, in.WorkspaceID, nullableUUID(in.EngagementID), slug, optionalString(moduleVersion), nullableUUID(&in.UserID),
			json.RawMessage(fmt.Sprintf(`{"tool":"%s","schema":%q}`, slug, schema)))
		if err != nil {
			return model.Artifact{}, model.Run{}, fmt.Errorf("create imported run: %w", err)
		}
	}

	expires := time.Now().AddDate(0, 0, in.RetentionDays)
	artifact, err := insertArtifact(ctx, tx, model.Artifact{
		WorkspaceID:    in.WorkspaceID,
		RunID:          &runID,
		ToolID:         &toolID,
		EngagementID:   in.EngagementID,
		Kind:           "report",
		Name:           in.Title,
		ContentType:    "application/json",
		Content:        in.Content,
		ContentBytes:   in.Content,
		Metadata:       in.Metadata,
		IdempotencyKey: in.IdempotencyKey,
		CreatedBy:      &in.UserID,
		ExpiresAt:      &expires,
	})
	if err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE runs SET artifact_count = artifact_count + 1 WHERE id = $1::uuid`, runID); err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	eventDetail, _ := json.Marshal(map[string]any{"artifact_id": artifact.ID, "tool": slug})
	if _, err := tx.Exec(ctx, `INSERT INTO run_events (run_id, event_type, detail) VALUES ($1::uuid, 'report.imported', $2::jsonb)`, runID, eventDetail); err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(in.WorkspaceID, actor, "report.imported", "report", artifact.ID, "success", map[string]any{
		"tool":     slug,
		"run_id":   runID,
		"size":     artifact.SizeBytes,
		"checksum": artifact.SHA256,
	})); err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Artifact{}, model.Run{}, err
	}
	artifact.ToolSlug = &slug
	run, err := s.RunByID(ctx, in.WorkspaceID, runID)
	return artifact, run, err
}

func (s *Store) ReportByIdempotencyKey(ctx context.Context, workspaceID, key string) (model.Artifact, error) {
	return s.scanArtifact(s.pool.QueryRow(ctx, `
		SELECT a.id::text, a.workspace_id::text, a.run_id::text, a.tool_id::text, t.slug, t.name,
		       a.engagement_id::text, a.kind, a.name, a.content_type, a.size_bytes, a.sha256,
		       a.content, a.metadata, a.idempotency_key, a.created_by::text, a.created_at, a.expires_at
		FROM artifacts a LEFT JOIN tools t ON t.id = a.tool_id
		WHERE a.workspace_id = $1::uuid AND a.idempotency_key = $2`, workspaceID, key))
}

type ReportFilter struct {
	Query    string
	Tool     string
	Limit    int
	BeforeAt *time.Time
	BeforeID string
}

func (s *Store) ListReports(ctx context.Context, workspaceID string, filter ReportFilter) ([]model.Artifact, error) {
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 50
	}
	beforeAt := any(nil)
	beforeID := uuid.Nil.String()
	if filter.BeforeAt != nil {
		beforeAt = *filter.BeforeAt
		beforeID = filter.BeforeID
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id::text, a.workspace_id::text, a.run_id::text, a.tool_id::text, t.slug, t.name,
		       a.engagement_id::text, a.kind, a.name, a.content_type, a.size_bytes, a.sha256,
		       '{}'::jsonb, a.metadata, a.idempotency_key, a.created_by::text, a.created_at, a.expires_at
		FROM artifacts a LEFT JOIN tools t ON t.id = a.tool_id
		WHERE a.workspace_id = $1::uuid AND a.kind = 'report'
		  AND ($2 = '' OR a.name ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR t.slug = $3)
		  AND ($4::timestamptz IS NULL OR (a.created_at, a.id) < ($4::timestamptz, $5::uuid))
		ORDER BY a.created_at DESC, a.id DESC LIMIT $6`,
		workspaceID, filter.Query, filter.Tool, beforeAt, beforeID, filter.Limit)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer rows.Close()
	items := []model.Artifact{}
	for rows.Next() {
		artifact, err := s.scanArtifact(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, artifact)
	}
	return items, rows.Err()
}

func (s *Store) ReportByID(ctx context.Context, workspaceID, id string) (model.Artifact, error) {
	return s.scanArtifact(s.pool.QueryRow(ctx, `
		SELECT a.id::text, a.workspace_id::text, a.run_id::text, a.tool_id::text, t.slug, t.name,
		       a.engagement_id::text, a.kind, a.name, a.content_type, a.size_bytes, a.sha256,
		       COALESCE(a.content_bytes, convert_to(a.content::text, 'UTF8')),
		       a.metadata, a.idempotency_key, a.created_by::text, a.created_at, a.expires_at
		FROM artifacts a LEFT JOIN tools t ON t.id = a.tool_id
		WHERE a.workspace_id = $1::uuid AND a.id = $2::uuid AND a.kind = 'report'`, workspaceID, id))
}

func (s *Store) scanArtifact(row interface{ Scan(...any) error }) (model.Artifact, error) {
	var item model.Artifact
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.RunID, &item.ToolID, &item.ToolSlug, &item.ToolName,
		&item.EngagementID, &item.Kind, &item.Name, &item.ContentType, &item.SizeBytes, &item.SHA256,
		&item.Content, &item.Metadata, &item.IdempotencyKey, &item.CreatedBy, &item.CreatedAt, &item.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Artifact{}, model.ErrNotFound
	}
	return item, err
}

func (s *Store) ReportMetrics(ctx context.Context, workspaceID string) (int64, []model.ActivityPoint, error) {
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE workspace_id = $1::uuid AND kind = 'report' AND tool_id IS NOT NULL`, workspaceID).Scan(&total); err != nil {
		return 0, nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT to_char(day::date, 'YYYY-MM-DD'), count(a.id)
		FROM generate_series(current_date - interval '6 days', current_date, interval '1 day') AS day
		LEFT JOIN artifacts a ON a.workspace_id = $1::uuid AND a.kind = 'report' AND a.tool_id IS NOT NULL
		 AND a.created_at >= day AND a.created_at < day + interval '1 day'
		GROUP BY day ORDER BY day`, workspaceID)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	points := []model.ActivityPoint{}
	for rows.Next() {
		var point model.ActivityPoint
		if err := rows.Scan(&point.Date, &point.Events); err != nil {
			return 0, nil, err
		}
		points = append(points, point)
	}
	return total, points, rows.Err()
}
