# Monarch

[![CI](https://github.com/GerhardBotha97/monarch/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/GerhardBotha97/monarch/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**Modular security-tooling control plane — v0.1.1**

> **Status: public preview.** This is a lab/demo control plane, not production-ready. The optional
> lab profile requires Docker socket access and must not be exposed to untrusted users. See
> [Known limitations](#known-limitations).

Monarch is the management and governance layer for a portfolio of LLM-based security tools. This
repository implements identity and MFA, RBAC, declarative tool registration, version history,
policies and allowlists, isolated simulations, report ingestion, API keys, audit, notifications,
metrics, tracing, Docker Compose and Kubernetes deployment assets.

The core control plane is a **management plane**: it does not expose an API that dispatches offensive
agents at external targets. Simulations run only against bundled synthetic fixtures. The optional lab
profile runs Strix and Artex only against operator-approved targets (OWASP Juice Shop by default)
through a controller allowlist; arbitrary targets and commands are rejected.

---

## Feature status

| Area | Implemented |
| --- | --- |
| Go gateway, React console, PostgreSQL, Compose | ✅ |
| Local auth, Argon2id, server sessions, idle/absolute expiry | ✅ |
| TOTP MFA, recovery codes, admin MFA-enforcement policy | ✅ |
| RBAC (5 roles, granular permissions, backend enforcement) | ✅ |
| User administration and password resets | ✅ |
| Service accounts and scoped API keys | ✅ |
| API key authorization follows the owner's current roles on every request | ✅ |
| API key rotation, revocation, expiry, CIDR and rate limits | ✅ |
| Distributed login/api-key rate limiting in PostgreSQL | ✅ |
| PostgreSQL row-level security with a non-owner runtime role | ✅ |
| Declarative registry: Strix, Artex, Decepticon manifests | ✅ |
| Tool enable/disable/archive and version history | ✅ |
| Allowlists (client IP, user, tool), engagements, versioned policy records | ✅ |
| Offline simulation queue, worker leases, heartbeat, cancellation, retries | ✅ |
| Persisted run logs, state timeline, SSE live logs | ✅ |
| Report import, validation, idempotency, export and retention | ✅ |
| Signed report envelope, JSON Schema and reference adapter | ✅ |
| Audit log with cursor pagination | ✅ |
| Dashboard metrics, runs/report activity, success rate | ✅ |
| Prometheus metrics endpoint and provisioning | ✅ |
| OpenTelemetry OTLP tracing + collector | ✅ |
| Webhook, Slack and SMTP notifications with delivery history | ✅ |
| OIDC authorization-code login with account linking | ✅ (requires provider config) |
| Docker Compose deployment | ✅ |
| Kubernetes manifests and network policies | ✅ (manifests provided, not cluster-tested here) |
| Lab-only Strix + Artex + Juice Shop profile | ✅ (Docker socket required; isolated network; approved targets only) |
| Runtime lab target allowlist (add/remove without restart) | ✅ |
| Runtime lab LLM credentials, encrypted in PostgreSQL | ✅ |
| Live Strix console and findings dashboard | ✅ |
| Lab assessment promotion to Runs/Reports/Engagements | ✅ |
| Automatic lab findings import | ✅ |
| Advanced Strix CLI and Artex task options | ✅ (server-validated) |
| Backup/restore runbook and scripts | ✅ |

See [Known limitations](#known-limitations) for the remaining gaps. This is a public preview, not a
production release.

---

## Quick start

Requirements: Docker with Compose v2, at least 4 GB of available memory, and free ports `8088`
(plus `3001` and `8787` if you use the lab profile).

```bash
make init          # creates .env from .env.example
# edit .env: replace MONARCH_BOOTSTRAP_ADMIN_PASSWORD, POSTGRES_PASSWORD,
# MONARCH_RUNTIME_PASSWORD, MONARCH_API_KEY_PEPPER and MONARCH_ENCRYPTION_KEY
make up
open http://localhost:8088
```

The bootstrap administrator is created only when the users table is empty:

```
Email:    admin@monarch.local
Password: the value of MONARCH_BOOTSTRAP_ADMIN_PASSWORD in .env
```

Development default: `monarch-dev-password-change-me`. Rotate it immediately from **System → Change
password**. Production rejects the known development password.

The stack runs PostgreSQL, migrations, gateway, worker, web, Caddy, Prometheus and the OpenTelemetry
collector. Only Caddy publishes a host port (`8088`); PostgreSQL binds to loopback for local gateway
development only. Local Compose serves HTTP; use TLS at the reverse proxy or ingress for any shared
deployment.

```bash
make smoke      # API/auth/security checks
make test       # Go tests + web typecheck/build
make test-e2e   # Playwright, stack must be running
docker compose ps
```

For a self-hosted deployment, including production configuration, TLS, backups, upgrades and
Kubernetes, see [`DEPLOYMENT.md`](DEPLOYMENT.md).

---

## Local development

Web development expects Node **24.18.0** (pinned in `.nvmrc`; run `nvm use` before `npm ci`).

```bash
make init        # creates .env if needed
make dev-db      # PostgreSQL on 127.0.0.1:5432
make migrate
make run-api     # gateway :8080, public origin http://localhost:5173
make run-web     # Vite :5173
make run-worker  # background worker
```

Host development uses `MONARCH_PUBLIC_ORIGIN=http://localhost:5173`; Compose overrides the browser
origin with `MONARCH_PROXY_ORIGIN=http://localhost:8088`.

Useful commands:

```bash
make help
make lint
make logs
make down
docker compose down -v   # destroys the local database volume
```

---

## Lab profile: Strix, Artex and approved targets

A dedicated, lab-only profile runs Strix in a container, the official Artex stack in a separate
Compose project, and OWASP Juice Shop as the default target. It is **not** started by `make up` and must
never be exposed to untrusted users: Strix and the Artex runner need host Docker socket access so they
can create their own sandbox containers.

Targets are stored in PostgreSQL. `MONARCH_LAB_ALLOWED_TARGETS` (comma-separated absolute http/https
URLs) seeds the list once on first start; after that, administrators add or remove targets from
**Lab → Targets** without restarting, and later changes to the env list are ignored. The gateway and
controller both reject unlisted targets, as well as URLs with credentials, queries or fragments.

```bash
make lab-up
```

Then open **Lab → LLM credentials** in Monarch and paste a key from
[opencode.ai](https://opencode.ai). The key is encrypted with `MONARCH_ENCRYPTION_KEY`, stored in
PostgreSQL, never returned by the API, and applied to both tools at launch. The environment remains a
fallback for headless deployments:

```bash
# Optional .env fallback when no runtime key is saved
OPENCODE_API_KEY=...
# Runtime model/base defaults can also be overridden here:
# STRIX_LLM=openai/deepseek-v4.1-flash
# LLM_API_BASE=https://opencode.ai/inference/go/openai/v1
# ARTEX_ADMIN_PASSWORD=monarch-lab-artex-password
```

Services/links:

| Service | Link |
| --- | --- |
| Monarch | http://localhost:8088 |
| Lab page | http://localhost:8088/lab |
| Juice Shop | http://localhost:3001 |
| Artex console | http://localhost:8787 |
| Strix | launched from **Lab → Start Strix** |

The Lab page starts only a predefined Strix scan or Artex task against an entry in the runtime
target allowlist; there is no free-form target input. The **Run output** console streams
Strix's filtered agent
progress — turns, tools, LLM calls, coverage and findings — from its internal `strix.log`. Strix and
Artex findings are auto-imported as Monarch reports when the scan or task finishes; manual import
remains available. Enable the relevant reporting integration in the Tool Registry first. Artex uses
its own console for the detailed agent view; the console login is `ARTEX` with `ARTEX_ADMIN_PASSWORD`
(the lab controller initializes it automatically).

OpenCode Go requires a stable `x-opencode-session` header on chat requests. The controller injects it
per run for Strix (`LLM_EXTRA_HEADERS`) and configures the Artex LLM profile with
`session_header_key: x-opencode-session`, so saved keys work without manual client configuration.

The **Overview** dashboard shows a live severity breakdown and the top findings from the most recent
Strix run that has findings. It refreshes every 5 seconds while a scan is running and every 30 seconds
otherwise; completed scans remain visible until a newer scan produces findings.

Lab scans are also first-class Monarch records. Starting a Strix scan or Artex task creates a
`lab_assessment` run under **Runs**, linked to an automatically managed
**Monarch Lab — OWASP Juice Shop** engagement under **Engagements**. The background reconciler syncs
the final status and automatically imports findings as a report attached to the run and engagement:
Strix uses `vulnerabilities.json`, Artex uses its findings API. Older runs can still be imported
manually from the Lab page. Auto-import requires the relevant reporting integration to be enabled.

The Lab launch cards also expose a validated subset of the tools’ advanced options. Strix supports
scan mode, max turns, max budget, fail-on severity, custom instruction and skills; Artex supports
timeout, turbo, coverage, task mode and planner options. The target selector is limited to the
operator allowlist; arbitrary targets and commands are never accepted.

Strix uses bounded, non-streaming LLM calls by default so a slow provider response fails or retries
instead of stalling the scan. Tune `STRIX_LLM_TIMEOUT`, `STRIX_LLM_STREAM_FIRST_EVENT_TIMEOUT`,
`STRIX_LLM_STREAM_IDLE_TIMEOUT`, `STRIX_LLM_STREAM_TOTAL_TIMEOUT` and `STRIX_LLM_DISABLE_STREAMING`
in `.env` if your provider requires streaming.

The Artex panel and runner share the `artex-data` volume; the runner bind-mounts the volume's host
path into each task worker. `ARTEX_HOST_WORKSPACE_ROOT` defaults to the path for the pinned
`monarch-lab-artex` Compose project and only needs overriding if the project or volume name changes.
Artex launches use the normal plan-then-execute flow (not a seed intent) so each worker gets the full
run budget; the lab goal also asks the agent to keep individual commands bounded.

For a complete lab reset:

```bash
make lab-down
docker compose -f compose.lab-artex.yaml down -v
docker volume rm monarch-lab-strix-runs
```

The lab profile creates the `monarch-lab` network shared by Juice Shop, the Strix sandbox and Artex
task proxies. Docker socket mounts exist only in `lab-controller`, the Strix CLI container it launches,
and `artex-runner`; the default gateway/database/web containers remain socket-free.

## Third-party components

The MIT license covers Monarch's own code. The optional lab profile pulls third-party projects that
keep their own licenses:

- [Strix](https://github.com/usestrix/strix) — Apache-2.0.
- [Artex](https://github.com/BaaRai/ARTEX) — AGPL-3.0.
- [OWASP Juice Shop](https://github.com/juice-shop/juice-shop) — MIT.
- Decepticon is registered as an external report-import tool (Apache-2.0). Its upstream report
  compatibility is not independently validated; use the adapter contract in
  [`docs/integrations/report-envelope.md`](docs/integrations/report-envelope.md).

Review each upstream project's license before redistribution or commercial use.

---

## Architecture

```
Browser
  │ HTTPS
  ▼
Caddy / Ingress
  ├── /, /assets/* ──► web (nginx)
  └── /api/*, /healthz, /readyz ──► gateway (Go)
                                      │
                                      ├── PostgreSQL (state, queue, audit, reports)
                                      ├── manifests (startup registry seed)
                                      └── OTLP ──► collector

worker (Go) ── claims jobs from PostgreSQL (FOR UPDATE SKIP LOCKED),
               runs only predefined synthetic fixtures, writes logs/artifacts
```

- **Gateway and worker share one Go module/image** with separate entrypoints (`cmd/gateway`,
  `cmd/worker`, `cmd/migrate`). Both assume the non-owner `monarch_runtime` role; PostgreSQL RLS
  filters every tenant table by `app.workspace_id`.
- **PostgreSQL is the queue**: worker leases, heartbeats, cancellation, retries and reconciliation.
- **SSE** carries live run logs; PostgreSQL remains authoritative for replay.
- **Reports are inert JSONB**: size-limited, schema-checked, idempotent and rendered as text.
- **Tool adapters use one contract**: the normalized envelope in
  [`contracts/report-envelope.schema.json`](contracts/report-envelope.schema.json) plus an optional
  HMAC signature. See [`docs/integrations/report-envelope.md`](docs/integrations/report-envelope.md)
  and the reference adapter in `integrations/adapters/`.

Repository layout:

```
apps/gateway/        Go gateway, worker, migrations entrypoint
apps/web/            React + TypeScript + Vite + Tailwind console
contracts/openapi.yaml
database/migrations/  Goose SQL migrations
integrations/manifests/  strix.yaml, artex.yaml, decepticon.yaml
deployment/          Caddy, Prometheus, OpenTelemetry, Kubernetes
docs/                architecture, ADRs, operations, API
scripts/             backup/restore helpers
tests/smoke/         authenticated API and security smoke checks
```

---

## Tool registry

Tools are registered from strict declarative YAML. Unknown fields are rejected, manifests cannot
enable a tool, and no command or invocation metadata is representable.

| Tool | Integration | Initial state |
| --- | --- | --- |
| Strix | report-import | disabled, unverified |
| Artex | report-import | disabled, unverified |
| Decepticon | report-import | disabled, Apache-2.0 |

Startup insertion is idempotent and never overwrites administrative state. Enable a reporting
integration from the registry page before importing reports for that tool. Security-relevant
lifecycle changes and version registrations are audited in the same transaction.

---

## Execution, reports and policies

- **Simulations** accept only predefined IDs: `synthetic-recon`, `report-validator`,
  `synthetic-assessment`. No free-form target address, command or external network path is accepted.
- **Worker** claims jobs from PostgreSQL, renews a 60-second lease, emits logs/events, produces a
  synthetic artifact and handles cancellation between steps.
- **Reports** require an enabled tool, a validated report envelope matching the tool's declared schema version, optional approved engagement, size limits, optional `Idempotency-Key`, and are stored with SHA-256 over the submitted bytes. Export returns those original bytes. API-key imports can be HMAC-signed; see [`docs/integrations/report-envelope.md`](docs/integrations/report-envelope.md).
- **Allowlists** restrict client IPs, users and report-import tools when enabled. **Engagements** record
  authorization evidence and validity. **Policies** are versioned governance records; every edit
  creates a new immutable version, but policy documents are not evaluated by the gateway.
- **API keys** use `mnk_live_<key_id>_<secret>`, are shown once, HMAC-hashed with a server pepper, and
  support scopes, expiry, rotation, revocation, CIDR restrictions and per-key rate limits. They are
  limited to read/import scopes and cannot invoke simulations. User-owned keys are capped by the
  owner's current role permissions on every request, so a downgrade takes effect immediately.
- **Notifications** support signed webhooks, Slack webhooks and SMTP email with delivery history.

---

## Security model

- Passwords: Argon2id, minimum 15 characters, per-password salt.
- Sessions: 256-bit random token stored as SHA-256 digest, HTTP-only/SameSite cookie, idle and
  absolute expiry, immediate revocation.
- CSRF: SameSite plus Origin/Referer validation for cookie-authenticated unsafe requests; API-key
  requests skip origin checks but require bearer credentials and scopes.
- MFA: TOTP secrets encrypted with AES-256-GCM using `MONARCH_ENCRYPTION_KEY`; recovery codes stored
  as SHA-256 hashes; optional administrator enrollment enforcement at login.
- Authorization: backend RBAC on every route; API keys receive their scopes intersected with the
  owner's current permissions; deny by default.
- Audit: append-only application trail for authentication, users, keys, policies, tools, runs,
  reports, allowlists, settings and notifications.
- Manifests and imported reports are untrusted data, never executable instructions or HTML.
- Containers: non-root where possible, read-only root filesystems, dropped capabilities,
  `no-new-privileges`, no Docker socket, isolated worker/database networks.
- Production checks reject insecure cookies, HTTP public origins, the development API-key pepper and
  missing encryption keys.

---

## Known limitations

Monarch is a **public preview**, not production-ready.

- The lab profile is lab-only. It mounts the Docker socket, runs intentionally vulnerable fixtures
  and must never be exposed to untrusted users. Only add targets you are authorized to test.
- Artex 0.7.1 can pause a task if a single sandbox command outlives the current run budget. The lab
  launch flow uses the planner (avoiding the smaller seed-intent cap) and asks the agent to keep
  commands bounded. Strix long-call stalls are bounded by the `STRIX_LLM_*` timeouts and the
  non-streaming default.
- RLS is enforced for the non-owner runtime role. The migration/owner connection intentionally
  bypasses policies; the gateway and worker must use `MONARCH_RUNTIME_DATABASE_URL` or assume the
  `monarch_runtime` role. The UI still operates a single workspace.
- Reports and artifacts remain in PostgreSQL; S3/object-storage offload is not implemented.
- Kubernetes and OIDC assets require environment-specific validation.
- Image signing, SBOM attestations, HA validation and a production incident-response process are not
  complete.

See [`docs/architecture/platform.md`](docs/architecture/platform.md) for the detailed boundary.

---

## API and contracts

Base path: `/api/v1`. Errors use RFC 9457 `application/problem+json` with `request_id`. Timestamps
are UTC. Cursor pagination is used for audit, runs and reports. Report adapters use the normalized
envelope in [`docs/integrations/report-envelope.md`](docs/integrations/report-envelope.md). SSE
endpoint:

```text
GET /api/v1/runs/{id}/events
Last-Event-ID: <run_log_id>
```

The OpenAPI contract is [`contracts/openapi.yaml`](contracts/openapi.yaml). Regenerate the typed
client after contract changes:

```bash
cd apps/web && npm run generate:api
```

API keys authenticate with:

```http
Authorization: Bearer mnk_live_...
```

---

## Operations

```bash
docker compose logs -f --tail=100
docker compose exec -T prometheus wget -qO- http://gateway:8080/metrics
docker compose run --rm migrate status
```

Prometheus is available internally at `prometheus:9090`; OTLP spans go to `otel:4318`. Enable tracing
in a host-run gateway with `MONARCH_OTLP_ENDPOINT=http://otel:4318`.

Backup and restore:

```bash
./scripts/backup.sh
./scripts/restore.sh backups/monarch-<stamp>.dump
```

See [`docs/operations/runbook.md`](docs/operations/runbook.md) for bootstrap, secret rotation,
retention, worker recovery, OIDC, notifications, Kubernetes and restore verification.

---

## Testing

```bash
cd apps/gateway && go test ./... && golangci-lint run ./...
cd apps/web && npm run typecheck && npm test && npm run build
cd apps/web && MONARCH_E2E_BASE_URL=http://localhost:8088 npm run test:e2e
./tests/smoke/smoke.sh
```

Coverage includes Argon2id password handling, MFA codes/recovery, manifest rejection of executable
fields, queue-backed run execution, API-key scope enforcement, report idempotency, RBAC denials,
notification delivery, SSE replay and mobile/desktop navigation. CI runs Go tests, contract
generation drift checks, web builds, container builds and the Compose E2E suite.

---

## Documentation and community

- [Architecture](docs/architecture/platform.md) — implemented architecture and boundaries.
- [Security model](docs/security-model.md) — enforced controls, recorded records and remaining boundaries.
- [Report envelope](docs/integrations/report-envelope.md) — signed adapter contract for new tools.
- [Deployment](DEPLOYMENT.md) — self-hosting with Compose or Kubernetes.
- [ADR: full platform](docs/adr/0002-full-platform.md) — design decisions.
- [Operations runbook](docs/operations/runbook.md) — bootstrap, secret rotation, retention and recovery.
- [API conventions](docs/api/README.md) and [OpenAPI contract](contracts/openapi.yaml).
- [Contributing](CONTRIBUTING.md) — setup, tests and pull-request expectations.
- [Security policy](SECURITY.md) — private vulnerability reporting.
- [Code of conduct](CODE_OF_CONDUCT.md).
- [Changelog](CHANGELOG.md).
- [License](LICENSE).

**Monarch v0.1.1 — Control Plane.** Core management and governance plane; the optional lab profile
runs only against operator-approved local fixtures.

---

## License

MIT. See [LICENSE](LICENSE).
