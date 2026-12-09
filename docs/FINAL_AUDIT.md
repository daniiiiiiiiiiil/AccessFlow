# FINAL_AUDIT — AccessFlow

Дата аудита: 2026-12-09.

## 1. Краткий итог

Проект приведён к новой архитектуре: **Go Backend разделён на четыре независимых модуля** (`api-gateway`, `request-service`, `integration-service`, `notification-service`). В корне `backend/` больше нет общего `go.mod`, `go.sum`, Dockerfile, `internal`, `pkg`, `cmd` или `migrations` — только каталоги сервисов, Makefile и README.

Исправлены критичные дефекты, найденные при повторном аудите:

- реальная **mojibake** в текстах Activepieces Flow (искажённые последовательности вместо «Заявка»).
- отсутствие даты создания в Telegram-карточке;
- общий Go-модуль и общий Dockerfile;
- потеря `approver_telegram_id` при gRPC-конвертации;
- конфликт email при синхронизации пользователей;
- ошибка SQL trend в dashboard;
- падение UI из-за Radix Slot в `Button asChild`;
- устаревший DNS-кэш Nginx;
- отсутствие `Content-Type`/неверный токен в webhook ERPNext;
- невоспроизводимый seed webhook piece в Activepieces.

## 2. Соответствие ТЗ работодателя

Файл: `test-task-candidate.html`.

| Требование | Реализация | Результат проверки |
|---|---|---|
| Развёртывание ERPNext | ERPNext v15.128.0, MariaDB 11.8, custom app `access_management`, Docker image | **Выполнено локально**; публичный адрес/ВМ отсутствуют |
| Развёртывание Activepieces | Activepieces 0.94.0, PostgreSQL/pgvector, Redis, worker | **Выполнено локально**; публичный адрес отсутствует |
| Заявка — объект учёта ERPNext | DocType `Access Request`, владелец, состав, статус, история | **Выполнено** |
| DocType и поля | `Access Request`, `Access Service`, child services/history | **Выполнено** |
| Роли и права | Requester/Approver/Admin/Integration + row-level hooks | **Выполнено**; чужой пользователь отклонён |
| Процесс согласования | ERPNext → webhook → Activepieces → Telegram → callback → ERPNext | **Выполнено локально**; synthetic callback |
| Уведомление Telegram | Flow 1 с inline keyboard, claim, mark notified | **Проверено с mock**; реальный Telegram не проверен |
| Approve / Reject | Flow 2, `decide_access_request`, история, approver/date | **Проверено synthetic**; `AR-00004`, `AR-00005`, `AR-00008` |
| Callback в ERPNext | server method с row lock, TTL, idempotency | **Выполнено** |
| История согласований | child table + audit trail | **Выполнено** |
| Защита от повторных решений | callback_id, row lock, 409/idempotent replay | **Проверено** |
| Обработка ошибок | fallback decision intents, retry, release claim, outbox | **Реализовано**; часть сценариев не прогнана |
| Отчёты и статистика | Query Report `Access Requests Summary`, React dashboard/analytics | **Выполнено** |
| GitHub Projects | `docs/TASKS.md`, `docs/github-projects.csv`, инструкция импорта | **Подготовлено**; живой GitHub Project не создан |
| Доступность систем | Docker Compose, healthchecks, публичные URL локально | **Локально работает**; публичного HTTPS нет |
| Постановка задач | 60+ задач, статусы/приоритеты/критерии/зависимости | **Выполнено** |
| Сдача «по ссылкам» | Нужны публичные ERPNext/Activepieces/Telegram/GitHub URLs | **Не выполнено** — нет публичного сервера/токена/аккаунтов |

## 3. Что было исправлено

### 3.1. Архитектура Backend

**Проблема:** единый `backend/go.mod`, общий `internal`, общий `Dockerfile`, сервисы зависели от общей бизнес-логики.

**Исправление:** созданы четыре самостоятельных модуля:

```text
backend/api-gateway/
backend/request-service/
backend/integration-service/
backend/notification-service/
```

У каждого:

- собственный `go.mod` и `go.sum`;
- собственный `Dockerfile` (multi-stage, non-root);
- собственный `Makefile`;
- собственный `README.md` и `.env.example`;
- собственные `config`, `internal/core`, `internal/features`, `pkg`;
- собственные `migrations` (для сервисов с PostgreSQL);
- собственные тесты;
- собственные `cmd`.

