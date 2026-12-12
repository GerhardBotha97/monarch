# Monarch MVP architecture (Strix-only) — historical

> **Superseded.** This document describes the initial Strix-only MVP. The implemented platform is
> documented in [`platform.md`](platform.md).

Status: implemented foundation, v0.1.1
Scope owner: Monarch control plane
Last updated: 2026-12-12

## 1. Scope

This release proves the management foundation with exactly one registered tool: **Strix**. The
registry, authorization, session, audit and dashboard code paths are generic; only the seeded
manifest is Strix-specific. Adding Artex or Decepticon later requires a manifest plus validation,
not a gateway change.

In scope:

- Local identity, server-side sessions and RBAC.
- Declarative tool registry and version history.
- Enable/disable/archive lifecycle.
- Audit logging and dashboard metrics.
- Containerized deployment with a single public entrypoint.
- API-first OpenAPI contract and typed frontend.

Out of scope for this release:

- Any execution against external targets or offensive tool invocation.
- Report ingestion/validation, runs, simulations and SSE.
- User administration, service accounts, API keys, allowlists and policies.
- Enterprise SSO, TOTP MFA, notifications, Prometheus/OpenTelemetry.
- Multi-workspace UI and PostgreSQL row-level security enforcement.
- Kubernetes and high-availability deployment.

## 2. Components

```
Browser
  │  HTTPS (Caddy; local HTTP in development)
  ▼
monarch-proxy (Caddy)
  ├── /, /assets/*  ──► monarch-web (nginx, static React build)
  └── /api/*, /healthz, /readyz ──► monarch-gateway (Go, chi)
                                        │
                                        ├── PostgreSQL (pgx pool)
                                        └── integrations/manifests/*.yaml (startup bootstrap)

monarch-migrate (same image, /app/migrate) applies Goose migrations to PostgreSQL before the gateway starts.
monarch-worker is scaffolded but has no handlers yet.
```

Network placement:

| Service | Networks | Public port |
| --- | --- | --- |
| proxy | `edge`, `backend` | `8088` |
| web | `edge` | none |
| gateway | `backend` | none |
| migrate | `backend` | none |
| db | `backend` | loopback `5432` for local development |

The proxy has the only published application port. PostgreSQL is never externally exposed. The
gateway, web and migration containers run non-root with read-only root filesystems; PostgreSQL uses a
data volume. Capabilities are dropped where compatible (`ALL` for proxy/gateway/migrate/web) and
`no-new-privileges` is enabled. The Docker socket is not mounted anywhere.

## 3. Request flow

```
HTTP request
  → Request-ID + client IP attribution
  → security headers + structured request log
  → /api/v1 group
      → session cookie lookup (SHA-256 digest)
      → revoked / expired / inactive / idle checks
      → identity + permission load
      → Origin validation for unsafe methods
      → route permission middleware (deny by default)
      → handler
          → validation
          → database transaction
              → state change
              → append-only audit event
          → RFC 9457 response or JSON resource
```

Public exceptions are `/healthz`, `/readyz`, `/api/v1/auth/login` and the built frontend. The
frontend's route guards are usability features only; every protected operation is authorized again
in the gateway.

## 4. Identity and sessions

- Passwords: Argon2id (`m=64 MiB, t=3, p=2`) with 16-byte salt and 32-byte key.
- Policy: minimum 15 characters, maximum 1024. Bootstrap password is validated at startup.
- Sessions: 32 random bytes, base64url token in an HTTP-only cookie; only a SHA-256 digest is stored.
- Idle timeout: 30 minutes (default), extended by authenticated activity.
- Absolute lifetime: 12 hours (default).
- Cookie flags: `HttpOnly`, `SameSite=Lax`, `Secure` when configured for production, `Path=/`.
- Session revocation is immediate for subsequent requests.
- Login rate limit: five attempts per minute per IP and per normalized email; a successful login
  clears both buckets. This is in-process and must move to a shared store before horizontal scaling.
- Bootstrap administrator: created only when `users` is empty. Production rejects the known
  development password. No public self-registration exists.

RBAC roles and permissions are seeded by migration. Permissions are loaded from the database on each
request and enforced by middleware:

| Role | MVP permissions |
| --- | --- |
| super_admin | all |
| admin | users, tools, policies, API keys, service accounts, runs, reports, audit, metrics |
| analyst | runs, report import/read, metrics |
| viewer | report read, metrics |
| auditor | report read, audit, metrics |

MFA is not implemented. `MONARCH_REQUIRE_ADMIN_MFA` is intentionally absent until TOTP lands; this
is a documented MVP gap, not a silently ignored setting.

## 5. Tool registry

The registry is initialized by reading `integrations/manifests/*.yaml` on gateway startup.

Manifest constraints:

- `apiVersion: monarch.io/v1`, `kind: ToolRegistration`.
- Strict YAML decoding; unknown fields are rejected.
- ID pattern: lowercase letters/digits/hyphens, 3–64 characters.
- Integration type is limited to `report-import` in this release.
- Capabilities and report formats are allowlisted.
- URLs must be absolute HTTP(S) or empty.
- `defaults.enabled` must be false: manifests cannot enable tools.
- No commands, executable content, runtime arguments or invocation endpoints are representable.

