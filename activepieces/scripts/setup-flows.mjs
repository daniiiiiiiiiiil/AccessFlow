#!/usr/bin/env node
/**
 * Import/update the two AccessFlow templates into a running Activepieces.
 *
 * Usage (from repository root, after docker compose is up):
 *   node activepieces/scripts/setup-flows.mjs
 *
 * Secrets are read from .env and injected into flow inputs. They are never
 * printed by this script. The flow JSON templates in activepieces/flows are
 * sanitized and safe to commit.
 */
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..", "..");
const envPath = path.join(root, ".env");
if (!fs.existsSync(envPath)) {
  console.error("Missing .env. Copy .env.example to .env first.");
  process.exit(1);
}

const env = {};
for (const line of fs.readFileSync(envPath, "utf8").split(/\r?\n/)) {
  const match = line.match(/^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)\s*$/);
  if (!match) continue;
  let value = match[2];
  if ((value.startsWith('"') && value.endsWith('"')) || (value.startsWith("'") && value.endsWith("'"))) {
    value = value.slice(1, -1);
  }
  env[match[1]] = value;
}

const baseUrl = (env.ACTIVEPIECES_SETUP_URL || env.ACTIVEPIECES_URL || "http://localhost:18081").replace(/\/+$/, "");
const publicUrl = (env.ACTIVEPIECES_PUBLIC_URL || "http://localhost:18081").replace(/\/+$/, "");
const email = env.ACTIVEPIECES_ADMIN_EMAIL;
const password = env.ACTIVEPIECES_ADMIN_PASSWORD;
if (!email || !password) {
  console.error("ACTIVEPIECES_ADMIN_EMAIL / ACTIVEPIECES_ADMIN_PASSWORD are required in .env");
  process.exit(1);
}

const replacements = {
  __ERPNEXT_API_KEY__: env.ERPNEXT_API_KEY || "",
  __ERPNEXT_API_SECRET__: env.ERPNEXT_API_SECRET || "",
  __ERPNEXT_INTEGRATION_TOKEN__: env.ERPNEXT_INTEGRATION_TOKEN || "",
  __ERPNEXT_WEBHOOK_SECRET__: env.ERPNEXT_WEBHOOK_SECRET || "",
  __TELEGRAM_BOT_TOKEN__: env.TELEGRAM_BOT_TOKEN || "",
  __TELEGRAM_WEBHOOK_SECRET__: env.TELEGRAM_WEBHOOK_SECRET || "",
};


const requiredSecrets = [
    "ERPNEXT_API_KEY",
    "ERPNEXT_API_SECRET",
    "ERPNEXT_INTEGRATION_TOKEN",
    "ERPNEXT_WEBHOOK_SECRET",
    "TELEGRAM_BOT_TOKEN",
    "TELEGRAM_WEBHOOK_SECRET",
];

const missingSecrets = requiredSecrets.filter(
    (name) => !env[name]?.trim()
);

if (missingSecrets.length > 0) {
    console.error("Не заполнены переменные в .env:");
    console.error(missingSecrets.join("\n"));
    process.exit(1);
}


function replaceDeep(value) {
  if (typeof value === "string") {
    let result = value;
    for (const [key, replacement] of Object.entries(replacements)) {
      result = result.split(key).join(replacement);
    }
    return result;
  }
  if (Array.isArray(value)) return value.map(replaceDeep);
  if (value && typeof value === "object") {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, replaceDeep(item)]));
  }
  return value;
}

async function request(pathname, options = {}) {
  const response = await fetch(`${baseUrl}/api/v1${pathname}`, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  const text = await response.text();
  let body = null;
  try { body = text ? JSON.parse(text) : null; } catch { body = text; }
  if (!response.ok) {
    throw new Error(`${options.method || "GET"} ${pathname} -> ${response.status}: ${String(body).slice(0, 500)}`);
  }
  return body;
}

const signIn = await request("/authentication/sign-in", {
  method: "POST",
  body: JSON.stringify({ email, password }),
});
const auth = { Authorization: `Bearer ${signIn.token}` };
const projectId = signIn.projectId;
if (!projectId) throw new Error("Activepieces sign-in returned no projectId");

const templates = [
  "01-access-request-to-telegram.json",
  "02-telegram-callback-to-erpnext.json",
];

const flows = await request(`/flows?projectId=${encodeURIComponent(projectId)}`, { headers: auth });
const existing = flows.data || [];
const result = {};

for (const filename of templates) {
  const fullPath = path.join(root, "activepieces", "flows", filename);
  const template = replaceDeep(JSON.parse(fs.readFileSync(fullPath, "utf8")));
  const displayName = template.request?.displayName || filename;
  let flow = existing.find((item) => item.displayName === displayName || item.version?.displayName === displayName) || null;
  if (!flow) {
    flow = await request("/flows", {
      method: "POST",
      headers: auth,
      body: JSON.stringify({ displayName, projectId }),
    });
  } else if (flow.status === "ENABLED") {
    await request(`/flows/${flow.id}`, {
      method: "POST",
      headers: auth,
      body: JSON.stringify({ type: "CHANGE_STATUS", request: { status: "DISABLED" } }),
    });
  }
  await request(`/flows/${flow.id}`, {
    method: "POST",
    headers: auth,
    body: JSON.stringify(template),
  });
  await request(`/flows/${flow.id}`, {
    method: "POST",
    headers: auth,
    body: JSON.stringify({ type: "LOCK_AND_PUBLISH", request: {} }),
  });
  await request(`/flows/${flow.id}`, {
    method: "POST",
    headers: auth,
    body: JSON.stringify({ type: "CHANGE_STATUS", request: { status: "ENABLED" } }),
  });
  const detail = await request(`/flows/${flow.id}`, { headers: auth });
  result[filename] = {
    id: flow.id,
    status: detail.status,
    publicWebhook: `${publicUrl}/api/v1/webhooks/${flow.id}`,
    internalWebhook: `http://ap-app/api/v1/webhooks/${flow.id}`,
  };
}

console.log(JSON.stringify(result, null, 2));
console.log("");
console.log("Next: set ERPNext Activepieces webhook URL to the internal flow 1 URL:");
console.log(`  docker compose run --rm --no-deps -e ACTIVEPIECES_WEBHOOK_URL=${result["01-access-request-to-telegram.json"].internalWebhook} erpnext-bootstrap`);
console.log("For Telegram setWebhook use the public flow 2 URL and TELEGRAM_WEBHOOK_SECRET.");
