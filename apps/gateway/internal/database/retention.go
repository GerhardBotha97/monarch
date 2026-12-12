package database

import (
	"context"
	"fmt"
)

type RetentionResult struct {
	RunLogs  int64
	Runs     int64
	Reports  int64
	Audit    int64
	Sessions int64
}

func (s *Store) CleanupRetention(ctx context.Context) (RetentionResult, error) {
	result := RetentionResult{}
	workspaces, err := s.pool.Query(ctx, `SELECT id::text FROM workspaces`)
	if err != nil {
		return result, err
	}
	defer workspaces.Close()
	ids := []string{}
	for workspaces.Next() {
		var id string
		if err := workspaces.Scan(&id); err != nil {
			return result, err
		}
		ids = append(ids, id)
	}
	for _, workspaceID := range ids {
		ctx = WithWorkspace(ctx, workspaceID)
		runDays := s.IntSetting(ctx, workspaceID, "retention.run_days", 365)
		logDays := s.IntSetting(ctx, workspaceID, "retention.log_days", 90)
		reportDays := s.IntSetting(ctx, workspaceID, "retention.report_days", 365)
		auditDays := s.IntSetting(ctx, workspaceID, "retention.audit_days", 365)

		tag, err := s.pool.Exec(ctx, `
			DELETE FROM run_logs WHERE created_at < now() - make_interval(days => $1)
			  AND run_id IN (SELECT id FROM runs WHERE workspace_id = $2::uuid)`, logDays, workspaceID)
		if err != nil {
			return result, fmt.Errorf("delete old run logs: %w", err)
		}
		result.RunLogs += tag.RowsAffected()

		tag, err = s.pool.Exec(ctx, `
			DELETE FROM runs WHERE workspace_id = $1::uuid
			  AND created_at < now() - make_interval(days => $2)
			  AND status IN ('completed', 'failed', 'cancelled')`, workspaceID, runDays)
		if err != nil {
			return result, fmt.Errorf("delete old runs: %w", err)
		}
		result.Runs += tag.RowsAffected()

		tag, err = s.pool.Exec(ctx, `
			DELETE FROM artifacts WHERE workspace_id = $1::uuid
			  AND created_at < now() - make_interval(days => $2)`, workspaceID, reportDays)
		if err != nil {
			return result, fmt.Errorf("delete old reports: %w", err)
		}
		result.Reports += tag.RowsAffected()

		tag, err = s.pool.Exec(ctx, `
			DELETE FROM audit_events WHERE workspace_id = $1::uuid
			  AND created_at < now() - make_interval(days => $2)`, workspaceID, auditDays)
		if err != nil {
			return result, fmt.Errorf("delete old audit events: %w", err)
		}
		result.Audit += tag.RowsAffected()

		tag, err = s.pool.Exec(ctx, `
			DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE workspace_id = $1::uuid)
			  AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days')`, workspaceID)
		if err != nil {
			return result, fmt.Errorf("delete expired sessions: %w", err)
		}
		result.Sessions += tag.RowsAffected()

		_, _ = s.pool.Exec(ctx, `DELETE FROM oidc_states WHERE workspace_id = $1::uuid AND expires_at < now() - interval '1 day'`, workspaceID)
		_, _ = s.pool.Exec(ctx, `DELETE FROM mfa_challenges WHERE user_id IN (SELECT id FROM users WHERE workspace_id = $1::uuid) AND (expires_at < now() - interval '1 day' OR consumed_at < now() - interval '1 day')`, workspaceID)
		_, _ = s.pool.Exec(ctx, `DELETE FROM api_key_rate_windows WHERE api_key_id IN (SELECT id FROM api_keys WHERE workspace_id = $1::uuid) AND window_start < now() - interval '1 hour'`, workspaceID)
		_, _ = s.pool.Exec(ctx, `DELETE FROM login_rate_windows WHERE workspace_id = $1::uuid AND window_start < now() - interval '1 hour'`, workspaceID)
	}
	return result, nil
}
