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

const userSummaryColumns = `
	u.id::text, u.workspace_id::text, u.email, u.display_name, u.password_hash, u.mfa_secret,
	u.is_active, u.mfa_enabled, u.last_login_at, u.created_at, u.updated_at,
	COALESCE(array_agg(r.key ORDER BY r.key) FILTER (WHERE r.key IS NOT NULL), '{}')`

func (s *Store) ListUsers(ctx context.Context, workspaceID string) ([]model.UserSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userSummaryColumns+`
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE u.workspace_id = $1::uuid
		GROUP BY u.id
		ORDER BY u.created_at ASC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := []model.UserSummary{}
	for rows.Next() {
		var user model.UserSummary
		if err := rows.Scan(
			&user.ID, &user.WorkspaceID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.MFASecret,
			&user.IsActive, &user.MFAEnabled, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.Roles,
		); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (s *Store) ListRoles(ctx context.Context, workspaceID string) ([]model.Role, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.key, r.name, r.description,
		       COALESCE(array_agg(rp.permission_key ORDER BY rp.permission_key) FILTER (WHERE rp.permission_key IS NOT NULL), '{}')
		FROM roles r
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		WHERE r.workspace_id = $1::uuid
		GROUP BY r.id
		ORDER BY r.key`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()

	roles := []model.Role{}
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ID, &role.Key, &role.Name, &role.Description, &role.Permissions); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}
	return roles, nil
}

func (s *Store) CreateUser(ctx context.Context, workspaceID, email, displayName, passwordHash string, roleKeys []string, actor model.Actor) (model.UserSummary, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.UserSummary{}, fmt.Errorf("begin user transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, workspace_id, email, display_name, password_hash)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)`,
		userID, workspaceID, strings.ToLower(strings.TrimSpace(email)), displayName, passwordHash,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.UserSummary{}, fmt.Errorf("%w: a user with this email already exists", model.ErrConflict)
		}
		return model.UserSummary{}, fmt.Errorf("insert user: %w", err)
	}

	roles, err := assignRoles(ctx, tx, workspaceID, userID, roleKeys)
	if err != nil {
		return model.UserSummary{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "user.created", "user", userID, "success", map[string]any{"roles": roles})); err != nil {
		return model.UserSummary{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.UserSummary{}, fmt.Errorf("commit user: %w", err)
	}

	user, err := s.userSummary(ctx, workspaceID, userID)
	if err != nil {
		return model.UserSummary{}, err
	}
	return user, nil
}

