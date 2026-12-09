# Тестирование и результаты

## 1. Принцип

Проверяется бизнес-логика, а не только сборка. Для внешних систем, которые нельзя поднять без токена/домена, явно разделены **проверенное** и **непроверенное**.

## 2. Unit-тесты Go

Запуск:

```bash
cd backend
go test ./... -count=1
go vet ./...
```

Покрытые области:

| Пакет | Что проверяется |
|---|---|
| `internal/core/domain` | валидация create, даты, self-approval, дубли сервисов, reason, `CanView`, финальные статусы, normalize decision |
| `internal/core/auth` | JWT issue/parse, подпись, expiry, роли |
| `internal/core/erpnext` | HMAC webhook, парсинг webhook, services |
| `pkg/httpx` | JSON decode, unknown fields, trailing body, error envelope, unwrap |
| `integration-service/internal/features/integration` | timing-safe compare, backoff cap |
| `notification-service/internal/features/notification` | текст итогового сообщения approve/reject |

Результат финального прогона (после исправлений dashboard/trend/nulls): **все пакеты ok**. `go test ./... -count=1` завершился с кодом 0; пакеты без тестов отмечены `[no test files]`.

## 3. Сквозные сценарии

### 3.1. Approve

Проверено на реальных контейнерах ERPNext + Activepieces + PostgreSQL + Integration/Request Service.

1. В ERPNext создана Pending-заявка `AR-2026-00004` с approver `approver@example.com`.
2. Через internal API `claim_access_request_notification` + `mark_access_request_notified` смоделировано состояние после успешной отправки Telegram (`telegram_message_id=900001`, `telegram_chat_id=100000001`). Это тот же контракт, который использует Flow 1.
3. В webhook Flow 2 отправлен synthetic Telegram update:

```json
{"callback_query":{"id":"cb-e2e-approve","from":{"id":100000001},
"message":{"message_id":900001,"chat":{"id":100000001}},
"data":"ar:AR-2026-00004:A"}}
```

с заголовком `X-Telegram-Bot-Api-Secret-Token`.
4. Activepieces Flow 2 выполнился (`SUCCEEDED`), вызвал `decide_access_request`.
5. ERPNext вернул success; заявка `AR-2026-00004` → **Approved**, `decision_by=approver@example.com`, история сохранена.

### 3.2. Reject

Аналогично для `AR-2026-00005`, `message_id=900002`, `data=ar:AR-2026-00005:R`.

Результат: **Rejected**, `decision_by=approver@example.com`.

### 3.3. Flow 1 — отправка карточки

Из-за отсутствия реального Telegram-токена использован локальный mock Telegram Bot API (`tests/mock-telegram`), подключённый к Docker network как `telegram-mock`.

1. Flow 1 временно настроен на `telegramApiBase=http://telegram-mock:8080` и тестовый токен.
2. Создана заявка `AR-2026-00007` через `create_access_request`.
3. ERPNext webhook → Activepieces Flow 1.
4. Flow 1 выполнил claim, отправил `sendMessage` с `inline_keyboard`, получил `message_id=701`.
5. `mark_access_request_notified` сохранил `telegram_message_id=701`, `telegram_chat_id=100000001`, `notification_sent_at`.
6. Run Flow 1 — `SUCCEEDED`; mock log содержит `sendMessage` с callback_data `ar:AR-2026-00007:A|R`.

**Не проверено:** фактическая доставка в Telegram и реальный callback из Telegram (нет токена и публичного HTTPS). Это ограничение честно отражено в отчёте.

### 3.4. Повторный callback

Повторный synthetic update с тем же `callback_id` для уже Approved `AR-2026-00004`:

- Flow 2 вернул 200, run `SUCCEEDED`;
- статус остался **Approved**, второго решения нет.

### 3.5. Чужой Telegram user

Callback от `from.id=999999` по Pending `AR-2026-00007`:

- Flow 2 отклонил на проверке approver;
- заявка осталась **Pending**;
- ERPNext не получил решение.

### 3.6. Создание через UI и идемпотентность

- В headless Chrome заполнена и отправлена форма `/requests/new`; создана `AR-2026-00008`, открылась карточка с Pending.
- `POST /api/v1/requests` с одним `Idempotency-Key` дважды вернул `AR-2026-00009` с `idempotent_replay=true`; вторая заявка не создана.
- После синхронизации справочника пользователи в форме: 4 (Requester, Approver, Admin, Integration); approver отображается с «Telegram ✓».

