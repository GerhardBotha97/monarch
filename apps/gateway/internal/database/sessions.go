package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) CreateSession(ctx context.Context, session model.Session, tokenHash string, audit model.AuditEvent) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin session transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		INSERT INTO sessions (id, user_id, token_hash, ip_address, user_agent, created_at, last_seen_at, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)`
	if _, err := tx.Exec(ctx, q,
		session.ID, session.UserID, tokenHash, session.IPAddress, session.UserAgent,
		session.CreatedAt, session.LastSeenAt, session.ExpiresAt,
	); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	if err := insertAudit(ctx, tx, audit); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit session: %w", err)
	}
	return nil
}

func (s *Store) SessionByTokenHash(ctx context.Context, tokenHash string) (model.Session, model.User, error) {
	const q = `
		SELECT s.id::text, s.user_id::text, s.created_at, s.last_seen_at, s.expires_at,
		       s.revoked_at, s.ip_address, s.user_agent,
		       u.id::text, u.workspace_id::text, u.email, u.display_name, u.password_hash, u.mfa_secret,
		       u.is_active, u.mfa_enabled, u.last_login_at, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1`

	var session model.Session
	var user model.User
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(
		&session.ID, &session.UserID, &session.CreatedAt, &session.LastSeenAt, &session.ExpiresAt,
		&session.RevokedAt, &session.IPAddress, &session.UserAgent,
		&user.ID, &user.WorkspaceID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.MFASecret,
		&user.IsActive, &user.MFAEnabled, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Session{}, model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.Session{}, model.User{}, fmt.Errorf("load session: %w", err)
	}
	return session, user, nil
}

func (s *Store) TouchSession(ctx context.Context, sessionID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET last_seen_at = now()
		WHERE id = $1::uuid AND last_seen_at < now() - interval '60 seconds'`, sessionID)
	if err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

func (s *Store) RevokeSession(ctx context.Context, userID, sessionID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND revoked_at IS NULL`, sessionID, userID)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (s *Store) RevokeSessionByHash(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke session by hash: %w", err)
	}
	return nil
}

func (s *Store) ListSessions(ctx context.Context, userID string) ([]model.Session, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id::text, created_at, last_seen_at, expires_at, revoked_at, ip_address, user_agent
		FROM sessions
		WHERE user_id = $1::uuid AND revoked_at IS NULL AND expires_at > now()
		ORDER BY last_seen_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	sessions := []model.Session{}
	for rows.Next() {
		var session model.Session
		if err := rows.Scan(
			&session.ID, &session.UserID, &session.CreatedAt, &session.LastSeenAt,
			&session.ExpiresAt, &session.RevokedAt, &session.IPAddress, &session.UserAgent,
		); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}
	return sessions, nil
}

func (s *Store) CountActiveSessions(ctx context.Context, workspaceID string, idle time.Duration) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE u.workspace_id = $1::uuid
		  AND s.revoked_at IS NULL
		  AND s.expires_at > now()
		  AND s.last_seen_at > now() - make_interval(secs => $2)`,
		workspaceID, idle.Seconds(),
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active sessions: %w", err)
	}
	return count, nil
}
