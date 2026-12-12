# Security model and guarantees

This document records what Monarch enforces, what it only records, and where the remaining
boundaries are. It is intentionally narrower than the marketing description and should be read with
the [known limitations](../README.md#known-limitations).

## Enforced controls

| Control | Behavior |
| --- | --- |
| Authentication | Browser sessions use 32 random bytes, store only a SHA-256 digest, and enforce idle/absolute expiry. API keys use `mnk_live_<key_id>_<secret>`, HMAC-SHA256 with `MONARCH_API_KEY_PEPPER`, constant-time comparison, revocation, owner-active, expiry and per-key CIDR checks. |
| API-key scopes | Default-deny route families: tools read, reports read, report import, runs read, metrics summary and audit read. Everything else is denied. |
| API-key rate limits | Fixed one-minute windows stored in PostgreSQL, shared by all gateway replicas. |
| Workspace client IP allowlist | Enabled lists require a match. Entries are validated IPs or CIDRs and compared with `net.ParseIP`/`net.ParseCIDR` containment, not exact strings. |
| User allowlist | Enabled lists require the authenticated user ID or email to match. Applied to browser sessions and API-key owners. |
| Tool allowlist | Enabled lists require a report-import tool slug to match. |
| Engagement gate | Report imports may reference only approved engagements that are valid on the current UTC date. |
| Report import | The envelope must be a JSON object; `schema_version` must match the tool when supplied; `findings` must be an array of objects with a recognized severity and a title/name/id. The artifact, run, run event and audit row commit atomically. `Idempotency-Key` is unique per workspace. |
| Report integrity | New artifacts store the exact submitted bytes in `content_bytes`; `sha256` and `size_bytes` are computed over those bytes and export returns them. |
| Worker leases | Claims use `FOR UPDATE SKIP LOCKED`. Completion, failure and retry use a compare-and-swap on job ID, attempt, lease owner and unexpired lease. The artifact, run state, completion event and audit row commit in the same transaction. Heartbeats cancel local work when the lease is lost. |
| Cancellation | Cancel transitions the run and its queued/running jobs in one transaction. A stale worker cannot overwrite the cancelled job because its completion guard requires `status = 'running'` and the current lease. |
| SSE replay | Run logs are durable; the SSE stream uses `Last-Event-ID` or `after` and replays the exact suffix after reconnects. |

## Recorded, not enforced

- **Policy documents** are versioned governance records. Creating or editing a policy writes an
  immutable version and an audit event. No authorization path loads or evaluates the document. The
  enforced rules are the typed checks and allowlists in the table above.
- **Audit denial records** are best-effort. Authorization, allowlist and API-key authentication
  failures write an audit row, but the response is not blocked if that write fails.
- **Run events** are operational history; they are not an audit substitute.

## Remaining boundaries

- PostgreSQL row-level security is **not enabled**. Workspace isolation is enforced by
  `workspace_id` predicates in application queries. The runtime database role owns the schema, so
  enabling RLS would require a separate non-owner role and a `SET LOCAL app.workspace_id` per
  transaction.
- `audit_events` is append-only by API convention, not by database enforcement. There is no hash
  chain, signature or WORM storage. Retention deletes old events. If the trail is used as evidence,
  export it to immutable storage or add an external anchor.
- Report bytes live in PostgreSQL. S3/object-storage offload is not implemented.
- `installation_state` and `health_state` do not block report imports; `admin_state = 'enabled'` is
  the gate. Tool health is advisory.
- Login rate limiting remains in-process; API-key rate limiting is shared through PostgreSQL.
- Kubernetes, OIDC and HA assets require environment-specific validation.

## Verification

The code-level checks live with the implementation:

- `apps/gateway/internal/database/report_validation_test.go` — report envelope validation.
- `apps/gateway/internal/database/policies_test.go` — allowlist entry validation.
- `tests/smoke/smoke.sh` — authentication, session, CSRF and API security checks.
- `apps/web/e2e/monarch.spec.ts` — desktop and mobile control-plane navigation.

Worker fencing, workspace isolation and audit-failure behavior are the next integration tests to add
against a disposable PostgreSQL instance.
