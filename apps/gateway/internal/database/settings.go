package database

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) ListSettings(ctx context.Context, workspaceID string) ([]model.Setting, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT key, value, updated_at FROM system_settings
		WHERE workspace_id = $1::uuid AND key NOT LIKE 'internal.%'
		ORDER BY key`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()
	items := []model.Setting{}
	for rows.Next() {
		var item model.Setting
		if err := rows.Scan(&item.Key, &item.Value, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetSetting(ctx context.Context, workspaceID, key string) (json.RawMessage, error) {
	var value json.RawMessage
	err := s.pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE workspace_id = $1::uuid AND key = $2`, workspaceID, key).Scan(&value)
	if err != nil {
		return nil, err
	}
	return value, nil
}

func (s *Store) IntSetting(ctx context.Context, workspaceID, key string, fallback int) int {
	raw, err := s.GetSetting(ctx, workspaceID, key)
	if err != nil {
		return fallback
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return fallback
	}
	return value
}

func (s *Store) BoolSetting(ctx context.Context, workspaceID, key string, fallback bool) bool {
	raw, err := s.GetSetting(ctx, workspaceID, key)
	if err != nil {
		return fallback
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return fallback
	}
	return value
}

func (s *Store) SetSettings(ctx context.Context, workspaceID string, values map[string]any, actor model.Actor) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for key, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode setting %s: %w", key, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO system_settings (workspace_id, key, value, updated_by, updated_at)
			VALUES ($1::uuid, $2, $3::jsonb, $4::uuid, now())
			ON CONFLICT (workspace_id, key)
			DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			workspaceID, key, encoded, nullableUUID(actor.ID)); err != nil {
			return fmt.Errorf("upsert setting %s: %w", key, err)
		}
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "settings.updated", "settings", workspaceID, "success", map[string]any{"updated": len(values)})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func IntValue(value int) string { return strconv.Itoa(value) }
