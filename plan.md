# **Monarch — Technical Design & Implementation Plan**

**Project:** Monarch\
**Product type:** Modular LLM security tooling gateway\
**Architecture:** Containerized, API-first, modular control plane\
**Frontend:** React, TypeScript, Vite\
**Database:** PostgreSQL\
**Document version:** 1.0\
**Status:** Proposed architecture

## **1. Executive summary**

Monarch will provide a centralized management layer between users and a portfolio of LLM-based security tools, including projects such as Artex, Strix and Decepticon.

Rather than maintaining separate management interfaces, authentication mechanisms, configurations and reporting systems for each tool, Monarch will provide a consistent administrative interface and API.

The core design objectives are:

- **Modularity:** Register, remove, enable and disable tools independently.
- **Centralized authentication:** Manage users, roles, permissions and API keys.
- **Governance:** Manage allowlists, approved engagements and organizational policies.
- **Lifecycle management:** Manage isolated simulation jobs and record externally conducted assessments.
- **Observability:** Maintain centralized logs, execution history, audit trails and performance metrics.
- **Containerization:** Package Monarch services independently using Docker.
- **Extensibility:** Introduce new modules without redesigning the core application.
- **API-first architecture:** Ensure administrative frontend functionality is also accessible through authenticated APIs.

**Scope boundary:** This design covers the management plane, reporting integrations and isolated execution of benign simulations. It does not implement automated dispatch of offensive agents against targets or expose offensive tool invocation through API keys, since that would enable autonomous offensive workflows. Externally conducted assessments can still be registered, audited and imported into Monarch.

## **2. Functional requirements**

| Capability           | Priority | Description                                            |
| -------------------- | -------- | ------------------------------------------------------ |
| Tool registry        | P0       | Register and remove tool records                       |
| Tool management      | P0       | Enable, disable and archive modules                    |
| Containerization     | P0       | Independently packaged services                        |
| User management      | P0       | Create, modify and disable users                       |
| Authentication       | P0       | Secure login and session management                    |
| RBAC                 | P0       | Role-based access control                              |
| API key management   | P0       | Generate, scope, rotate and revoke keys                |
| Allowlists           | P0       | Manage trusted clients and approved engagement records |
| Execution management | P0       | Start, stop and monitor isolated simulation jobs       |
| Execution history    | P0       | Persist run records in PostgreSQL                      |
| Version management   | P0       | Track registered tool versions                         |
| Documentation        | P0       | Link to upstream tool documentation                    |
| Audit logging        | P0       | Record administrative and security events              |
| Dashboard            | P1       | Display platform metrics and charts                    |
| Report management    | P1       | Import and export assessment reports                   |
| Notifications        | P2       | Slack, email and webhook notifications                 |
| SSO                  | P2       | Enterprise identity provider integration               |
| Kubernetes           | P2       | Distributed deployment support                         |

P0 represents requirements for the initial release.

## **3. Proposed technology stack**

| Component                | Technology                         |
| ------------------------ | ---------------------------------- |
| Frontend                 | React, TypeScript, Vite            |
| UI components            | shadcn/ui                          |
| Styling                  | Tailwind CSS                       |
| Server state             | TanStack Query                     |
| Client state             | Zustand                            |
| Routing                  | React Router                       |
| Charts                   | Recharts                           |
| Backend                  | Go                                 |
| HTTP framework           | Chi                                |
| API specification        | OpenAPI 3.1                        |
| Database                 | PostgreSQL                         |
| Database driver          | pgx                                |
| SQL generation           | sqlc                               |
| Database migrations      | Goose                              |
| Authentication           | Server-side sessions, OIDC support |
| Background processing    | PostgreSQL-backed jobs             |
| Live updates             | Server-Sent Events (SSE)           |
| Structured logging       | Go slog                            |
| Metrics                  | Prometheus                         |
| Distributed tracing      | OpenTelemetry                      |
| Reverse proxy            | Caddy                              |
| Containerization         | Docker                             |
| Local orchestration      | Docker Compose                     |
| Production orchestration | Kubernetes — future                |
| CI/CD                    | GitHub Actions                     |
| Frontend testing         | Vitest, Playwright                 |
| Backend testing          | Go testing, Testcontainers         |

### **3.1 Why Go for the gateway?**

Monarch is primarily a management, networking and data-processing application rather than an LLM inference application.

Go provides:

- Efficient concurrency.
- Low memory overhead.
- Straightforward container deployment.
- Strong static typing.
- Native HTTP support.
- Simple distribution as a compiled binary.
- No dependency on the programming languages used by registered tools.

I recommend starting with a **modular monolith**, rather than introducing numerous microservices, Redis, Kafka or Kubernetes prematurely. Individual components can be extracted into separate services when scaling requirements justify it.

## **4. System architecture**

High-level architecture. Assessment tools operated externally remain outside the execution environment; their metadata and reports can be imported.

### **4.1 Core components**

| Service              | Responsibility                                               |
| -------------------- | ------------------------------------------------------------ |
| `monarch-web`        | React frontend                                               |
| `monarch-gateway`    | REST API, authentication, authorization and business logic   |
| `monarch-worker`     | Background processing, report validation and simulation jobs |
| `monarch-db`         | Persistent data and job queue                                |
| `monarch-proxy`      | TLS termination and reverse proxy                            |
| `monarch-migrate`    | Database schema migrations                                   |
| `monarch-prometheus` | Infrastructure metrics                                       |
| `monarch-otel`       | Telemetry collection                                         |
| `monarch-simulator`  | Offline synthetic fixtures and predefined simulations        |