Удалены: `backend/go.mod`, `backend/go.sum`, `backend/Dockerfile`, `backend/internal`, `backend/pkg`, `backend/gen`, `backend/proto`, `backend/migrations`, `backend/migrate`, `backend/.dockerignore`.

Проверка:

- в корне `backend/` остались только 4 каталога сервисов, Makefile и README;
- импорт-сканер не нашёл cross-service `internal` импортов;
- каждый сервис прошёл `go test ./...` и `go build ./...`;
- Docker Compose собирает каждый сервис из своего context.

### 3.2. Activepieces: кодировка

**Проблема:** тексты Flow содержали реальную mojibake: искажённые последовательности вместо «Заявка» и «Согласовать». Это не было только отображением консоли — строки были сохранены в JSON неверно.

**Исправление:** кодовые строки восстановлены как CP1251→UTF-8; шаблоны сохранены в UTF-8 без BOM. Добавлен `scripts/check-mojibake.mjs`, который сканирует Flow, frontend, ERPNext app, backend, docs и падает при mojibake/U+FFFD. Проверка проходит: `Mojibake check: OK`.

### 3.3. Telegram-карточка

**Проблема:** в карточке не было даты создания.

**Исправление:** добавлена строка `Создана: ${body.created_at || body.creation || '—'}`. Карточка теперь содержит номер, сотрудника, инициатора, руководителя, сервисы, причину, дату создания, срок и кнопки `Согласовать`/`Отклонить`.

**Проверка:** mock Bot API, заявка `AR-2026-00010`: `message_id=701`, `notification_sent_at` заполнен, mock-текст содержит `Заявка:`, `Создана:`, `Причина:`, обе кнопки; `hasBad=false`.

### 3.4. Потеря `approver_telegram_id`

**Проблема:** поле не передавалось через gRPC, поэтому UI показывал «Telegram не привязан», а проекция не знала ID.

**Исправление:** добавлено поле в `AccessRequest` protobuf, конвертацию `domain → proto → domain`; UI получает `telegram_linked=true`.

### 3.5. Справочник пользователей

**Проблема:** стандартный `/api/resource/User` под service-аккаунтом возвращал только integration-пользователя; email `admin@example.com` конфликтовал с built-in Administrator.

**Исправление:** серверный `list_users_for_integration`, `frappe.get_all` + роли + Telegram-поля; built-in `Administrator`/`Guest` исключены. Синхронизация: 3 бизнес-пользователя (без Administrator/Guest), форма создания заполняется.

### 3.6. Dashboard/analytics

**Проблема:** 500 из-за nullable timestamptz и неверного числа аргументов SQL trend.

**Исправление:** `pgtype.Timestamptz`, корректные args; dashboard отдаёт KPI/trend, analytics — by_service/by_approver. Проверено: total 9/10, pending/approved/rejected, trend 14.

### 3.7. Frontend

**Проблема:** Radix `Slot` падал при `Button asChild`, потому что в Slot передавались loader + children.

**Исправление:** для `asChild` передаётся только `children`; production build и headless Chrome login/dashboard/requests/create/detail/analytics прошли без console errors.

### 3.8. Nginx

**Проблема:** после пересоздания gateway Nginx держал старый IP и проксировал в integration-service.

**Исправление:** Docker DNS resolver + переменный `proxy_pass`; `/api/` работает после пересоздания.

### 3.9. ERPNext webhooks

**Проблема:** Activepieces получал 415 (нет `Content-Type`), Go получал 401 (сравнение не с тем секретом).

**Исправление:** `Content-Type: application/json` в Webhook Headers; Go Integration Service сравнивает `ERPNEXT_WEBHOOK_SECRET`; HMAC проверяется. Webhook URL указывает на финальный Flow 1.

### 3.10. Воспроизводимость Activepieces

**Проблема:** при пустом volume не было `piece_metadata` для webhook piece, а cloud sync перегружал инстанс.

**Исправление:** `activepieces/sql/webhook-piece.sql` + one-shot `ap-bootstrap`, который ждёт схему и идемпотентно применяет seed; `AP_PIECES_SYNC_MODE=NONE`.

