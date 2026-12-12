-- +goose Up

-- Distributed fixed-window login throttling. Counters live in PostgreSQL so
-- every gateway replica sees the same IP, email and MFA challenge budget.
CREATE TABLE login_rate_windows (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    scope text NOT NULL,
    key text NOT NULL,
    window_start timestamptz NOT NULL,
    count integer NOT NULL,
    PRIMARY KEY (workspace_id, scope, key, window_start)
);

CREATE INDEX login_rate_windows_start_idx ON login_rate_windows (window_start);

-- +goose Down
DROP TABLE IF EXISTS login_rate_windows;