The gateway and worker can initially share the same Go codebase and container image, using separate application entry points.

## **5. Repository structure**

I recommend a monorepo to simplify versioning, shared contracts and deployment.

```
monarch/
├── apps/
│   ├── web/
│   │   ├── src/
│   │   │   ├── components/
│   │   │   ├── features/
│   │   │   ├── hooks/
│   │   │   ├── layouts/
│   │   │   ├── pages/
│   │   │   ├── services/
│   │   │   ├── stores/
│   │   │   └── types/
│   │   ├── Dockerfile
│   │   └── vite.config.ts
│   └── gateway/
│       ├── cmd/
│       │   ├── gateway/
│       │   ├── worker/
│       │   └── migrate/
│       ├── internal/
│       │   ├── auth/
│       │   ├── users/
│       │   ├── rbac/
│       │   ├── apikeys/
│       │   ├── registry/
│       │   ├── policies/
│       │   ├── runs/
│       │   ├── reports/
│       │   ├── simulations/
│       │   ├── audit/
│       │   ├── metrics/
│       │   ├── middleware/
│       │   └── database/
│       ├── Dockerfile
│       └── go.mod
├── integrations/
│   ├── manifests/
│   ├── schemas/
│   └── report-importers/
├── simulations/
│   ├── fixtures/
│   └── Dockerfile
├── database/
│   ├── migrations/
│   ├── queries/
│   └── seeds/
├── packages/
│   └── api-client/
├── deployment/
│   ├── compose/
│   ├── caddy/
│   ├── prometheus/
│   └── kubernetes/
├── contracts/
│   └── openapi.yaml
├── tests/
│   ├── integration/
│   ├── security/
│   └── e2e/
├── docs/
│   ├── architecture/
│   ├── adr/
│   ├── api/
│   └── operations/
├── .github/workflows/
├── compose.yaml
├── .env.example
├── Makefile
└── README.md
```

## **6. Modular tool registry**

The registry should be independent of the gateway's business logic. Adding a new tool should not require modifying authentication, dashboard or reporting modules.

Each registered tool has a manifest describing its identity, version, supported reporting capabilities and documentation.

### **6.1 Example tool manifest**

```
apiVersion: monarch.io/v1
kind: ToolRegistration

metadata:
  id: example-tool
  name: Example Security Tool
  description: Security assessment reporting
  version: 1.0.0
  vendor: Example
  license: unverified

spec:
  integrationType: report-import

  documentation:
    homepage: https://example.com
    userGuide: https://example.com/docs

  capabilities:
    - report-import
    - version-tracking
    - assessment-history

  reports:
    schemaVersion: "1.0"
    supportedFormats:
      - json

  deployment:
    management: external
    versionVerification: manual

  defaults:
    enabled: false
```

The manifest is declarative metadata. It does not accept shell commands, executable code, arbitrary runtime arguments or tool invocation endpoints.

### **6.2 Initial registry entries**

# **A**

**Artex**

External registration · Version unverifiedDocumentation and report compatibility pending validation

Not configured

# **S**

**Strix**

External registration · Version unverifiedDocumentation and report compatibility pending validation

Not configured

# **D**

**Decepticon**

External registration · Version unverifiedDocumentation and report compatibility pending validation

Not configured

### **6.3 Tool lifecycle**

Administrative and installation states must be stored separately.

| State category | Possible values                                                |
| -------------- | -------------------------------------------------------------- |
| Administrative | Enabled, disabled, archived                                    |
| Installation   | Unknown, reported installed, verified installed, not installed |
| Health         | Unknown, healthy, degraded, unavailable                        |
| Version        | Unverified, verified, update available                         |

A tool being enabled does not necessarily mean it is installed or healthy.

### **6.4 Module management**

Administrators should be able to register a manifest, edit its metadata, enable or disable its reporting integration, register a new version, archive the tool and inspect its historical reports.

Disabling a module should prevent new report imports for that module while retaining existing history. Archiving must not cascade-delete historical records.

### **6.5 Version management**

Store the following metadata for each version:

- Upstream version.
- Source repository URL.
- Release documentation URL.
- Report schema version.
- Reported container image and digest, where applicable.
- Registration date.
- Verification status.
- Verifying administrator.
- Deprecation status.

Historical runs must always reference the version recorded at the time of the assessment, rather than the current version.

The exact repositories, licenses, version numbers and report formats for Artex, Strix and Decepticon have not been validated in this design. They should not be marked as installed until independently verified.

## **7. Authentication and identity management**

Monarch should distinguish between two identity types:

| Identity        | Purpose                                     |
| --------------- | ------------------------------------------- |
| Human user      | Dashboard access and administration         |
| Service account | Machine-to-machine reporting and management |

### **7.1 Dashboard authentication**

For the initial release, support local email and password authentication, with optional TOTP-based MFA and recovery codes.

Use Argon2id for password hashing, secure HTTP-only cookies for session identifiers, server-side session validation and rate limiting on authentication endpoints. These choices follow established OWASP authentication and password-storage guidance.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://cheatsheetseries.owasp.org\&sz=32)

OWASP Cheat Sheet Series+1



Proposed session defaults:

| Setting                   | Default       |
| ------------------------- | ------------- |
| Idle timeout              | 30 minutes    |
| Absolute session lifetime | 12 hours      |
| Minimum password length   | 15 characters |
| MFA for administrators    | Required      |
| Public self-registration  | Disabled      |
| Session revocation        | Supported     |