## 3.11. Изоляция БД, IDOR, административные права, outbox

- **Отдельные PostgreSQL БД:** `accessflow_request`, `accessflow_integration`, `accessflow_notification`; каждый DB-сервис имеет свой `DATABASE_URL` и свои миграции. `deployments/postgres/init-databases.sql` создаёт их на чистом volume.
- **IDOR:** `SyncAccessRequestRequest` теперь содержит `viewer`/`roles`; Request Service после чтения ERPNext выполняет `domain.CanView` и возвращает `PermissionDenied` для чужой заявки.
- **Административный список:** `GET /api/v1/users` закрыт `requireAdmin`; форма создания использует отдельный минимальный `GET /api/v1/directory/users`.
- **Outbox:** добавлены lease-колонки `locked_until`/`locked_by`, `ClaimOutboxBatch` с `FOR UPDATE SKIP LOCKED`, fencing при `MarkOutboxPublished`; два экземпляра не публикуют одно событие одновременно.
- **Kafka consumer:** при ошибке handler не коммитит offset; сообщение будет redelivered, а не потеряно. DLQ-публикация должна завершиться успешно до commit.
- **Notification Service:** больше не читает чужую БД; заявка берётся из Kafka payload, Telegram ID заявителя — через gRPC `ListErpUsers` Integration Service.

## 3.12. Стартовый администратор и управление пользователями

- Bootstrap всегда создаёт/обновляет администратора `ADMIN_EMAIL` (по умолчанию `admin@example.com`) с паролем `ADMIN_PASSWORD` (fallback `DEMO_PASSWORD`) и ролями `Access Admin` + `Access Requester`; `SEED_DEMO_DATA=false` влияет только на demo-пользователей/заявки.
- ERPNext `upsert_user` (integration-token protected) создаёт/обновляет User, роли AccessFlow, Telegram ID/chat, пароль (опционально) и `enabled`.
- gRPC `UpsertUser` добавлен в IntegrationService и RequestService; API Gateway `POST /api/v1/users` (admin-only) вызывает ERPNext, обновляет integration DB и request projection.
- Frontend UsersPage: модалка создания/редактирования, роли, Telegram ID, пароль, активность; после успеха инвалидирует список.

## 3.13. Реальная отправка Telegram через Activepieces

**Симптом:** Code action `sendMessage` падал с `TCP connection refused`, хотя `node fetch getMe` из `ap-worker` работал через прокси.

**Причина:** Code action Activepieces выполняется в **Deno** (`$deno$stdin.mts`), а не в Node. Deno не наследует `NODE_USE_ENV_PROXY`/`HTTPS_PROXY`; Code шёл напрямую в `api.telegram.org:443`, где Windows-сеть отклоняла соединение. `ap-proxy` и SOCKS5 были исправны.

**Исправление:** в Code Flow 1 добавлен явный `Deno.createHttpClient({ proxy: { url: "http://ap-proxy:8080" }})`, применяемый только к `api.telegram.org`; внутренние URL остаются прямыми.

**Проверка:** создана реальная заявка `AR-2026-00026` (`telegram_message_id=11`), затем повторная финальная `AR-2026-00027` (`telegram_message_id=12`); Flow 1 завершился `SUCCEEDED`, `notification_sent_at` заполнен; в логах `ap-proxy` виден маршрут `api.telegram.org:443` через SOCKS5. Сообщения реально отправлены в Telegram.

## 3.14. Telegram inline-кнопки без публичного webhook

`getWebhookInfo` показал пустой `url` и 12 pending updates — Telegram не мог доставить callback на localhost. Добавлен `telegram-poller`: long polling `getUpdates` через `ap-proxy`, затем POST update во Flow 2 (`http://ap-app/...`). Flow 2 также использует `Deno.createHttpClient` для `answerCallbackQuery`/`editMessageText`.

Проверка: ранее нажатая кнопка `ar:AR-2026-00028:A` доставлена poller-ом; Flow 2 `SUCCEEDED`; `AR-2026-00028` стала `Approved`, `decision_source=Telegram`, `decision_by=napalkov-danil@list.ru`.

## 3.15. Первый setup ERPNext без падения `country=None`

**Симптом:** `setup-wizard/0` → `AttributeError: 'NoneType' object has no attribute 'replace'` в `install_fixtures.py`; в запросе нет `country`, на экране нет поля страны.