### 3.7. Webhook ERPNext → Go

- Webhook с `Content-Type: application/json` и `X-Access-Webhook-Token` принят Integration Service.
- HMAC `X-Frappe-Webhook-Signature` проверяется.
- При неверном токене возвращается 401, запись остаётся в `Webhook Request Log`.

## 4. Проверка API

```bash
curl -s http://localhost/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"requester@example.com", "password":"DemoPass123!"}'
```

Ожидаемо: `token`, `expires_at`, `user.roles` содержат `Access Requester`.

Проверено:

- login через ERPNext;
- `GET /api/v1/requests` с JWT и ролевой фильтрацией;
- `GET /api/v1/services`;
- `GET /api/v1/dashboard` (исправление SQL trend; после финальной сборки);
- `Idempotency-Key` при создании: повтор вернул `idempotent_replay=true`, тот же `AR-2026-00009`.
- `GET /api/v1/users` вернул 3 бизнес-профиля после исправления серверного `list_users_for_integration`; `/directory/users` — 3.

## 4.1. Проверка после рефакторинга Backend

- `backend/` содержит четыре независимых модуля; в корне нет общего `go.mod`, `go.sum`, Dockerfile, `internal`, `pkg`, `cmd`, `migrations`.
- Для каждого сервиса отдельно выполнены `gofmt`, `go vet`, `go test ./...`, `go build ./...` — без ошибок.
- Docker Compose собирает каждый сервис из собственного build context.
- MariaDB/PostgreSQL миграции применяются каждым DB-сервисом при старте под advisory lock; отдельный `migrate`-сервис удалён.
- Импорт-сканер не обнаружил зависимостей от `internal` другого сервиса.

## 4.2. Проверка Activepieces после исправления кодировки

- `scripts/check-mojibake.mjs` — PASS; mojibake и U+FFFD не найдены.
- `scripts/check-flows.mjs` — PASS; проверены `sendMessage`, inline keyboard, callback_data, дата создания, secret token, approver/message checks, `decide_access_request`, `answerCallbackQuery`, fallback.
- Flow 1 с mock Bot API: `AR-2026-00010`, `message_id=701`, `notification_sent_at` заполнен, в тексте есть `Заявка:`, `Создана:`, `Причина:`, обе кнопки; mojibake нет.
- Flow 2: `AR-2026-00008` переведена в **Approved**, `AR-2026-00010` — в **Rejected** после synthetic callback через реальный Activepieces; Flow run `SUCCEEDED`.

## 4.3. Изоляция БД, IDOR и административные права

- В PostgreSQL созданы отдельные БД `accessflow_request`, `accessflow_integration`, `accessflow_notification`; запросы к ним идут по отдельным `DATABASE_URL`.
- Request DB содержит заявки/проекцию; Integration DB — directory/events/decision intents; Notification DB — notification attempts.
- `GET /api/v1/users` от requester — **403**; от admin — **200**.
- `GET /api/v1/directory/users` от requester — **200**, 3 пользователя без email.
- IDOR: заявка `AR-2026-00013` создана от approver с другим approver; requester вызвал `POST /requests/AR-2026-00013/sync` — **403 FORBIDDEN**.
- Outbox: в `accessflow_request.outbox_events` присутствуют lease-колонки; опубликовано 20 событий, 0 «залипших» lease.

## 4.4. E2E smoke

`tests/e2e/smoke.ps1` проверяет login, dashboard, идемпотентное создание (`AR-2026-00012`) и detail. Результат: `SMOKE TEST PASSED`.

## 4.5. Стартовый администратор и управление пользователями

- `SEED_DEMO_DATA=false` bootstrap: создан/активен `admin@example.com`, demo-пользователи не создаются; лог `Demo users and requests disabled`.
- Вход admin через `/api/v1/auth/login`: roles `Access Admin`, `Access Requester`.
- `POST /api/v1/users` с `test.user@example.com` → 201, роли/Telegram сохранены; login нового пользователя работает.
- Обновление `api.user@example.com`: full_name/roles/Telegram обновлены; пароль не менялся (login старым паролем работает).
- `enabled=false`: login 401; повторный upsert `enabled=true` восстанавливает доступ.
- UI `/users`: модалка создания с Email/ФИО/паролем/ролями/Telegram ID; создан `UI User`, список обновился без ошибок console.

