# Deploying Monarch

This guide covers a self-hosted Monarch deployment. Monarch is a **public preview**, not
production-ready; use it for trusted users and isolated environments. The reference deployment is a
single Docker Compose host. Kubernetes manifests are included, but they have not been cluster-tested
here.

For day-two operations, incident response and lab-specific notes, see
[`docs/operations/runbook.md`](docs/operations/runbook.md).

---

## 1. Deployment options

| Option | Use when | Status |
| --- | --- | --- |
| Docker Compose | Single trusted Linux host or VM | Reference deployment |
| Kubernetes | Existing cluster with an ingress controller | Manifests provided; validate before use |
| Local development | Editing Monarch itself | Not a deployment target |

The default Compose stack runs PostgreSQL, migrations, the gateway, the worker, the web console,
Caddy, Prometheus and the OpenTelemetry collector. The optional lab profile is separate and must
never be exposed to untrusted users.

---

## 2. Prerequisites

- Docker Engine with Compose v2, or a Kubernetes cluster.
- At least 4 GB of available memory for the Compose stack.
- A DNS name and TLS certificate for any shared deployment.
- A host firewall or cloud security group that exposes only the TLS entrypoint.
- Outbound HTTPS for OIDC, SMTP and optional telemetry.
- A password manager or secret manager for the values below.

Do not publish PostgreSQL, the lab tools or the internal service ports to the internet.

---

## 3. Docker Compose deployment

### 3.1 Prepare the host

```bash
git clone <repository-url> monarch
cd monarch
make init
```

`make init` copies `.env.example` to `.env`. Keep `.env` out of version control; it contains secrets.

### 3.2 Generate secrets

Generate each value independently. Do not reuse the development defaults.

```bash
openssl rand -base64 32   # MONARCH_ENCRYPTION_KEY (must be base64-encoded 32 bytes)
openssl rand -hex 32      # MONARCH_API_KEY_PEPPER
openssl rand -hex 24      # POSTGRES_PASSWORD
openssl rand -hex 24      # MONARCH_RUNTIME_PASSWORD
openssl rand -hex 32      # MONARCH_REPORT_SIGNING_SECRET (optional)
```

Use a password manager for `MONARCH_BOOTSTRAP_ADMIN_PASSWORD` and any OIDC or SMTP credentials.

### 3.3 Configure `.env`

At minimum, set the following for a shared deployment:

```dotenv
MONARCH_ENV=production
MONARCH_PROXY_ORIGIN=https://monarch.example.com
MONARCH_COOKIE_SECURE=true
MONARCH_REQUIRE_ADMIN_MFA=true
MONARCH_LAB_ENABLED=false

POSTGRES_USER=monarch
POSTGRES_PASSWORD=<generated>
POSTGRES_DB=monarch
MONARCH_RUNTIME_PASSWORD=<generated>

MONARCH_REPORT_SIGNING_SECRET=<generated>   # optional; enables signed report imports
MONARCH_REPORT_SIGNATURE_REQUIRED=true      # optional; API-key imports must be signed

MONARCH_BOOTSTRAP_ADMIN_EMAIL=admin@example.com
MONARCH_BOOTSTRAP_ADMIN_PASSWORD=<generated>

MONARCH_API_KEY_PEPPER=<generated>
MONARCH_ENCRYPTION_KEY=<generated-base64-32-bytes>
```

Notes:

- Compose derives the browser-facing `MONARCH_PUBLIC_ORIGIN` from `MONARCH_PROXY_ORIGIN`. The
  `MONARCH_PUBLIC_ORIGIN` value in `.env` is used only when running the gateway directly on the host.
- `MONARCH_ENV=production` requires an HTTPS origin, secure cookies, a non-default API-key pepper and
  an encryption key; the gateway refuses to start otherwise. Bootstrap also rejects the development
  administrator password.
- `MONARCH_LAB_ENABLED=false` keeps the lab API surface disabled. The lab profile is not started by
  `make up` in any case, but disable it explicitly on production hosts. If the lab profile is
  enabled, `MONARCH_LAB_ALLOWED_TARGETS` seeds the runtime target list; keep only hosts you are
  authorized to test and manage further targets from **Lab → Targets**.
