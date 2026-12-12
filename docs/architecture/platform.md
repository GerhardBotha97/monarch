# Monarch platform architecture

Status: implemented v0.1.1 control plane
Last updated: 2026-12-12

## 1. Components

```
Browser ──HTTPS──► Caddy / Ingress ──► web (React build)
                              └─────► gateway (Go, chi)
                                        ├── PostgreSQL (store, queue, audit, reports)
                                        ├── manifests (startup registry)
                                        └── OTLP ──► collector
worker (Go) ── PostgreSQL job queue ── synthetic fixtures only
```

| Component | Responsibility |
| --- | --- |
| `monarch-web` | React/TypeScript console, static nginx build |
| `monarch-gateway` | API, auth/MFA, RBAC, registry, policy, runs, reports, SSE, notifications |
| `monarch-worker` | Job leases, simulation execution, retention, delivery retries |
| `monarch-db` | PostgreSQL state, queue, audit, reports |
| `monarch-proxy` | Caddy TLS/reverse proxy, security headers |
| `monarch-migrate` | Goose migrations |
| `monarch-prometheus` | Metrics scrape/storage |
| `monarch-otel` | OTLP trace collection |

Kubernetes manifests replace Caddy with an Ingress and run gateway/web replicas; the worker remains a
single lease consumer (scale with care because of lease/retry behavior).

## 2. Identity and authorization

- Local accounts: Argon2id hashes, 15-character minimum, bootstrap only on an empty database.
- Sessions: 32-byte random tokens, SHA-256 digest in PostgreSQL, HTTP-only SameSite cookie, 30-minute
  idle / 12-hour absolute expiry, revocation on password reset.
- MFA: TOTP (30s, six digits), AES-256-GCM encrypted seed, hashed one-time recovery codes, five-minute
  login challenge. Optional `auth.admin_mfa_required` policy blocks all privileged routes until an
  administrator enrolls; the UI presents a dedicated enrollment gate.
- OIDC: authorization-code flow with state/nonce validation, account linking by issuer+subject and
  email, optional auto-provisioning with a seeded default role. SSO MFA is delegated to the IdP.
- RBAC: seeded roles `super_admin`, `admin`, `analyst`, `viewer`, `auditor`; permissions are loaded
  from PostgreSQL on every request. Frontend guards are usability only.
- API keys: `mnk_live_<key_id>_<secret>`, HMAC-SHA256 with `MONARCH_API_KEY_PEPPER`, scopes, expiry,
  revocation, rotation, CIDR allowlist and per-key rate limit. API-key requests are scope-guarded by
  route and cannot use user-session-only routes. User-owned keys reload the owner's current roles and
  permissions on every request, and the effective scopes are intersected with them.
- Login and API-key rate limits are fixed one-minute windows stored in PostgreSQL, so every gateway
  replica shares the same budget.

## 3. Governance

- **Allowlists** (`client_ip`, `tool`, `user`) are evaluated for authenticated traffic and report
  imports. An enabled allowlist with no matching entry denies. Empty categories allow.
- **Engagements** record client, owner, status, authorization evidence, scope and validity. Report
  imports may reference an engagement; approved and currently valid is required.
- **Policies** are versioned JSON governance records. Creation writes version 1; each update writes a
  new immutable version. They are not evaluated by the gateway; typed authorization checks and
  allowlists are the enforced controls.
- **Settings** cover retention windows, max report size, admin MFA policy and notifications. Unknown
  keys and out-of-bounds values are rejected.

## 4. Tool registry

`integrations/manifests/*.yaml` is strict (`KnownFields(true)`), allowlists capabilities/formats,
rejects automatic enablement and executable fields. Startup inserts missing slugs; existing admin
state is preserved. Strix, Artex and Decepticon are seeded disabled/unverified. Lifecycle actions
and version registration write audit rows in the same transaction.

## 5. Runs and reports

- Simulations accept only `synthetic-recon`, `report-validator`, `synthetic-assessment`.
- Queue: PostgreSQL `jobs` with `FOR UPDATE SKIP LOCKED`, attempts, `available_at`, 60-second leases,
  10-second heartbeats and expired-lease reconciliation.
- Executor writes bounded logs (16 KB per message), state events, and a synthetic JSON artifact. It
  checks cancellation between steps; lease expiry retries up to `max_attempts`; timeout is 5 minutes.
- SSE endpoint replays logs after `Last-Event-ID`/`after`, emits state changes and terminates with
  `done`. Persisted logs remain authoritative.
- Reports require an enabled tool and matching schema, are limited by env/settings, optionally use an
  idempotency key, are stored as JSONB with SHA-256, and create an `imported_assessment` run. Export
  streams the original JSON with `Content-Disposition`. Tool adapters can attach an optional
  HMAC-SHA256 signature over `<timestamp>.<raw body>`; see `docs/integrations/report-envelope.md`.

## 6. Observability

- Prometheus registry exposes `monarch_http_requests_total`, request histograms, auth failures,
  policy denials, jobs queued/active, reports imported/failures and registered tools. `/metrics` is
  not routed through the public proxy.
- OpenTelemetry tracing uses OTLP HTTP (`/v1/traces`) when `MONARCH_OTLP_ENDPOINT` is set.
- Structured slog JSON logs include request ID, method, route, status, duration and client IP; secrets
  and credentials are never logged.
- Audit events are application-level append-only and return cursors; retention cleanup can delete
  old events by policy.

## 7. Data model (principal tables)

