const http = require("node:http");
const fs = require("node:fs");

const logFile = process.env.MOCK_LOG_FILE || "/tmp/telegram-requests.jsonl";
let messageId = 700;

const server = http.createServer((req, res) => {
  let body = "";
  req.on("data", (chunk) => (body += chunk));
  req.on("end", () => {
    let parsed = null;
    try { parsed = JSON.parse(body || "{}"); } catch {}
    fs.appendFileSync(logFile, JSON.stringify({ url: req.url, method: req.method, body: parsed }) + "\n");
    res.setHeader("Content-Type", "application/json");
    if (req.url.includes("/sendMessage")) {
      messageId += 1;
      res.end(JSON.stringify({ ok: true, result: { message_id: messageId } }));
      return;
    }
    if (req.url.includes("/getMe")) {
      res.end(JSON.stringify({ ok: true, result: { id: 1, is_bot: true, username: "accessflow_test_bot" } }));
      return;
    }
    res.end(JSON.stringify({ ok: true, result: true }));
  });
});

server.listen(8080, "0.0.0.0", () => {
  console.log("telegram mock listening on 8080");
});