Bootstrap is insert-only: an existing `(workspace_id, slug)` is never overwritten, so administrator
state and metadata survive restarts. Registration writes a `tool.registered` audit event.

Lifecycle:

```
disabled ──enable──► enabled ──disable──► disabled
    │                   │
    └──────archive──────┴──► archived (terminal; history retained)
```

`archived` is terminal through the API. Metadata and version registration are rejected once archived.
Version registration inserts an immutable row, sets the reported `current_version`, and audits the
action in the same transaction. Versions start as `unverified`.

## 6. Data model (implemented tables)

| Table | Responsibility |
| --- | --- |
| `workspaces` | Tenant boundary, seeded default workspace |
| `users` | Human identities and Argon2id hashes |
| `roles`, `permissions` | RBAC definitions |
| `role_permissions`, `user_roles` | Mappings |
| `sessions` | Hashed session tokens, idle/absolute expiry |
| `tools` | Registry metadata and administrative/installation/health/version states |
| `tool_versions` | Version history snapshots |
| `tool_configurations` | Reserved workspace-specific settings |
| `audit_events` | Append-only application-level audit trail |
| `system_settings` | Reserved administrator-managed settings |

Timestamps are `timestamptz`; the runtime sets `time.Local = UTC` and returns UTC in JSON. Primary
keys are UUIDs. Foreign keys are enforced. Audit events are written in the same transaction as
critical state changes.

Workspace scoping is applied to every query and route. PostgreSQL row-level security is **not**
enabled yet because the runtime currently uses the migration owner role and single-workspace
assumption; enabling FORCE RLS without a separate non-owner role and per-transaction
`monarch.workspace_id` setting would create false assurance. This is the first database hardening
item for the next phase. MON-SEC-007 is enforced at the application layer in this release.

## 7. Audit and metrics

Audit events cover authentication, logout, session revocation/rejection, bootstrap, tool
registration, metadata updates, lifecycle transitions, version registration and authorization
denials. Each event records actor type/id/email, action, resource, outcome, request ID, client IP and
JSON metadata. The API exposes cursor-based pagination and filters.

Dashboard metrics are derived from live tables:

- registered/enabled/archived tool counts;
- active sessions within the idle window;
- audit events in the last 24 hours;
- audit events per UTC day for seven days.

No synthetic dashboard values are returned. Runs and report metrics remain zero/absent until those
features exist.

## 8. API and frontend contract

`contracts/openapi.yaml` is the source of truth. The web app uses generated types
(`apps/web/src/lib/api/schema.d.ts`) and `openapi-fetch`. Errors are RFC 9457
`application/problem+json` with a `request_id`. List resources use explicit envelopes
(`{"tools": …}`, `{"events": …}`). Audit uses cursor pagination.

The frontend is dark-first, responsive and uses TanStack Query for server state, Zustand for sidebar
state, React Router, Recharts and Tailwind. It renders imported content as text, never HTML.

## 9. Security control map

| Invariant | MVP implementation |
| --- | --- |
| MON-SEC-001 deny by default | Backend permission middleware; route groups default authenticated |
| MON-SEC-002 no plaintext API secrets | No API keys yet; session tokens stored as SHA-256 digests |
| MON-SEC-003 no public PostgreSQL | Internal network + loopback-only dev binding |
| MON-SEC-004 no Docker socket | No socket mounts in compose or images |
| MON-SEC-005 no arbitrary imported commands | No execution endpoints; manifest fields are declarative |
| MON-SEC-006 tool output is data | No tool output ingestion yet; UI escapes text |
| MON-SEC-007 workspace isolation | Application-layer checks on every implemented query |
| MON-SEC-008 audit critical changes | Same-transaction audit for registry/auth state |
| MON-SEC-009 simulations use fixtures | No simulations in MVP |
| MON-SEC-010 no offensive execution API | No target or tool invocation API exists |

## 10. Known risks and next steps

> Historical MVP list. RLS, MFA, scoped API keys, policies/allowlists, runs/reports, observability
> and distributed rate limiting are implemented in the current platform; see
> [`platform.md`](platform.md) and [`../security-model.md`](../security-model.md).

1. **Enable RLS properly**: separate owner/migration role from runtime role, add policies, set
   workspace per transaction, test cross-workspace denial.
2. **MFA and recovery codes** for privileged accounts; enforce for administrators.
3. **Service accounts/API keys** with scoped hashes, rotation, expiry and per-key rate limits.
4. **Policies/allowlists/engagements** and deny-by-default evaluation with audit.
5. **Runs/report ingestion** with size limits, schema validation, sanitization and SSE.
6. **Observability**: Prometheus metrics, OpenTelemetry traces, queue metrics.
7. **Operations**: automated backups, restore drills, retention jobs, secret manager, TLS.
8. **CI/CD**: Gitleaks, Semgrep, Trivy, Syft, Cosign, dependency updates and image digest pinning.
