package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const labTargetColumns = `id::text, workspace_id::text, url, label, enabled, created_by::text, created_at, updated_at`

func (s *Store) ListLabTargets(ctx context.Context, workspaceID string) ([]model.LabTarget, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+labTargetColumns+`
		FROM lab_targets
		WHERE workspace_id = $1::uuid
		ORDER BY created_at ASC, url ASC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list lab targets: %w", err)
	}
	defer rows.Close()
	items := []model.LabTarget{}
	for rows.Next() {
		var item model.LabTarget
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.URL, &item.Label, &item.Enabled, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateLabTarget(ctx context.Context, workspaceID, targetURL, label string, actor model.Actor) (model.LabTarget, error) {
	targetURL = strings.TrimSpace(targetURL)
	label = strings.TrimSpace(label)
	if targetURL == "" || len(targetURL) > 2000 {
		return model.LabTarget{}, fmt.Errorf("%w: target URL is required and must be at most 2000 characters", model.ErrInvalid)
	}
	if len(label) > 120 {
		return model.LabTarget{}, fmt.Errorf("%w: label must be at most 120 characters", model.ErrInvalid)
	}
	id := uuid.NewString()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.LabTarget{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var item model.LabTarget
	err = tx.QueryRow(ctx, `
		INSERT INTO lab_targets (id, workspace_id, url, label, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid)
		RETURNING `+labTargetColumns,
		id, workspaceID, targetURL, label, nullableUUID(actor.ID),
	).Scan(&item.ID, &item.WorkspaceID, &item.URL, &item.Label, &item.Enabled, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.LabTarget{}, fmt.Errorf("%w: this target is already in the allowlist", model.ErrConflict)
		}
		return model.LabTarget{}, fmt.Errorf("create lab target: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "lab_target.created", "lab_target", id, "success", map[string]any{
		"url": item.URL, "label": item.Label,
	})); err != nil {
		return model.LabTarget{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.LabTarget{}, err
	}
	return item, nil
}

func (s *Store) DeleteLabTarget(ctx context.Context, workspaceID, id string, actor model.Actor) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var targetURL, label string
	err = tx.QueryRow(ctx, `
		DELETE FROM lab_targets WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING url, label`, id, workspaceID).Scan(&targetURL, &label)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete lab target: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "lab_target.deleted", "lab_target", id, "success", map[string]any{
		"url": targetURL, "label": label,
	})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SeedLabTargets inserts the environment allowlist once per workspace. A
// system setting records that seeding happened, so deleting every runtime
// target stays effective across restarts instead of restoring the env seed.
func (s *Store) SeedLabTargets(ctx context.Context, workspaceID string, urls []string, actor model.Actor) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('monarch.lab_targets_seed'))`); err != nil {
		return 0, fmt.Errorf("acquire lab target seed lock: %w", err)
	}
	var seeded bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM system_settings
			WHERE workspace_id = $1::uuid AND key = 'internal.lab_targets_seeded'
		)`, workspaceID).Scan(&seeded); err != nil {
		return 0, fmt.Errorf("read lab target seed state: %w", err)
	}
	if seeded {
		return 0, nil
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM lab_targets WHERE workspace_id = $1::uuid`, workspaceID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count lab targets: %w", err)
	}
	inserted := 0
	if count == 0 {
		for _, targetURL := range urls {
			tag, err := tx.Exec(ctx, `
				INSERT INTO lab_targets (id, workspace_id, url, label, created_by)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid)
				ON CONFLICT (workspace_id, url) DO NOTHING`,
				uuid.NewString(), workspaceID, targetURL, "Seeded from environment", nullableUUID(actor.ID))
			if err != nil {
				return 0, fmt.Errorf("seed lab target: %w", err)
			}
			inserted += int(tag.RowsAffected())
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO system_settings (workspace_id, key, value)
		VALUES ($1::uuid, 'internal.lab_targets_seeded', 'true'::jsonb)
		ON CONFLICT (workspace_id, key) DO UPDATE SET value = 'true'::jsonb, updated_at = now()`,
		workspaceID); err != nil {
		return 0, fmt.Errorf("record lab target seed state: %w", err)
	}
	if inserted > 0 {
		if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "lab_target.seeded", "lab_target", workspaceID, "success", map[string]any{
			"targets": urls,
		})); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return inserted, nil
}
