package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) DefaultWorkspace(ctx context.Context) (model.Workspace, error) {
	const q = `
		SELECT id::text, slug, name, created_at, updated_at
		FROM workspaces
		ORDER BY created_at ASC
		LIMIT 1`

	var w model.Workspace
	err := s.pool.QueryRow(ctx, q).Scan(&w.ID, &w.Slug, &w.Name, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Workspace{}, model.ErrNotFound
	}
	if err != nil {
		return model.Workspace{}, fmt.Errorf("load default workspace: %w", err)
	}
	return w, nil
}

func (s *Store) UserByID(ctx context.Context, userID string) (model.User, error) {
	var u model.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, email, display_name, password_hash, mfa_secret,
		       is_active, mfa_enabled, last_login_at, created_at, updated_at
		FROM users WHERE id = $1::uuid`, userID).Scan(
		&u.ID, &u.WorkspaceID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.MFASecret,
		&u.IsActive, &u.MFAEnabled, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	return u, err
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (s *Store) UserByEmail(ctx context.Context, workspaceID, email string) (model.User, error) {
	const q = `
		SELECT id::text, workspace_id::text, email, display_name, password_hash, mfa_secret,
		       is_active, mfa_enabled, last_login_at, created_at, updated_at
		FROM users
		WHERE workspace_id = $1::uuid AND lower(email) = lower($2)`

	var u model.User
	err := s.pool.QueryRow(ctx, q, workspaceID, email).Scan(
		&u.ID, &u.WorkspaceID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.MFASecret,
		&u.IsActive, &u.MFAEnabled, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("load user by email: %w", err)
	}
	return u, nil
}

func (s *Store) Identity(ctx context.Context, userID string) (model.Identity, error) {
	identity := model.Identity{Roles: []string{}, Permissions: []string{}}

	const userQuery = `
		SELECT id::text, workspace_id::text, email, display_name, password_hash, mfa_secret,
		       is_active, mfa_enabled, last_login_at, created_at, updated_at
		FROM users WHERE id = $1::uuid`
	err := s.pool.QueryRow(ctx, userQuery, userID).Scan(
		&identity.User.ID, &identity.User.WorkspaceID, &identity.User.Email, &identity.User.DisplayName,
		&identity.User.PasswordHash, &identity.User.MFASecret, &identity.User.IsActive, &identity.User.MFAEnabled,
		&identity.User.LastLoginAt, &identity.User.CreatedAt, &identity.User.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Identity{}, model.ErrNotFound
	}
	if err != nil {
		return model.Identity{}, fmt.Errorf("load identity: %w", err)
	}

	roleRows, err := s.pool.Query(ctx, `
		SELECT r.key
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1::uuid
		ORDER BY r.key`, userID)
	if err != nil {
		return model.Identity{}, fmt.Errorf("load roles: %w", err)
	}
	defer roleRows.Close()
	for roleRows.Next() {
		var role string
		if err := roleRows.Scan(&role); err != nil {
			return model.Identity{}, fmt.Errorf("scan role: %w", err)
		}
		identity.Roles = append(identity.Roles, role)
	}
	if err := roleRows.Err(); err != nil {
		return model.Identity{}, fmt.Errorf("iterate roles: %w", err)
	}

	permRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT rp.permission_key
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		WHERE ur.user_id = $1::uuid
		ORDER BY rp.permission_key`, userID)
	if err != nil {
		return model.Identity{}, fmt.Errorf("load permissions: %w", err)
	}
	defer permRows.Close()
	for permRows.Next() {
		var permission string
		if err := permRows.Scan(&permission); err != nil {
			return model.Identity{}, fmt.Errorf("scan permission: %w", err)
		}
		identity.Permissions = append(identity.Permissions, permission)
	}
	if err := permRows.Err(); err != nil {
		return model.Identity{}, fmt.Errorf("iterate permissions: %w", err)
	}

	return identity, nil
}

// BootstrapAdmin creates the first administrator if the workspace has no users.
// The advisory lock prevents two gateway instances from racing on first boot.
func (s *Store) BootstrapAdmin(ctx context.Context, workspaceID, email, displayName, passwordHash string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin bootstrap transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('monarch.bootstrap'))`); err != nil {
		return false, fmt.Errorf("acquire bootstrap lock: %w", err)
	}

	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return false, nil
	}

	var roleID string
	if err := tx.QueryRow(ctx,
		`SELECT id::text FROM roles WHERE workspace_id = $1::uuid AND key = 'super_admin'`, workspaceID,
	).Scan(&roleID); err != nil {
		return false, fmt.Errorf("load super_admin role: %w", err)
	}

	userID := uuid.NewString()
	const insertUser = `
		INSERT INTO users (id, workspace_id, email, display_name, password_hash)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)`
	if _, err := tx.Exec(ctx, insertUser, userID, workspaceID, strings.ToLower(email), displayName, passwordHash); err != nil {
		return false, fmt.Errorf("insert bootstrap user: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id) VALUES ($1::uuid, $2::uuid)`, userID, roleID,
	); err != nil {
		return false, fmt.Errorf("assign bootstrap role: %w", err)
	}

	event := model.AuditEvent{
		ID:           uuid.NewString(),
		WorkspaceID:  workspaceID,
		ActorType:    "system",
		Action:       "user.bootstrap",
		ResourceType: "user",
		ResourceID:   &userID,
		Outcome:      "success",
		Metadata:     []byte(`{"role":"super_admin"}`),
	}
	if err := insertAudit(ctx, tx, event); err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit bootstrap: %w", err)
	}
	return true, nil
}

func (s *Store) UpdateLastLogin(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET last_login_at = now(), updated_at = now() WHERE id = $1::uuid`, userID)
	if err != nil {
		return fmt.Errorf("update last login: %w", err)
	}
	return nil
}

// UpdatePassword changes the user's password and revokes every other active
// session in the same transaction. The audit row is committed with the change.
func (s *Store) UpdatePassword(ctx context.Context, userID, currentSessionID, passwordHash string, audit model.AuditEvent) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin password transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1::uuid`,
		userID, passwordHash,
	)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}

	_, err = tx.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE user_id = $1::uuid AND id <> $2::uuid AND revoked_at IS NULL`,
		userID, currentSessionID,
	)
	if err != nil {
		return fmt.Errorf("revoke other sessions: %w", err)
	}

	if err := insertAudit(ctx, tx, audit); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit password change: %w", err)
	}
	return nil
}
