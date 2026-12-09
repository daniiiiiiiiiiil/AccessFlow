# AccessFlow — автоматизация согласования доступов

AccessFlow — учебно-боевой проект сквозного бизнес-процесса выдачи сотрудникам доступов к корпоративным сервисам. Заявка является объектом учёта **ERPNext**, согласование выполняется **одной кнопкой в Telegram**, а решение автоматически возвращается в **ту же самую** заявку. Вся инфраструктура поднимается через Docker Compose.

> Главный принцип: **ERPNext — источник истины**. PostgreSQL Go-сервисов хранит read model, журналы интеграций, идемпотентность и outbox, но не подменяет ERPNext. У каждого DB-сервиса своя логическая PostgreSQL-база: `accessflow_request`, `accessflow_integration`, `accessflow_notification`.

## Что реализовано

- ERPNext v15.128.0: DocType `Access Request`, роли, права, server-side state machine, история, webhooks, demo-данные.
- Стартовый администратор (`ADMIN_EMAIL`/`ADMIN_PASSWORD`) создаётся всегда, даже при `SEED_DEMO_DATA=false`; управление пользователями и Telegram-привязкой доступно из UI и `POST /api/v1/users`.
- Серверный метод `decide_access_request`: блокировка строки, проверка approver/Telegram identity, TTL, запрет повторного решения, идемпотентная обработка callback.
- Activepieces 0.94.0: два реальных Flow — `Access Request → Telegram` и `Telegram callback → ERPNext`; Inline Keyboard, callback_data, claim-защита от повторной отправки.
- Telegram Bot API: отправка карточки, проверка `secret_token`, callback query, редактирование сообщения, удаление клавиатуры. Реальный токен в проект не включён.
- Go Backend: API Gateway, Request Service, Integration Service, Notification Service; REST, gRPC, PostgreSQL, Redis, Kafka, JWT, RBAC, rate limit, retry, outbox, fallback-очередь решений.
- React + TypeScript + Vite + Tailwind + shadcn-style UI: вход, Dashboard, заявки, создание, детали, пользователи, аналитика. Только реальные API, без mock-данных.
- Docker Compose: ERPNext, MariaDB, Activepieces, PostgreSQL, Redis, Kafka, Go-сервисы, Nginx/frontend, health checks, volumes.
- Документация, unit-тесты, GitHub Actions, список задач и материалы для собеседования.

## Скриншоты

| Dashboard | Заявки |
|---|---|
| ![Dashboard](docs/screenshots/dashboard.png) | ![Requests](docs/screenshots/requests.png) |

| Детали заявки | Создание |
|---|---|
| ![Detail](docs/screenshots/request-detail.png) | ![Create](docs/screenshots/create-request.png) |

| Пользователи и Telegram | Форма администратора |
|---|---|
| ![Users](docs/screenshots/users.png) | ![User form](docs/screenshots/users-form.png) |

## Технологический стек

| Контур | Технологии |
|---|---|
| ERP | ERPNext 15.128.0, Frappe, MariaDB 11.8 |
| Автоматизация | Activepieces 0.94.0, PostgreSQL + pgvector, Redis |
| Backend | Go 1.26, chi, gRPC/protobuf, pgx, Kafka (segmentio), Redis, JWT |
| Frontend | React 19, TypeScript, Vite, Tailwind CSS, Radix/shadcn-style, TanStack Query, Zustand, React Hook Form, Zod, Recharts |
| Инфраструктура | Docker Compose, Nginx, Ubuntu 22.04 target, GitHub Actions |

## Архитектура

```mermaid
flowchart LR
  U[Сотрудник / инициатор] -->|REST / JWT| GW[API Gateway]
  GW -->|gRPC| RS[Request Service]
  GW -->|gRPC| IS[Integration Service]
  RS -->|gRPC| IS
  RS --> PG[(PostgreSQL)]
  RS --> K[(Kafka)]
  IS --> ERP[ERPNext]
  IS --> PG
  IS --> K
  ERP -->|Webhook| AP[Activepieces]
  AP -->|Telegram Bot API| TG[Telegram]
  TG -->|callback_query| AP
  AP -->|decide_access_request| ERP
  ERP -->|Webhook| IS
  IS -->|erp.access-request.changed| K
  K --> RS
  K --> NS[Notification Service]
  NS -->|итоговый чек| TG
  UI[React UI] -->|/api| GW
```