- `MONARCH_RUNTIME_PASSWORD` is applied by the `migrate` service to the non-owner
  `monarch_runtime` role. Compose starts the gateway and worker with
  `MONARCH_RUNTIME_DATABASE_URL`, so the owner database credential is not used by the application.
  Change the password through the same path and restart the gateway/worker.
- Report signatures are optional until `MONARCH_REPORT_SIGNATURE_REQUIRED=true`. Browser-session
  imports from the console remain usable without a signature; API-key adapters must sign.
- Optional: configure `MONARCH_OIDC_*`, `MONARCH_SMTP_*` and `MONARCH_OTLP_ENDPOINT` now, or add them
  later and restart the gateway.
- If the host is shared, change the development lab secrets too, or leave the lab profile stopped.

### 3.4 Start and verify

```bash
make up
docker compose ps
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/readyz
```

`make up` builds the images, starts PostgreSQL, runs the `migrate` service to completion, then starts
the gateway, worker, web and proxy. Startup order is enforced by Compose health checks and
`depends_on`.

If `readyz` fails, inspect the migration and database logs:

```bash
docker compose logs migrate db gateway
```

### 3.5 First login and hardening

Open the URL that matches `MONARCH_PROXY_ORIGIN` (for the local quick start,
`http://localhost:8088`) and sign in with the bootstrap administrator:

```text
Email:    MONARCH_BOOTSTRAP_ADMIN_EMAIL
Password: MONARCH_BOOTSTRAP_ADMIN_PASSWORD
```

The bootstrap administrator is created only when the `users` table is empty. Then:

1. Change the password from **System → Change password**.
2. Enroll TOTP from **System → Multi-factor authentication** and store the recovery codes.
3. Keep `MONARCH_REQUIRE_ADMIN_MFA=true` for shared deployments.
4. Create named users or service accounts; stop using the bootstrap account for daily work.
5. Review **Settings**, **Policies & Allowlists** and **API Keys** before inviting users.

---

## 4. TLS and reverse proxy

The bundled Caddy service is an HTTP entrypoint on `MONARCH_PROXY_PORT` (default `8088`). Choose one
of these options for a shared deployment.

### Option A: Caddy terminates TLS (simplest)

Replace `:8088` in `deployment/caddy/Caddyfile` with your hostname, publish ports `80` and `443` in
Compose, and mount persistent storage at `/data` so certificates survive restarts. For example:

```caddyfile
monarch.example.com {
    encode zstd gzip
    # keep the existing handle blocks and security headers
}
```

```yaml
# compose.override.yaml
services:
  proxy:
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - caddy-data:/data

volumes:
  caddy-data:
```

Set `MONARCH_PROXY_ORIGIN=https://monarch.example.com` and `MONARCH_COOKIE_SECURE=true`, then restart
the proxy.

### Option B: External TLS terminator in front of Caddy

```text
Browser -> TLS terminator :443 -> Caddy :8088 -> gateway / web
```

Configure the terminator to forward `Host`, `X-Forwarded-Proto`, `X-Forwarded-Host` and
`X-Forwarded-For`. Compose sets `MONARCH_TRUST_PROXY=true`, so the gateway honours the client IP
header.

Set:

```dotenv
MONARCH_ENV=production
MONARCH_PROXY_ORIGIN=https://monarch.example.com
MONARCH_COOKIE_SECURE=true
```

Bind the Caddy port to loopback or firewall it so only the TLS terminator can reach it:

```yaml
# compose.override.yaml
services:
  proxy:
    ports:
      - "127.0.0.1:8088:8088"
```

Caddy is the direct client of the terminator. If you rely on client-IP allowlists or per-IP rate
limits, configure Caddy's `trusted_proxies` for the terminator, or route the terminator directly to
the gateway and web. Otherwise every request appears to come from the terminator.

Enable HSTS at the TLS terminator after HTTPS is working.

---

## 5. Production checklist

