# Monarch API conventions

- Base path: `/api/v1`; health probes live at `/healthz` and `/readyz`.
- Contract: [`../../contracts/openapi.yaml`](../../contracts/openapi.yaml).
- Auth: HTTP-only session cookie for the console; `Authorization: Bearer mnk_live_...` for API keys.
- API keys are scope-limited to `tools:read`, `reports:read`, `reports:import`, `runs:read`,
  `metrics:read` and `audit:read`. They cannot use user-session-only routes or invoke simulations.
  User-owned keys are further capped by the owner's current role permissions on every request.
- Errors: RFC 9457 `application/problem+json` with `type`, `title`, `status`, `detail` and
  `request_id`.
- Timestamps: RFC 3339 UTC. Dates: `YYYY-MM-DD` UTC.
- Pagination: audit/runs/reports use an opaque `cursor` and return `next_cursor` when another page is
  likely. Limits are server-bounded.
- Idempotency: report import accepts `Idempotency-Key` (max 128 characters); repeating a key returns
  the previous report instead of duplicating it.
- Report signing: when configured, `POST /api/v1/reports/import` accepts
  `X-Monarch-Timestamp` and `X-Monarch-Signature: sha256=<HMAC>`. See
  [`../integrations/report-envelope.md`](../integrations/report-envelope.md).
- SSE: `GET /api/v1/runs/{id}/events`; resume with `Last-Event-ID` or `?after=<log id>`.
- Lab only: `/api/v1/lab/*` starts Strix scans and Artex tasks against the runtime target allowlist
  (seeded once from `MONARCH_LAB_ALLOWED_TARGETS`, then managed at `/api/v1/lab/targets`), streams
  Strix logs, imports Strix/Artex findings, and stores the runtime LLM key used by both tools. It is
  unavailable unless the lab profile is running; launches require `runs:execute`; target and
  credential changes require `settings:manage`.
  Strix launches create a `lab_assessment` run linked to the managed lab engagement; completed
  findings are auto-imported into a report. The start endpoints accept a validated subset of Strix
  CLI flags and Artex task options, plus an allowlisted `target`. `/api/v1/lab/strix/findings`
  returns a compact summary for the Overview dashboard.
- Content limits: JSON bodies 1 MB by default; report imports are bounded by
  `limits.max_report_size_mb` and `MONARCH_MAX_REPORT_SIZE_MB` (maximum 100 MB).
- Never place credentials in URLs or query strings.

See the generated TypeScript types in `apps/web/src/lib/api/schema.d.ts`; regenerate after contract
changes with `cd apps/web && npm run generate:api`.
