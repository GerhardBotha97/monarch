-- +goose Up
CREATE TABLE workspaces (
    id uuid PRIMARY KEY,
    slug text NOT NULL UNIQUE,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO workspaces (id, slug, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'default', 'Default Workspace');

CREATE TABLE users (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    email text NOT NULL,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    mfa_enabled boolean NOT NULL DEFAULT false,
    last_login_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_nonempty CHECK (length(trim(email)) > 3)
);

CREATE UNIQUE INDEX users_workspace_email_lower_idx ON users (workspace_id, lower(email));

CREATE TABLE roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    key text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    is_system boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, key)
);

CREATE TABLE permissions (
    key text PRIMARY KEY,
    description text NOT NULL
);

INSERT INTO permissions (key, description) VALUES
    ('platform:configure', 'Change immutable platform configuration'),
    ('users:manage', 'Create, modify and disable users'),
    ('tools:manage', 'Register, configure and archive tools'),
    ('policies:manage', 'Manage allowlists and policy records'),
    ('apikeys:manage', 'Create and revoke API keys'),
    ('apikeys:create', 'Create a personal API key when explicitly granted'),
    ('service_accounts:manage', 'Manage machine identities'),
    ('runs:execute', 'Start isolated simulations'),
    ('reports:import', 'Import assessment reports'),
    ('reports:read', 'View reports and assessment history'),
    ('audit:read', 'Query audit events'),
    ('metrics:read', 'View platform metrics'),
    ('settings:manage', 'Change administrator-managed settings');

INSERT INTO roles (workspace_id, key, name, description) VALUES
    ('00000000-0000-0000-0000-000000000001', 'super_admin', 'Super Admin', 'Unrestricted platform administration'),
    ('00000000-0000-0000-0000-000000000001', 'admin', 'Admin', 'Operational administration'),
    ('00000000-0000-0000-0000-000000000001', 'analyst', 'Analyst', 'Run assessments and import reports'),
    ('00000000-0000-0000-0000-000000000001', 'viewer', 'Viewer', 'Read-only reporting access'),
    ('00000000-0000-0000-0000-000000000001', 'auditor', 'Auditor', 'Read reporting and audit history');

CREATE TABLE user_roles (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id uuid NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE role_permissions (
    role_id uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_key text NOT NULL REFERENCES permissions(key) ON DELETE RESTRICT,
    PRIMARY KEY (role_id, permission_key)
);

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key
FROM roles r
CROSS JOIN permissions p
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001' AND r.key = 'super_admin';

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, v.permission_key
FROM roles r
JOIN (VALUES
    ('admin', 'users:manage'),
    ('admin', 'tools:manage'),
    ('admin', 'policies:manage'),
    ('admin', 'apikeys:manage'),
    ('admin', 'service_accounts:manage'),
    ('admin', 'runs:execute'),
    ('admin', 'reports:import'),
    ('admin', 'reports:read'),
    ('admin', 'audit:read'),
    ('admin', 'metrics:read'),
    ('analyst', 'runs:execute'),
    ('analyst', 'reports:import'),
    ('analyst', 'reports:read'),
    ('analyst', 'metrics:read'),
    ('viewer', 'reports:read'),
    ('viewer', 'metrics:read'),
    ('auditor', 'reports:read'),
    ('auditor', 'audit:read'),
    ('auditor', 'metrics:read')
) AS v(role_key, permission_key) ON v.role_key = r.key
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001';

CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    ip_address text NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expiry_idx ON sessions (expires_at);

CREATE TABLE tools (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    slug text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    vendor text NOT NULL DEFAULT '',
    license text NOT NULL DEFAULT 'unverified',
    integration_type text NOT NULL,
    admin_state text NOT NULL DEFAULT 'disabled'
        CHECK (admin_state IN ('enabled', 'disabled', 'archived')),
    installation_state text NOT NULL DEFAULT 'unknown'
        CHECK (installation_state IN ('unknown', 'reported_installed', 'verified_installed', 'not_installed')),
    health_state text NOT NULL DEFAULT 'unknown'
        CHECK (health_state IN ('unknown', 'healthy', 'degraded', 'unavailable')),
    version_state text NOT NULL DEFAULT 'unverified'
        CHECK (version_state IN ('unverified', 'verified', 'update_available')),
    current_version text,
    homepage text,
    user_guide text,
    capabilities text[] NOT NULL DEFAULT '{}',
    report_schema_version text NOT NULL DEFAULT '',
    supported_formats text[] NOT NULL DEFAULT '{}',
    manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, slug)
);

CREATE INDEX tools_workspace_state_idx ON tools (workspace_id, admin_state);

CREATE TABLE tool_versions (
    id uuid PRIMARY KEY,
    tool_id uuid NOT NULL REFERENCES tools(id) ON DELETE RESTRICT,
    version text NOT NULL,
    source_repository text,
    release_notes_url text,
    report_schema_version text NOT NULL DEFAULT '',
    container_image text,
    container_digest text,
    verification_status text NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'verified', 'rejected')),
    is_deprecated boolean NOT NULL DEFAULT false,
    registered_by uuid REFERENCES users(id) ON DELETE SET NULL,
    registered_at timestamptz NOT NULL DEFAULT now(),
    verified_by uuid REFERENCES users(id) ON DELETE SET NULL,
    verified_at timestamptz,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (tool_id, version)
);

CREATE INDEX tool_versions_tool_idx ON tool_versions (tool_id, registered_at DESC);

CREATE TABLE tool_configurations (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    tool_id uuid NOT NULL REFERENCES tools(id) ON DELETE CASCADE,
    settings jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, tool_id)
);

CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    actor_type text NOT NULL CHECK (actor_type IN ('user', 'system', 'anonymous', 'service_account')),
    actor_id uuid,
    actor_email text,
    action text NOT NULL,
    resource_type text NOT NULL,
    resource_id text,
    outcome text NOT NULL CHECK (outcome IN ('success', 'failure')),
    request_id text,
    ip_address text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_events_workspace_created_idx ON audit_events (workspace_id, created_at DESC, id DESC);
CREATE INDEX audit_events_action_idx ON audit_events (workspace_id, action);
CREATE INDEX audit_events_resource_idx ON audit_events (workspace_id, resource_type, resource_id);

CREATE TABLE system_settings (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    key text NOT NULL,
    value jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, key)
);

-- +goose Down
DROP TABLE IF EXISTS system_settings;
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS tool_configurations;
DROP TABLE IF EXISTS tool_versions;
DROP TABLE IF EXISTS tools;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS workspaces;
