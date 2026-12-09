# Итоговый отчёт по проекту AccessFlow

## 1. Постановка задачи

Нужно автоматизировать процесс выдачи сотруднику доступов к корпоративным сервисам. Заявка должна быть объектом учёта ERPNext, решение — приниматься руководителем одной кнопкой в Telegram, а результат — автоматически возвращаться в **ту же** заявку. Дополнительно требуется Backend на Go с REST/gRPC/Kafka/PostgreSQL/Redis, React UI, Docker, тесты и документация.

Исходные материалы:

- `test-task-candidate.html`;
- `Снимок экрана 2026-12-07 171525.png`;
- расширенное мастер-ТЗ пользователя.

## 2. Анализ требований

Ключевые инварианты:

1. ERPNext — источник истины; вторая ERP не создаётся.
2. Идентификатор заявки не меняется; решение обновляет первоначальный документ.
3. Руководитель подтверждается на серверной стороне, а не только в UI/боте.
4. Повторный webhook/callback не создаёт дубль.
5. Человек участвует только в создании заявки и решении.
6. Права: заявитель видит своё, approver — назначенное, admin — всё.
7. Внешние системы (ERPNext, Activepieces, Telegram) обязательны; самописные аналоги недопустимы.

Полный разбор: [REQUIREMENTS.md](REQUIREMENTS.md).

## 3. Архитектура

Выбрана схема:

```text
React → Nginx → API Gateway → Request/Integration Service
                                  ↘ PostgreSQL / Kafka / Redis
ERPNext → Activepieces → Telegram → Activepieces → decide_access_request → ERPNext
ERPNext → Integration Service → Kafka → Request Service
```

- **API Gateway** — REST, JWT, роли, rate limit, gRPC-прокси.
- **Request Service** — read model, создание, список, dashboard, analytics, outbox.
- **Integration Service** — ERPNext REST, webhook, синхронизация, fallback решений, gRPC.
- **Notification Service** — только итоговые чеки/алерты, не approval-карточки.
- **Activepieces** — два Flow: webhook → Telegram, callback → ERPNext.
- **ERPNext** — DocType, роли, права, state machine, webhooks, server methods.

Backend разделён на **четыре независимых Go-модуля**. В корне `backend/` нет общего `go.mod`, `go.sum`, Dockerfile или `internal`: только `api-gateway/`, `request-service/`, `integration-service/`, `notification-service/`, Makefile и README.

Каждый сервис имеет собственные:

```text
backend/<service>/
├── cmd/<service>/main.go
├── config/
├── internal/core/{domain,ports,grpc,kafka,cache,metrics,telemetry,...}/
├── internal/features/<feature>/{repository,service.go,transport}/
├── migrations/        # если сервис использует PostgreSQL
├── proto/ + gen/      # если сервис использует gRPC
├── pkg/               # только реально нужные пакеты
├── tests/
├── go.mod
├── go.sum
├── Dockerfile
├── Makefile
├── .env.example
└── README.md
```

Сервисы не импортируют `internal` друг друга. Контракты gRPC дублируются как сгенерированные локальные пакеты; это осознанная изоляция. Docker Compose собирает каждый образ из собственного build context. Подробности и команды независимой сборки — в [backend/README.md](../backend/README.md).

Подробно: [ARCHITECTURE.md](ARCHITECTURE.md), [ADR.md](ADR.md).

## 4. Выбор технологий и обоснование

| Решение | Причина |
|---|---|
| ERPNext v15.128.0 | зрелая v15, MariaDB 11.8, предсказуемый custom app |
| Activepieces 0.94.0 | self-hosted, webhook/Code steps, реальные Flow, UI |
| Go 1.26 | быстрый, статическая сборка, удобные gRPC/Kafka клиенты |
| PostgreSQL 16 | read model, транзакции, JSONB, advisory lock |
| Redis 7 | rate limit и JWT denylist |
| Kafka 3.9 KRaft | без Zookeeper, 4 используемых topic'а |
| gRPC/protobuf | строгие inter-service контракты |
| React/Vite/Tailwind | быстрый SPA без Next.js |
| Nginx | статика SPA + reverse proxy `/api` |
| MariaDB 11.8 | штатная СУБД ERPNext; не заменяется PostgreSQL |

## 5. Что реализовано

### ERPNext

- DocType `Access Request` с полями request_id, employee, requester, approver, services, reason, dates, status, decision, Telegram ids, history.
- DocType `Access Service`, child `Access Request Service`, `Access Request History`.
- Роли `Access Requester`, `Access Approver`, `Access Admin`, `Access Integration`.
- Row-level permissions через `permission_query_conditions` и `has_permission`.
- Серверный state machine Draft→Pending→Approved/Rejected; запрет смены статуса в обход.
- `decide_access_request`: row lock, approver/Telegram/message, TTL, callback idempotency, history.
- `create_access_request`: idempotency key, серверная валидация, Pending, webhook.
- `claim/release/mark notification` — защита от дублирующей отправки.
- 4 webhook (2 в Activepieces, 2 в Go), Content-Type/token/HMAC.
- Demo-пользователи и сервисы, bootstrap идемпотентен.
- Кастомный Docker image с установленным Python-приложением.
- **Не сделано:** стандартный Frappe Workflow как отдельный арбитр (осознанно), отдельный Dashboard Chart в Desk (React dashboard и Query Report есть).

### Activepieces