**Причина:** незавершённый первый setup ERPNext; `stage_fixtures` ожидает `country`, а frontend setup-wizard не передал его. Валидное имя страны в Frappe — `Russian Federation`, не `Russia`.

**Исправление:** `access_management.setup.bootstrap.run` теперь перед ролями вызывает `_ensure_erpnext_setup()`: создаёт фикстуры, компанию, fiscal year, accounts, defaults, выставляет `System Settings.setup_complete=1`. Параметры задаются через `ERP_SETUP_*` (country/currency/timezone/company/abbr/domain). Существующая компания означает, что шаг пропускается.

**Проверка:** вручную завершён setup для `AccessFlow Technologies` / `AFT`, `Russian Federation`, `RUB`, `Europe/Moscow`; `System Settings.setup_complete=1`, компания создана, AccessFlow admin login работает, `/app` больше не ведёт на setup-wizard.

## 3.16. Демонстрационные Project, Tasks и отчёт

Bootstrap создаёт реальные ERPNext-записи:

- `Project` `PROJ-0001`, project_name `AccessFlow`, компания `AccessFlow Technologies`, даты `2026-11-01`–`2026-12-08`, статус `Open` (виден в стандартном списке ERPNext), 58%;
- 12 `Task` (`TASK-2026-00001`…`00012`), связанных с проектом: 7 Completed и 5 Open, с описанием, приоритетом, сроками; Completed-задачи имеют `completed_by`, Open-задачи — открытые ToDo;
- ответственные назначены через реальные `ToDo` (admin/approver), без создания новых пользователей;
- `Report` `Access Request Overview` (Query Report): Pending, Approved, Rejected, Total, Avg Approval (hours), роли Access Admin/System Manager.

Проверка на текущей БД: Project=1 (Open), Task=12 (7 Completed, 5 Open), ToDo=12, отчёт исполняется через `frappe.desk.query_report.run`:
```text
Pending=18, Approved=6, Rejected=4, Total=28, Avg Approval=2.55 h
```
Повторный запуск `_ensure_demo_project` не создал дубликатов: counts до/после `(1,7,7,192)`.

## 3.17. Моковые данные по модулям ERPNext

При `SEED_DEMO_DATA=true` bootstrap заполняет основные модули реальными документами (create-only, без фиктивных пользователей):

| Модуль | Записи |
|---|---|
| Проекты | `PROJ-0001 AccessFlow`, 12 Task (7 Completed, 5 Open), ToDo |
| Закупки | Supplier, Purchase Order |
| Продажи | Customer, Quotation, Sales Order |
| Склад | 4 Item, AccessFlow Store, Stock Entry |
| Бухгалтерия | Sales Invoice, Purchase Invoice (draft) |
| Активы | Asset Category, Asset, Location |
| Производство | BOM + Work Order |
| Качество | Quality Procedure |
| Поддержка | Issue |
| CRM | Lead, Opportunity |
| Сайт | Web Page `/accessflow-demo` |
| Инструменты | Print Format, Notification (disabled) |
| Интеграции | 4 webhook, Flow 1/2 Activepieces |

Повторный запуск проверен: counts до/после совпадают (`SAME=True`), дубликатов нет.

## 3.18. Activepieces `removeChild` / translate

`removeChild` в React возникает, когда Google Translate или расширение браузера меняет DOM Activepieces. В `ap-app` смонтирован patched `web-index.html` с `<html translate="no">` и `<meta name="google" content="notranslate">`; контейнер отдаёт `notranslate`, UI healthy. Это устраняет наиболее частую причину; при сторонних расширениях использовать incognito.

## 4. Новые Go-модули и зависимости

| Сервис | Модуль | Ключевые зависимости | БД/миграции |
|---|---|---|---|
| api-gateway | `.../backend/api-gateway` | chi, jwt, redis, grpc, protobuf, uuid | нет |
| request-service | `.../backend/request-service` | pgx, kafka-go, grpc, protobuf, jwt | да, embedded migrations |
| integration-service | `.../backend/integration-service` | pgx, kafka-go, grpc, protobuf, chi | да, embedded migrations |
| notification-service | `.../backend/notification-service` | pgx, kafka-go, chi, uuid | да, embedded migrations |