Provide OIDC integration in a later release for identity providers such as Microsoft Entra ID, Okta and Google Workspace.

### **7.2 Role-based access control**

| Permission             | Super Admin | Admin | Analyst | Viewer | Auditor |
| ---------------------- | ----------- | ----- | ------- | ------ | ------- |
| Platform configuration | Yes         | —     | —       | —      | —       |
| Manage users           | Yes         | Yes   | —       | —      | —       |
| Manage tools           | Yes         | Yes   | —       | —      | —       |
| Manage policies        | Yes         | Yes   | —       | —      | —       |
| Manage API keys        | Yes         | Yes   | Own\*   | —      | —       |
| Run simulations        | Yes         | Yes   | Yes     | —      | —       |
| Import reports         | Yes         | Yes   | Yes     | —      | —       |
| View reports           | Yes         | Yes   | Yes     | Yes    | Yes     |
| View audit logs        | Yes         | Yes   | —       | —      | Yes     |

\*Only when explicitly granted API key creation permission.

All authorization decisions must be enforced by the backend. Frontend route guards are a usability feature, not a security boundary.

### **7.3 API key management**

API keys should belong to a service account or an explicitly authorized user.

Example key format:

```
mnk_live_<key_id>_<random_secret>
```

Generate secrets using a cryptographically secure random-number generator. Store a keyed cryptographic digest of the secret, rather than the plaintext API key.

Supported scopes:

```
tools:read
reports:read
reports:import
runs:read
metrics:read
audit:read
```

API key records should contain a name, owner, scopes, creation date, expiry date, last-used timestamp and revocation status.

Keys must be displayed only once on creation. The gateway must support immediate revocation, rotation, configurable expiry, per-key rate limits and optional source-network restrictions. Credentials must not appear in URLs or application logs.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://cheatsheetseries.owasp.org\&sz=32)

OWASP Cheat Sheet Series+1



## **8. Policy and allowlist management**

Monarch should maintain a centralized governance module.

| Policy type         | Purpose                                          |
| ------------------- | ------------------------------------------------ |
| Client IP allowlist | Restrict access to the gateway                   |
| User allowlist      | Restrict account eligibility                     |
| Tool allowlist      | Identify approved reporting integrations         |
| Engagement register | Record authorized assessment scope               |
| Artifact policy     | Restrict accepted report formats and sizes       |
| Environment policy  | Restrict simulation modules to approved fixtures |

Engagement records should contain authorization evidence, an owner, an approval status, approved scope descriptions, validity dates and review notes.

These records provide governance and traceability. They do not independently verify ownership of an external system or authorize Monarch to interact with it.

### **Policy evaluation**

Authenticated request

Account and credential validation

RBAC permission check

Client allowlist validation

Resource and policy validation

Authorized management operation

Any failed validation terminates the request and produces an appropriate audit event.

Policy evaluation should be deny-by-default, versioned and auditable.

## **9. Execution and run management**

Monarch should separate the concept of an assessment record from an executable internal job.

| Run type            | Description                                                  |
| ------------------- | ------------------------------------------------------------ |
| Simulation          | A predefined job operating exclusively on synthetic fixtures |
| Imported assessment | A historical record from an externally operated tool         |
| Internal processing | Report validation, normalization or metrics aggregation      |

This distinction prevents the management service from becoming an arbitrary command execution interface.

### **9.1 Execution state machine**

### **9.2 Run record**

Each run should have an immutable identifier and preserve sufficient metadata for historical review.

```
{
  "id": "run_01",
  "type": "simulation",
  "module_id": "report-validator",
  "module_version": "1.0.0",
  "status": "completed",
  "created_by": "user_01",
  "created_at": "2026-12-12T08:00:00Z",
  "started_at": "2026-12-12T08:00:01Z",
  "completed_at": "2026-12-12T08:00:05Z",
  "duration_ms": 4000,
  "exit_reason": "success",
  "log_count": 25,
  "artifact_count": 1
}
```

### **9.3 Background worker requirements**

For internal processing and simulations, use a PostgreSQL-backed job queue with worker leases, heartbeats, cancellation, timeouts and idempotency controls.

PostgreSQL supports queue-like workloads using `FOR UPDATE SKIP LOCKED`, allowing multiple consumers to claim jobs without waiting on rows claimed by other workers.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://www.postgresql.org\&sz=32)

PostgreSQL



Initial configuration:

| Setting                                       | Proposed default |
| --------------------------------------------- | ---------------- |
| Concurrent internal jobs                      | 4                |
| Worker heartbeat                              | 10 seconds       |
| Worker lease duration                         | 60 seconds       |
| Simulation timeout                            | 5 minutes        |
| Retry limit for transient processing failures | 2                |
| Maximum log event size                        | 16 KB            |
| Maximum report upload size                    | 25 MB            |

These values should be configurable by platform administrators within enforced upper bounds.

An externally conducted assessment's status can be recorded in Monarch, but Monarch cannot terminate that external execution. The interface must clearly distinguish actual internal cancellation from an imported status update.

### **9.4 Live log streaming**

Use Server-Sent Events rather than WebSockets for the initial release because log updates primarily flow from server to browser.

The execution details page should support automatic scrolling, pausing the display, severity filtering, text search, reconnection from the last event, and downloading sanitized logs. PostgreSQL remains the authoritative source of persisted events; the live stream is only a delivery mechanism.

## **10. PostgreSQL database design**

