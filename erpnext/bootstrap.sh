#!/usr/bin/env bash
# Runs inside the ERPNext image after the site exists.
# Installs the custom app and applies the idempotent bootstrap.
set -euo pipefail

cd /home/frappe/frappe-bench

SITE="${ERPNEXT_SITE_NAME:-frontend}"

if [ ! -d "sites/${SITE}" ]; then
  echo "[bootstrap] site ${SITE} does not exist" >&2
  exit 1
fi

if [ -z "${ERPNEXT_INTEGRATION_TOKEN:-}" ]; then
  echo "[bootstrap] ERPNEXT_INTEGRATION_TOKEN is required" >&2
  exit 1
fi
if [ -z "${ERPNEXT_WEBHOOK_SECRET:-}" ]; then
  echo "[bootstrap] ERPNEXT_WEBHOOK_SECRET is required" >&2
  exit 1
fi

if ! grep -qx "access_management" sites/apps.txt 2>/dev/null; then
  echo "access_management" >> sites/apps.txt
fi

if bench --site "${SITE}" list-apps 2>/dev/null | grep -qx "access_management"; then
  echo "[bootstrap] access_management is already installed"
else
  echo "[bootstrap] installing access_management"
  # --force makes retries safe after a partially completed first install
  # (for example, a Module Def row that was committed before a DocType error).
  bench --site "${SITE}" install-app access_management --force
fi

echo "[bootstrap] writing site configuration"
bench --site "${SITE}" set-config access_integration_token "${ERPNEXT_INTEGRATION_TOKEN}"
bench --site "${SITE}" set-config access_webhook_secret "${ERPNEXT_WEBHOOK_SECRET}"
bench --site "${SITE}" set-config access_request_ttl_hours "${ACCESS_REQUEST_TTL_HOURS:-72}"
if [ -n "${ACTIVEPIECES_WEBHOOK_URL:-}" ]; then
  bench --site "${SITE}" set-config access_activepieces_webhook_url "${ACTIVEPIECES_WEBHOOK_URL}"
fi

echo "[bootstrap] running access_management.setup.bootstrap.run"
bench --site "${SITE}" execute access_management.access_management.setup.bootstrap.run

bench --site "${SITE}" clear-cache
bench --site "${SITE}" set-maintenance-mode off || true

echo "[bootstrap] done"