- [ ] `MONARCH_ENV=production`, HTTPS origin and secure cookies.
- [ ] Unique `POSTGRES_PASSWORD`, `MONARCH_API_KEY_PEPPER` and `MONARCH_ENCRYPTION_KEY`.
- [ ] Bootstrap password rotated; MFA enrolled and required for administrators.
- [ ] `MONARCH_LAB_ENABLED=false`; no Docker socket mounted into production services.
- [ ] TLS termination, HSTS and a firewall that exposes only `80/443`.
- [ ] PostgreSQL not reachable from untrusted networks.
- [ ] Backups scheduled, encrypted and restore-tested.
- [ ] SMTP, OIDC and telemetry endpoints use TLS where supported.
- [ ] `/readyz`, Prometheus metrics and OTel traces monitored with alerting.
- [ ] Audit logs and API keys reviewed; unused keys revoked.
- [ ] Image tags or digests pinned; a patch cadence is defined.
- [ ] Kubernetes users have reviewed storage, ingress and NetworkPolicies.

---

## 6. Data, backup and restore

Persistent data lives in Docker volumes:

- `monarch-db` — PostgreSQL data.
- `monarch-prometheus` — Prometheus time series.
- `monarch-lab-strix-runs` — lab scan output, only when the lab profile is used.

Create a database backup:

```bash
make backup
```

The script writes `backups/monarch-<timestamp>.dump` using `pg_dump -Fc` and verifies the archive
listing. Copy backups off the host and encrypt them.

Restore is destructive. Stop the application services first, then restore:

```bash
docker compose stop gateway worker proxy
./scripts/restore.sh backups/monarch-<timestamp>.dump --yes
# The script recreates the RLS runtime role before restoring and runs migrations
# afterwards so grants, policies and the runtime password are current.
docker compose start gateway worker proxy
curl -fsS http://127.0.0.1:8088/readyz
```

A PostgreSQL dump does not include cluster roles. Restoring into a fresh cluster therefore requires
the `monarch_runtime` role to exist before `pg_restore`; `scripts/restore.sh` handles this and
re-applies migrations plus `MONARCH_RUNTIME_PASSWORD` afterwards.

Back up `.env` and `MONARCH_ENCRYPTION_KEY` separately. The encryption key protects MFA seeds and
runtime lab credentials; losing it makes those values unrecoverable even if the database is intact.

`docker compose down -v` destroys the database volume. Use it only for disposable environments.

---

## 7. Upgrades

```bash
make backup
git fetch --tags
git checkout <tag>   # e.g. the latest release tag
# review .env.example for new or renamed settings
make up
docker compose ps
curl -fsS http://127.0.0.1:8088/readyz
```

`make up` rebuilds the images and runs the migration service before the gateway and worker start. If
a migration fails, the stack does not reach readiness; inspect `docker compose logs migrate`.

To roll back, restore the pre-upgrade backup and check out the previous tag. Database migrations are
forward-only in normal operation; do not run a down migration against a production database without a
tested backup.

---

## 8. Kubernetes

The manifests under `deployment/kubernetes/` are a starting point. They are not cluster-tested in this
repository; validate them against your ingress controller, storage class and network policy
implementation.

### 8.1 Build and publish images

From the repository root:

```bash
docker build -f apps/gateway/Dockerfile -t registry.example.com/monarch-gateway:0.1.1 .
docker build -f apps/web/Dockerfile -t registry.example.com/monarch-web:0.1.1 .
docker push registry.example.com/monarch-gateway:0.1.1
docker push registry.example.com/monarch-web:0.1.1
```

### 8.2 Prepare the manifests

1. Copy the secret example and fill every value:

   ```bash
   cp deployment/kubernetes/secret.example.yaml deployment/kubernetes/secret.yaml
   ```

   `deployment/kubernetes/secret.yaml` is gitignored. Use External Secrets, SOPS or your cloud secret
   manager for real deployments.

2. Update `deployment/kubernetes/configmap.yaml`:
   - `MONARCH_PUBLIC_ORIGIN` to your HTTPS origin.
   - Any SMTP, OIDC or telemetry settings you need.

3. Update `deployment/kubernetes/kustomization.yaml` to reference `secret.yaml` instead of
   `secret.example.yaml`.

4. Update image tags in `gateway.yaml`, `worker.yaml`, `web.yaml` and `migrate-job.yaml`.

5. Update `deployment/kubernetes/ingress.yaml` with your hostname and TLS secret.

6. Review `deployment/kubernetes/database.yaml` for storage class and size. Keep `POSTGRES_USER` and
   `POSTGRES_DB` as `monarch`, or update the database readiness probe and `MONARCH_DATABASE_URL`
   together.

