package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) ListServiceAccounts(ctx context.Context, workspaceID string) ([]model.ServiceAccount, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, description, is_active, created_by::text, created_at, updated_at
		FROM service_accounts WHERE workspace_id = $1::uuid ORDER BY name`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list service accounts: %w", err)
	}
	defer rows.Close()
	items := []model.ServiceAccount{}
	for rows.Next() {
		var item model.ServiceAccount
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Description, &item.IsActive, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateServiceAccount(ctx context.Context, workspaceID, name, description string, actor model.Actor) (model.ServiceAccount, error) {
	id := uuid.NewString()
	item := model.ServiceAccount{ID: id, WorkspaceID: workspaceID, Name: name, Description: description, IsActive: true}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO service_accounts (id, workspace_id, name, description, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid)
		RETURNING created_at, updated_at`, id, workspaceID, name, description, nullableUUID(actor.ID)).Scan(&item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.ServiceAccount{}, fmt.Errorf("%w: a service account with this name already exists", model.ErrConflict)
		}
		return model.ServiceAccount{}, fmt.Errorf("create service account: %w", err)
	}
	if err := s.WriteAudit(ctx, newAuditEvent(workspaceID, actor, "service_account.created", "service_account", id, "success", map[string]any{"name": name})); err != nil {
		return model.ServiceAccount{}, err
	}
	return item, nil
}

func (s *Store) UpdateServiceAccount(ctx context.Context, workspaceID, id string, name, description *string, isActive *bool, actor model.Actor) (model.ServiceAccount, error) {
	var item model.ServiceAccount
	err := s.pool.QueryRow(ctx, `
		UPDATE service_accounts SET
			name = COALESCE($3, name),
			description = COALESCE($4, description),
			is_active = COALESCE($5, is_active),
			updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING id::text, workspace_id::text, name, description, is_active, created_by::text, created_at, updated_at`,
		id, workspaceID, optionalString(name), optionalString(description), isActive,
	).Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Description, &item.IsActive, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ServiceAccount{}, model.ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.ServiceAccount{}, fmt.Errorf("%w: a service account with this name already exists", model.ErrConflict)
		}
		return model.ServiceAccount{}, fmt.Errorf("update service account: %w", err)
	}
	if err := s.WriteAudit(ctx, newAuditEvent(workspaceID, actor, "service_account.updated", "service_account", id, "success", nil)); err != nil {
		return model.ServiceAccount{}, err
	}
	return item, nil
}

const apiKeyColumns = `
	k.id::text, k.workspace_id::text, k.service_account_id::text, sa.name,
	k.user_id::text, k.name, k.key_id, k.scopes, k.allowed_cidrs, k.rate_limit_per_minute,
	k.expires_at, k.last_used_at, k.revoked_at, k.created_by::text, k.created_at,
	COALESCE(sa.is_active, u.is_active, false), u.email, u.display_name`

type apiKeyScanner interface {
	Scan(dest ...any) error
}

func scanAPIKey(row apiKeyScanner) (model.APIKey, error) {
	var item model.APIKey
	err := row.Scan(
		&item.ID, &item.WorkspaceID, &item.ServiceAccountID, &item.ServiceAccount,
		&item.UserID, &item.Name, &item.KeyID, &item.Scopes, &item.AllowedCIDRs, &item.RateLimitPerMin,
		&item.ExpiresAt, &item.LastUsedAt, &item.RevokedAt, &item.CreatedBy, &item.CreatedAt,
		&item.OwnerIsActive, &item.OwnerEmail, &item.OwnerDisplayName,
	)
	if err == nil {
		item.KeyPrefix = keyDisplayPrefix(item.KeyID)
	}
	return item, err
}

func keyDisplayPrefix(keyID string) string {
	if len(keyID) < 8 {
		return "mnk_live_…"
	}
	return "mnk_live_" + keyID[:8] + "…"
}

func (s *Store) ListAPIKeys(ctx context.Context, workspaceID string) ([]model.APIKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+apiKeyColumns+`
		FROM api_keys k
		LEFT JOIN service_accounts sa ON sa.id = k.service_account_id
		LEFT JOIN users u ON u.id = k.user_id
		WHERE k.workspace_id = $1::uuid
		ORDER BY k.created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()
	items := []model.APIKey{}
	for rows.Next() {
		item, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListAPIKeysForUser(ctx context.Context, workspaceID, userID string) ([]model.APIKey, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+apiKeyColumns+`
		FROM api_keys k
		LEFT JOIN service_accounts sa ON sa.id = k.service_account_id
		LEFT JOIN users u ON u.id = k.user_id
		WHERE k.workspace_id = $1::uuid AND k.user_id = $2::uuid
		ORDER BY k.created_at DESC`, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("list user api keys: %w", err)
	}
	defer rows.Close()
	items := []model.APIKey{}
	for rows.Next() {
		item, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, item model.APIKey, secretHash string, actor model.Actor) (model.APIKey, error) {
	item.ID = uuid.NewString()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.APIKey{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO api_keys (id, workspace_id, service_account_id, user_id, name, key_id, secret_hash,
			scopes, allowed_cidrs, rate_limit_per_minute, expires_at, created_by)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11, $12::uuid)`,
		item.ID, item.WorkspaceID, nullableUUID(item.ServiceAccountID), nullableUUID(item.UserID), item.Name,
		item.KeyID, secretHash, item.Scopes, item.AllowedCIDRs, item.RateLimitPerMin, item.ExpiresAt, nullableUUID(actor.ID),
	)
	if err != nil {
		return model.APIKey{}, fmt.Errorf("create api key: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(item.WorkspaceID, actor, "api_key.created", "api_key", item.ID, "success", map[string]any{
		"scopes": item.Scopes,
		"name":   item.Name,
	})); err != nil {
		return model.APIKey{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.APIKey{}, err
	}
	return s.APIKeyByID(ctx, item.WorkspaceID, item.ID)
}

