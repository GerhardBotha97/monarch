-- +goose Up

-- Runtime-managed lab target allowlist. The env allowlist seeds this table on
-- first start; administrators add or remove targets from the Lab page after
-- that. The controller still validates every launch against the list supplied
-- by the gateway.
CREATE TABLE lab_targets (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    url text NOT NULL,
    label text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, url)
);

CREATE INDEX lab_targets_workspace_idx ON lab_targets (workspace_id, created_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON lab_targets TO monarch_runtime;
ALTER TABLE lab_targets ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON lab_targets
    USING (workspace_id = monarch_current_workspace())
    WITH CHECK (workspace_id = monarch_current_workspace());

-- +goose Down
DROP TABLE IF EXISTS lab_targets;
DELETE FROM system_settings WHERE key = 'internal.lab_targets_seeded';
