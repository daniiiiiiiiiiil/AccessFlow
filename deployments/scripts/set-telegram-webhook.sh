#!/usr/bin/env bash
# Register Telegram callback webhook for Flow 2.
# Usage: ./deployments/scripts/set-telegram-webhook.sh <FLOW2_ID>
set -euo pipefail

cd "$(dirname "$0")/../.."
if [ -f .env ]; then
  # shellcheck disable=SC1091
  set -a; . ./.env; set +a
fi

FLOW_ID="${1:-${TELEGRAM_FLOW2_ID:-}}"
if [ -z "${FLOW_ID}" ]; then
  echo "Usage: $0 <FLOW2_ID> (or TELEGRAM_FLOW2_ID in .env)" >&2
  exit 1
fi
: "${TELEGRAM_BOT_TOKEN:?TELEGRAM_BOT_TOKEN is required}"
: "${TELEGRAM_WEBHOOK_SECRET:?TELEGRAM_WEBHOOK_SECRET is required}"
: "${ACTIVEPIECES_PUBLIC_URL:?ACTIVEPIECES_PUBLIC_URL is required}"

if [[ "${ACTIVEPIECES_PUBLIC_URL}" != https://* ]]; then
  echo "WARNING: Telegram requires a public HTTPS URL; current ACTIVEPIECES_PUBLIC_URL=${ACTIVEPIECES_PUBLIC_URL}" >&2
fi

URL="${ACTIVEPIECES_PUBLIC_URL%/}/api/v1/webhooks/${FLOW_ID}"
curl -fsS -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/setWebhook" \
  -H "Content-Type: application/json" \
  -d "{\"url\":\"${URL}\",\"secret_token\":\"${TELEGRAM_WEBHOOK_SECRET}\",\"allowed_updates\":[\"callback_query\"]}"

echo
echo "Webhook registered: ${URL}"
echo "Check: https://api.telegram.org/bot<TOKEN>/getWebhookInfo"