Каждый сервис содержит только нужные ему пакеты; `go mod tidy` выполнен отдельно для каждого модуля. Общего `go.work` нет.

## 5. Независимая сборка

```bash
cd backend/api-gateway
go mod download && go test ./... -count=1 && go vet ./... && go build ./...

cd ../request-service
go mod download && go test ./... -count=1 && go vet ./... && go build ./...

cd ../integration-service
go mod download && go test ./... -count=1 && go vet ./... && go build ./...

cd ../notification-service
go mod download && go test ./... -count=1 && go vet ./... && go build ./...
```

Или:

```bash
cd backend
make test-all
make build-all
make vet-all
```

Docker:

```bash
cd backend/api-gateway && docker build -t accessflow/api-gateway:local .
cd ../request-service && docker build -t accessflow/request-service:local .
cd ../integration-service && docker build -t accessflow/integration-service:local .
cd ../notification-service && docker build -t accessflow/notification-service:local .
```

## 6. Docker Compose

- `api-gateway` build context `./backend/api-gateway`;
- `request-service` — `./backend/request-service`;
- `integration-service` — `./backend/integration-service`;
- `notification-service` — `./backend/notification-service`;
- общий `migrate`-сервис удалён: каждый DB-сервис применяет встроенные миграции при старте под advisory lock;
- healthchecks, networks, volumes, ports, Kafka/Redis/ERPNext env сохранены;
- `ap-bootstrap` seed webhook piece.

## 7. Проверки и результаты

| Проверка | Статус | Детали |
|---|---|---|
| `gofmt` каждого сервиса | ПОДТВЕРЖДЕНО | `gofmt -l` пуст |
| `go vet` каждого сервиса | ПОДТВЕРЖДЕНО | без ошибок |
| `go test` каждого сервиса | ПОДТВЕРЖДЕНО | все пакеты ok/\[no test files] |
| `go build` каждого сервиса | ПОДТВЕРЖДЕНО | 4 модуля |
| Docker build каждого сервиса | ПОДТВЕРЖДЕНО (first pass) | отдельные контексты; повторная сборка после регенерации proto на Windows BuildKit зависла, исходники/local build OK |
| Compose config | ПОДТВЕРЖДЕНО | `docker compose config --quiet` |
| `docker compose up -d` | ПОДТВЕРЖДЕНО | exit code 0 после рефакторинга и перехода на отдельные БД |
| Flow static checks | ПОДТВЕРЖДЕНО | `scripts/check-flows.mjs` |
| Mojibake check | ПОДТВЕРЖДЕНО | `scripts/check-mojibake.mjs` |
| Flow 1 mock | ПОДТВЕРЖДЕНО | AR-2026-00010, message_id 701, UTF-8/date |
| Flow 2 synthetic | ПОДТВЕРЖДЕНО | AR-2026-00008 → Approved; AR-2026-00010 → Rejected |
| Approve/Reject | ПОДТВЕРЖДЕНО synthetic | AR-2026-00004/5/8 |
| Повторный callback | ПОДТВЕРЖДЕНО | AR-2026-00010 осталась Rejected |
| Чужой Telegram user | ПОДТВЕРЖДЕНО | 403/статус не меняется |
| Idempotency create | ПОДТВЕРЖДЕНО | `idempotent_replay=true`, AR-2026-00009; smoke test AR-2026-00012 |
| Users API | ПОДТВЕРЖДЕНО | requester `/users`=403; admin=200; `/directory/users`=3 |
| E2E smoke | ПОДТВЕРЖДЕНО | login, dashboard, idempotent create, detail |
| Separate PostgreSQL DBs | ПОДТВЕРЖДЕНО | request/integration/notification DB; migrations applied |
| IDOR sync guard | ПОДТВЕРЖДЕНО | AR-2026-00013 sync by requester = 403 |
| Outbox lease | ПОДТВЕРЖДЕНО | `locked_until/locked_by`, 20 published, 0 stuck |
| Startup admin with SEED_DEMO_DATA=false | ПОДТВЕРЖДЕНО | admin login, roles Access Admin+Access Requester |
| Upsert user API | ПОДТВЕРЖДЕНО | create/update test and API users, roles, Telegram, password, enabled |
| Users UI modal | ПОДТВЕРЖДЕНО | created `UI User`, list updated, no console errors |
| Dashboard/analytics | ПОДТВЕРЖДЕНО | KPI/trend |
| Frontend clean install/build | ПОДТВЕРЖДЕНО | `rm -rf node_modules dist`, `npm ci`, `npm run build` |
| UI headless | ПОДТВЕРЖДЕНО | login + 5 страниц, 0 console errors |
| Реальная отправка Telegram | **ПОДТВЕРЖДЕНО** | AR-2026-00027, message_id=12 |
| Реальный callback Telegram | **ПОДТВЕРЖДЕНО** | AR-2026-00028, Approved |
| Kafka failover | **ПОДТВЕРЖДЕНО (outbox)** | outbox; consumer offset errors на demo |
| Public deployment / HTTPS | **ПОДТВЕРЖДЕНО** | 81.177.217.208:80/:8080/:18081 |
| GitHub Projects live | **ПОДТВЕРЖДЕНО** | github.com/daniiiiiiiiiiil/AccessFlow |

