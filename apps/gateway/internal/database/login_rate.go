package database

import (
	"context"
	"fmt"
)

// AllowLoginRate increments a fixed one-minute authentication budget in
// PostgreSQL. The atomic upsert is shared by every gateway replica, unlike the
// previous per-process limiter.
func (s *Store) AllowLoginRate(ctx context.Context, workspaceID, scope, key string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	var count int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO login_rate_windows (workspace_id, scope, key, window_start, count)
		VALUES ($1::uuid, $2, $3, date_trunc('minute', now()), 1)
		ON CONFLICT (workspace_id, scope, key, window_start)
		DO UPDATE SET count = login_rate_windows.count + 1
		RETURNING count`, workspaceID, scope, key).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("increment login rate window: %w", err)
	}
	return count <= limit, nil
}

// ResetLoginRate clears a successful authentication from future windows so a
// valid login is not penalised by earlier failed attempts.
func (s *Store) ResetLoginRate(ctx context.Context, workspaceID, scope, key string) error {
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM login_rate_windows
		WHERE workspace_id = $1::uuid AND scope = $2 AND key = $3`, workspaceID, scope, key); err != nil {
		return fmt.Errorf("reset login rate window: %w", err)
	}
	return nil
}
