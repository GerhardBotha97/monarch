# Changelog

All notable changes to Monarch are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Security model and guarantee matrix in `docs/security-model.md`.
- Integration tests for worker lease fencing, concurrent run-log appends and report workspace
  isolation.
- Enforced user allowlists and IP/CIDR matching for client-IP allowlists.
- PostgreSQL-backed fixed-window rate limiting for API keys, shared across gateway replicas.
- PostgreSQL-backed login, MFA and password-change rate limiting, shared across gateway replicas.
- Row-level security for every tenant table with a non-owner `monarch_runtime` role and a
  per-connection workspace setting.
- Lab target allowlist (`MONARCH_LAB_ALLOWED_TARGETS`) so Strix and Artex can assess approved
  targets other than Juice Shop.
- Runtime lab target management: PostgreSQL-backed targets with Lab UI/API add and remove, audited
  and seeded from the environment on first start.
- Normalized report envelope JSON Schema, HMAC signing for report imports, and a standard-library
  Python reference adapter.
- RLS, login-rate, report-signature and lab-target test coverage.

### Changed

- API-key authentication reloads the owner's current roles and permissions and intersects them with
  the key's scopes on every request.
- The lab engagement scope now describes the approved target allowlist instead of a fixed target.

### Changed

- Policy documents are now described as governance records rather than runtime rules.
- Report imports validate the common report envelope and export the exact submitted bytes.
- The report size limit uses the configured value instead of a separate fixed 25 MiB cap.
- Tool detail pages state that only Admin state gates imports; installation and health are advisory.

### Fixed

- A user role downgrade now removes the affected permissions from existing user-owned API keys
  immediately, without requiring rotation or revocation.
- Disabling a non-administrator user is no longer blocked by the last-super-administrator guard.
- Worker completion, failure and retry are fenced to the job attempt, lease owner and unexpired
  lease. The artifact, run state, completion event and audit row commit in one transaction, and a
  lost heartbeat cancels local work.
- Expired leases reset the run to `queued`; concurrent run-log appends are serialized per run.
- Allowlist entries are validated, user allowlists are enforced, and create/update/delete audits
  record the entry sets.
- API-key lifecycle, engagement and allowlist deletion audits are atomic with the mutation.
- Failed API-key authentication and rate-limited attempts are audited.

## [0.1.1] - 2026-12-12

### Added

- Self-hosting guide in `DEPLOYMENT.md` covering Docker Compose, TLS, secrets, backups, upgrades and
  Kubernetes.

### Changed

- Refreshed GitHub Actions and `@types/node`. TypeScript remains on 5.x because
  `openapi-typescript@7.13.0` requires a `^5.x` peer.

### Security

- Updated Go to 1.27.5, pgx to v5.13.0, chi to v5.5.0, x/net to v0.64.0 and x/crypto to v0.61.0 to
  address GO-2026-5004, GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7039, GO-2026-7038,
  GO-2026-7037 and the related chi/pgx advisories.

## [0.1.0] - 2026-12-12

### Added

- Go gateway, React/TypeScript console, PostgreSQL persistence and Docker Compose stack.
- Local authentication with Argon2id, server-side sessions, idle/absolute expiry and revocation.
- TOTP MFA, recovery codes and administrator MFA-enforcement policy.
- RBAC with five seeded roles, granular permissions and backend enforcement.
- User administration, service accounts and scoped API keys with rotation, revocation, expiry,
  CIDR and rate limits.
- Declarative tool registry for Strix, Artex and Decepticon with lifecycle and version history.
- Allowlists, engagements, versioned policies and audit logging.
- Offline simulation queue with worker leases, heartbeats, retries and cancellation.
- Persisted run logs, run timelines and SSE live output.
- Report import with schema validation, idempotency, checksums, export and retention.
- Prometheus metrics, OpenTelemetry tracing and webhook/Slack/SMTP notifications.
- OIDC authorization-code login with account linking.
- Kubernetes manifests, network policies and Caddy/ingress assets.
- Optional lab profile with OWASP Juice Shop, Strix and Artex.
- Runtime lab LLM credentials encrypted with the Monarch encryption key.
- Filtered live Strix console and a findings dashboard.
- Strix and Artex lab assessments promoted to `lab_assessment` runs, linked to the managed
  **Monarch Lab — OWASP Juice Shop** engagement.
- Automatic report import for completed lab assessments.
- Advanced, server-validated Strix CLI options and Artex task options in the Lab UI.
- Lab sandbox cleanup on cancellation and periodic orphan reaping.

### Changed

- Artex lab tasks use the normal plan-then-execute flow instead of a seed intent, so each worker gets
  the full run budget and a long first command does not trip the seed-intent cap.
- The Strix lab controller passes bounded LLM timeout settings and disables streaming by default;
  the live console prints a heartbeat while a long LLM call is in flight.

### Fixed

- The Artex panel and runner now share the `artex-data` volume, so panel-created task workspaces are
  visible to worker sandboxes and the sandbox `chdir` failure is resolved.
- Strix scans fail or retry promptly on slow provider calls instead of stalling for the full stream
  timeout.

### Security

- AES-256-GCM encryption for MFA seeds and runtime lab API keys.
- Inert JSON report storage and plain-text rendering.
- Non-root containers, read-only root filesystems, dropped capabilities, `no-new-privileges` and
  network policies.
- CSRF origin validation, secure cookies, production configuration checks and audit trails.

### Known limitations

- Public preview; not production-ready.
- The lab profile requires Docker socket access and must not be exposed to untrusted users.
- Artex 0.7.1 can pause a task if a single sandbox command outlives the current run budget; the lab
  flow uses the planner and bounded-command guidance to reduce this.
- Strix long-call stalls are bounded by the `STRIX_LLM_*` timeouts and the non-streaming default.
- PostgreSQL RLS, distributed rate limiting, S3 artifact offload, image signing/SBOM and HA
  validation are not complete.
- Kubernetes and OIDC assets require environment-specific validation.

[Unreleased]: https://github.com/GerhardBotha97/monarch/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/GerhardBotha97/monarch/releases/tag/v0.1.1
[0.1.0]: https://github.com/GerhardBotha97/monarch/releases/tag/v0.1.0