func (s *Store) APIKeyByID(ctx context.Context, workspaceID, id string) (model.APIKey, error) {
	item, err := scanAPIKey(s.pool.QueryRow(ctx, `
		SELECT `+apiKeyColumns+`
		FROM api_keys k
		LEFT JOIN service_accounts sa ON sa.id = k.service_account_id
		LEFT JOIN users u ON u.id = k.user_id
		WHERE k.workspace_id = $1::uuid AND k.id = $2::uuid`, workspaceID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.APIKey{}, model.ErrNotFound
	}
	return item, err
}

func (s *Store) APIKeyByPublicID(ctx context.Context, keyID string) (model.APIKey, string, error) {
	var secretHash string
	row := s.pool.QueryRow(ctx, `
		SELECT `+apiKeyColumns+`, k.secret_hash
		FROM api_keys k
		LEFT JOIN service_accounts sa ON sa.id = k.service_account_id
		LEFT JOIN users u ON u.id = k.user_id
		WHERE k.key_id = $1`, keyID)
	item, err := scanAPIKeyWithHash(row, &secretHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.APIKey{}, "", model.ErrNotFound
	}
	if err != nil {
		return model.APIKey{}, "", fmt.Errorf("load api key: %w", err)
	}
	return item, secretHash, nil
}

func scanAPIKeyWithHash(row pgx.Row, secretHash *string) (model.APIKey, error) {
	var item model.APIKey
	err := row.Scan(
		&item.ID, &item.WorkspaceID, &item.ServiceAccountID, &item.ServiceAccount,
		&item.UserID, &item.Name, &item.KeyID, &item.Scopes, &item.AllowedCIDRs, &item.RateLimitPerMin,
		&item.ExpiresAt, &item.LastUsedAt, &item.RevokedAt, &item.CreatedBy, &item.CreatedAt,
		&item.OwnerIsActive, &item.OwnerEmail, &item.OwnerDisplayName, secretHash,
	)
	if err == nil {
		item.KeyPrefix = keyDisplayPrefix(item.KeyID)
	}
	return item, err
}

func (s *Store) TouchAPIKey(ctx context.Context, id string) {
	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1::uuid AND (last_used_at IS NULL OR last_used_at < now() - interval '60 seconds')`, id)
}

// AllowAPIKeyRate increments the key's fixed one-minute window in PostgreSQL.
// The row-level upsert is atomic across gateway replicas, unlike the previous
// in-process counter.
func (s *Store) AllowAPIKeyRate(ctx context.Context, apiKeyID string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	var count int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO api_key_rate_windows (api_key_id, window_start, count)
		VALUES ($1::uuid, date_trunc('minute', now()), 1)
		ON CONFLICT (api_key_id, window_start)
		DO UPDATE SET count = api_key_rate_windows.count + 1
		RETURNING count`, apiKeyID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count <= limit, nil
}

func (s *Store) RevokeAPIKey(ctx context.Context, workspaceID, id string, actor model.Actor) (model.APIKey, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.APIKey{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL`, id, workspaceID)
	if err != nil {
		return model.APIKey{}, fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.APIKey{}, model.ErrNotFound
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "api_key.revoked", "api_key", id, "success", nil)); err != nil {
		return model.APIKey{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.APIKey{}, err
	}
	return s.APIKeyByID(ctx, workspaceID, id)
}

func (s *Store) RotateAPIKey(ctx context.Context, workspaceID, id, newKeyID, newSecretHash string, actor model.Actor) (model.APIKey, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.APIKey{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE api_keys SET key_id = $3, secret_hash = $4, revoked_at = NULL, last_used_at = NULL
		WHERE id = $1::uuid AND workspace_id = $2::uuid`, id, workspaceID, newKeyID, newSecretHash)
	if err != nil {
		return model.APIKey{}, fmt.Errorf("rotate api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.APIKey{}, model.ErrNotFound
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "api_key.rotated", "api_key", id, "success", nil)); err != nil {
		return model.APIKey{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.APIKey{}, err
	}
	return s.APIKeyByID(ctx, workspaceID, id)
}

func (s *Store) CountTools(ctx context.Context, workspaceID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM tools WHERE workspace_id = $1::uuid`, workspaceID).Scan(&count)
	return count, err
}

func (s *Store) JobCounts(ctx context.Context, workspaceID string) (queued, active int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'queued'), count(*) FILTER (WHERE status = 'running')
		FROM jobs WHERE workspace_id = $1::uuid`, workspaceID).Scan(&queued, &active)
	return
}

func (s *Store) CountActiveAPIKeys(ctx context.Context, workspaceID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM api_keys
		WHERE workspace_id = $1::uuid AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())`, workspaceID).Scan(&count)
	return count, err
}

func (s *Store) ServiceAccountActive(ctx context.Context, id string) (bool, error) {
	var active bool
	err := s.pool.QueryRow(ctx, `SELECT is_active FROM service_accounts WHERE id = $1::uuid`, id).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, model.ErrNotFound
	}
	return active, err
}

var _ = time.Now
