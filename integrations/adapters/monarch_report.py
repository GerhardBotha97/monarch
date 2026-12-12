#!/usr/bin/env python3
"""Normalize tool findings and submit a signed Monarch report.

The adapter uses only the Python standard library. It converts a findings
array (or an object with a findings key) into the normalized envelope defined
by contracts/report-envelope.schema.json and posts it to
POST /api/v1/reports/import with an optional HMAC signature.

Examples:
  python3 monarch_report.py --tool decepticon --target https://app.example.com \
      --input findings.json --api-key "$MONARCH_API_KEY"

  MONARCH_REPORT_SIGNING_SECRET=... python3 monarch_report.py ... \
      --url http://localhost:8088/api/v1/reports/import

Signature headers (when a secret is configured):
  X-Monarch-Timestamp: <unix seconds>
  X-Monarch-Signature: sha256=<hex HMAC-SHA256(timestamp + "." + body)>
"""

from __future__ import annotations

import argparse
import hashlib
import hmac
import json
import os
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from typing import Any

SCHEMA_VERSION = "1.0"
SEVERITIES = {"critical", "high", "medium", "low", "info", "informational"}
SEVERITY_ALIASES = {
    "moderate": "medium",
    "informational": "info",
    "error": "high",
    "warning": "medium",
    "note": "info",
}


def normalize_severity(value: Any) -> str:
    text = str(value or "info").strip().lower()
    text = SEVERITY_ALIASES.get(text, text)
    if text not in SEVERITIES:
        print(f"warning: unknown severity {value!r}; using info", file=sys.stderr)
        return "info"
    return "info" if text == "informational" else text


def normalize_finding(raw: dict[str, Any], index: int) -> dict[str, Any]:
    title = str(raw.get("title") or raw.get("name") or raw.get("id") or "").strip()
    if not title:
        title = f"Finding {index + 1}"
    finding: dict[str, Any] = {
        "title": title[:500],
        "severity": normalize_severity(raw.get("severity")),
    }
    optional = {
        "id": 200,
        "description": 20000,
        "endpoint": 2000,
        "method": 16,
        "evidence": 20000,
        "remediation": 20000,
        "cwe": 40,
    }
    for key, limit in optional.items():
        value = raw.get(key)
        if value is not None and str(value).strip():
            finding[key] = str(value).strip()[:limit]
    if raw.get("cvss") is not None:
        try:
            finding["cvss"] = float(raw["cvss"])
        except (TypeError, ValueError):
            pass
    if isinstance(raw.get("references"), list):
        finding["references"] = [str(item) for item in raw["references"][:50]]
    extra = raw.get("metadata")
    if isinstance(extra, dict):
        finding["metadata"] = extra
    return finding


def load_findings(payload: Any) -> list[dict[str, Any]]:
    if isinstance(payload, list):
        findings = payload
    elif isinstance(payload, dict) and isinstance(payload.get("findings"), list):
        findings = payload["findings"]
    else:
        raise SystemExit("input must be a findings array or an object with a findings array")
    normalized = []
    for index, item in enumerate(findings):
        if not isinstance(item, dict):
            raise SystemExit(f"findings[{index}] must be a JSON object")
        normalized.append(normalize_finding(item, index))
    return normalized


def summarize(findings: list[dict[str, Any]]) -> dict[str, int]:
    counts = {"critical": 0, "high": 0, "medium": 0, "low": 0, "info": 0}
    for finding in findings:
        severity = finding["severity"]
        counts[severity] = counts.get(severity, 0) + 1
    return counts


def build_request(args: argparse.Namespace, findings: list[dict[str, Any]]) -> dict[str, Any]:
    envelope: dict[str, Any] = {
        "schema_version": SCHEMA_VERSION,
        "tool": args.tool,
        "title": args.title or f"{args.tool} assessment",
        "generated_at": datetime.now(timezone.utc).isoformat().replace("+00:00", "Z"),
        "findings": findings,
        "summary": summarize(findings),
        "metadata": {"adapter": "monarch-report/1.0"},
    }
    if args.target:
        envelope["target"] = args.target
    if args.engagement_id:
        envelope["engagement_id"] = args.engagement_id
    if args.tool_version:
        envelope["tool_version"] = args.tool_version
    request: dict[str, Any] = {
        "tool_id": args.tool,
        "report_schema_version": SCHEMA_VERSION,
        "title": envelope["title"],
        "content": envelope,
        "metadata": {"source": "monarch-report-adapter"},
    }
    if args.engagement_id:
        request["engagement_id"] = args.engagement_id
    if args.tool_version:
        request["tool_version"] = args.tool_version
    return request


def sign_body(secret: str, timestamp: str, body: bytes) -> str:
    mac = hmac.new(secret.encode(), timestamp.encode() + b"." + body, hashlib.sha256)
    return "sha256=" + mac.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description="Submit a normalized Monarch report")
    default_url = os.environ.get("MONARCH_URL", "http://localhost:8088").rstrip("/") + "/api/v1/reports/import"
    parser.add_argument("--url", default=default_url)
    parser.add_argument("--api-key", default=os.environ.get("MONARCH_API_KEY", ""), help="reports:import API key")
    parser.add_argument("--tool", required=True, help="registered tool slug")
    parser.add_argument("--input", required=True, help="findings JSON file, or - for stdin")
    parser.add_argument("--title", default="", help="report title")
    parser.add_argument("--target", default="", help="authorized assessment target")
    parser.add_argument("--engagement-id", default="", help="approved engagement UUID")
    parser.add_argument("--tool-version", default="", help="upstream tool version")
    parser.add_argument("--idempotency-key", default="", help="stable retry key; defaults to the body digest")
    parser.add_argument("--signing-secret", default=os.environ.get("MONARCH_REPORT_SIGNING_SECRET", ""))
    parser.add_argument("--dry-run", action="store_true", help="print the request instead of sending it")
    args = parser.parse_args()

    if not args.api_key and not args.dry_run:
        print("error: --api-key or MONARCH_API_KEY is required", file=sys.stderr)
        return 2
    if args.input == "-":
        raw = sys.stdin.read()
    else:
        with open(args.input, "r", encoding="utf-8") as handle:
            raw = handle.read()
    try:
        payload = json.loads(raw)
    except json.JSONDecodeError as error:
        print(f"error: input is not valid JSON: {error}", file=sys.stderr)
        return 2

    request = build_request(args, load_findings(payload))
    body = json.dumps(request, separators=(",", ":"), sort_keys=True).encode()
    idempotency = args.idempotency_key or hashlib.sha256(body).hexdigest()
    headers = {
        "Content-Type": "application/json",
        "Authorization": f"Bearer {args.api_key}",
        "Idempotency-Key": idempotency,
    }
    if args.signing_secret:
        timestamp = str(int(time.time()))
        headers["X-Monarch-Timestamp"] = timestamp
        headers["X-Monarch-Signature"] = sign_body(args.signing_secret, timestamp, body)
    if args.dry_run:
        print(json.dumps({"url": args.url, "headers": headers, "body": request}, indent=2))
        return 0

    http_request = urllib.request.Request(args.url, data=body, headers=headers, method="POST")
    try:
        with urllib.request.urlopen(http_request, timeout=30) as response:
            result = response.read().decode()
            print(result)
            return 0
    except urllib.error.HTTPError as error:
        print(f"error: Monarch returned {error.code}: {error.read().decode(errors='replace')}", file=sys.stderr)
        return 1
    except urllib.error.URLError as error:
        print(f"error: cannot reach Monarch: {error.reason}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
