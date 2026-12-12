package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) CreateOIDCState(ctx context.Context, workspaceID, state, nonce, redirectPath string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oidc_states (workspace_id, state, nonce, redirect_path, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5)`,
		workspaceID, state, nonce, redirectPath, expiresAt)
	return err
}

func (s *Store) ConsumeOIDCState(ctx context.Context, workspaceID, state string) (string, string, error) {
	var nonce, redirectPath string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM oidc_states
		WHERE workspace_id = $1::uuid AND state = $2 AND expires_at > now()
		RETURNING nonce, redirect_path`, workspaceID, state).Scan(&nonce, &redirectPath)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", model.ErrUnauthorized
	}
	return nonce, redirectPath, err
}

func (s *Store) OIDCUser(ctx context.Context, issuer, subject string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `SELECT user_id::text FROM oidc_identities WHERE issuer = $1 AND subject = $2`, issuer, subject).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", model.ErrNotFound
	}
	return userID, err
}

func (s *Store) LinkOIDCIdentity(ctx context.Context, userID, issuer, subject, email string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oidc_identities (id, user_id, issuer, subject, email)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		ON CONFLICT (issuer, subject) DO NOTHING`, uuid.NewString(), userID, issuer, subject, email)
	return err
}

func (s *Store) CreateOIDCUser(ctx context.Context, workspaceID, email, displayName, roleKey string) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	userID := uuid.NewString()
	email = strings.ToLower(strings.TrimSpace(email))
	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, workspace_id, email, display_name, password_hash)
		VALUES ($1::uuid, $2::uuid, $3, $4, '!oidc-no-local-password')`,
		userID, workspaceID, email, displayName)
	if err != nil {
		return model.User{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		SELECT $1::uuid, id FROM roles WHERE workspace_id = $2::uuid AND key = $3`,
		userID, workspaceID, roleKey); err != nil {
		return model.User{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, model.Actor{Type: "system"}, "user.oidc.created", "user", userID, "success", map[string]any{"email": email, "role": roleKey})); err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, err
	}
	var user model.User
	err = s.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, email, display_name, password_hash, mfa_secret,
		       is_active, mfa_enabled, last_login_at, created_at, updated_at
		FROM users WHERE id = $1::uuid`, userID).
		Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.MFASecret,
			&user.IsActive, &user.MFAEnabled, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return model.User{}, fmt.Errorf("load OIDC user: %w", err)
	}
	return user, nil
}
