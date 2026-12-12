# Monarch operations runbook (v0.1.1)

Assumes a single trusted Docker Compose host. Kubernetes notes are at the end. For a step-by-step
self-hosting guide, see [`DEPLOYMENT.md`](../../DEPLOYMENT.md).

## 1. Start, stop and status

```bash
cp .env.example .env     # first run
vi .env                  # secrets and production origin
docker compose up --build -d
docker compose ps
docker compose logs -f --tail=100
```

Startup order: PostgreSQL → migrations → gateway/worker → web → proxy. Prometheus and the OTel
collector start alongside the backend.

```bash
docker compose down      # preserve database
docker compose down -v   # DESTROYS local data
```

Only `MONARCH_PROXY_PORT` (default 8088) is published. PostgreSQL binds `127.0.0.1:5432` for host
development only.

## 2. Bootstrap, MFA and password rotation

- First boot creates the administrator only if `users` is empty.
- Production rejects the known development password.
- **System → Change password** rotates the credential, revokes other sessions and audits.
- **System → Multi-factor authentication** enrolls TOTP and displays recovery codes once.
- `settings.auth.admin_mfa_required=true` blocks privileged users from all routes except `/auth/me`,
  `/auth/logout` and MFA enrollment. The UI shows a dedicated gate.
- Lost bootstrap credential with no other admin: in development, remove the DB volume and bootstrap
  again; in production, recover from backup or use a separately provisioned administrator.

## 3. Health, logs and metrics

```bash
curl -fsS http://localhost:8088/healthz
curl -fsS http://localhost:8088/readyz
docker compose logs -f gateway worker
docker compose exec -T prometheus wget -qO- http://gateway:8080/metrics | head
docker compose logs otel --tail=50
```

- `/readyz` fails when PostgreSQL is unavailable.
- `/metrics` is internal; Caddy never routes it.
- OTLP traces are enabled by default to `http://otel:4318` in Compose. Set
  `MONARCH_OTLP_ENDPOINT` for another collector.
- The enforced-versus-recorded control matrix is in
  [`docs/security-model.md`](../security-model.md). Worker completion is lease-fenced; report imports
  validate the common envelope and export the submitted bytes; allowlists support client IP/CIDR,
  user and tool entries; policy documents are governance records, not runtime rules.

## 4. Backup and restore

Back up before upgrades, before retention changes and on a schedule.

```bash
./scripts/backup.sh
# or manually:
mkdir -p backups
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
docker compose exec -T db pg_dump -U "${POSTGRES_USER:-monarch}" -Fc "${POSTGRES_DB:-monarch}" \
  > "backups/monarch-${STAMP}.dump"
docker compose exec -T db pg_restore --list < "backups/monarch-${STAMP}.dump" | head
```

Restore (destructive; confirm target):

```bash
docker compose stop gateway worker proxy
./scripts/restore.sh backups/monarch-<stamp>.dump
docker compose start gateway worker proxy
```

Verify readiness, login, tool registry, runs/reports, audit and a new audited change. The MVP does not
schedule backups; use host cron/systemd or your platform backup service and store dumps off-host.

## 5. Migrations and upgrades

```bash
docker compose run --rm migrate status
docker compose run --rm migrate up
```

Migrations run automatically before gateway start. Review destructive changes and take a backup
first. After upgrade run `make smoke`, then verify login, registry, worker and SSE.

## 6. Worker and queue recovery

- Leases are 60 seconds; heartbeats every 10 seconds.
- Expired leases are reconciled every 15 seconds; jobs retry up to `max_attempts` (2).
- A worker shutdown requeues in-flight work with a short delay.
- Inspect queue state:

```sql
SELECT status, count(*) FROM jobs GROUP BY status;
SELECT id, status, attempts, lease_expires_at, last_error FROM jobs
WHERE status <> 'completed' ORDER BY created_at DESC LIMIT 20;
```

If a job is stuck, verify the worker is running and the lease is not future-dated. Do not delete
jobs with existing terminal runs unless the associated run is also archived.

## 7. MFA, API keys, SSO and notifications

- TOTP secrets are encrypted with `MONARCH_ENCRYPTION_KEY` (base64 32 bytes). Rotating that key makes
  existing TOTP seeds unreadable; re-enroll MFA after rotation.
- API key secrets are HMAC'd with `MONARCH_API_KEY_PEPPER`. Rotating the pepper invalidates every key
  unless keys are recreated. Rotate keys from the API Keys page and plan a migration window.
- API keys are limited to read/import scopes and per-key rate limits/CIDRs.
- OIDC requires issuer, client ID/secret, redirect URL and a valid default role. Test the callback in
  staging before production. Local MFA is bypassed for SSO by design; enforce MFA at the IdP.