7. Review `deployment/kubernetes/network-policies.yaml`. The default policy denies all ingress and
   egress. Add DNS egress for your CNI, and allow any SMTP, OIDC or OTLP endpoints you use.

### 8.3 Apply

Run the migration Job before rolling the gateway and worker:

```bash
kubectl apply -f deployment/kubernetes/namespace.yaml
kubectl apply -f deployment/kubernetes/configmap.yaml \
  -f deployment/kubernetes/secret.yaml \
  -f deployment/kubernetes/database.yaml
kubectl apply -f deployment/kubernetes/migrate-job.yaml
kubectl -n monarch wait --for=condition=complete job/monarch-migrate --timeout=300s
kubectl apply -k deployment/kubernetes
```

Then verify the ingress, `/healthz` and `/readyz` through your TLS endpoint. The manifests use a
single PostgreSQL StatefulSet and do not provide HA, database TLS, image signing or SBOM
attestations.

---

## 9. Lab profile (lab-only)

The lab profile runs Strix, Artex and OWASP Juice Shop. It requires host Docker socket access and
creates isolated sandbox containers. It is **not** part of the default stack and must never be exposed
to untrusted users.

```bash
make lab-up
make lab-logs
make lab-down
```

Set `MONARCH_LAB_ENABLED=true` only on a lab host. For production, leave it `false`. If you run the
lab on a shared host, replace the development values for:

- `MONARCH_LAB_CONTROLLER_TOKEN`
- `ARTEX_RUNNER_TOKEN`
- `ARTEX_ADMIN_PASSWORD`
- `ARTEX_POSTGRES_PASSWORD`
- `OPENCODE_API_KEY` or the runtime key saved in **Lab → LLM credentials**

The Artex panel and runner share the `artex-data` volume; `ARTEX_HOST_WORKSPACE_ROOT` defaults to the
volume path for the pinned `monarch-lab-artex` Compose project. Strix uses bounded, non-streaming LLM
calls by default. See the README lab section and the operations runbook for details and reset
commands.

To remove lab data:

```bash
make lab-down
docker compose -f compose.lab-artex.yaml down -v
docker volume rm monarch-lab-strix-runs
```

---

## 10. Troubleshooting

| Symptom | Check |
| --- | --- |
| `/readyz` returns 503 | `docker compose logs migrate db gateway`; confirm the database password and migration completion. |
| Login redirects or cookies are rejected | `MONARCH_PROXY_ORIGIN` must match the browser URL; HTTPS requires `MONARCH_COOKIE_SECURE=true`; the TLS proxy must send `X-Forwarded-Proto: https`. |
| Caddy returns 502 | `docker compose ps`; the gateway or web container is unhealthy. Check `docker compose logs gateway web proxy`. |
| Port already in use | Change `MONARCH_PROXY_PORT` and update `MONARCH_PROXY_ORIGIN`. |
| Migration fails | Inspect `docker compose logs migrate`; restore the pre-upgrade backup before retrying. |
| Lost bootstrap administrator | Restore a backup or provision an administrator directly in the database; do not delete the production database. |
| Lab task cannot see its workspace | Confirm the Artex panel and runner both mount `artex-data` and that `ARTEX_HOST_WORKSPACE_ROOT` points at the volume's `tasks` directory. |
| Strix scan appears idle | The console prints a heartbeat during long LLM calls; tune `STRIX_LLM_*` if your provider needs different timeouts. |

For deeper procedures, see [`docs/operations/runbook.md`](docs/operations/runbook.md).

---

## 11. Known limitations

Monarch is a public preview. Do not treat the default stack as a hardened production appliance.

- RLS is enforced only when the gateway/worker use the runtime role. An owner DSN bypasses policies;
  keep the owner credentials on the migrate job and use `MONARCH_RUNTIME_DATABASE_URL` at runtime.
- Reports and artifacts remain in PostgreSQL; S3/object-storage offload is not implemented.
- Kubernetes and OIDC assets require environment-specific validation.
- Image signing, SBOM attestations, HA validation and a production incident-response process are not
  complete.
- Artex 0.7.1 can pause a task if a single sandbox command outlives the current run budget; the lab
  flow uses the planner and bounded-command guidance to reduce this.

See the [README known limitations](README.md#known-limitations) for the current list.