PostgreSQL will act as the primary application datastore and initially eliminate the need for additional queueing or logging infrastructure.

### **10.1 Entity relationships**

### **10.2 Database tables**

| Table                 | Primary responsibility               |
| --------------------- | ------------------------------------ |
| `workspaces`          | Organizational separation            |
| `users`               | Human identities                     |
| `roles`               | Role definitions                     |
| `permissions`         | Granular permissions                 |
| `user_roles`          | User role assignments                |
| `role_permissions`    | Permission mappings                  |
| `sessions`            | Authenticated sessions               |
| `service_accounts`    | Machine identities                   |
| `api_keys`            | API credential metadata              |
| `tools`               | Tool registry                        |
| `tool_versions`       | Historical tool versions             |
| `tool_configurations` | Workspace-specific settings          |
| `allowlists`          | Access restrictions                  |
| `allowlist_entries`   | Individual rules                     |
| `engagements`         | Assessment governance                |
| `policies`            | Policy definitions                   |
| `policy_versions`     | Historical policy versions           |
| `runs`                | Run metadata                         |
| `run_logs`            | Structured log events                |
| `run_events`          | State transitions                    |
| `jobs`                | Internal processing queue            |
| `artifacts`           | Reports and attachments              |
| `audit_events`        | Security and administrative activity |
| `metric_rollups`      | Aggregated dashboard statistics      |
| `system_settings`     | Platform configuration               |

### **10.3 Database conventions**

| Convention          | Implementation                         |
| ------------------- | -------------------------------------- |
| Primary keys        | UUID                                   |
| Timestamps          | `TIMESTAMPTZ`, stored in UTC           |
| Flexible metadata   | `JSONB`                                |
| Foreign keys        | Enforced                               |
| Tenant isolation    | `workspace_id` and row-level security  |
| Schema changes      | Version-controlled migrations          |
| Historical deletion | Restricted                             |
| Audit records       | Append-only application permissions    |
| Large log tables    | Time-based partitioning when necessary |

Implement workspace isolation from the beginning, even if Monarch initially serves only one organization.

PostgreSQL row-level security should serve as an additional isolation mechanism alongside application-layer authorization. Use separate application and migration roles, ensuring the runtime database role cannot bypass the intended row policies.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://www.postgresql.org\&sz=32)

PostgreSQL+1



### **10.4 Retention policies**

| Data                            | Proposed retention  |
| ------------------------------- | ------------------- |
| Run metadata                    | 365 days            |
| Detailed run logs               | 90 days             |
| Assessment reports              | 365 days            |
| Audit logs                      | 365 days            |
| Detailed infrastructure metrics | 30 days             |
| Aggregated metrics              | 365 days            |
| Expired sessions                | 7 days after expiry |

Retention periods are proposed defaults, not legal compliance determinations.

For the first release, store size-limited normalized reports in PostgreSQL. Introduce S3-compatible object storage when artifact sizes or retention requirements justify it.

## **11. REST API design**

All public endpoints should be versioned under:

```
/api/v1
```

Generate a typed TypeScript API client from the OpenAPI specification so that frontend and backend contracts remain synchronized.

### **Authentication**

| Method | Endpoint             | Purpose              |
| ------ | -------------------- | -------------------- |
| POST   | `/auth/login`        | Authenticate         |
| POST   | `/auth/logout`       | End session          |
| GET    | `/auth/me`           | Current identity     |
| POST   | `/auth/mfa/verify`   | Verify MFA           |
| GET    | `/auth/sessions`     | List active sessions |
| DELETE | `/auth/sessions/:id` | Revoke session       |

### **Tools and versions**

| Method | Endpoint              | Purpose                       |
| ------ | --------------------- | ----------------------------- |
| GET    | `/tools`              | List registered tools         |
| POST   | `/tools`              | Register tool                 |
| GET    | `/tools/:id`          | Tool details                  |
| PATCH  | `/tools/:id`          | Update metadata               |
| POST   | `/tools/:id/enable`   | Enable reporting integration  |
| POST   | `/tools/:id/disable`  | Disable reporting integration |
| POST   | `/tools/:id/archive`  | Archive registration          |
| GET    | `/tools/:id/versions` | Version history               |
| POST   | `/tools/:id/versions` | Register version              |

### **Run management and reports**

| Method | Endpoint                  | Purpose                             |
| ------ | ------------------------- | ----------------------------------- |
| GET    | `/runs`                   | List historical runs                |
| GET    | `/runs/:id`               | Retrieve run details                |
| GET    | `/runs/:id/logs`          | Retrieve persisted logs             |
| GET    | `/runs/:id/events`        | Stream sanitized events             |
| GET    | `/runs/:id/artifacts`     | List reports                        |
| POST   | `/simulations`            | Start predefined offline simulation |
| POST   | `/simulations/:id/cancel` | Cancel simulation                   |
| POST   | `/reports/import`         | Import assessment report            |
| GET    | `/reports/:id`            | Retrieve imported report            |

### **Administration**