`workspaces`, `users`, `roles`, `permissions`, `user_roles`, `role_permissions`, `sessions`,
`mfa_challenges`, `mfa_recovery_codes`, `service_accounts`, `api_keys`, `tools`, `tool_versions`,
`tool_configurations`, `allowlists`, `allowlist_entries`, `engagements`, `policies`,
`policy_versions`, `runs`, `run_logs`, `run_events`, `jobs`, `artifacts`, `audit_events`,
`notification_channels`, `notification_deliveries`, `oidc_states`, `oidc_identities`,
`system_settings`, `lab_targets`.

Primary keys are UUIDs except append-only log/event IDs (bigserial). Timestamps are UTC. Foreign keys
restrict historical deletion. Workspace scoping is enforced in every query and by PostgreSQL
row-level security: the gateway and worker assume the non-owner `monarch_runtime` role, and every
connection acquires a workspace with `app.workspace_id`. The migration owner intentionally bypasses
RLS and is not used by the runtime.

## 8. Deployment and security

Compose: only Caddy publishes a port; DB binds loopback for development; gateway/worker/migrate run
non-root with read-only roots and dropped capabilities; no Docker socket. The migrate job creates a
login for `monarch_runtime` when `MONARCH_RUNTIME_PASSWORD` is set, and gateway/worker connect with
`MONARCH_RUNTIME_DATABASE_URL`; the owner DSN remains migration-only. Kubernetes: restricted pod
security, non-root, read-only roots, seccomp, NetworkPolicies, PVC for PostgreSQL, Ingress TLS
placeholder, Prometheus.

## 9. Lab profile (optional, non-production)

The `lab` Compose profile adds OWASP Juice Shop, a Strix CLI image, a restricted lab controller and a
separate pinned Artex stack. It exists for authorized local testing of the registry/reporting flows
with real external tools.

- The target allowlist lives in PostgreSQL (`lab_targets`). `MONARCH_LAB_ALLOWED_TARGETS` seeds it
  once on first start; later env changes are ignored. Administrators add or remove targets at
  runtime from the Lab page. The gateway validates the selection, sends the current allowlist with
  the launch, and the controller validates it again. Unlisted origins, credentials, queries and
  fragments are rejected. Juice Shop remains the default seeded target. No arbitrary command is
  accepted.
- `lab-controller` owns a Docker socket and creates one Strix container per run with a 2 GB/2 CPU
  limit, fixed scan modes and a named run volume. It exposes only status/start/stop/logs/findings.
  Strix sandboxes are labelled with the run ID; cancel kills the CLI container and removes those
  sandboxes, and a periodic reaper cleans leftovers after crashes.
- Strix sandbox containers attach to the shared `monarch-lab` network via
  `STRIX_DOCKER_SANDBOX_NETWORK`; the CLI never receives user-supplied target input.
- Artex runs from pinned GHCR images in a separate Compose project, with its own PostgreSQL, panel,
  runner and per-task workers. Its runner is the only Artex service with a socket mount.
- The lab controller bootstraps the Artex administrator from `ARTEX_ADMIN_PASSWORD`, logs in, creates
  a bounded task for the approved target and automatically adds CIDR/subdomain scopes for the lab
  network and target host.
- Strix and Artex LLM credentials can be saved at runtime from **Lab → LLM credentials**. The key is
  encrypted with `MONARCH_ENCRYPTION_KEY`, stored in PostgreSQL and never returned by the API; the
  gateway decrypts it only to hand it to the lab controller for a launch. Artex receives the route
  through a managed LLM profile before the task is created.
- A Strix scan or Artex task is recorded as a `lab_assessment` run when it starts, linked to the
  automatically managed **Monarch Lab — OWASP Juice Shop** engagement (the historical name is kept
  for continuity; its scope now covers the approved lab allowlist). A background reconciler syncs
  status and auto-imports findings into a report attached to that run and engagement (Strix
  `vulnerabilities.json`, Artex findings API). The run detail page links back to the live console;
  manual import remains available for older runs.
- The Lab launch cards expose a server-validated subset of the Strix CLI and Artex task options:
  scan mode, max turns, max budget, fail-on severity, instruction, skills; Artex timeout, turbo,
  coverage, task mode and planner controls. Free-form targets and commands are not accepted.
- OpenCode Go requires a stable `x-opencode-session` header on chat requests. The controller sends it
  for Strix through `LLM_EXTRA_HEADERS` and selects `x-opencode-session` as the Artex profile session
  header. Both settings travel with each launch, so no manual client changes are needed.
- Both tools default to the OpenCode Go OpenAI-compatible endpoint
  (`https://opencode.ai/inference/go/openai/v1`, model `deepseek-v4.1-flash`). Saved runtime values
  take precedence; environment variables remain a fallback for headless deployments.
- The lab controller streams Strix's filtered internal `strix.log` over SSE, so the Lab console shows
  agent turns, tool calls, LLM outcomes, coverage and findings without the repetitive DEBUG noise.
- A compact `/api/v1/lab/strix/findings` summary feeds the Overview dashboard: severity counts and the
  highest-risk findings from the latest Strix run, refreshed live while the scan is running. The full
  run payload stays in the Lab page and the durable record is created through report import.
- Findings can be imported into Monarch as inert JSON reports; Strix must be enabled as a reporting
  integration first.
- The lab profile is explicitly excluded from the default stack and from production guidance.
  Socket access is a deliberate lab-only exception to the default isolation model.

## 10. Known gaps

1. S3-compatible artifact storage for large reports.
2. OIDC integration and Kubernetes manifests need environment-specific end-to-end validation.
3. SIEM export, image signing/SBOM attestation, automated backup scheduling and HA failover.
4. Worker scale-out requires lease/retry review and a dedicated queue partitioning strategy.
5. Report signing uses one shared workspace secret; per-tool keys and rotation are not implemented.
6. The UI is still single-workspace even though the schema and RLS policies are tenant-aware.
