# E2E smoke test

Requires a running local stack (`docker compose up -d`) and the demo requester.

PowerShell:

```powershell
$env:DEMO_PASSWORD = "DemoPass123!"
.\tests\e2e\smoke.ps1
```

The script checks:

- ERPNext-backed login through API Gateway;
- dashboard endpoint;
- idempotent `POST /api/v1/requests` (same key returns same request);
- request detail has `Pending`.

It intentionally does not simulate a Telegram decision. Telegram E2E requires a real bot token and a public HTTPS webhook; this is documented in `docs/TESTING.md` and `docs/FINAL_AUDIT.md`.
