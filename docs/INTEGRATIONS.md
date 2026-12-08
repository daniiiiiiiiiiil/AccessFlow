# Интеграции

## 1. ERPNext

### 1.1. Аутентификация

- Сервисный доступ: `Authorization: token <ERPNEXT_API_KEY>:<ERPNEXT_API_SECRET>`.
- Пользовательский логин: `POST /api/method/login` с `usr`/`pwd`; cookie используется только для проверки credentials, затем Integration Service получает профиль/роли через `get_user_profile`.
- Служебный пользователь `integration@example.com` имеет роль `Access Integration`.
- API key/secret создаются bootstrap-скриптом в зашифрованной таблице `__Auth`; в Git не попадают.

### 1.2. Server methods

Все методы находятся в `access_management.access_management.api.access_requests`.

| Метод | Назначение | Защита |
|---|---|---|
| `create_access_request` | создать Pending-заявку | role + `X-Access-Integration-Token` |
| `get_access_request_for_flow` | прочитать заявку для Flow | role + token |
| `get_user_profile` | профиль/роли для Go | role + token |
| `claim_access_request_notification` | атомарно зарезервировать отправку | role + token |
| `release_access_request_notification` | освободить claim при ошибке Telegram | role + token |
| `mark_access_request_notified` | сохранить message/chat id | role + token |
| `decide_access_request` | единственный путь решения | role + token + approver/message/TTL checks |

`create_access_request` принимает `idempotency_key`; при повторе возвращает исходную заявку. `decide_access_request` возвращает:

```json
{"success": true, "idempotent": false, "request_id": "AR-2026-00004", "status": "Approved", "decided_by": "approver@example.com"}
```

Ошибки: `403 FORBIDDEN`, `409 ALREADY_DECIDED`, `410 EXPIRED`, `422 VALIDATION`.

### 1.3. Webhooks

Создаются bootstrap-скриптом:

| Webhook | Событие | URL | Условие |
|---|---|---|---|
| Access Request to Activepieces (insert) | after_insert | `http://ap-app/api/v1/webhooks/<flow1-id>` | `doc.status=="Pending" and not doc.notification_sent_at` |
| Access Request to Activepieces (update) | on_update | тот же | тот же |
| Access Request to Go Integration (insert) | after_insert | `http://integration-service:8080/webhooks/erpnext` | `status in Pending/Approved/Rejected` |
| Access Request to Go Integration (update) | on_update | тот же | тот же |

Заголовки: `Content-Type: application/json`, `X-Access-Webhook-Token`, для Go дополнительно `X-Frappe-Webhook-Signature` (HMAC SHA-256). Frappe делает 3 попытки при ошибке; тела логируются в `Webhook Request Log`.

### 1.4. Роли и права

См. [SECURITY.md](SECURITY.md). Ключевое: `permission_query_conditions` ограничивает выдачу списка, `has_permission` — доступ к документу, а `decide_access_request` повторно проверяет approver.

## 2. Activepieces

### 2.1. Версия и окружение

- `ghcr.io/activepieces/activepieces:0.94.0`.
- Отдельные PostgreSQL (`pgvector/pgvector:0.8.0-pg14`) и Redis 7.0.7.
- `AP_EXECUTION_MODE=UNSANDBOXED` (код Flow доверенный).
- `AP_PIECES_SYNC_MODE=NONE` после первичной загрузки каталога: облачная синхронизация 12k pieces перегружает demo-инстанс. В БД уже есть `@activepieces/piece-webhook@0.2.0`.
- `ap-bootstrap` (postgres:16-alpine) ждёт появления таблицы `piece_metadata`, затем применяет `activepieces/sql/webhook-piece.sql`. Это делает свежий Docker-стек воспроизводимым без облачной синхронизации; сид идемпотентен (delete+insert только одной строки).
- Worker использует `AP_FRONTEND_URL=http://ap-app:80`, чтобы Socket.IO/trigger hooks работали внутри Docker; app UI — публичный `ACTIVEPIECES_PUBLIC_URL`.

### 2.2. Flow 1 — `AccessFlow Access Request to Telegram`

- Trigger: `@activepieces/piece-webhook` / `catch_webhook` (`authType=none`).
- Action: Code step `send_approval`.
- Inputs: `trigger`, `erpUrl`, `erpKey`, `erpSecret`, `integrationToken`, `telegramToken`, `webhookToken`. Для локального mock-теста база Telegram API подменялась только в тестовом экземпляре Flow; шаблон использует `https://api.telegram.org`.
- Логика:
  1. Проверить `x-access-webhook-token`.
  2. Взять `request_id`.
  3. `claim_access_request_notification` с TTL 300 с.
  4. Если claim не получен — завершить.
  5. Сформировать текст и `inline_keyboard` с `callback_data`.
  6. `sendMessage`.
  7. `mark_access_request_notified`.
  8. При ошибке — `release_access_request_notification` и throw.

### 2.3. Flow 2 — `AccessFlow Telegram Callback to ERPNext`