| Method | Endpoint               | Purpose                 |
| ------ | ---------------------- | ----------------------- |
| GET    | `/users`               | List users              |
| POST   | `/users`               | Create user             |
| PATCH  | `/users/:id`           | Modify user             |
| GET    | `/roles`               | List roles              |
| GET    | `/service-accounts`    | List machine identities |
| POST   | `/service-accounts`    | Create machine identity |
| GET    | `/api-keys`            | List API keys           |
| POST   | `/api-keys`            | Create API key          |
| DELETE | `/api-keys/:id`        | Revoke key              |
| POST   | `/api-keys/:id/rotate` | Rotate key              |
| GET    | `/allowlists`          | List allowlists         |
| POST   | `/allowlists`          | Create allowlist        |
| PATCH  | `/allowlists/:id`      | Modify allowlist        |
| GET    | `/engagements`         | List engagement records |
| POST   | `/engagements`         | Register engagement     |
| GET    | `/policies`            | List policies           |
| GET    | `/audit`               | Query audit events      |
| GET    | `/metrics/summary`     | Dashboard statistics    |
| GET    | `/settings`            | Platform settings       |
| PATCH  | `/settings`            | Update settings         |

### **11.1 API standards**

Use RFC 9457 Problem Details for errors, cursor-based pagination for large collections, UTC timestamps, request correlation IDs and idempotency keys for report creation and other applicable operations.

Example error response:

```
{
  "type": "urn:monarch:errors:permission-denied",
  "title": "Permission denied",
  "status": 403,
  "detail": "The credential lacks reports:import.",
  "request_id": "req_01"
}
```

The API contract must not expose a generic endpoint accepting arbitrary commands or external target instructions.

## **12. Frontend design**

Monarch should have a dark-first, professional security operations interface, with a collapsible sidebar, responsive layouts and a light-mode option.

### **12.1 Navigation structure**

## **MONARCH**

v0.1.0

**Overview**

Tool Registry

Runs

Reports

Engagements

Policies & Allowlists

ADMINISTRATION

Users & Roles

Service Accounts

API Keys

Audit Logs

System Health

Settings

### **12.2 Dashboard concept**

The following is an illustrative dashboard using synthetic data. Metrics are provisional and can be refined during the next design iteration.

# **Overview**

Monarch control plane

Operational

7 days30 days90 days

Registered tools

# **3**

3 registry entries

Simulation runs

# **84**

Selected period

Reports imported

# **32**

Selected period

Success rate

# **96.4%**

Internal processing

Mean job duration

# **4.2s**

Simulation jobs

Active API keys

# **8**

Management credentials

### **Platform activity**

Simulations

Report imports

### **Simulation outcomes**

Completed

**81**

Failed

**2**

Cancelled

**1**

### **Registered tools**

**Artex**

Version pending verification

Not configured

**Strix**

Version pending verification

Not configured

**Decepticon**

Version pending verification

Not configured

### **Recent activity**

Report imported

2 minutes ago

Simulation completed

14 minutes ago

API key rotated

1 hour ago

Interactive design preview — synthetic demonstration data, not a connected Monarch instance.

### **12.3 Page specifications**

| Page          | Main functionality                                 |
| ------------- | -------------------------------------------------- |
| Login         | Credentials, MFA, recovery                         |
| Overview      | Metrics, recent activity, platform health          |
| Tools         | Search, status, version, enable/disable            |
| Tool details  | Metadata, documentation, versions, history         |
| Runs          | Filtering, status, timestamps, duration            |
| Run details   | Logs, timeline, reports and simulation controls    |
| Reports       | Search, import, view, export                       |
| Engagements   | Authorization records and scope review             |
| API keys      | Create, scope, expire, rotate and revoke           |
| Users         | Account management and assignments                 |
| Policies      | Allowlists and versioned policy records            |
| Audit logs    | Administrative and security activity               |
| System health | Service readiness and resource metrics             |
| Settings      | Retention, authentication and system configuration |

## **13. Logging and observability**

Monarch should maintain four distinct telemetry categories.

| Category           | Purpose                                    | Storage                  |
| ------------------ | ------------------------------------------ | ------------------------ |
| Application logs   | Debugging and operational errors           | Structured stdout        |
| Run logs           | Simulation and imported assessment history | PostgreSQL               |
| Audit logs         | Security and administrative accountability | PostgreSQL               |
| Metrics and traces | Availability and performance               | Prometheus/OpenTelemetry |

### **13.1 Structured logging format**

```
{
  "timestamp": "2026-12-12T08:00:00Z",
  "level": "INFO",
  "service": "monarch-gateway",
  "event": "tool.registration.updated",
  "request_id": "req_01",
  "workspace_id": "workspace_01",
  "actor_id": "user_01",
  "resource_id": "tool_01",
  "outcome": "success"
}
```

Never record passwords, API key secrets, session tokens or authorization headers. Imported reports and logs should be sanitized before persistence and rendered as untrusted text, never executable HTML.

### **13.2 Audit requirements**

Audit events should cover login attempts, account modifications, role changes, API key creation and revocation, module state changes, allowlist modifications, report imports, simulation cancellation and retention-policy changes.

Each event should identify the actor, operation, affected resource, result, timestamp and correlation ID.

For security-critical modifications, write the audit event in the same database transaction as the underlying state change.

### **13.3 Proposed metrics**

| Metric                                     | Description                     |
| ------------------------------------------ | ------------------------------- |
| `monarch_http_requests_total`              | Request volume                  |
| `monarch_http_request_duration_seconds`    | API latency                     |
| `monarch_auth_failures_total`              | Failed authentication           |
| `monarch_policy_denials_total`             | Authorization failures          |
| `monarch_jobs_active`                      | Active internal jobs            |
| `monarch_jobs_queued`                      | Queue depth                     |
| `monarch_jobs_completed_total`             | Completed internal jobs         |
| `monarch_job_duration_seconds`             | Job latency                     |
| `monarch_reports_imported_total`           | Report ingestion volume         |
| `monarch_report_validation_failures_total` | Invalid report imports          |
| `monarch_db_connections`                   | Database connection utilization |
| `monarch_registered_tools`                 | Registry size                   |