Подробно: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/ADR.md](docs/ADR.md), [docs/BUSINESS_PROCESS.md](docs/BUSINESS_PROCESS.md).

## Структура репозитория

```text
.
├── backend/                       # только независимые Go-сервисы
│   ├── api-gateway/               # собственные go.mod/go.sum/Dockerfile/README/Makefile
│   │   ├── cmd/api-gateway/main.go
│   │   ├── config/config.go
│   │   ├── internal/core/{auth,domain,convert}/
│   │   ├── internal/features/gateway/
│   │   ├── gen/access/v1/
│   │   └── proto/access/v1/
│   ├── request-service/           # собственные go.mod/go.sum/Dockerfile/migrations/README
│   ├── integration-service/       # собственные go.mod/go.sum/Dockerfile/migrations/README
│   ├── notification-service/      # собственные go.mod/go.sum/Dockerfile/migrations/README
│   ├── Makefile                   # только оркестрация независимых команд
│   └── README.md
├── erpnext/                        # custom Frappe app + custom image
│   ├── custom_app/access_management/
│   ├── Dockerfile
│   └── bootstrap.sh
├── activepieces/flows/             # экспортируемые Flow-шаблоны
├── frontend/                       # React SPA
├── deployments/                    # nginx templates, scripts
├── docs/
├── tests/                          # e2e-сценарии и mock Telegram
├── .github/workflows/ci.yml
├── docker-compose.yml
├── .env.example
└── README.md
```

Backend разделён на **четыре независимых Go-модуля**. В корне `backend/` нет общего `go.mod`, `go.sum`, Dockerfile или `internal` — только каталоги сервисов, Makefile и README. Каждый сервис собирается, тестируется и запускается отдельно; подробности — в [backend/README.md](backend/README.md).

## Быстрый запуск через Docker

Требования: Docker Desktop / Docker Engine + Docker Compose v2, минимум ~8 ГБ RAM и ~12 ГБ свободного диска.

```bash
cp .env.example .env
# заполните CHANGE_ME значения; для локального demo достаточно сгенерировать секреты
docker compose up -d
```

Windows PowerShell:

```powershell
Copy-Item .env.example .env
docker compose up -d
```

Стек поднимается не мгновенно: ERPNext создаёт site и устанавливает custom app, Activepieces инициализирует БД. Проверка:

```bash
docker compose ps
docker compose logs -f erpnext-bootstrap
```

> Первый запуск Activepieces: откройте http://localhost:18081 и зарегистрируйте администратора (`ACTIVEPIECES_ADMIN_EMAIL` / пароль). После этого выполните `node activepieces/scripts/setup-flows.mjs`.

Публичные адреса локального demo:

| Сервис | URL |
|---|---|
| React UI + Nginx | http://localhost |
| ERPNext | http://localhost:8080 |
| Activepieces | http://localhost:18081 |
| API Gateway (debug) | http://localhost:18082 |
| PostgreSQL (host, debug) | 127.0.0.1:55432 |
| Redis (host, debug) | 127.0.0.1:16379 |
| Kafka (host, debug) | 127.0.0.1:19092 |

Порты 5432/6379/9092 намеренно не используются на хосте: на Windows они часто заняты системными исключениями. Внутри Docker сеть использует штатные порты.

### Demo-учётные записи

Создаются идемпотентным bootstrap-скриптом (значения из `.env`):

| Роль | Email | Пароль |
|---|---|---|
| Заявитель | `requester@example.com` | `DEMO_PASSWORD` |
| Руководитель | `approver@example.com` | `DEMO_PASSWORD` |
| Администратор | `ADMIN_EMAIL` (`admin@example.com`) | `ADMIN_PASSWORD` |

По умолчанию в репозитории пароль не хранится. В локальном `.env` примера используется `DemoPass123!`; для production смените его и отключите `SEED_DEMO_DATA=false`.

### Telegram