## 4.6. Реальная отправка Telegram

- Code action запускается в Deno; `NODE_USE_ENV_PROXY` не применяется.
- Flow 1 использует `Deno.createHttpClient` с `http://ap-proxy:8080`, только для `api.telegram.org`.
- Созданы `AR-2026-00026` (`message_id=11`) и финальная `AR-2026-00027` (`message_id=12`); Flow 1 `SUCCEEDED`, `notification_sent_at` заполнен.
- `ap-proxy` log: `... -> 1@socks5://host.docker.internal:10808 -> api.telegram.org:443`.
- Сообщение получено в Telegram (проверено пользователем/боте).

## 4.7. Telegram inline-кнопки без webhook

- `telegram-poller` выполняет `deleteWebhook` и long polling `getUpdates`.
- Poller forwarded callback `ar:AR-2026-00028:A`; Flow 2 `SUCCEEDED`.
- `AR-2026-00028` → `Approved`, `decision_source=Telegram`.
- Flow 2 answers/edits message через Deno proxy.
- Если настроен публичный webhook, остановить poller.

## 4.8. Демо-проект и отчёт ERPNext

- Bootstrap создал `PROJ-0001` (`AccessFlow`, статус Open) и 12 `Task` (7 Completed, 5 Open); проект виден в стандартном списке (ERPNext фильтрует Project по Open).
- Ответственные: существующие `admin@example.com`, `approver@example.com`; созданы только ToDo.
- Отчёт `Access Request Overview` исполняется: Pending=18, Approved=6, Rejected=4, Total=28, Avg=2.55 h.
- Повторный запуск не создал дубликатов; счётчики Project/Task/ToDo/Report не изменились.

## 4.9. Моковые данные по модулям

Bootstrap заполнил: Supplier/Customer, Purchase Order, Quotation, Sales Order, Stock Entry, Sales/Purchase Invoice, Asset Category/Asset, BOM/Work Order, Quality Procedure, Issue, Lead, Opportunity, Web Page.

Проверка: `SAME=True` при повторном запуске; Project=1, Task=7, Report `Access Request Overview` исполняется.

## 5. Проверка Frontend

```bash
cd frontend
npm ci
npm run build
```

- TypeScript strict, Vite production build — OK.
- Headless Chrome проверил login и страницы Dashboard/Requests/Detail/Create/Analytics; ошибок в console не было.
- Скриншоты: `docs/screenshots/dashboard.png`, `requests.png`, `request-detail.png`, `create-request.png`, `analytics.png`.
- Loading/error/empty states, toasts, skeleton.
- Роли: пользователи видят пункт «Пользователи» только admin; кнопок Approve/Reject в UI нет.

## 6. Команды финальной проверки

```bash
# 1. Стек
docker compose ps
curl -s http://localhost:8080/api/method/ping
curl -s http://localhost:18081/api/v1/health
curl -s http://localhost:18082/healthz

# 2. Go
cd backend
gofmt -l .
go vet ./...
go test ./... -count=1

# 3. Frontend
cd ../frontend
npm ci
npm run build

# 4. Compose-конфиг
cd ..
docker compose config --quiet

# 5. Активные Flow
node activepieces/scripts/setup-flows.mjs
```

## 7. Известные ограничения тестирования

- Реальный Telegram: нужен `TELEGRAM_BOT_TOKEN` и HTTPS-домен; без них проверены mock send и synthetic callback.
- Kafka consumer периодически пишет `unknown error reading partition` на demo-брокере; outbox/топики созданы, но полный сценарий «Kafka упала/поднялась» не прогонялся.
- Notification Service не отправлял реальные сообщения (нет токена); логика идемпотентности проверена unit-тестом текста и схемой БД.
- Нагрузочное тестирование и multi-instance не выполнялись.
- Windows/Docker Desktop: host-порты 55432/16379/19092/18081/18082 выбраны из-за занятых стандартных портов.

## 8. Что считать «готово» для демонстрации

- `docker compose up -d` поднимает контур.
- UI открывается, login работает.
- ERPNext содержит заявки и историю.
- Flow 2 меняет исходную заявку на Approved/Rejected (подтверждено).
- Flow 1 отправляет карточку в mock; для реального Telegram достаточно заполнить токен и HTTPS.
- Go unit tests и frontend build проходят.
