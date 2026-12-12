# Report envelope and tool adapters

This document defines the normalized report envelope used to bring findings
from external tools into Monarch without a bespoke controller. A tool only
needs to push JSON to `POST /api/v1/reports/import` with a scoped API key.

- JSON Schema: [`contracts/report-envelope.schema.json`](../../contracts/report-envelope.schema.json)
- Reference adapter: [`integrations/adapters/monarch_report.py`](../../integrations/adapters/monarch_report.py)
- Example findings: [`integrations/adapters/examples/findings.json`](../../integrations/adapters/examples/findings.json)

## Prerequisites

1. Register the tool (`integrations/manifests/<tool>.yaml`) and enable its
   reporting integration from **Tools**. Imports are rejected while the tool is
   disabled.
2. Create an API key owned by a user or service account with the
   `reports:import` scope. API keys cannot be used for administration, tool
   lifecycle changes or runs.
3. Optionally attach the report to an approved, currently valid engagement.
   Unapproved or expired engagements are rejected.
4. Keep the request under `MONARCH_MAX_REPORT_SIZE_MB` (or the administrator
   setting, whichever is lower).

## Envelope

```json
{
  "schema_version": "1.0",
  "tool": "decepticon",
  "title": "Decepticon assessment",
  "generated_at": "2026-12-12T19:00:00Z",
  "target": "https://app.example.com",
  "engagement_id": "7f1c0d88-8c43-4b2e-9a8a-0ed4d0cc8d21",
  "tool_version": "2.0.0",
  "summary": { "critical": 0, "high": 1, "medium": 1, "low": 0, "info": 0 },
  "findings": [
    {
      "id": "LAB-001",
      "title": "Broken object-level authorization",
      "severity": "high",
      "description": "A user can read another user's basket.",
      "endpoint": "GET /rest/basket/1",
      "method": "GET",
      "cwe": "CWE-639",
      "cvss": 7.1,
      "evidence": "Request and response excerpt.",
      "remediation": "Authorize the object against the caller.",
      "references": ["https://cwe.mitre.org/data/definitions/639.html"]
    }
  ],
  "metadata": { "adapter": "monarch-report/1.0" }
}
```

The gateway validates the envelope structurally:

- `schema_version` must match the tool's registered report schema.
- `findings` must be an array of objects with a recognized severity and a
  `title`, `name` or `id`.
- Imported content is inert JSON. It is never executed and is rendered as text.

`summary` is informational. Monarch computes activity from the findings and its
own run records.

## Import request

The envelope is wrapped with the import metadata:

```json
{
  "tool_id": "decepticon",
  "engagement_id": "…",
  "report_schema_version": "1.0",
  "tool_version": "2.0.0",
  "title": "Decepticon assessment",
  "content": { "schema_version": "1.0", "tool": "decepticon", "findings": [] },
  "metadata": { "source": "ci" }
}
```

Headers:

| Header | Value |
| --- | --- |
| `Authorization` | `Bearer mnk_live_<key_id>_<secret>` |
| `Content-Type` | `application/json` |
| `Idempotency-Key` | Optional stable retry key (max 128 characters) |
| `X-Monarch-Timestamp` | Unix seconds (signature only) |
| `X-Monarch-Signature` | `sha256=<hex>` (signature only) |

A repeated `Idempotency-Key` returns the original report instead of creating a
duplicate.

## Signing

Signing adds body integrity on top of API-key authentication. It is optional by
default and can be enforced for machine imports:

```bash
MONARCH_REPORT_SIGNING_SECRET=<at least 16 characters>
MONARCH_REPORT_SIGNATURE_REQUIRED=true
```

When a secret is configured, any request that supplies a signature is verified.
When `MONARCH_REPORT_SIGNATURE_REQUIRED=true`, every **API-key** import must be
signed. Browser-session imports from the console and lab are unaffected,
because they are protected by the session and CSRF checks instead.

The signed payload is the exact raw HTTP body:

```
<unix timestamp> "." <raw request body>
```

Signature:

```
X-Monarch-Signature: sha256=<HMAC-SHA256(secret, timestamp + "." + body)>
```

Timestamps more than five minutes from the gateway clock are rejected. Requests
with a bad, missing or malformed signature receive `401 Unauthorized`.

### curl example

```bash
BODY='{"tool_id":"decepticon","report_schema_version":"1.0","title":"Assessment","content":{"schema_version":"1.0","tool":"decepticon","findings":[{"title":"Example","severity":"high"}]}}'
TS=$(date +%s)
SIG=$(printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$MONARCH_REPORT_SIGNING_SECRET" -hex | awk '{print $2}')
curl -fsS -X POST "$MONARCH_URL/api/v1/reports/import" \
  -H "Authorization: Bearer $MONARCH_API_KEY" \
  -H "Content-Type: application/json" \
  -H "X-Monarch-Timestamp: $TS" \
  -H "X-Monarch-Signature: sha256=$SIG" \
  --data-binary "$BODY"
```

## Reference adapter

The adapter uses only the Python standard library. It normalizes severity
aliases, builds the summary, computes an idempotency key and optionally signs
the body.

```bash
export MONARCH_URL=http://localhost:8088
export MONARCH_API_KEY=mnk_live_...
export MONARCH_REPORT_SIGNING_SECRET=...   # optional

python3 integrations/adapters/monarch_report.py \
  --tool decepticon \
  --target https://app.example.com \
  --title "Decepticon assessment" \
  --engagement-id 7f1c0d88-8c43-4b2e-9a8a-0ed4d0cc8d21 \
  --input findings.json
```

Use `--dry-run` to inspect the normalized request without sending it. Input may
be a findings array or an object with a `findings` array. Unknown severities
are normalized to `info` with a warning.

## Adding another tool

1. Add or update the tool manifest and validate that the tool is enabled.
2. Produce the envelope above from the tool's native output. Keep tool-specific
   fields inside `metadata` or `finding.metadata`.
3. Use the adapter in CI, a webhook worker or a small script with a
   `reports:import` key.
4. If the tool needs live lab orchestration, follow the existing Strix/Artex
   pattern: a lab-only controller with a fixed target allowlist, Docker resource
   limits and report import. Do not give the control plane an arbitrary command
   or target execution API.

This keeps Monarch a management plane: tools 4, 5 and 6 integrate through a
signed data contract rather than a new bespoke controller.
