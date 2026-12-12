#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${MONARCH_SMOKE_BASE_URL:-http://localhost:8088}"
EMAIL="${MONARCH_SMOKE_EMAIL:-admin@monarch.local}"
PASSWORD="${MONARCH_SMOKE_PASSWORD:-monarch-dev-password-change-me}"
ORIGIN="${MONARCH_SMOKE_ORIGIN:-$BASE_URL}"

TMP="$(mktemp -d)"
JAR="$TMP/cookies.txt"
trap 'rm -rf "$TMP"' EXIT

pass() { printf '  ok   %s\n' "$1"; }
fail() { printf '  FAIL %s\n' "$1"; exit 1; }
code() { printf '%s' "$1"; }

echo "Monarch smoke test: $BASE_URL"

status=$(curl -sS -o "$TMP/body" -w '%{http_code}' "$BASE_URL/healthz")
[[ "$status" == "200" ]] && pass "liveness endpoint" || fail "liveness returned $status"

status=$(curl -sS -o "$TMP/body" -w '%{http_code}' "$BASE_URL/readyz")
[[ "$status" == "200" ]] && pass "database readiness" || fail "readiness returned $status"

status=$(curl -sS -o "$TMP/body" -w '%{http_code}' "$BASE_URL/api/v1/auth/me")
[[ "$status" == "401" ]] && pass "unauthenticated request rejected" || fail "expected 401, got $status"

status=$(curl -sS -o "$TMP/body" -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  -H "Origin: $ORIGIN" \
  -d '{"email":"'$EMAIL'","password":"definitely-wrong"}' \
  "$BASE_URL/api/v1/auth/login")
[[ "$status" == "401" ]] && pass "invalid credentials rejected" || fail "expected 401, got $status"

status=$(curl -sS -o "$TMP/body" -c "$JAR" -D "$TMP/login-headers" -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  -H "Origin: $ORIGIN" \
  -d '{"email":"'$EMAIL'","password":"'$PASSWORD'"}' \
  "$BASE_URL/api/v1/auth/login")
[[ "$status" == "200" ]] && pass "administrator login" || fail "login returned $status: $(cat "$TMP/body")"

if grep -qi '^set-cookie: monarch_session=.*HttpOnly' "$TMP/login-headers"; then
  pass "HTTP-only session cookie"
else
  fail "session cookie is missing HttpOnly"
fi

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' "$BASE_URL/api/v1/auth/me")
[[ "$status" == "200" ]] && pass "authenticated identity" || fail "expected 200, got $status"

status=$(curl -sS -o "$TMP/tools.json" -b "$JAR" -w '%{http_code}' "$BASE_URL/api/v1/tools")
[[ "$status" == "200" ]] && pass "tool registry readable" || fail "tools returned $status"
python3 - "$TMP/tools.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
slugs = [tool["slug"] for tool in data["tools"]]
if "strix" not in slugs:
    raise SystemExit("strix missing from registry")
print("  ok   Strix is registered")
PY

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' "$BASE_URL/api/v1/metrics/summary")
[[ "$status" == "200" ]] && pass "metrics summary readable" || fail "metrics returned $status"

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' "$BASE_URL/api/v1/audit?limit=5")
[[ "$status" == "200" ]] && pass "audit log readable" || fail "audit returned $status"

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' \
  -H 'Content-Type: application/json' -H "Origin: $ORIGIN" \
  -d '{"current_password":"not-the-current-password","new_password":"replacement-password-value"}' \
  "$BASE_URL/api/v1/auth/password")
[[ "$status" == "422" ]] && pass "password change requires current credential" || fail "expected 422, got $status"

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' \
  -X POST -H "Origin: https://attacker.invalid" \
  "$BASE_URL/api/v1/tools/strix/disable")
[[ "$status" == "403" ]] && pass "cross-origin write rejected" || fail "expected 403, got $status"

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' \
  -X POST -H "Origin: $ORIGIN" "$BASE_URL/api/v1/auth/logout")
[[ "$status" == "204" ]] && pass "logout" || fail "logout returned $status"

status=$(curl -sS -o "$TMP/body" -b "$JAR" -w '%{http_code}' "$BASE_URL/api/v1/auth/me")
[[ "$status" == "401" ]] && pass "revoked session rejected" || fail "expected 401 after logout, got $status"

if curl -sSI "$BASE_URL/" | grep -qi '^content-security-policy:'; then
  pass "CSP header via reverse proxy"
fi

echo "Smoke test passed."
