#!/usr/bin/env bash
# Minimal backup for demo/production-like deployments.
set -euo pipefail
cd "$(dirname "$0")/../.."
if [ -f .env ]; then set -a; . ./.env; set +a; fi

STAMP="$(date +%Y%m%d-%H%M%S)"
mkdir -p backups

docker compose exec -T erpnext-db \
  mariadb-dump -uroot -p"${ERPNEXT_DB_ROOT_PASSWORD:-admin}" --all-databases \
  > "backups/erpnext-${STAMP}.sql"

docker compose exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-access}" "${POSTGRES_DB:-access_management}" \
  > "backups/go-${STAMP}.sql"

docker compose exec -T ap-postgres \
  pg_dump -U "${ACTIVEPIECES_POSTGRES_USER:-activepieces}" "${ACTIVEPIECES_POSTGRES_DATABASE:-activepieces}" \
  > "backups/activepieces-${STAMP}.sql"

echo "Backups written to backups/*-${STAMP}.sql"
