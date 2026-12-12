# ADR-0001: Strix-only MVP and management-plane boundary

- Status: Superseded by [ADR-0002](0002-full-platform.md)
- Date: 2026-12-12
- Deciders: Monarch engineering

## Context

The full technical design (`plan.md`) describes a modular control plane for multiple LLM security
tools. Starting with all tools, analytics, runs and policy features at once would delay validation of
the core security boundaries. The first increment must prove the registry, identity, authorization
and audit loop without creating an offensive execution surface.

## Decisions

1. **Ship one registry entry, not one bespoke integration.**
   Only `strix.yaml` is seeded, but the schema, API and lifecycle are generic. Artex and Decepticon
   are added later as manifests.

2. **Manifests are declarative and strict.**
   YAML is decoded with unknown-field rejection. Integration type, capabilities and report formats
   are allowlisted. Manifests cannot enable a tool automatically and cannot contain commands or
   invocation metadata.

3. **Build the security foundation first.**
   The MVP includes local auth, Argon2id, server-side sessions, RBAC, CSRF origin checks, rate
   limiting, audit logging and the dashboard. Without these, the registry would be an unauditable
   admin panel.

4. **No execution surface.**
   No runs, simulations, report ingestion or external target instructions are exposed in this
   release. This preserves MON-SEC-005/006/009/010 and keeps the deliverable a governance plane.

5. **PostgreSQL remains the only stateful dependency.**
   Sessions, registry state, versions and audit live in PostgreSQL. No Redis, Kafka or object store
   is introduced before workload evidence justifies it.

6. **Hand-written pgx queries instead of sqlc for this increment.**
   The MVP has a small, security-sensitive query surface. Hand-written SQL keeps transaction and
   audit coupling explicit and avoids a code-generation dependency in the first release. SQL
   remains organized for later sqlc adoption. This is a reversible implementation choice, not an
   architectural commitment.

7. **Application-layer workspace scoping now; RLS next.**
   Every query and handler is workspace-scoped. PostgreSQL RLS is deferred until a non-owner runtime
   role and per-transaction workspace context exist. Enabling FORCE RLS while running as the owner
   would be misleading.

8. **In-process rate limiting and single-workspace UI.**
   Both are acceptable for a single-instance MVP and are explicitly scoped for replacement before
   horizontal scaling.

9. **Docker Compose with one public entrypoint.**
   Caddy is the only published application port. PostgreSQL uses a loopback-only host binding for
   local gateway development. Containers run non-root with read-only filesystems where possible.

10. **OpenAPI as the contract.**
    The committed spec generates frontend types, preventing the API and console from drifting.

## Consequences

Positive:

- The registry and audit model can be validated with a real tool.
- Adding tools later is a manifest change, not a gateway refactor.
- The initial release cannot be used as an arbitrary offensive execution interface.
- Security-critical state changes are auditable and transactionally consistent.

Negative / accepted debt:

- MFA, user administration, API keys, policies and runs are not available yet.
- RLS, distributed rate limiting, Prometheus/OpenTelemetry and automated backups are deferred.
- The frontend bundle includes the charting library in the initial chunk (optimization pending).
- The Strix registration is intentionally unverified, undocumented and disabled until an
  administrator validates it.
