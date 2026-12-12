-- +goose Up

-- ---------------------------------------------------------------------------
-- Row-level security for the non-owner runtime role
--
-- The gateway and worker assume `monarch_runtime` (or connect with a dedicated
-- login) before issuing queries. Every tenant table is filtered by the
-- workspace identifier supplied through `app.workspace_id`. The migration
-- owner is intentionally not the runtime role, so application bugs cannot see
-- another workspace's rows.
-- ---------------------------------------------------------------------------

-- OIDC authorization state is tenant data too. Existing rows belong to the
-- single workspace that existed before this migration.
ALTER TABLE oidc_states ADD COLUMN workspace_id uuid REFERENCES workspaces(id) ON DELETE CASCADE;
UPDATE oidc_states
SET workspace_id = (SELECT id FROM workspaces ORDER BY created_at ASC LIMIT 1)
WHERE workspace_id IS NULL;
ALTER TABLE oidc_states ALTER COLUMN workspace_id SET NOT NULL;
CREATE INDEX oidc_states_workspace_idx ON oidc_states (workspace_id, expires_at);

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'monarch_runtime') THEN
        CREATE ROLE monarch_runtime NOLOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO monarch_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO monarch_runtime;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO monarch_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO monarch_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO monarch_runtime;

-- Local development may authenticate as the migration owner and assume the
-- runtime role with SET ROLE. Production should use a dedicated runtime login.
GRANT monarch_runtime TO CURRENT_USER;

-- Global reference data is read-only for the runtime.
REVOKE INSERT, UPDATE, DELETE ON workspaces, permissions, goose_db_version FROM monarch_runtime;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION monarch_current_workspace() RETURNS uuid
LANGUAGE sql STABLE AS $$
    SELECT NULLIF(current_setting('app.workspace_id', true), '')::uuid
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION monarch_current_workspace() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION monarch_current_workspace() TO monarch_runtime;

-- ---------------------------------------------------------------------------
-- Tenant tables that carry workspace_id directly
-- ---------------------------------------------------------------------------
-- +goose StatementBegin
DO $$
DECLARE
    table_name text;
BEGIN
    FOREACH table_name IN ARRAY ARRAY[
        'users', 'roles', 'tools', 'tool_configurations', 'audit_events',
        'system_settings', 'service_accounts', 'api_keys', 'allowlists',
        'engagements', 'policies', 'runs', 'jobs', 'artifacts',
        'notification_channels', 'lab_llm_settings', 'login_rate_windows',
        'oidc_states'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', table_name);
        EXECUTE format(
            'CREATE POLICY workspace_isolation ON %I USING (workspace_id = monarch_current_workspace()) WITH CHECK (workspace_id = monarch_current_workspace())',
            table_name
        );
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Workspaces are the tenant root; readable metadata, writable only by the
-- owner/migration role (runtime write grants were revoked above).
ALTER TABLE workspaces ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_read ON workspaces FOR SELECT USING (true);

-- ---------------------------------------------------------------------------
-- Child tables inherit their parent's workspace boundary
-- ---------------------------------------------------------------------------
ALTER TABLE user_roles ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON user_roles
    USING (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = user_roles.user_id
          AND u.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = user_roles.user_id
          AND u.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON role_permissions
    USING (EXISTS (
        SELECT 1 FROM roles r
        WHERE r.id = role_permissions.role_id
          AND r.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM roles r
        WHERE r.id = role_permissions.role_id
          AND r.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON sessions
    USING (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = sessions.user_id
          AND u.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = sessions.user_id
          AND u.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE mfa_challenges ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON mfa_challenges
    USING (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = mfa_challenges.user_id
          AND u.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = mfa_challenges.user_id
          AND u.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE mfa_recovery_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON mfa_recovery_codes
    USING (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = mfa_recovery_codes.user_id
          AND u.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = mfa_recovery_codes.user_id
          AND u.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE tool_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON tool_versions
    USING (EXISTS (
        SELECT 1 FROM tools t
        WHERE t.id = tool_versions.tool_id
          AND t.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM tools t
        WHERE t.id = tool_versions.tool_id
          AND t.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE allowlist_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON allowlist_entries
    USING (EXISTS (
        SELECT 1 FROM allowlists a
        WHERE a.id = allowlist_entries.allowlist_id
          AND a.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM allowlists a
        WHERE a.id = allowlist_entries.allowlist_id
          AND a.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE policy_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON policy_versions
    USING (EXISTS (
        SELECT 1 FROM policies p
        WHERE p.id = policy_versions.policy_id
          AND p.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM policies p
        WHERE p.id = policy_versions.policy_id
          AND p.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE run_logs ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON run_logs
    USING (EXISTS (
        SELECT 1 FROM runs r
        WHERE r.id = run_logs.run_id
          AND r.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM runs r
        WHERE r.id = run_logs.run_id
          AND r.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE run_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON run_events
    USING (EXISTS (
        SELECT 1 FROM runs r
        WHERE r.id = run_events.run_id
          AND r.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM runs r
        WHERE r.id = run_events.run_id
          AND r.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE notification_deliveries ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON notification_deliveries
    USING (EXISTS (
        SELECT 1 FROM notification_channels c
        WHERE c.id = notification_deliveries.channel_id
          AND c.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM notification_channels c
        WHERE c.id = notification_deliveries.channel_id
          AND c.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE oidc_identities ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON oidc_identities
    USING (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = oidc_identities.user_id
          AND u.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = oidc_identities.user_id
          AND u.workspace_id = monarch_current_workspace()
    ));

ALTER TABLE api_key_rate_windows ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON api_key_rate_windows
    USING (EXISTS (
        SELECT 1 FROM api_keys k
        WHERE k.id = api_key_rate_windows.api_key_id
          AND k.workspace_id = monarch_current_workspace()
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM api_keys k
        WHERE k.id = api_key_rate_windows.api_key_id
          AND k.workspace_id = monarch_current_workspace()
    ));

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE
    table_name text;
BEGIN
    FOREACH table_name IN ARRAY ARRAY[
        'users', 'roles', 'tools', 'tool_configurations', 'audit_events',
        'system_settings', 'service_accounts', 'api_keys', 'allowlists',
        'engagements', 'policies', 'runs', 'jobs', 'artifacts',
        'notification_channels', 'lab_llm_settings', 'login_rate_windows',
        'oidc_states', 'user_roles', 'role_permissions', 'sessions',
        'mfa_challenges', 'mfa_recovery_codes', 'tool_versions',
        'allowlist_entries', 'policy_versions', 'run_logs', 'run_events',
        'notification_deliveries', 'oidc_identities', 'api_key_rate_windows',
        'workspaces'
    ]
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS workspace_isolation ON %I', table_name);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', table_name);
    END LOOP;
END
$$;
-- +goose StatementEnd

DROP POLICY IF EXISTS workspace_read ON workspaces;
DROP FUNCTION IF EXISTS monarch_current_workspace();
DROP INDEX IF EXISTS oidc_states_workspace_idx;
ALTER TABLE oidc_states DROP COLUMN IF EXISTS workspace_id;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM monarch_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    REVOKE USAGE, SELECT ON SEQUENCES FROM monarch_runtime;
DROP OWNED BY monarch_runtime;
DROP ROLE IF EXISTS monarch_runtime;
