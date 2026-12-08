#!/usr/bin/env node
/** Static contract checks for the two Activepieces flow templates. */
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const root = path.resolve(import.meta.dirname, "..");
const flow1 = JSON.parse(fs.readFileSync(path.join(root, "activepieces/flows/01-access-request-to-telegram.json"), "utf8"));
const flow2 = JSON.parse(fs.readFileSync(path.join(root, "activepieces/flows/02-telegram-callback-to-erpnext.json"), "utf8"));
const code1 = flow1.request.trigger.nextAction.settings.sourceCode.code;
const code2 = flow2.request.trigger.nextAction.settings.sourceCode.code;

const checks = [
  ["Flow 1 uses sendMessage", code1.includes("sendMessage")],
  ["Flow 1 has inline keyboard", code1.includes("inline_keyboard") && code1.includes("callback_data")],
  ["Flow 1 has both decisions", code1.includes(":A`") && code1.includes(":R`")],
  ["Flow 1 includes creation date", code1.includes("Создана:") && code1.includes("created_at")],
  ["Flow 1 includes reason", code1.includes("Причина:")],
  ["Flow 1 claims notification", code1.includes("claim_access_request_notification")],
  ["Flow 1 handles Telegram failure", code1.includes("release_access_request_notification")],
  ["Flow 1 uses explicit Deno proxy for Telegram", code1.includes("createHttpClient") && code1.includes("ap-proxy")],
  ["Flow 2 validates Telegram secret", code2.includes("x-telegram-bot-api-secret-token")],
  ["Flow 2 validates approver", code2.includes("approver_telegram_id") && code2.includes("fromId")],
  ["Flow 2 validates message id", code2.includes("telegram_message_id")],
  ["Flow 2 checks pending status", code2.includes("Pending")],
  ["Flow 2 calls ERPNext decision", code2.includes("decide_access_request")],
  ["Flow 2 answers callback", code2.includes("answerCallbackQuery")],
  ["Flow 2 removes keyboard on final result", code2.includes("removeKeyboard")],
  ["Flow 2 has fallback", code2.includes("fallback/decisions")],
  ["Flow 2 uses explicit Deno proxy for Telegram", code2.includes("createHttpClient") && code2.includes("ap-proxy")],
];

let failed = 0;
for (const [name, ok] of checks) {
  console.log(`${ok ? "OK" : "FAIL"}  ${name}`);
  if (!ok) failed++;
}
if (failed) {
  console.error(`Flow contract check failed: ${failed}`);
  process.exit(1);
}
console.log("Flow contract check: OK");