1. Создайте бота через [@BotFather](https://t.me/BotFather), получите токен и username.
2. Заполните в `.env`: `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, `TELEGRAM_BOT_URL`, `TELEGRAM_WEBHOOK_SECRET`.
3. Привяжите Telegram ID руководителя: в ERPNext откройте пользователя `approver@example.com` и заполните `telegram_user_id` / `telegram_chat_id` (числовой ID; можно узнать у бота или через `getUpdates`).
4. Настройте webhook Telegram на Flow 2 (нужен публичный HTTPS-домен):

```bash
curl -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/setWebhook" \
  -H "Content-Type: application/json" \
  -d "{\"url\":\"https://YOUR_DOMAIN/api/v1/webhooks/WD80IbcS1SlfpPnEKX1Lc\",\"secret_token\":\"${TELEGRAM_WEBHOOK_SECRET}\",\"allowed_updates\":[\"callback_query\"]}"
```

5. Убедитесь, что Flow 2 использует тот же `TELEGRAM_WEBHOOK_SECRET`; Flow 1 отправляет карточку в Telegram.
6. Проверьте: `getWebhookInfo`, создайте заявку через UI, нажмите Approve/Reject.

> Без публичного HTTPS-домена Telegram не сможет доставить webhook. Локальный callback можно проверить синтетическим запросом к Flow 2 (см. [docs/TESTING.md](docs/TESTING.md)); это не заменяет реальный Telegram E2E.

## Основные API

| Метод | Endpoint | Назначение |
|---|---|---|
| POST | `/api/v1/auth/login` | вход по учётной записи ERPNext, выдача JWT |
| GET | `/api/v1/auth/me` | текущий пользователь |
| POST | `/api/v1/auth/logout` | отзыв JWT через Redis denylist |
| GET | `/api/v1/requests` | список с фильтрами, поиском, сортировкой, пагинацией |
| POST | `/api/v1/requests` | создание заявки с `Idempotency-Key` |
| GET | `/api/v1/requests/{id}` | детали и история |
| POST | `/api/v1/requests/{id}/sync` | синхронизация из ERPNext |
| POST | `/api/v1/requests/sync` | полная синхронизация (admin) |
| GET | `/api/v1/dashboard` | KPI и тренд |
| GET | `/api/v1/analytics?days=30` | аналитика |
| GET | `/api/v1/users` | admin-only: полный справочник и Telegram-привязка |
| POST | `/api/v1/users` | admin-only: создать/обновить пользователя ERPNext |
| GET | `/api/v1/directory/users` | минимальный справочник для формы создания |
| GET | `/api/v1/services` | справочник сервисов |

Пример:

```bash
TOKEN=$(curl -s http://localhost/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"requester@example.com","password":"DemoPass123!"}' | jq -r .token)

curl -s http://localhost/api/v1/requests \
  -H "Authorization: Bearer $TOKEN"
```

## Тестирование

```bash
cd backend
make test-all
make vet-all
make build-all

cd ../frontend
rm -rf node_modules dist
npm ci
npm run build

cd ..
node scripts/check-mojibake.mjs
node scripts/check-flows.mjs
```

Сквозные сценарии и ограничения описаны в [docs/TESTING.md](docs/TESTING.md). Реальный Telegram E2E требует токена и HTTPS-домена; без них проверены:

- ERPNext создаёт Pending-заявку и отправляет webhook.
- Flow 2 (Activepieces) принимает synthetic callback c secret header, проверяет approver/message id, вызывает `decide_access_request`; заявка `AR-2026-00004` стала Approved, `AR-2026-00005` — Rejected.
- Flow 1 проверяется с mock Telegram Bot API (claim → sendMessage → mark notified); реальная отправка в Telegram помечена как непроверенная.

## Документация

- [docs/REQUIREMENTS.md](docs/REQUIREMENTS.md) — анализ ТЗ и схемы.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — сервисы, потоки, контракты.
- [docs/BUSINESS_PROCESS.md](docs/BUSINESS_PROCESS.md) — бизнес-процесс.
- [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md) — ERPNext, Activepieces, Telegram, Kafka.
- [docs/DATABASE.md](docs/DATABASE.md) — схема PostgreSQL.
- [docs/SECURITY.md](docs/SECURITY.md) — JWT, RBAC, webhook, callback.
- [docs/TESTING.md](docs/TESTING.md) — тесты и результаты.
- [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) — Ubuntu 22.04 / Docker.
- [docs/PROJECT_REPORT.md](docs/PROJECT_REPORT.md) — итоговый отчёт.
- [docs/FINAL_AUDIT.md](docs/FINAL_AUDIT.md) — аудит, исправления и остаточные ограничения.
- [docs/INTERVIEW_PREPARATION.md](docs/INTERVIEW_PREPARATION.md) — подготовка к собеседованию.
- [docs/TASKS.md](docs/TASKS.md) — задачи и статусы.
- [docs/ADR.md](docs/ADR.md) — архитектурные решения.

## GitHub

Репозиторий и GitHub Projects пользователь создаёт самостоятельно. Подготовлены `.github/workflows/ci.yml`, `.gitignore`, `.env.example` и инструкция публикации в [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

```text
GITHUB_REPOSITORY_URL=
GITHUB_PROJECTS_URL=
```

## Первый запуск ERPNext

Bootstrap сам завершает первичную настройку ERPNext: фикстуры, компания, фискальный год, счета и defaults. Страна/валюта/компания задаются в `.env`:

```env
ERP_SETUP_COUNTRY=Russian Federation
ERP_SETUP_CURRENCY=RUB
ERP_SETUP_TIMEZONE=Europe/Moscow
ERP_SETUP_COMPANY_NAME=AccessFlow Technologies
ERP_SETUP_COMPANY_ABBR=AFT
```

Это обходит ошибку setup-wizard `country=None` и убирает необходимость вручную искать поле страны. Если компания уже существует, шаг пропускается.

## Hosted-стенд и приёмка

- AccessFlow: `http://81.177.217.208/`
- ERPNext: `http://81.177.217.208:8080/app/home`
- Activepieces: `http://81.177.217.208:18081/`
- Telegram: `https://t.me/ERPTestovoe_bot`
- GitHub: `https://github.com/daniiiiiiiiiiil/AccessFlow`

Полный пошаговый чек-лист: [docs/HOSTED_ACCEPTANCE_CHECKLIST.md](docs/HOSTED_ACCEPTANCE_CHECKLIST.md).
Карта всей документации: [docs/README.md](docs/README.md).

## Демо-данные модулей ERPNext

Bootstrap создаёт связанные демо-записи: поставщика/клиента, закупку, КП, заказ, склад, Stock Entry, счета, актив, BOM/Work Order, Quality Procedure, Issue, Lead/Opportunity и Web Page. Все данные create-only: повторный запуск не создаёт дубликаты и не перезаписывает изменения.

## Telegram-кнопки без публичного HTTPS

В локальной среде Telegram не может вызвать `http://localhost`, поэтому кнопки поддерживаются сервисом `telegram-poller`. Он делает `deleteWebhook` + `getUpdates`, забирает `callback_query` через `ap-proxy` и отправляет update во Flow 2 внутри Docker-сети. Публичный туннель не требуется.

```bash
docker compose up -d telegram-poller
docker compose logs -f telegram-poller
```

Если позже настроен публичный HTTPS-webhook, poller нужно остановить, иначе Telegram-режимы будут конфликтовать.

## Демо-проект ERPNext

При `SEED_DEMO_DATA=true` bootstrap создаёт реальные записи ERPNext:

- проект `PROJ-0001` / `AccessFlow` с описанием, датами и статусом;
- 12 связанных задач (7 Completed, 5 Open) с описанием, сроками, статусами и ответственными через ToDo;
- Query Report `Access Request Overview` с Pending/Approved/Rejected/Total/средним временем согласования.

Открыть: `/app/project`, `/app/task`, `/app/query-report/Access Request Overview`.

## Telegram через Activepieces и прокси

Code action Activepieces выполняется в **Deno**, поэтому `NODE_USE_ENV_PROXY`/`HTTPS_PROXY` из `ap-worker` не действуют на `fetch` внутри Code. Flow 1 использует явный `Deno.createHttpClient({ proxy: { url: "http://ap-proxy:8080" } })` только для `api.telegram.org`. Внутренние адреса (`erpnext-frontend`, `integration-service`) идут напрямую. Не удаляйте `ap-proxy` и не отключайте TLS.

## Известные ограничения

- Реальная отправка Telegram и реальный callback из Telegram не проверены без `TELEGRAM_BOT_TOKEN` и HTTPS-домена.
- Activepieces Flow 1/2 собраны через webhook + Code steps, а не через отдельные Telegram-piece: это осознанный выбор для воспроизводимости и проверяемости; Telegram Bot API вызывается напрямую из Flow.
- Kafka end-to-end проверен на уровне кода/outbox и инфраструктуры; полный сценарий с падением брокера нужно прогнать отдельно.
- `SEED_DEMO_DATA=true` создаёт демонстрационные заявки; для production отключите.
- Windows/Docker Desktop требует свободные host-порты; они вынесены на 55432/16379/19092/18081/18082.

Подробный список: [docs/PROJECT_REPORT.md](docs/PROJECT_REPORT.md), [docs/TASKS.md](docs/TASKS.md).
