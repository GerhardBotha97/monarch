package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

// LabLLMSettings is the runtime LLM configuration shared by the lab tools.
// APIKeyCiphertext is encrypted by the caller before it reaches the database.
type LabLLMSettings struct {
	Model            string
	BaseURL          string
	APIKeyCiphertext string
	APIKeyHint       string
	UpdatedAt        time.Time
}

func (s *Store) GetLabLLMSettings(ctx context.Context, workspaceID string) (LabLLMSettings, error) {
	var settings LabLLMSettings
	err := s.pool.QueryRow(ctx, `
		SELECT model, base_url, api_key_ciphertext, api_key_hint, updated_at
		FROM lab_llm_settings WHERE workspace_id = $1::uuid`, workspaceID).
		Scan(&settings.Model, &settings.BaseURL, &settings.APIKeyCiphertext, &settings.APIKeyHint, &settings.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LabLLMSettings{}, nil
	}
	if err != nil {
		return LabLLMSettings{}, fmt.Errorf("get lab LLM settings: %w", err)
	}
	return settings, nil
}

func (s *Store) SaveLabLLMSettings(ctx context.Context, workspaceID string, settings LabLLMSettings, actor model.Actor) (LabLLMSettings, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return LabLLMSettings{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, `
		INSERT INTO lab_llm_settings (workspace_id, model, base_url, api_key_ciphertext, api_key_hint, updated_by, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid, now())
		ON CONFLICT (workspace_id) DO UPDATE SET
			model = EXCLUDED.model,
			base_url = EXCLUDED.base_url,
			api_key_ciphertext = EXCLUDED.api_key_ciphertext,
			api_key_hint = EXCLUDED.api_key_hint,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
		RETURNING model, base_url, api_key_ciphertext, api_key_hint, updated_at`,
		workspaceID, settings.Model, settings.BaseURL, settings.APIKeyCiphertext, settings.APIKeyHint, nullableUUID(actor.ID)).
		Scan(&settings.Model, &settings.BaseURL, &settings.APIKeyCiphertext, &settings.APIKeyHint, &settings.UpdatedAt); err != nil {
		return LabLLMSettings{}, fmt.Errorf("save lab LLM settings: %w", err)
	}
	event := newAuditEvent(workspaceID, actor, "lab.llm.updated", "lab_llm", workspaceID, "success", map[string]any{
		"model":    settings.Model,
		"base_url": settings.BaseURL,
		"key_set":  settings.APIKeyCiphertext != "",
	})
	if err := insertAudit(ctx, tx, event); err != nil {
		return LabLLMSettings{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return LabLLMSettings{}, err
	}
	return settings, nil
}

func (s *Store) ClearLabLLMSettings(ctx context.Context, workspaceID string, actor model.Actor) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM lab_llm_settings WHERE workspace_id = $1::uuid`, workspaceID); err != nil {
		return fmt.Errorf("clear lab LLM settings: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "lab.llm.cleared", "lab_llm", workspaceID, "success", nil)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