Do not include user identifiers, arbitrary URLs or run identifiers as Prometheus labels. This avoids unbounded metric cardinality.

## **14. Containerization and deployment**

### **14.1 Container inventory**

| Container            | Public port | Persistent storage |
| -------------------- | ----------- | ------------------ |
| `monarch-proxy`      | 443         | TLS certificates   |
| `monarch-web`        | None        | No                 |
| `monarch-gateway`    | None        | No                 |
| `monarch-worker`     | None        | No                 |
| `monarch-db`         | None        | Yes                |
| `monarch-migrate`    | None        | No                 |
| `monarch-simulator`  | None        | No                 |
| `monarch-prometheus` | None        | Yes                |
| `monarch-otel`       | None        | No                 |

Only the reverse proxy should expose a public application port.

### **14.2 Network segmentation**

Docker Compose supports internal networks that restrict external connectivity. Simulation containers should reside on isolated networks, with no external network access and no access to the container runtime socket.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://docs.docker.com\&sz=32)

Docker Docs+2



The gateway must not have administrative access to Docker.

### **14.3 Container security requirements**

- Run containers as non-root users.
- Use read-only root filesystems wherever possible.
- Drop unnecessary Linux capabilities.
- Enforce CPU, memory and process limits.
- Prohibit privileged containers.
- Prohibit host networking and host PID namespaces.
- Prohibit Docker socket mounts.
- Pin production images by digest.
- Generate software bills of materials (SBOMs).
- Scan images and dependencies during CI/CD.
- Store credentials outside container images.
- Use separate database credentials for each service.

### **14.4 Deployment environments**

| Environment | Deployment                              |
| ----------- | --------------------------------------- |
| Development | Docker Compose with synthetic data      |
| Testing     | Ephemeral containers in CI              |
| Staging     | Dedicated Linux host                    |
| Production  | Hardened Linux host with Docker Compose |
| Enterprise  | Kubernetes with managed PostgreSQL      |

### **14.5 Initial infrastructure requirements**

These are provisional sizing estimates for a low-volume control-plane deployment, excluding external tools and LLM inference.

Minimum

# **4 vCPU**

8 GB RAM

100 GB SSD

Recommended

# **8 vCPU**

16 GB RAM

250 GB SSD

## **15. Security threat model**

Monarch should be treated as a high-value security application because it manages sensitive assessment records, identities and administrative credentials.

| Threat                          | Mitigation                                             |
| ------------------------------- | ------------------------------------------------------ |
| Compromised API key             | Scoped permissions, expiry, rate limits, revocation    |
| Unauthorized administration     | RBAC, MFA and session validation                       |
| Cross-workspace data exposure   | Application authorization and PostgreSQL RLS           |
| Malicious tool manifest         | Strict schema validation and declarative metadata only |
| Malicious imported report       | Size limits, schema validation, sanitization           |
| Stored cross-site scripting     | Output encoding and restrictive CSP                    |
| Container compromise            | Non-root execution, isolation, restricted capabilities |
| Container runtime compromise    | No runtime socket access from application containers   |
| Audit tampering                 | Restricted database permissions and external archival  |
| Credential leakage              | Secret management and log redaction                    |
| Denial of service               | Request limits, job quotas and resource constraints    |
| Supply-chain compromise         | Pinned dependencies, SBOMs and image scanning          |
| Unauthorized outbound traffic   | Network isolation and restrictive egress policies      |
| LLM prompt injection in reports | Treat imported content as data, not instructions       |

### **15.1 Security design invariants**

The following requirements must not be overridden by ordinary application configuration:

```
MON-SEC-001: Deny access unless explicitly authorized.
MON-SEC-002: Never persist plaintext API key secrets.
MON-SEC-003: Never expose PostgreSQL publicly.
MON-SEC-004: Never mount the host Docker socket.
MON-SEC-005: Never execute arbitrary imported commands.
MON-SEC-006: Never trust imported tool output as instructions.
MON-SEC-007: Enforce workspace isolation on every resource.
MON-SEC-008: Audit security-critical state changes.
MON-SEC-009: Restrict simulations to synthetic fixtures.
MON-SEC-010: Never expose external offensive execution APIs.
```

## **16. Configuration management**

Configuration should be divided into infrastructure settings, administrator-managed settings and secrets.

### **Infrastructure settings**

```
MONARCH_ENV=production
MONARCH_HTTP_PORT=8080
MONARCH_LOG_LEVEL=info

MONARCH_SESSION_IDLE_MINUTES=30
MONARCH_SESSION_MAX_HOURS=12

MONARCH_WORKER_CONCURRENCY=4
MONARCH_JOB_TIMEOUT_SECONDS=300

MONARCH_RUN_RETENTION_DAYS=365
MONARCH_LOG_RETENTION_DAYS=90
MONARCH_AUDIT_RETENTION_DAYS=365

MONARCH_MAX_REPORT_SIZE_MB=25
MONARCH_REQUIRE_ADMIN_MFA=true
MONARCH_PUBLIC_REGISTRATION=false
MONARCH_TELEMETRY_ENABLED=true
```

### **Administrator-managed configuration**

| Setting                  | Storage    |
| ------------------------ | ---------- |
| Tool registration        | PostgreSQL |
| Enabled modules          | PostgreSQL |
| Users and roles          | PostgreSQL |
| Allowlists               | PostgreSQL |
| API key metadata         | PostgreSQL |
| Retention policies       | PostgreSQL |
| Notification preferences | PostgreSQL |
| Dashboard preferences    | PostgreSQL |

