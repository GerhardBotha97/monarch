package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type AuditFilter struct {
	ActionPrefix string
	Outcome      string
	ResourceType string
	ResourceID   string
	Limit        int
	BeforeTime   *time.Time
	BeforeID     string
}

func insertAudit(ctx context.Context, q queryer, event model.AuditEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if len(event.Metadata) == 0 {
		event.Metadata = json.RawMessage(`{}`)
	}
	const stmt = `
		INSERT INTO audit_events (
			id, workspace_id, actor_type, actor_id, actor_email, action,
			resource_type, resource_id, outcome, request_id, ip_address, metadata
		) VALUES ($1::uuid, $2::uuid, $3, $4::uuid, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)`
	_, err := q.Exec(ctx, stmt,
		event.ID, event.WorkspaceID, event.ActorType, nullableUUID(event.ActorID), event.ActorEmail,
		event.Action, event.ResourceType, event.ResourceID, event.Outcome,
		event.RequestID, event.IPAddress, event.Metadata,
	)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

func nullableUUID(value *string) any {
	if value == nil || *value == "" {
		return nil
	}
	return *value
}

func (s *Store) WriteAudit(ctx context.Context, event model.AuditEvent) error {
	return insertAudit(ctx, s.pool, event)
}

func (s *Store) ListAudit(ctx context.Context, workspaceID string, filter AuditFilter) ([]model.AuditEvent, error) {
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 50
	}

	beforeTime := any(nil)
	beforeID := uuid.Nil.String()
	if filter.BeforeTime != nil {
		beforeTime = *filter.BeforeTime
		if filter.BeforeID != "" {
			beforeID = filter.BeforeID
		}
	}

	const q = `
		SELECT id::text, workspace_id::text, actor_type, actor_id::text, actor_email,
		       action, resource_type, resource_id, outcome, request_id, ip_address, metadata, created_at
		FROM audit_events
		WHERE workspace_id = $1::uuid
		  AND ($2 = '' OR action LIKE $2 || '%')
		  AND ($3 = '' OR outcome = $3)
		  AND ($4 = '' OR resource_type = $4)
		  AND ($5 = '' OR resource_id = $5)
		  AND ($6::timestamptz IS NULL OR (created_at, id) < ($6::timestamptz, $7::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $8`

	rows, err := s.pool.Query(ctx, q,
		workspaceID, filter.ActionPrefix, filter.Outcome, filter.ResourceType, filter.ResourceID,
		beforeTime, beforeID, filter.Limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()

	events := []model.AuditEvent{}
	for rows.Next() {
		var event model.AuditEvent
		if err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.ActorType, &event.ActorID, &event.ActorEmail,
			&event.Action, &event.ResourceType, &event.ResourceID, &event.Outcome,
			&event.RequestID, &event.IPAddress, &event.Metadata, &event.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit events: %w", err)
	}
	return events, nil
}

func (s *Store) MetricsSummary(ctx context.Context, workspaceID string, idle time.Duration) (model.MetricsSummary, error) {
	summary := model.MetricsSummary{Activity: []model.ActivityPoint{}, GeneratedAt: time.Now().UTC()}

	const totals = `
		SELECT
			count(*) FILTER (WHERE true),
			count(*) FILTER (WHERE admin_state = 'enabled'),
			count(*) FILTER (WHERE admin_state = 'archived')
		FROM tools WHERE workspace_id = $1::uuid`
	if err := s.pool.QueryRow(ctx, totals, workspaceID).Scan(
		&summary.RegisteredTools, &summary.EnabledTools, &summary.ArchivedTools,
	); err != nil {
		return summary, fmt.Errorf("count tools: %w", err)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_events
		WHERE workspace_id = $1::uuid AND created_at > now() - interval '24 hours'`, workspaceID,
	).Scan(&summary.AuditEvents24h); err != nil {
		return summary, fmt.Errorf("count recent audit events: %w", err)
	}

	active, err := s.CountActiveSessions(ctx, workspaceID, idle)
	if err != nil {
		return summary, err
	}
	summary.ActiveSessions = active

	const activity = `
		SELECT to_char(day::date, 'YYYY-MM-DD'), count(a.id)
		FROM generate_series(current_date - interval '6 days', current_date, interval '1 day') AS day
		LEFT JOIN audit_events a
		  ON a.workspace_id = $1::uuid
		 AND a.created_at >= day
		 AND a.created_at < day + interval '1 day'
		GROUP BY day
		ORDER BY day`
	rows, err := s.pool.Query(ctx, activity, workspaceID)
	if err != nil {
		return summary, fmt.Errorf("load activity series: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var point model.ActivityPoint
		if err := rows.Scan(&point.Date, &point.Events); err != nil {
			return summary, fmt.Errorf("scan activity point: %w", err)
		}
		summary.Activity = append(summary.Activity, point)
	}
	if err := rows.Err(); err != nil {
		return summary, fmt.Errorf("iterate activity series: %w", err)
	}

	return summary, nil
}
