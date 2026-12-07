#!/usr/bin/env bash
# Fail if a non-empty secret-looking value is present in tracked files.
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
check() {
  local pattern="$1"
  local label="$2"
  if git grep -nE "${pattern}" -- . ':!*.example' ':!docs/*' ':!.env' >/tmp/accessflow-secret-scan 2>/dev/null; then
    echo "Possible secret (${label}):" >&2
    cat /tmp/accessflow-secret-scan >&2
    fail=1
  fi
}
check 'TELEGRAM_BOT_TOKEN=[0-9]+:[A-Za-z0-9_-]{20,}' "telegram token"
check 'JWT_SECRET=[A-Fa-f0-9]{32,}' "jwt secret"
check 'ERPNEXT_API_SECRET=[A-Fa-f0-9]{32,}' "erpnext api secret"
check 'BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY' "private key"

if [ "$fail" -ne 0 ]; then
  echo "Secret scan failed" >&2
  exit 1
fi
echo "Secret scan: no obvious committed secrets"
