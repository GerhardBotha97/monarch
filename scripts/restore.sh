#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

DUMP="${1:-}"
if [[ -z "$DUMP" || ! -f "$DUMP" ]]; then
  echo "usage: $0 backups/monarch-<stamp>.dump" >&2
  exit 2
fi
if [[ "${2:-}" != "--yes" ]]; then
  echo "This is destructive. Re-run with --yes after stopping gateway/worker/proxy." >&2
  exit 2
fi

USER="${POSTGRES_USER:-monarch}"
DB="${POSTGRES_DB:-monarch}"
if [[ -f .env ]]; then
  user_line=$(grep -E '^POSTGRES_USER=' .env | tail -1 || true)
  db_line=$(grep -E '^POSTGRES_DB=' .env | tail -1 || true)
  [[ -n "$user_line" ]] && USER="${user_line#*=}"
  [[ -n "$db_line" ]] && DB="${db_line#*=}"
fi

# Cluster roles are not included in a pg_dump archive, so recreate the non-owner
# RLS role before restoring grants and policies that reference it.
docker compose exec -T db psql -U "$USER" -d postgres -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'monarch_runtime') THEN
        CREATE ROLE monarch_runtime NOLOGIN;
    END IF;
END
$$;
GRANT monarch_runtime TO CURRENT_USER;
SQL

docker compose exec -T db dropdb -U "$USER" --if-exists "$DB"
docker compose exec -T db createdb -U "$USER" "$DB"
docker compose exec -T db pg_restore -U "$USER" -d "$DB" < "$DUMP"

# Re-apply migrations and the runtime-role password after the data restore.
docker compose run --rm migrate

echo "Restore complete. Start gateway/worker/proxy and verify /readyz, login, registry, runs, reports and audit."