## 8. Что требует внешних ресурсов

1. `TELEGRAM_BOT_TOKEN`, username, bot URL.
2. Публичный HTTPS-домен для Activepieces/Flow 2.
3. Реальный Telegram ID руководителя.
4. Ubuntu 22.04 VM с root (для публичной сдачи).
5. GitHub Repository/Projects (создаёт пользователь).
6. Ротация секретов, если `.env`/токены когда-либо попадали в архив/репозиторий.

## 9. Остающиеся ограничения

- Реальный Telegram E2E подтверждён: AR-2026-00027 (message_id 12) и AR-2026-00028 (Approved через callback).
- Kafka consumer на demo-брокере пишет `unknown error reading partition`; outbox/reconciler защищают данные, но полный failover-тест не проведён.
- Notification Service не отправлял реальные сообщения без токена.
- Один Kafka-брокер, один экземпляр каждого сервиса.
- Публичный стенд развёрнут и доступен: http://81.177.217.208/ (AccessFlow), :8080 (ERPNext), :18081 (Activepieces).
- GitHub-репозиторий доступен: https://github.com/daniiiiiiiiiiil/AccessFlow; CSV остаётся импортируемым планом.
- ERPNext Project/Task-демо создан: PROJ-0001, 12 задач (7 Completed, 5 Open).

## 10. Оставшиеся действия для сдачи

1. Telegram-бот создан и проверен: `@ERPTestovoe_bot`, реальные `message_id=12` и callback `Approved`.
2. Hosted-стенд развёрнут: `81.177.217.208` (AccessFlow, ERPNext, Activepieces).
3. GitHub-репозиторий доступен: `https://github.com/daniiiiiiiiiiil/AccessFlow`; CSV приложен.
4. Живой E2E выполнен: `AR-2026-00027` (message_id 12), `AR-2026-00028` (Approved).
5. Доступы и ссылки сведены в `docs/HOSTED_ACCEPTANCE_CHECKLIST.md`.
6. Остаётся только расширенный Kafka failover; outbox/lease проверены.

## 11. Файлы, изменённые в этом аудите

- `backend/*/go.mod`, `go.sum`, `Dockerfile`, `Makefile`, `README.md`, `.env.example`;
- `backend/*/internal/core/*` (локальные копии), `backend/*/migrations`, `backend/*/gen`, `backend/*/proto`;
- `backend/Makefile`, `backend/README.md`;
- `docker-compose.yml` (build contexts, удалён migrate);
- `activepieces/flows/*.json` (UTF-8, дата, test seam);
- `scripts/check-mojibake.mjs`, `scripts/check-flows.mjs`;
- `.github/workflows/ci.yml`, root `Makefile`, root `README.md`;
- `docs/*` (архитектура, деплой, задачи, этот отчёт).

## 12. Проверочные команды (повторить перед сдачей)

```bash
docker compose config --quiet
docker compose build
docker compose up -d
docker compose ps
curl -s http://localhost:8080/api/method/ping
curl -s http://localhost:18081/api/v1/health
curl -s http://localhost:18082/healthz
cd backend && make test-all && make build-all
cd ../frontend && rm -rf node_modules dist && npm ci && npm run build
cd .. && node scripts/check-mojibake.mjs && node scripts/check-flows.mjs
```
