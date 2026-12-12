#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p backups
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT="backups/monarch-${STAMP}.dump"

USER="${POSTGRES_USER:-monarch}"
DB="${POSTGRES_DB:-monarch}"
if [[ -f .env ]]; then
  # shellcheck disable=SC1091
  user_line=$(grep -E '^POSTGRES_USER=' .env | tail -1 || true)
  db_line=$(grep -E '^POSTGRES_DB=' .env | tail -1 || true)
  [[ -n "$user_line" ]] && USER="${user_line#*=}"
  [[ -n "$db_line" ]] && DB="${db_line#*=}"
fi

docker compose exec -T db pg_dump -U "$USER" -Fc "$DB" > "$OUT"
echo "Backup written: $OUT"
docker compose exec -T db pg_restore --list < "$OUT" | head -5
