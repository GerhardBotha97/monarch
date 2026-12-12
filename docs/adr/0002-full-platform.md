# ADR-0002: Full control-plane platform

- Status: Accepted
- Date: 2026-12-12
- Supersedes: ADR-0001 (Strix-only MVP)

## Context

The Strix-only MVP validated authentication, RBAC, the declarative registry, lifecycle audit and the
dashboard. The next increment expands the same architecture to all planned control-plane features
without introducing external offensive execution.

## Decisions

1. **Keep the modular monolith.** Gateway, worker and migration command share one Go module/image.
   PostgreSQL remains the only stateful dependency and also provides the job queue.
2. **Scope API keys explicitly.** Keys are limited to read/import operations and never grant runs
   creation, settings, user administration or tool lifecycle changes.
3. **Evaluate governance centrally.** Client-IP, user and tool allowlists, engagements and typed
   authorization checks are enforced by the gateway; versioned policy documents are governance
   records, not executable rules. Every change is audited.
4. **Simulations are fixtures only.** The worker accepts predefined definitions, never raw commands
   or targets. Execution logs are bounded and persisted.
5. **SSE for live output.** Server-to-browser log delivery uses SSE with replay from PostgreSQL;
   no WebSocket dependency is introduced.
6. **Reports are inert JSONB.** Size-limited, schema-checked, idempotent and rendered as text. S3
   offload is deferred until artifact scale requires it.
7. **TOTP MFA and OIDC coexist.** Local accounts can enroll TOTP; SSO delegates MFA to the provider.
   Administrator enrollment can be enforced by policy.
8. **Observability is built in.** Prometheus metrics and OTLP tracing are first-class, with health and
   readiness probes; no high-cardinality labels.
9. **Deployment stays container-first.** Compose is the reference environment; Kubernetes manifests
   and NetworkPolicies are provided for a future managed deployment.
10. **Retention is configuration-driven.** Worker cleanup uses administrator settings with bounded
    values; audit remains append-only at the application layer.

## Consequences

Positive: all control-plane workflows are functional and testable, API keys are narrowly scoped,
simulations cannot reach external targets, and the audit trail covers governance changes.

Accepted debt: RLS is not yet enabled; rate limiting is per-instance; OIDC/Kubernetes need
environment validation; artifacts remain in PostgreSQL; CI does not yet sign images or produce SBOM
attestations.

## Update (2026-12-12)

PostgreSQL RLS with a non-owner runtime role and PostgreSQL-backed login throttling are now
implemented; the accepted debt above is retained as historical context. Report signing, the
normalized adapter contract and lab target allowlisting were added later. See
[`../architecture/platform.md`](../architecture/platform.md) for the current state.