func (s *Store) UpdateUser(ctx context.Context, workspaceID, userID string, displayName *string, isActive *bool, roleKeys []string, actor model.Actor) (model.UserSummary, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.UserSummary{}, fmt.Errorf("begin user update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentActive bool
	if err := tx.QueryRow(ctx, `SELECT is_active FROM users WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`, userID, workspaceID).Scan(&currentActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.UserSummary{}, model.ErrNotFound
		}
		return model.UserSummary{}, fmt.Errorf("lock user: %w", err)
	}

	if displayName != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET display_name = $2, updated_at = now() WHERE id = $1::uuid`, userID, *displayName); err != nil {
			return model.UserSummary{}, fmt.Errorf("update user name: %w", err)
		}
	}
	if isActive != nil && *isActive != currentActive {
		if !*isActive {
			var currentlySuperAdmin bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
					WHERE ur.user_id = $1::uuid AND r.key = 'super_admin'
				)`, userID).Scan(&currentlySuperAdmin); err != nil {
				return model.UserSummary{}, err
			}
			if currentlySuperAdmin {
				ok, err := hasOtherActiveSuperAdmin(ctx, tx, workspaceID, userID)
				if err != nil {
					return model.UserSummary{}, err
				}
				if !ok {
					return model.UserSummary{}, fmt.Errorf("%w: cannot disable the last active super administrator", model.ErrInvalidTransition)
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET is_active = $2, updated_at = now() WHERE id = $1::uuid`, userID, *isActive); err != nil {
			return model.UserSummary{}, fmt.Errorf("update user state: %w", err)
		}
	}

	var roles []string
	if roleKeys != nil {
		var currentlySuperAdmin bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
				WHERE ur.user_id = $1::uuid AND r.key = 'super_admin'
			)`, userID).Scan(&currentlySuperAdmin); err != nil {
			return model.UserSummary{}, err
		}
		if currentlySuperAdmin && !containsString(roleKeys, "super_admin") {
			ok, err := hasOtherActiveSuperAdmin(ctx, tx, workspaceID, userID)
			if err != nil {
				return model.UserSummary{}, err
			}
			if !ok {
				return model.UserSummary{}, fmt.Errorf("%w: cannot remove super administrator from the last active administrator", model.ErrInvalidTransition)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1::uuid`, userID); err != nil {
			return model.UserSummary{}, fmt.Errorf("clear user roles: %w", err)
		}
		roles, err = assignRoles(ctx, tx, workspaceID, userID, roleKeys)
		if err != nil {
			return model.UserSummary{}, err
		}
	} else {
		rows, err := tx.Query(ctx, `SELECT r.key FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1::uuid`, userID)
		if err != nil {
			return model.UserSummary{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				return model.UserSummary{}, err
			}
			roles = append(roles, key)
		}
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "user.updated", "user", userID, "success", map[string]any{"roles": roles})); err != nil {
		return model.UserSummary{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.UserSummary{}, fmt.Errorf("commit user update: %w", err)
	}
	return s.userSummary(ctx, workspaceID, userID)
}

func (s *Store) ResetUserPassword(ctx context.Context, workspaceID, userID, passwordHash string, actor model.Actor) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin password reset: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1::uuid AND workspace_id = $3::uuid`, userID, passwordHash, workspaceID)
	if err != nil {
		return fmt.Errorf("reset password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1::uuid AND revoked_at IS NULL`, userID); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "user.password.reset", "user", userID, "success", nil)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) userSummary(ctx context.Context, workspaceID, userID string) (model.UserSummary, error) {
	var user model.UserSummary
	err := s.pool.QueryRow(ctx, `
		SELECT `+userSummaryColumns+`
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE u.workspace_id = $1::uuid AND u.id = $2::uuid
		GROUP BY u.id`, workspaceID, userID).Scan(
		&user.ID, &user.WorkspaceID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.MFASecret,
		&user.IsActive, &user.MFAEnabled, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.Roles,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.UserSummary{}, model.ErrNotFound
	}
	if err != nil {
		return model.UserSummary{}, fmt.Errorf("load user summary: %w", err)
	}
	return user, nil
}

func assignRoles(ctx context.Context, tx pgx.Tx, workspaceID, userID string, roleKeys []string) ([]string, error) {
	if len(roleKeys) == 0 {
		return []string{}, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, key FROM roles
		WHERE workspace_id = $1::uuid AND key = ANY($2::text[])`, workspaceID, roleKeys)
	if err != nil {
		return nil, fmt.Errorf("load roles: %w", err)
	}
	defer rows.Close()
	found := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		found[key] = id
	}
	if len(found) != len(roleKeys) {
		return nil, fmt.Errorf("%w: one or more roles do not exist", model.ErrInvalid)
	}
	assigned := make([]string, 0, len(roleKeys))
	for _, key := range roleKeys {
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1::uuid, $2::uuid) ON CONFLICT DO NOTHING`, userID, found[key]); err != nil {
			return nil, fmt.Errorf("assign role %s: %w", key, err)
		}
		assigned = append(assigned, key)
	}
	return assigned, nil
}

func containsString(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func hasOtherActiveSuperAdmin(ctx context.Context, tx pgx.Tx, workspaceID, excludedUserID string) (bool, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT count(DISTINCT u.id)
		FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id
		WHERE u.workspace_id = $1::uuid AND u.is_active = true AND r.key = 'super_admin'
		  AND u.id <> $2::uuid`, workspaceID, excludedUserID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("count super administrators: %w", err)
	}
	return count > 0, nil
}