- Flow 1 `AccessFlow Access Request to Telegram`: webhook → проверка токена → claim → Telegram `sendMessage` с Inline Keyboard → `mark_access_request_notified`; при ошибке release.
- Flow 2 `AccessFlow Telegram Callback to ERPNext`: webhook → secret token → проверка approver/message/status → `decide_access_request` → `answerCallbackQuery` → редактирование сообщения; fallback при 5xx.
- Flow-шаблоны с placeholders и setup-скрипт.
- Worker подключён к Socket.IO через внутренний `AP_FRONTEND_URL`.
- Каталог pieces ограничен; webhook piece установлен, тяжёлая cloud-синхронизация отключена.

### Go Backend

- 4 независимых сервиса, собственные Dockerfile и миграции.
- REST: login/me/logout, requests CRUD/list/sync, dashboard, analytics, users, services.
- JWT HS256, RBAC, Redis rate limit/denylist.
- gRPC контракты `access.v1`, internal token, deadlines.
- PostgreSQL: 10 таблиц, индексы, транзакции, outbox, idempotency, decision inbox.
- Kafka: 4 topics, producer/consumer, at-least-once, retry.
- ERPNext client: token auth, login, profile/roles, create/get/list, decide, retry/error mapping.
- Durable fallback решения.
- Health/readiness, graceful shutdown, structured logs.

### React UI

- Login через ERPNext.
- Sidebar/topbar, light corporate design.
- Dashboard KPI + Recharts.
- Requests table: search/filter/sort/pagination.
- Create form: RHF + Zod, users/services from API.
- Detail: status, history, decision, Telegram state, sync.
- Users and Analytics.
- Loading/error/empty/skeleton/toast; role-aware navigation; no Approve/Reject buttons.
- Production build.

### Инфраструктура

- `docker-compose.yml` с ERPNext/MariaDB/Redis, Activepieces/PostgreSQL/pgvector/Redis, Kafka, Go, frontend/Nginx, healthchecks, volumes.
- Non-default host ports для Windows.
- Nginx proxy с resolver, security headers.
- GitHub Actions CI.
- `.env.example`, `.gitignore`, `.gitattributes`.

## 6. Результаты проверки

### Проверено фактически

| Проверка | Результат |
|---|---|
| ERPNext ping | `200 {"message":"pong"}` |
| ERPNext DocTypes/data | демо-заявки и 6 сервисов |
| Login через UI/API | `requester@example.com`, roles `Access Requester...` |
| Dashboard API | KPI и trend отдаются; значения меняются после решений |
| Services API | 6 |
| Flow 2 Approve | `AR-2026-00004` → **Approved** |
| Flow 2 Reject | `AR-2026-00005` → **Rejected** |
| Duplicate callback | статус не изменился |
| Wrong Telegram user | `AR-2026-00007` осталась Pending |
| Flow 1 mock | `AR-2026-00007`, `sendMessage`, message_id 701, `notification_sent_at` |
| Frontend build | Vite production build OK |
| Activepieces Flow status | оба ENABLED |
| Docker Compose | контур запущен; UI 200; health 200 |

### Не проверено / ограничения

- Реальная доставка Telegram и реальный callback из Telegram: нет `TELEGRAM_BOT_TOKEN` и публичного HTTPS.
- Notification Service не отправлял реальные сообщения: нет токена.
- Kafka consumer на demo-брокере периодически пишет `unknown error reading partition`; outbox и topics есть, полный disaster-recovery сценарий не прогнан.
- Не выполнено нагрузочное тестирование и multi-instance.
- Нет production TLS/домена, нет Ubuntu VM с root в доступе.
- Нет отдельного Dashboard Chart в Desk; Query Report `Access Requests Summary` создан, React dashboard реализован.
- Реальный GitHub repo/Projects не создавались по условию.

## 7. Обработка нестандартных ситуаций

| Ситуация | Реализация |
|---|---|
| Дублирующий webhook | claim + unique payload hash |
| Два нажатия | row lock + Pending, 409 второму |
| Повтор callback | callback_id → idempotent success |
| Чужой user | 403 в Flow 2 и ERPNext |
| Истёк TTL | 410 EXPIRED |
| ERPNext недоступен | decision_intents + retry |
| Telegram недоступен | release claim |
| Kafka недоступен | outbox |
| PostgreSQL недоступен | readyz 503 |
| Рестарт | БД-состояние + reconciler |

## 8. Безопасность

JWT, RBAC, rate limit, webhook token/HMAC, Telegram secret, approver/message checks, TTL, idempotency, secrets in env, no tokens in Git, limit body, parameterized SQL, security headers. Подробно: [SECURITY.md](SECURITY.md).

## 9. Что нужно от пользователя

1. `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, `TELEGRAM_BOT_URL`.
2. Публичный HTTPS-домен для Activepieces (Telegram webhook).
3. Числовой Telegram ID руководителя.
4. GitHub Repository URL и GitHub Projects URL после создания.
5. (Опционально) доступ к Ubuntu 22.04 VM с root для production-развёртывания.

## 10. Возможные улучшения

- Перейти на нативные Telegram-piece/HTTP-piece в Activepieces вместо Code steps.
- Добавить Frappe Dashboard Chart/дашборд.
- mTLS между Go-сервисами, Vault/Docker secrets.
- Kafka DLQ + integration-тесты с падением брокера.
- Code splitting frontend, e2e Playwright в CI.
- Prometheus/Grafana (без переусложнения).
- Реальная выдача доступов в Jira/GitLab/1С через адаптеры.

## 11. Ссылки

```text
ERPNext:            http://81.177.217.208:8080/app
Activepieces:       http://81.177.217.208:18081/
Frontend:           http://81.177.217.208
API Gateway:        http://81.177.217.208:18082
Telegram Bot URL:   https://t.me/ERPTestovoe_bot
GitHub Repository:  https://github.com/daniiiiiiiiiiil/AccessFlow
```
