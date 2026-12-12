-- +goose Up

-- ---------------------------------------------------------------------------
-- MFA
-- ---------------------------------------------------------------------------
ALTER TABLE users ADD COLUMN mfa_secret text;
ALTER TABLE users ADD COLUMN mfa_pending_secret text;

CREATE TABLE mfa_challenges (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE mfa_recovery_codes (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash text NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, code_hash)
);

-- ---------------------------------------------------------------------------
-- Service accounts and API keys
-- ---------------------------------------------------------------------------
CREATE TABLE service_accounts (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);

CREATE TABLE api_keys (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE RESTRICT,
    service_account_id uuid REFERENCES service_accounts(id) ON DELETE CASCADE,
    user_id uuid REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    key_id text NOT NULL UNIQUE,
    secret_hash text NOT NULL,
    scopes text[] NOT NULL DEFAULT '{}',
    allowed_cidrs text[] NOT NULL DEFAULT '{}',
    rate_limit_per_minute integer NOT NULL DEFAULT 120 CHECK (rate_limit_per_minute BETWEEN 1 AND 10000),
    expires_at timestamptz,
    last_used_at timestamptz,
    revoked_at timestamptz,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT api_keys_owner_present CHECK (service_account_id IS NOT NULL OR user_id IS NOT NULL)
);

CREATE INDEX api_keys_workspace_idx ON api_keys (workspace_id, created_at DESC);
CREATE INDEX api_keys_service_account_idx ON api_keys (service_account_id);

-- ---------------------------------------------------------------------------
-- Allowlists, engagements and policies
-- ---------------------------------------------------------------------------
CREATE TABLE allowlists (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name text NOT NULL,
    type text NOT NULL CHECK (type IN ('client_ip', 'user', 'tool')),
    description text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);

CREATE TABLE allowlist_entries (
    id uuid PRIMARY KEY,
    allowlist_id uuid NOT NULL REFERENCES allowlists(id) ON DELETE CASCADE,
    value text NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (allowlist_id, value)
);

CREATE INDEX allowlist_entries_list_idx ON allowlist_entries (allowlist_id);

CREATE TABLE engagements (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name text NOT NULL,
    client_name text NOT NULL DEFAULT '',
    owner_id uuid REFERENCES users(id) ON DELETE SET NULL,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'rejected', 'expired')),
    authorization_evidence text NOT NULL DEFAULT '',
    scope text NOT NULL DEFAULT '',
    valid_from date,
    valid_until date,
    review_notes text NOT NULL DEFAULT '',
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name),
    CHECK (valid_from IS NULL OR valid_until IS NULL OR valid_until >= valid_from)
);

CREATE INDEX engagements_workspace_status_idx ON engagements (workspace_id, status, created_at DESC);

CREATE TABLE policies (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name text NOT NULL,
    type text NOT NULL,
    description text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    current_version integer NOT NULL DEFAULT 1,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);

CREATE TABLE policy_versions (
    id uuid PRIMARY KEY,
    policy_id uuid NOT NULL REFERENCES policies(id) ON DELETE CASCADE,
    version integer NOT NULL,
    document jsonb NOT NULL DEFAULT '{}'::jsonb,
    note text NOT NULL DEFAULT '',
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (policy_id, version)
);

CREATE INDEX policy_versions_policy_idx ON policy_versions (policy_id, version DESC);

-- ---------------------------------------------------------------------------
-- Runs, jobs, logs, events and artifacts
-- ---------------------------------------------------------------------------
CREATE TABLE runs (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    engagement_id uuid REFERENCES engagements(id) ON DELETE SET NULL,
    type text NOT NULL CHECK (type IN ('simulation', 'imported_assessment', 'internal_processing')),
    module_id text NOT NULL,
    module_version text,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    completed_at timestamptz,
    duration_ms integer,
    exit_reason text,
    log_count integer NOT NULL DEFAULT 0,
    artifact_count integer NOT NULL DEFAULT 0,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX runs_workspace_created_idx ON runs (workspace_id, created_at DESC, id DESC);
CREATE INDEX runs_status_idx ON runs (workspace_id, status);

CREATE TABLE run_logs (
    id bigserial PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    sequence bigint NOT NULL,
    level text NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, sequence)
);

CREATE INDEX run_logs_run_idx ON run_logs (run_id, id);