- Webhook/Slack destinations must be HTTPS outside development. SMTP requires host/port/from and
  optionally credentials. Delivery history is visible in Settings; failed deliveries record the
  last error.
- Notification channels include webhook secrets in their config; restrict Settings access.

## 8. Retention

Worker cleanup runs at startup and every six hours using:

| Setting | Default |
| --- | --- |
| `retention.run_days` | 365 |
| `retention.log_days` | 90 |
| `retention.report_days` | 365 |
| `retention.audit_days` | 365 |

Sessions expired/revoked more than seven days are removed. Settings are bounded 1–3650. Back up
before reducing retention dramatically. Audit is append-only at the application layer; database
owners can still mutate rows.

## 9. Incident checks

1. `/readyz` failure → inspect PostgreSQL, credentials and migrations.
2. Repeated 500s → inspect structured gateway logs and request IDs; include them in reports.
3. Worker backlog → `jobs` status, worker logs, lease expiry.
4. Report rejected → tool enabled? schema matches? allowlist permits? engagement approved/valid?
   size limit? idempotency conflict?
5. API key 403 → scope, expiry, revocation, service account active state, CIDR, rate limit.
6. MFA lockout → recovery code; if unavailable, disable MFA directly only as a documented emergency
   operation and rotate credentials.
7. Notification failures → delivery rows, destination HTTPS, SMTP settings.

## 11. Lab profile (Strix / Artex / Juice Shop)

This is a local, isolated lab only. It mounts the host Docker socket into the Strix controller and
Artex runner so those tools can create their own sandboxes. Do not expose it to untrusted users.

```bash
make lab-up
# Juice Shop:  http://localhost:3001
# Artex:       http://localhost:8787  (ARTEX / ARTEX_ADMIN_PASSWORD)
# Strix:       Monarch Lab page (approved target)
```

Open **Lab → LLM credentials** in Monarch and save the OpenCode key there. It is encrypted with the
Monarch encryption key, stored in PostgreSQL and never returned; new Strix and Artex launches use it
immediately. `OPENCODE_API_KEY` / `LLM_API_KEY` in `.env` remain a fallback when no runtime key is
saved. The lab controller initializes the Artex administrator from `ARTEX_ADMIN_PASSWORD`, pushes the
runtime LLM route into Artex before each task, and automatically creates a task scope for the lab
network. OpenCode Go’s required `x-opencode-session` header is added automatically for both tools.
Targets are stored in PostgreSQL and seeded from the comma-separated `MONARCH_LAB_ALLOWED_TARGETS`
allowlist (Juice Shop by default). Add or remove targets from **Lab → Targets** at runtime; the
gateway and controller reject unlisted origins, embedded credentials, queries and fragments. Use
`http://juice-shop:3000` as the default target or add another authorized fixture/host. The Monarch Lab
page starts Strix and Artex only against allowlisted targets; the Strix console streams filtered agent
progress (turns, tools, LLM calls and findings)
and findings are auto-imported as a report when the scan finishes. Each Strix scan and Artex task is
recorded under **Runs** as a `lab_assessment` and linked to the managed
**Monarch Lab — OWASP Juice Shop** engagement. Advanced launch options expose validated Strix CLI
flags and Artex task settings; arbitrary targets and commands are not accepted.

Strix launches with `LLM_DISABLE_STREAMING=true` and bounded `LLM_TIMEOUT` / `LLM_STREAM_*`
timeouts (see `.env.example`). A stalled provider call now fails or retries instead of hanging the
scan. If your provider requires streaming, set `STRIX_LLM_DISABLE_STREAMING=false` and raise the
stream timeouts.

The Artex panel and runner share the `artex-data` volume, so the panel's `/app/data/tasks/<id>` is the
same directory the runner bind-mounts into the task worker. `ARTEX_HOST_WORKSPACE_ROOT` must be the
Docker host path of that volume's `tasks` directory; the Compose default matches the pinned
`monarch-lab-artex` project. If the workspace `chdir` error returns, check that both containers mount
`artex-data` and that the host path resolves to the volume mountpoint. Artex launches use
plan-then-execute (no seed intent) so each worker gets the full run budget, and the lab goal asks the
agent to keep individual commands bounded.

Reset:

```bash
make lab-down
docker compose -f compose.lab-artex.yaml down -v
docker volume rm monarch-lab-strix-runs
```

## 12. Kubernetes

Apply `deployment/kubernetes/` after building/publishing images and replacing:
namespace, origin/TLS host, image tags, secrets, storage class and Ingress class. Run the migration
Job before rolling gateway/worker deployments. NetworkPolicies deny by default; allow egress to the
database, HTTPS/SMTP/OTLP as required. These manifests are provided for validation, not yet tested in
a live cluster.