- Trigger: тот же webhook piece; URL регистрируется как Telegram webhook.
- Action: Code step `validate_decide`.
- Inputs: `trigger`, ERP credentials, `telegramToken`, `telegramWebhookSecret`, `integrationServiceUrl`.
- Логика:
  1. Проверить `x-telegram-bot-api-secret-token`.
  2. Разобрать `callback_query`.
  3. Проверить `approver_telegram_id`, `telegram_message_id`, chat id, статус.
  4. Вызвать `decide_access_request`.
  5. `answerCallbackQuery`, `editMessageText`/remove keyboard.
  6. При 403/409/410/422 — сообщить пользователю, не менять статус.
  7. При сети/5xx — fallback в Integration Service.

### 2.3.1. Прокси для Telegram из Code action

Code action Activepieces 0.94 выполняется в **Deno**, а не в Node. Поэтому `NODE_USE_ENV_PROXY=1` и `HTTPS_PROXY` из `ap-worker` не применяются к `fetch` внутри Code. Flow 1 создаёт явный клиент:

```js
const telegramClient = Deno.createHttpClient({
  proxy: { url: inputs.telegramProxy || "http://ap-proxy:8080" }
});
const response = await fetch(telegramUrl, { ..., client: telegramClient });
```

`ap-proxy` (gost) поднимает HTTP-прокси и отправляет трафик через SOCKS5 Windows (`host.docker.internal:10808`). Прокси применяется только к `api.telegram.org`; ERPNext и внутренние сервисы идут напрямую по `NO_PROXY`. TLS не отключается.

### 2.4. Почему Code, а не Telegram piece

В self-hosted 0.94 каталог pieces зависит от cloud registry; для воспроизводимости выбран webhook + Code. Это **реальный Activepieces Flow** (триггер, шаги, публикация, выполнение), а Telegram Bot API вызывается напрямую с проверкой secret token. Для production можно заменить Code на нативные Telegram/HTTP pieces без изменения бизнес-контракта.

### 2.5. Публичный URL

Telegram требует HTTPS. Для локального теста используется synthetic POST в webhook Flow 2. В production:

```bash
curl -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/setWebhook" \
  -H 'Content-Type: application/json' \
  -d "{\"url\":\"https://YOUR_DOMAIN/api/v1/webhooks/<flow2-id>\",\"secret_token\":\"${TELEGRAM_WEBHOOK_SECRET}\",\"allowed_updates\":[\"callback_query\"]}"
```

Проверка: `getWebhookInfo`. Сообщение бота должно быть отправлено в личный чат; approver должен предварительно нажать Start.

## 3. Telegram Bot API

Используемые методы:

- `sendMessage` — карточка с `reply_markup.inline_keyboard`;
- `answerCallbackQuery` — остановить spinner и показать текст;
- `editMessageText` / `editMessageReplyMarkup` — убрать кнопки;
- `getWebhookInfo` — диагностика.

Проверки:

- `from.id` == `approver_telegram_id`;
- сообщение/чат;
- TTL;
- повторный callback;
- secret token.

Токен не хранится в коде. Если `TELEGRAM_BOT_TOKEN` пуст, Flow 1 завершится ошибкой после release claim; Notification Service работает в disabled-режиме и пишет предупреждение.

## 4. Go Integration Service → ERPNext

- База: `ERPNEXT_URL=http://erpnext-frontend:8080`.
- Таймаут 20–30 с; retry для GET/idempotent POST, без слепого retry для create.
- Create передаёт `idempotency_key`, поэтому повтор безопасен.
- Webhook HMAC проверяется до парсинга.
- Ошибки ERPNext маппятся в gRPC:
  - 401/403 → `Unauthenticated`;
  - 404 → `NotFound`;
  - 409 → `Aborted`;
  - 5xx/сеть → `Unavailable`.

## 5. Kafka

Topics и гарантии — в [ARCHITECTURE.md](ARCHITECTURE.md). Формат:

```json
{
  "id": "uuid",
  "type": "access-request.created",
  "version": 1,
  "producer": "request-service",
  "occurred_at": "2026-12-07T18:40:00Z",
  "payload": { "request_id": "AR-2026-00004", "status": "Pending" }
}
```

Ключ — `request_id`, чтобы события одной заявки шли в одну партицию. Consumer'ы идемпотентны по event id/состоянию.

## 6. gRPC

- Пакет `access.v1`, сгенерирован `protoc` (Go).
- Внутренняя аутентификация: metadata `x-internal-token`.
- Health-методы не требуют токена, но не раскрывают данные.
- Версионирование: `v1`; при breaking change — `v2` и параллельная поддержка.

## 7. Диагностика

| Симптом | Проверка |
|---|---|
| ERPNext webhook не уходит | `Webhook Request Log`, `docker compose logs erpnext-queue-short` |
| Activepieces 415 | в Webhook Headers нет `Content-Type: application/json` |
| Flow не включается | worker не подключён к Socket.IO: `AP_FRONTEND_URL` внутри worker |
| Callback 403 | `from.id` ≠ `approver_telegram_id` |
| Callback 409 | уже есть финальное решение |
| Callback 410 | истёк TTL |
| Go webhook 401 | неверный `X-Access-Webhook-Token` (сравнивается с `ERPNEXT_WEBHOOK_SECRET`) |
| Dashboard 500 | SQL trend/scan; смотреть `dashboard calculation failed` в request-service |
| Kafka errors | проверить advertised listener, топики, `kafka-init` |
