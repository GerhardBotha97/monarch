package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const runColumns = `
	r.id::text, r.workspace_id::text, r.engagement_id::text, r.type, r.module_id, r.module_version,
	r.status, r.created_by::text, u.email, r.created_at, r.started_at, r.completed_at,
	r.duration_ms, r.exit_reason, r.log_count, r.artifact_count, r.metadata`

func scanRun(row interface{ Scan(...any) error }) (model.Run, error) {
	var run model.Run
	err := row.Scan(
		&run.ID, &run.WorkspaceID, &run.EngagementID, &run.Type, &run.ModuleID, &run.ModuleVersion,
		&run.Status, &run.CreatedBy, &run.CreatedByEmail, &run.CreatedAt, &run.StartedAt, &run.CompletedAt,
		&run.DurationMS, &run.ExitReason, &run.LogCount, &run.ArtifactCount, &run.Metadata,
	)
	return run, err
}

type RunFilter struct {
	Type     string
	Status   string
	Limit    int
	BeforeAt *time.Time
	BeforeID string
}

func (s *Store) ListRuns(ctx context.Context, workspaceID string, filter RunFilter) ([]model.Run, error) {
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
		SELECT `+runColumns+`
		FROM runs r LEFT JOIN users u ON u.id = r.created_by
		WHERE r.workspace_id = $1::uuid
		  AND ($2 = '' OR r.type = $2)
		  AND ($3 = '' OR r.status = $3)
		  AND ($4::timestamptz IS NULL OR (r.created_at, r.id) < ($4::timestamptz, $5::uuid))
		ORDER BY r.created_at DESC, r.id DESC LIMIT $6`,
		workspaceID, filter.Type, filter.Status, beforeAt, beforeID, filter.Limit)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()
	items := []model.Run{}
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, run)
	}
	return items, rows.Err()
}

func (s *Store) RunByID(ctx context.Context, workspaceID, id string) (model.Run, error) {
	run, err := scanRun(s.pool.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r LEFT JOIN users u ON u.id = r.created_by
		WHERE r.workspace_id = $1::uuid AND r.id = $2::uuid`, workspaceID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Run{}, model.ErrNotFound
	}
	return run, err
}