### **Secret management**

Use mounted secret files or a dedicated secrets manager for database credentials, session-signing secrets, API key hashing keys, MFA encryption keys, TLS private keys and future OIDC client secrets.

Secrets should be independently rotatable and must never be committed to the repository.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://cheatsheetseries.owasp.org\&sz=32)

OWASP Cheat Sheet Series



## **17. Non-functional requirements**

These are proposed engineering targets, subject to load testing.

| Requirement                    | Target                                  |
| ------------------------------ | --------------------------------------- |
| API response latency           | p95 below 200 ms for routine requests   |
| Dashboard load time            | Below 2 seconds on a local network      |
| Live event delivery            | Below 1 second under normal load        |
| Concurrent authenticated users | 100                                     |
| Concurrent internal jobs       | 4 initially                             |
| Availability                   | 99.9% production objective              |
| Recovery point objective       | 15 minutes                              |
| Recovery time objective        | 60 minutes                              |
| API key revocation             | Effective on subsequent requests        |
| Audit coverage                 | 100% of defined privileged operations   |
| Backend test coverage          | At least 80% of critical business logic |
| Accessibility                  | WCAG 2.2 AA target                      |

Meeting the availability and recovery objectives will require appropriate backup infrastructure and deployment redundancy. A single Docker Compose host cannot guarantee them.

## **18. CI/CD pipeline**

1

**Pull request**

Review and branch protection

2

**Static analysis**

Linting, SAST and secret scanning

3

**Testing**

Unit, integration and security tests

4

**Container builds**

Multi-stage Docker images

5

**Supply-chain checks**

SBOM, vulnerability scanning and signing

6

**Staging deployment**

Migrations, smoke tests and E2E tests

7

**Production approval**

Manual release authorization

8

**Production deployment**

Health verification and rollback capability

Suggested CI/CD tooling includes Gitleaks, Semgrep, Trivy, Syft, Cosign, Dependabot or Renovate, golangci-lint and ESLint.

Database migrations should be backward-compatible where possible. Destructive schema changes must require explicit approval and a verified recovery strategy.

## **19. Implementation roadmap**

The development order should prioritize the application foundation and security boundaries before dashboard polish.

### **Development roadmap**

Illustrative schedule for one experienced full-stack engineer, excluding external offensive execution integrations.

Estimated development window

**8–10 weeks**

### **Phase 1 — Platform foundation**

Establish the monorepo, backend skeleton, frontend skeleton, Docker Compose environment, PostgreSQL migrations, OpenAPI contracts, health endpoints and CI workflows.

**Acceptance criteria:** Monarch starts locally through Docker Compose, the frontend communicates with the backend, and database migrations complete successfully.

### **Phase 2 — Identity and authentication**

Implement login, logout, secure sessions, user administration, MFA, permissions, role management and authorization middleware.

**Acceptance criteria:** Unauthenticated requests are rejected, disabled accounts cannot authenticate, and role restrictions are enforced by backend tests.

### **Phase 3 — Modular tool registry**

Implement manifest validation, tool registration, enable/disable states, version history, documentation links and registry administration pages.

**Acceptance criteria:** Administrators can register a new reporting module without modifying gateway business logic, and historical records preserve their recorded tool version.

### **Phase 4 — API keys and policies**

Implement service accounts, API key lifecycle management, scopes, allowlists, engagement records and policy auditing.

**Acceptance criteria:** Expired, revoked or insufficiently scoped credentials are rejected, and policy decisions are auditable.

### **Phase 5 — Runs, simulations and reports**

Implement internal job management, simulation cancellation, persisted logs, SSE streaming, report ingestion and artifact validation.

**Acceptance criteria:** Internal jobs have deterministic state transitions, terminal records remain immutable, cancellation works, and imported reports are sanitized.

### **Phase 6 — Frontend and dashboard**

Complete the application navigation, management screens, charts, status displays, filters and responsive layouts.

**Acceptance criteria:** Every supported administrative workflow is available through the frontend, with appropriate loading, error and empty states.

### **Phase 7 — Observability**

Implement Prometheus metrics, OpenTelemetry instrumentation, dashboard aggregations and operational health monitoring.

**Acceptance criteria:** Administrators can identify service failures, API errors, database health problems and internal queue backlogs.

### **Phase 8 — Security hardening and release**

Complete the threat model, automated security testing, backup and restore validation, documentation and production deployment configuration.

**Acceptance criteria:** No unresolved critical or high-risk release-blocking findings, successful restoration from backup and documented operational procedures.

## **20. Engineering backlog**

## **Monarch implementation tracker**

0 of 25 tasks completed

# **0%**

AllP0P1P2

MON-001 · P0

Initialize Go and React monorepo

MON-002 · P0

Configure Docker Compose and network isolation

MON-003 · P0

Implement PostgreSQL schema and migrations

MON-004 · P0

Define OpenAPI specification

MON-005 · P0

Implement authentication and sessions

MON-006 · P0

Implement RBAC middleware

MON-007 · P0

Implement user administration

MON-008 · P0

Implement modular tool registry

MON-009 · P0

Implement tool version history

MON-010 · P0

Implement service accounts and API keys

MON-011 · P0

Implement policy and allowlist management

MON-012 · P0

Implement audit event persistence

MON-013 · P0

Implement simulation lifecycle management

MON-014 · P0