CREATE TABLE run_events (
    id bigserial PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    event_type text NOT NULL,
    detail jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX run_events_run_idx ON run_events (run_id, id);

CREATE TABLE jobs (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    run_id uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    attempts integer NOT NULL DEFAULT 0,
    max_attempts integer NOT NULL DEFAULT 2,
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_owner text,
    lease_expires_at timestamptz,
    heartbeat_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    UNIQUE (run_id)
);

CREATE INDEX jobs_claim_idx ON jobs (status, available_at, created_at);
CREATE INDEX jobs_lease_idx ON jobs (status, lease_expires_at);

CREATE TABLE artifacts (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    run_id uuid REFERENCES runs(id) ON DELETE SET NULL,
    tool_id uuid REFERENCES tools(id) ON DELETE SET NULL,
    engagement_id uuid REFERENCES engagements(id) ON DELETE SET NULL,
    kind text NOT NULL DEFAULT 'report' CHECK (kind IN ('report', 'attachment')),
    name text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/json',
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    content jsonb NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key text,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz,
    UNIQUE (workspace_id, idempotency_key)
);

CREATE INDEX artifacts_workspace_created_idx ON artifacts (workspace_id, created_at DESC);
CREATE INDEX artifacts_tool_idx ON artifacts (tool_id, created_at DESC);
CREATE INDEX artifacts_run_idx ON artifacts (run_id);

-- ---------------------------------------------------------------------------
-- Notifications
-- ---------------------------------------------------------------------------
CREATE TABLE notification_channels (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('webhook', 'slack', 'email')),
    config jsonb NOT NULL DEFAULT '{}'::jsonb,
    events text[] NOT NULL DEFAULT '{}',
    enabled boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name)
);

CREATE TABLE notification_deliveries (
    id uuid PRIMARY KEY,
    channel_id uuid NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
    event text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts integer NOT NULL DEFAULT 0,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    delivered_at timestamptz
);

CREATE INDEX notification_deliveries_channel_idx ON notification_deliveries (channel_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- OIDC
-- ---------------------------------------------------------------------------
CREATE TABLE oidc_states (
    state text PRIMARY KEY,
    nonce text NOT NULL,
    redirect_path text NOT NULL DEFAULT '/',
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oidc_identities (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issuer text NOT NULL,
    subject text NOT NULL,
    email text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

-- ---------------------------------------------------------------------------
-- Seed settings and permissions
-- ---------------------------------------------------------------------------
INSERT INTO system_settings (workspace_id, key, value) VALUES
    ('00000000-0000-0000-0000-000000000001', 'retention.run_days', '365'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'retention.log_days', '90'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'retention.report_days', '365'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'retention.audit_days', '365'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'limits.max_report_size_mb', '25'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'auth.admin_mfa_required', 'false'::jsonb),
    ('00000000-0000-0000-0000-000000000001', 'notifications.enabled', 'true'::jsonb)
ON CONFLICT (workspace_id, key) DO NOTHING;

INSERT INTO permissions (key, description) VALUES
    ('ratelimit:manage', 'Change per-key rate limits'),
    ('notifications:manage', 'Manage notification channels'),
    ('runs:read', 'View runs, logs and run artifacts')
ON CONFLICT (key) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r JOIN permissions p ON p.key IN ('ratelimit:manage', 'notifications:manage', 'runs:read')
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001' AND r.key = 'super_admin'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r JOIN permissions p ON p.key IN ('notifications:manage', 'runs:read')
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001' AND r.key = 'admin'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, 'runs:read' FROM roles r
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001' AND r.key IN ('analyst', 'viewer', 'auditor')
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS oidc_identities;
DROP TABLE IF EXISTS oidc_states;
DROP TABLE IF EXISTS notification_deliveries;
DROP TABLE IF EXISTS notification_channels;
DROP TABLE IF EXISTS artifacts;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS run_events;
DROP TABLE IF EXISTS run_logs;
DROP TABLE IF EXISTS runs;
DROP TABLE IF EXISTS policy_versions;
DROP TABLE IF EXISTS policies;
DROP TABLE IF EXISTS engagements;
DROP TABLE IF EXISTS allowlist_entries;
DROP TABLE IF EXISTS allowlists;
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS service_accounts;
DROP TABLE IF EXISTS mfa_recovery_codes;
DROP TABLE IF EXISTS mfa_challenges;
ALTER TABLE users DROP COLUMN IF EXISTS mfa_pending_secret;
ALTER TABLE users DROP COLUMN IF EXISTS mfa_secret;