func (s *Store) RunByLabRunID(ctx context.Context, workspaceID, labRunID string) (model.Run, error) {
	run, err := scanRun(s.pool.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r LEFT JOIN users u ON u.id = r.created_by
		WHERE r.workspace_id = $1::uuid AND r.metadata->>'lab_run_id' = $2
		ORDER BY r.created_at DESC LIMIT 1`, workspaceID, labRunID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Run{}, model.ErrNotFound
	}
	return run, err
}

// CreateLabRun records a Strix lab container as a first-class Monarch run so it
// appears under Runs and can receive an auto-imported report on completion.
func (s *Store) CreateLabRun(ctx context.Context, workspaceID string, engagementID *string, moduleID, labRunID, target, mode string, extra map[string]any, actor model.Actor) (model.Run, error) {
	metadataMap := map[string]any{
		"source":     "lab",
		"tool":       moduleID,
		"lab_run_id": labRunID,
		"target":     target,
		"mode":       mode,
	}
	for key, value := range extra {
		metadataMap[key] = value
	}
	metadata, err := json.Marshal(metadataMap)
	if err != nil {
		return model.Run{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Run{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	runID := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO runs (id, workspace_id, engagement_id, type, module_id, status, created_by, started_at, metadata)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'lab_assessment', $4, 'running', $5::uuid, now(), $6::jsonb)`,
		runID, workspaceID, nullableUUID(engagementID), moduleID, nullableUUID(actor.ID), metadata)
	if err != nil {
		return model.Run{}, fmt.Errorf("create lab run: %w", err)
	}
	eventDetail, _ := json.Marshal(map[string]any{"tool": moduleID, "lab_run_id": labRunID, "target": target, "mode": mode})
	if _, err := tx.Exec(ctx, `INSERT INTO run_events (run_id, event_type, detail) VALUES ($1::uuid, 'lab.started', $2::jsonb)`, runID, eventDetail); err != nil {
		return model.Run{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "run.created", "run", runID, "success", map[string]any{
		"source": "lab", "tool": moduleID, "lab_run_id": labRunID, "target": target, "mode": mode,
	})); err != nil {
		return model.Run{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Run{}, err
	}
	return s.RunByID(ctx, workspaceID, runID)
}

var simulationDefinitions = map[string]bool{
	"synthetic-recon":      true,
	"report-validator":     true,
	"synthetic-assessment": true,
}

func (s *Store) CreateSimulation(ctx context.Context, workspaceID, definition string, engagementID *string, actor model.Actor) (model.Run, error) {
	if !simulationDefinitions[definition] {
		return model.Run{}, fmt.Errorf("%w: unknown simulation definition", model.ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Run{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	runID := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO runs (id, workspace_id, engagement_id, type, module_id, module_version, status, created_by, metadata)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'simulation', $4, '1.0.0', 'queued', $5::uuid, $6::jsonb)`,
		runID, workspaceID, nullableUUID(engagementID), definition, nullableUUID(actor.ID),
		json.RawMessage(fmt.Sprintf(`{"definition":%q,"synthetic":true}`, definition)))
	if err != nil {
		return model.Run{}, fmt.Errorf("create run: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO jobs (id, workspace_id, run_id, kind, payload)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'simulation', $4::jsonb)`,
		uuid.NewString(), workspaceID, runID, json.RawMessage(fmt.Sprintf(`{"definition":%q}`, definition)))
	if err != nil {
		return model.Run{}, fmt.Errorf("create job: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO run_events (run_id, event_type, detail) VALUES ($1::uuid, 'run.queued', '{}'::jsonb)`, runID); err != nil {
		return model.Run{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "run.created", "run", runID, "success", map[string]any{"definition": definition})); err != nil {
		return model.Run{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Run{}, err
	}
	return s.RunByID(ctx, workspaceID, runID)
}

func (s *Store) CancelRun(ctx context.Context, workspaceID, id string, actor model.Actor) (model.Run, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Run{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM runs WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`, id, workspaceID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Run{}, model.ErrNotFound
	}
	if err != nil {
		return model.Run{}, err
	}
	if status != "queued" && status != "running" {
		return model.Run{}, fmt.Errorf("%w: run is already terminal", model.ErrInvalidTransition)
	}
	_, err = tx.Exec(ctx, `
		UPDATE runs SET status = 'cancelled', completed_at = now(), exit_reason = 'cancelled_by_user',
			duration_ms = COALESCE(EXTRACT(EPOCH FROM (now() - started_at)) * 1000, 0)::int
		WHERE id = $1::uuid`, id)
	if err != nil {
		return model.Run{}, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE jobs SET status = 'cancelled', completed_at = now(), updated_at = now(),
			lease_owner = NULL, lease_expires_at = NULL
		WHERE run_id = $1::uuid AND status IN ('queued', 'running')`, id)
	if err != nil {
		return model.Run{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO run_events (run_id, event_type, detail) VALUES ($1::uuid, 'run.cancelled', '{}'::jsonb)`, id); err != nil {
		return model.Run{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "run.cancelled", "run", id, "success", nil)); err != nil {
		return model.Run{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Run{}, err
	}
	return s.RunByID(ctx, workspaceID, id)
}

func (s *Store) RunLogs(ctx context.Context, runID string, afterID int64, limit int) ([]model.RunLog, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, run_id::text, sequence, level, message, created_at
		FROM run_logs WHERE run_id = $1::uuid AND id > $2
		ORDER BY id ASC LIMIT $3`, runID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.RunLog{}
	for rows.Next() {
		var item model.RunLog
		if err := rows.Scan(&item.ID, &item.RunID, &item.Sequence, &item.Level, &item.Message, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) RunEvents(ctx context.Context, runID string, afterID int64, limit int) ([]model.RunEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, run_id::text, event_type, detail, created_at
		FROM run_events WHERE run_id = $1::uuid AND id > $2
		ORDER BY id ASC LIMIT $3`, runID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.RunEvent{}
	for rows.Next() {
		var item model.RunEvent
		if err := rows.Scan(&item.ID, &item.RunID, &item.Type, &item.Detail, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) AppendRunLog(ctx context.Context, runID, level, message string) (model.RunLog, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.RunLog{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize sequence allocation per run. The previous max+1 approach could
	// collide under concurrent attempts; the transaction-scoped advisory lock
	// makes the read, insert and run counter update one ordered operation.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, runID); err != nil {
		return model.RunLog{}, fmt.Errorf("lock run log sequence: %w", err)
	}
	var item model.RunLog
	err = tx.QueryRow(ctx, `
		WITH next AS (
			SELECT COALESCE(max(sequence), 0) + 1 AS sequence FROM run_logs WHERE run_id = $1::uuid
		), inserted AS (
			INSERT INTO run_logs (run_id, sequence, level, message)
			SELECT $1::uuid, next.sequence, $2, $3 FROM next
			RETURNING id, run_id::text, sequence, level, message, created_at
		), touched AS (
			UPDATE runs SET log_count = log_count + 1 WHERE id = $1::uuid
		)
		SELECT id, run_id, sequence, level, message, created_at FROM inserted`,
		runID, level, message).Scan(&item.ID, &item.RunID, &item.Sequence, &item.Level, &item.Message, &item.CreatedAt)
	if err != nil {
		return model.RunLog{}, fmt.Errorf("append run log: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.RunLog{}, err
	}
	return item, nil
}

func (s *Store) AppendRunEvent(ctx context.Context, runID, eventType string, detail any) error {
	return appendRunEvent(ctx, s.pool, runID, eventType, detail)
}

func appendRunEvent(ctx context.Context, q queryer, runID, eventType string, detail any) error {
	encoded, err := json.Marshal(detail)
	if err != nil {
		encoded = []byte(`{}`)
	}
	_, err = q.Exec(ctx, `INSERT INTO run_events (run_id, event_type, detail) VALUES ($1::uuid, $2, $3::jsonb)`, runID, eventType, encoded)
	return err
}

func (s *Store) MarkRunRunning(ctx context.Context, runID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE runs SET status = 'running', started_at = COALESCE(started_at, now())
		WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID)
	return err
}

func (s *Store) FinishRun(ctx context.Context, runID, status, exitReason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE runs SET status = $2, completed_at = now(), exit_reason = $3,
			duration_ms = COALESCE(EXTRACT(EPOCH FROM (now() - started_at)) * 1000, 0)::int
		WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID, status, exitReason)
	return err
}

func (s *Store) RunCancelled(ctx context.Context, runID string) bool {
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM runs WHERE id = $1::uuid`, runID).Scan(&status); err != nil {
		return false
	}
	return status == "cancelled"
}

func (s *Store) ClaimJob(ctx context.Context, workerName string) (model.Job, error) {
	var job model.Job
	err := s.pool.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id FROM jobs
			WHERE status = 'queued' AND available_at <= now()
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE jobs j SET
			status = 'running', attempts = attempts + 1, lease_owner = $1,
			lease_expires_at = now() + interval '60 seconds', heartbeat_at = now(), updated_at = now()
		FROM candidate
		WHERE j.id = candidate.id
		RETURNING j.id::text, j.workspace_id::text, j.run_id::text, j.kind, j.status, j.payload,
		          j.attempts, j.max_attempts, j.lease_owner, j.lease_expires_at, j.created_at`,
		workerName).Scan(&job.ID, &job.WorkspaceID, &job.RunID, &job.Kind, &job.Status, &job.Payload,
		&job.Attempts, &job.MaxAttempts, &job.LeaseOwner, &job.LeaseExpiresAt, &job.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Job{}, model.ErrNotFound
	}
	if err != nil {
		return model.Job{}, fmt.Errorf("claim job: %w", err)
	}
	return job, nil
}

func (s *Store) HeartbeatJob(ctx context.Context, jobID, workerName string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET heartbeat_at = now(), lease_expires_at = now() + interval '60 seconds', updated_at = now()
		WHERE id = $1::uuid AND lease_owner = $2 AND status = 'running'`, jobID, workerName)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) RequeueExpiredJobs(ctx context.Context) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		UPDATE jobs SET
			status = CASE WHEN attempts < max_attempts THEN 'queued' ELSE 'failed' END,
			available_at = now(),
			lease_owner = NULL, lease_expires_at = NULL,
			last_error = 'worker lease expired', updated_at = now(),
			completed_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END
		WHERE status = 'running' AND lease_expires_at < now()
		RETURNING run_id::text, status`)
	if err != nil {
		return 0, err
	}
	var failedRuns, requeuedRuns []string
	count := 0
	for rows.Next() {
		var runID, status string
		if err := rows.Scan(&runID, &status); err != nil {
			rows.Close()
			return 0, err
		}
		count++
		switch status {
		case "failed":
			failedRuns = append(failedRuns, runID)
		case "queued":
			requeuedRuns = append(requeuedRuns, runID)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, runID := range requeuedRuns {
		if _, err := tx.Exec(ctx, `
			UPDATE runs SET status = 'queued', started_at = NULL, exit_reason = 'retrying'
			WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID); err != nil {
			return 0, err
		}
	}
	for _, runID := range failedRuns {
		if _, err := tx.Exec(ctx, `
			UPDATE runs SET status = 'failed', completed_at = now(), exit_reason = 'worker_lease_expired'
			WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) RetryJob(ctx context.Context, jobID, runID, workerName string, attempt, delaySeconds int, lastError string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var leasedRunID string
	err = tx.QueryRow(ctx, `
		UPDATE jobs SET status = 'queued', available_at = now() + make_interval(secs => $4),
			lease_owner = NULL, lease_expires_at = NULL, last_error = $5, updated_at = now()
		WHERE id = $1::uuid AND status = 'running' AND attempts = $2 AND lease_owner = $3
		  AND lease_expires_at > now()
		RETURNING run_id::text`, jobID, attempt, workerName, delaySeconds, lastError).Scan(&leasedRunID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrLeaseLost
	}
	if err != nil {
		return fmt.Errorf("retry job: %w", err)
	}
	if leasedRunID != runID {
		return fmt.Errorf("retry job: lease run mismatch")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE runs SET status = 'queued', started_at = NULL, exit_reason = 'retrying'
		WHERE id = $1::uuid AND status IN ('running', 'queued')`, runID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ArtifactInput is the report a worker writes atomically with job completion.
type ArtifactInput struct {
	ToolID   *string
	Name     string
	Content  json.RawMessage
	Metadata json.RawMessage
}

// CompleteRunAndJob commits a worker result only while the caller still owns
// the job lease. The artifact, run state, completion event and audit row are
// written in the same transaction, so a stale or retried attempt cannot leave
// partial output behind.
func (s *Store) CompleteRunAndJob(ctx context.Context, workspaceID, jobID, runID, workerName string, attempt int, artifact ArtifactInput, actor model.Actor) (model.Artifact, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Artifact{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var leasedRunID string
	err = tx.QueryRow(ctx, `
		UPDATE jobs SET status = 'completed', completed_at = now(), updated_at = now(),
			lease_owner = NULL, lease_expires_at = NULL
		WHERE id = $1::uuid AND status = 'running' AND attempts = $2 AND lease_owner = $3
		  AND lease_expires_at > now()
		RETURNING run_id::text`, jobID, attempt, workerName).Scan(&leasedRunID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Artifact{}, model.ErrLeaseLost
	}
	if err != nil {
		return model.Artifact{}, fmt.Errorf("complete job: %w", err)
	}
	if leasedRunID != runID {
		return model.Artifact{}, fmt.Errorf("complete job: lease run mismatch")
	}

	tag, err := tx.Exec(ctx, `
		UPDATE runs SET status = 'completed', completed_at = now(), exit_reason = 'success',
			duration_ms = COALESCE(EXTRACT(EPOCH FROM (now() - started_at)) * 1000, 0)::int
		WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID)
	if err != nil {
		return model.Artifact{}, err
	}
	if tag.RowsAffected() == 0 {
		return model.Artifact{}, fmt.Errorf("%w: run is not active", model.ErrInvalidTransition)
	}

	item, err := insertArtifact(ctx, tx, model.Artifact{
		WorkspaceID:  workspaceID,
		RunID:        &runID,
		ToolID:       artifact.ToolID,
		Kind:         "report",
		Name:         artifact.Name,
		ContentType:  "application/json",
		Content:      artifact.Content,
		ContentBytes: artifact.Content,
		Metadata:     artifact.Metadata,
	})
	if err != nil {
		return model.Artifact{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE runs SET artifact_count = artifact_count + 1 WHERE id = $1::uuid`, runID); err != nil {
		return model.Artifact{}, err
	}
	if err := appendRunEvent(ctx, tx, runID, "run.completed", map[string]any{
		"job_id": jobID, "attempt": attempt, "artifact_id": item.ID,
	}); err != nil {
		return model.Artifact{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "run.completed", "run", runID, "success", map[string]any{
		"job_id": jobID, "attempt": attempt, "artifact_id": item.ID,
	})); err != nil {
		return model.Artifact{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Artifact{}, err
	}
	return item, nil
}

// FinishRunAndJob records a terminal failed or cancelled outcome while the
// caller still owns the job lease.
func (s *Store) FinishRunAndJob(ctx context.Context, workspaceID, jobID, runID, workerName string, attempt int, status, reason string, actor model.Actor) error {
	if status != "failed" && status != "cancelled" {
		return fmt.Errorf("%w: status must be failed or cancelled", model.ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var leasedRunID string
	err = tx.QueryRow(ctx, `
		UPDATE jobs SET status = $4, completed_at = now(), updated_at = now(),
			lease_owner = NULL, lease_expires_at = NULL
		WHERE id = $1::uuid AND status = 'running' AND attempts = $2 AND lease_owner = $3
		  AND lease_expires_at > now()
		RETURNING run_id::text`, jobID, attempt, workerName, status).Scan(&leasedRunID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrLeaseLost
	}
	if err != nil {
		return fmt.Errorf("finish job: %w", err)
	}
	if leasedRunID != runID {
		return fmt.Errorf("finish job: lease run mismatch")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE runs SET status = $2, completed_at = now(), exit_reason = $3,
			duration_ms = COALESCE(EXTRACT(EPOCH FROM (now() - started_at)) * 1000, 0)::int
		WHERE id = $1::uuid AND status IN ('queued', 'running')`, runID, status, reason); err != nil {
		return err
	}
	eventType := "run." + status
	detail := map[string]any{"job_id": jobID, "attempt": attempt, "reason": reason}
	if err := appendRunEvent(ctx, tx, runID, eventType, detail); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, eventType, "run", runID, "success", detail)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) RunArtifacts(ctx context.Context, runID string) ([]model.Artifact, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id::text, a.workspace_id::text, a.run_id::text, a.tool_id::text, t.slug, t.name,
		       a.engagement_id::text, a.kind, a.name, a.content_type, a.size_bytes, a.sha256,
		       '{}'::jsonb, a.metadata, a.idempotency_key, a.created_by::text, a.created_at, a.expires_at
		FROM artifacts a LEFT JOIN tools t ON t.id = a.tool_id
		WHERE a.run_id = $1::uuid ORDER BY a.created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Artifact{}
	for rows.Next() {
		var item model.Artifact
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.RunID, &item.ToolID, &item.ToolSlug, &item.ToolName,
			&item.EngagementID, &item.Kind, &item.Name, &item.ContentType, &item.SizeBytes, &item.SHA256,
			&item.Content, &item.Metadata, &item.IdempotencyKey, &item.CreatedBy, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SimulationMetrics(ctx context.Context, workspaceID string) (total, completed, failed, cancelled int64, meanMS int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE status = 'completed'),
		       count(*) FILTER (WHERE status = 'failed'),
		       count(*) FILTER (WHERE status = 'cancelled'),
		       COALESCE(avg(duration_ms) FILTER (WHERE duration_ms IS NOT NULL), 0)::bigint
		FROM runs WHERE workspace_id = $1::uuid`, workspaceID).Scan(&total, &completed, &failed, &cancelled, &meanMS)
	return
}

func (s *Store) RunActivity(ctx context.Context, workspaceID string) ([]model.ActivityPoint, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT to_char(day::date, 'YYYY-MM-DD'), count(r.id)
		FROM generate_series(current_date - interval '6 days', current_date, interval '1 day') AS day
		LEFT JOIN runs r ON r.workspace_id = $1::uuid AND r.type = 'simulation'
		 AND r.created_at >= day AND r.created_at < day + interval '1 day'
		GROUP BY day ORDER BY day`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []model.ActivityPoint{}
	for rows.Next() {
		var point model.ActivityPoint
		if err := rows.Scan(&point.Date, &point.Events); err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, rows.Err()
}