Implement report ingestion and validation

MON-015 · P0

Implement PostgreSQL run logs

MON-016 · P0

Implement live SSE event delivery

MON-017 · P0

Build frontend administration pages

MON-018 · P1

Build dashboard and charts

MON-019 · P1

Implement Prometheus and OpenTelemetry

MON-020 · P0

Implement retention and backup procedures

MON-021 · P0

Complete security and integration testing

MON-022 · P0

Complete deployment documentation

MON-023 · P2

Implement enterprise OIDC

MON-024 · P2

Implement notifications

MON-025 · P2

Add Kubernetes deployment support

&#x20;Copy backlog as Markdown

## **21. Testing and acceptance criteria**

| Test scenario                             | Expected behavior                             |
| ----------------------------------------- | --------------------------------------------- |
| Unauthenticated API request               | HTTP 401                                      |
| Unauthorized administrative operation     | HTTP 403                                      |
| Revoked API key                           | Request rejected                              |
| Expired session                           | Reauthentication required                     |
| Cross-workspace resource access           | Resource inaccessible                         |
| Duplicate tool registration               | HTTP 409                                      |
| Malformed tool manifest                   | Validation error                              |
| Disabled reporting module                 | New imports rejected                          |
| Archived tool                             | Existing history retained                     |
| Oversized report                          | HTTP 413                                      |
| Invalid report schema                     | HTTP 422                                      |
| Malicious HTML in imported logs           | Rendered as inert text                        |
| Simulation cancellation                   | Job stops and terminal state persists         |
| Simulation timeout                        | Job fails with timeout reason                 |
| Worker restart                            | Eligible internal work reconciled safely      |
| SSE reconnection                          | Persisted events replayed without duplication |
| Database unavailable                      | Readiness check fails                         |
| Gateway restart                           | Persistent records remain intact              |
| Privileged operation                      | Corresponding audit event exists              |
| Simulation attempts external connectivity | Network access blocked                        |
| Backup restoration                        | Data restored and integrity verified          |

### **Definition of done**

Every implementation ticket must include working functionality, automated tests, updated API documentation where applicable, error handling, security consideration, structured logging and peer review.

## **22. Future extensibility**

The architecture should leave room for additional management capabilities without fundamentally changing the gateway.

| Feature                                       | Proposed release |
| --------------------------------------------- | ---------------- |
| Slack and Microsoft Teams notifications       | v0.2             |
| Webhooks for administrative and report events | v0.2             |
| SAML/OIDC authentication                      | v0.2             |
| Report comparison                             | v0.3             |
| Historical assessment trends                  | v0.3             |
| S3-compatible artifact storage                | v0.3             |
| Advanced workspace management                 | v0.4             |
| SIEM integrations                             | v0.4             |
| Kubernetes deployment                         | v0.5             |
| High-availability deployment                  | v0.5             |
| LLM-based report summarization                | v0.6             |
| Compliance reporting                          | v0.6             |

## **23. Architecture decisions**

The following decisions establish the initial implementation baseline.

| Decision                | Selected approach                           |
| ----------------------- | ------------------------------------------- |
| Product name            | Monarch                                     |
| Architecture            | API-first modular monolith                  |
| Backend language        | Go                                          |
| Frontend                | React + TypeScript + Vite                   |
| UI                      | shadcn/ui + Tailwind CSS                    |
| Primary datastore       | PostgreSQL                                  |
| Queue                   | PostgreSQL                                  |
| Live updates            | SSE                                         |
| Deployment              | Docker Compose initially                    |
| Authentication          | Local accounts + MFA                        |
| Authorization           | RBAC and scoped API keys                    |
| Tool modularity         | Declarative manifests and reporting modules |
| Historical logs         | PostgreSQL                                  |
| Metrics                 | Prometheus                                  |
| Telemetry               | OpenTelemetry                               |
| Tenant isolation        | Workspace-based                             |
| Default security policy | Deny-by-default                             |
| Visual identity         | Dark-first security operations console      |
| Repository strategy     | Monorepo                                    |

## **24. Outstanding decisions and limitations**

Several decisions were made provisionally because you have not yet specified them:

- **Go as the backend language:** Selected for performance, concurrency and container deployment.
- **Dashboard metrics:** Initial operational metrics are proposed; the final dashboard requirements remain open.
- **Multi-tenancy:** Included at the database level to avoid expensive architectural changes later.
- **Authentication:** Local authentication is prioritized over enterprise SSO.
- **Infrastructure:** Docker Compose is prioritized over Kubernetes to reduce initial complexity.
- **Retention:** Default periods require review against your operational requirements.
- **Tool compatibility:** The upstream versions, repositories, licenses, container compatibility and reporting formats have not been verified.

The principal scope limitation is that this handover deliberately excludes containerized deployment and automated invocation of live offensive agents. Tool enable/disable controls govern registered reporting integrations, and start/stop controls govern isolated simulations. This is therefore an implementation-ready architectural baseline for the **management and governance plane**, not a complete offensive orchestration engine.

No source code, production containers or tested implementation have been produced at this stage.

## **25. Final recommendation**

Monarch should own authentication, authorization, governance, tool registration, version history, reporting, audit logging and observability, without becoming dependent on the internal architecture of any individual security tool.

The combination of **Go, React, PostgreSQL and Docker** provides a solid initial foundation without introducing unnecessary infrastructure complexity.

I would designate the initial release **Monarch v0.1.0 — Control Plane**, with the engineering backlog above serving as the starting point for implementation.