package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) SetMFAPendingSecret(ctx context.Context, userID, encryptedSecret string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET mfa_pending_secret = $2 WHERE id = $1::uuid`, userID, encryptedSecret)
	if err != nil {
		return fmt.Errorf("store pending MFA secret: %w", err)
	}
	return nil
}

func (s *Store) EnableMFA(ctx context.Context, userID, encryptedSecret string, recoveryHashes []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin MFA enable: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE users SET mfa_secret = $2, mfa_pending_secret = NULL, mfa_enabled = true, updated_at = now()
		WHERE id = $1::uuid`, userID, encryptedSecret)
	if err != nil {
		return fmt.Errorf("enable MFA: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1::uuid`, userID); err != nil {
		return err
	}
	for _, hash := range recoveryHashes {
		if _, err := tx.Exec(ctx, `INSERT INTO mfa_recovery_codes (id, user_id, code_hash) VALUES ($1::uuid, $2::uuid, $3)`, uuid.NewString(), userID, hash); err != nil {
			return fmt.Errorf("insert recovery code: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) DisableMFA(ctx context.Context, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE users SET mfa_secret = NULL, mfa_pending_secret = NULL, mfa_enabled = false, updated_at = now() WHERE id = $1::uuid`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1::uuid`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) MFAState(ctx context.Context, userID string) (bool, *string, *string, error) {
	var enabled bool
	var secret, pending *string
	err := s.pool.QueryRow(ctx, `SELECT mfa_enabled, mfa_secret, mfa_pending_secret FROM users WHERE id = $1::uuid`, userID).
		Scan(&enabled, &secret, &pending)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil, nil, model.ErrNotFound
		}
		return false, nil, nil, fmt.Errorf("load MFA state: %w", err)
	}
	return enabled, secret, pending, nil
}

func (s *Store) CreateMFAChallenge(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mfa_challenges (id, user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4)`, uuid.NewString(), userID, tokenHash, expiresAt)
	if err != nil {
		return fmt.Errorf("create MFA challenge: %w", err)
	}
	return nil
}

func (s *Store) MFAChallengeUser(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `
		SELECT user_id::text FROM mfa_challenges
		WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > now()`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", model.ErrUnauthorized
	}
	return userID, err
}

func (s *Store) ConsumeMFAChallenge(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `
		UPDATE mfa_challenges SET consumed_at = now()
		WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > now()
		RETURNING user_id::text`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", model.ErrUnauthorized
	}
	if err != nil {
		return "", fmt.Errorf("consume MFA challenge: %w", err)
	}
	return userID, nil
}

func (s *Store) UseRecoveryCode(ctx context.Context, userID, codeHash string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE mfa_recovery_codes SET used_at = now()
		WHERE user_id = $1::uuid AND code_hash = $2 AND used_at IS NULL`, userID, codeHash)
	if err != nil {
		return false, fmt.Errorf("use recovery code: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) CleanupMFAChallenges(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM mfa_challenges WHERE expires_at < now() - interval '1 day' OR consumed_at < now() - interval '1 day'`)
	return err
}
