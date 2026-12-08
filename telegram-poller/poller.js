/*
 * Local Telegram callback receiver for Activepieces.
 *
 * Telegram cannot deliver button presses to http://localhost. This small
 * long-polling service receives callback_query updates through the same
 * ap-proxy used by the worker and forwards them to Flow 2 inside the Docker
 * network. No public HTTPS tunnel is required.
 */
const TOKEN = process.env.TELEGRAM_BOT_TOKEN || "";
const SECRET = process.env.TELEGRAM_WEBHOOK_SECRET || "";
const FLOW2_URL =
  process.env.TELEGRAM_FLOW2_WEBHOOK_URL ||
  "http://ap-app/api/v1/webhooks/MHk5QhDiPhsbU5LuY9Tnk";
const POLL_TIMEOUT = Number(process.env.TELEGRAM_POLL_TIMEOUT || 25);

if (!TOKEN) {
  console.error("TELEGRAM_BOT_TOKEN is not set");
  process.exit(1);
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function telegram(method, body) {
  const response = await fetch(`https://api.telegram.org/bot${TOKEN}/${method}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
  });
  const data = await response.json().catch(() => null);
  if (!response.ok || !data?.ok) {
    throw new Error(`Telegram ${method} failed: HTTP ${response.status} ${data?.description || ""}`);
  }
  return data.result;
}

async function forward(update) {
  const response = await fetch(FLOW2_URL, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Telegram-Bot-Api-Secret-Token": SECRET,
    },
    body: JSON.stringify(update),
  });
  if (!response.ok) {
    const text = await response.text();
    throw new Error(`Flow 2 returned HTTP ${response.status}: ${text.slice(0, 200)}`);
  }
}

async function main() {
  // getUpdates and a webhook are mutually exclusive. Drop the webhook only;
  // do not discard pending button presses.
  await telegram("deleteWebhook", { drop_pending_updates: false });
  console.log("Telegram polling started; callback_query -> Flow 2", { flow2: FLOW2_URL });

  let offset = 0;
  while (true) {
    let updates;
    try {
      updates = await telegram("getUpdates", {
        offset,
        timeout: POLL_TIMEOUT,
        allowed_updates: ["callback_query"],
      });
    } catch (error) {
      console.error("getUpdates failed", error.message);
      await sleep(3000);
      continue;
    }

    for (const update of updates || []) {
      offset = update.update_id + 1;
      if (!update.callback_query) continue;
      try {
        await forward(update);
        console.log("callback forwarded", {
          update_id: update.update_id,
          callback_id: update.callback_query.id,
          data: update.callback_query.data,
        });
      } catch (error) {
        console.error("callback forward failed", {
          update_id: update.update_id,
          error: error.message,
        });
      }
    }
  }
}

main().catch((error) => {
  console.error("poller fatal", error);
  process.exit(1);
});
