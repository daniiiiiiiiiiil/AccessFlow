# Архитектура AccessFlow

Документ описывает фактически реализованную архитектуру, а не концептуальную схему «на будущее». Все сервисы запускаются в `docker-compose.yml`; ERPNext остаётся системой учёта заявок.

## 1. Контекст и границы

```mermaid
flowchart TB
  Employee[Сотрудник / инициатор] -->|создаёт заявку| UI[React UI]
  UI -->|REST + JWT| GW[API Gateway]
  Manager[Руководитель] -->|Approve / Reject| TG[Telegram]
  TG <--> AP[Activepieces]
  AP -->|webhook / decide_access_request| ERP[ERPNext]
  ERP -->|webhook| AP
  AP -->|webhook| IS[Integration Service]
  GW -->|gRPC| RS[Request Service]
  GW -->|gRPC| IS
  RS -->|gRPC| IS
  RS --> PG[(PostgreSQL)]
  RS --> K[(Kafka)]
  IS --> PG
  IS --> K
  K --> RS
  K --> NS[Notification Service]
  NS -->|итоговый чек| TG
  ERP --- MariaDB[(MariaDB)]
  AP --- APPG[(PostgreSQL + pgvector)]
  AP --- APRedis[(Redis)]
  RS --- Redis[(Redis)]
```

**Что входит в систему:** заявка, маршрут согласования, уведомление, решение, история, read model, аудит интеграций, React UI.

**Что не входит:** фактическая выдача доступа в Jira/GitLab/1С. Процесс завершается фиксацией решения; выдача — отдельная интеграция с целевыми системами.

## 2. Компоненты и ответственность

### ERPNext

- Хранит DocType `Access Request`, `Access Service`, историю и окончательный статус.
- Проверяет права на серверной стороне в `decide_access_request`.
- Публикует webhooks:
  - в Activepieces — при `Pending` и отсутствии уведомления;
  - в Integration Service — при изменении заявки.
- Содержит API `create_access_request`, `get_access_request_for_flow`, `get_user_profile`, `claim...`, `release...`, `mark...`, `decide...`.
- Не вызывает Telegram и не принимает решение из UI. Единственный путь решения извне — подписанный server method.

### Activepieces

- Flow 1: принимает ERPNext webhook, проверяет токен, делает claim, отправляет Telegram-карточку с Inline Keyboard, фиксирует message id.
- Flow 2: принимает Telegram callback, проверяет `secret_token`, approver, message id, статус, вызывает `decide_access_request`, отвечает на callback и убирает клавиатуру.
- Не является системой учёта: после решения данные возвращаются в ERPNext.
- При недоступности ERPNext Flow 2 отправляет решение в durable fallback Integration Service.

### API Gateway

- Единая точка входа для React.
- Проверяет JWT, роли, rate limit, тело запроса.
- Проксирует REST в Request/Integration Service по gRPC.
- Хранит JWT denylist в Redis.
- Не хранит бизнес-состояние заявок.

### Request Service

- Read model заявок, пользователей и сервисов в PostgreSQL.
- Создание заявки: валидация → idempotency → gRPC Integration Service → проекция + outbox.
- Список, поиск, фильтры, пагинация, dashboard, analytics.
- Синхронизация из ERPNext (по кнопке, по Kafka-событию, раз в 2 минуты).
- Outbox publisher в Kafka.
- Публикует `access-request.created` и `access-request.status-changed`.
- Не принимает решений и не пишет финальный статус в ERPNext.

### Integration Service

- Единственный адаптер ERPNext REST.
- Аутентификация пользователя через Frappe login + профиль/роли через `get_user_profile`.
- Webhook ERPNext → проверка токена и HMAC → дедупликация по SHA-256 → событие в Kafka.
- Durable fallback решений: `POST /api/v1/fallback/decisions` → `decision_intents` → worker retry → ERPNext.
- Синхронизация справочника пользователей/сервисов.
- gRPC API для Gateway и Request Service.

### Notification Service

- Опционален для основного процесса; **не отправляет approval-карточки**.
- Consume `access-request.status-changed`: отправляет заявителю короткий итоговый чек, если у него заполнен Telegram ID.
- Consume `integration.failed`: алерты администратору (если задан `TELEGRAM_ADMIN_CHAT_ID`).
- Идемпотентность через `notification_attempts` + unique key; retry worker.
- Если токен не задан — работает в disabled-режиме и явно сообщает об этом в `/readyz`.

### React UI

- Вход по учётной записи ERPNext, JWT в sessionStorage.
- Dashboard, заявки, создание, детали, пользователи, аналитика.
- Не содержит кнопок Approve/Reject: решение только в Telegram.
- Все данные — из реального API; mock-данных нет.

## 3. Потоки

### 3.1. Создание заявки

```mermaid
sequenceDiagram
  autonumber
  participant UI as React UI
  participant GW as API Gateway
  participant RS as Request Service
  participant IS as Integration Service
  participant ERP as ERPNext
  participant DB as PostgreSQL

  UI->>GW: POST /api/v1/requests + Idempotency-Key
  GW->>RS: gRPC CreateAccessRequest
  RS->>DB: reserve idempotency key
  RS->>IS: gRPC CreateErpAccessRequest
  IS->>ERP: POST create_access_request
  ERP->>ERP: validate + insert Pending + history
  ERP-->>IS: request {id,status,...}
  IS-->>RS: ErpAccessRequest
  RS->>DB: upsert projection + outbox(created) in one tx
  RS->>DB: complete idempotency response
  RS-->>GW: response
  GW-->>UI: 201 {request}
```

ERPNext webhook на `after_insert` уходит в Activepieces. Повторный Idempotency-Key вернёт исходную заявку, а не создаст новую.

### 3.2. Уведомление и Approve/Reject

```mermaid
sequenceDiagram
  autonumber
  participant ERP as ERPNext
  participant AP as Activepieces Flow 1
  participant TG as Telegram
  participant F2 as Activepieces Flow 2
  participant DB as ERPNext DB

  ERP-->>AP: webhook {request_id, employee, services, ...}
  AP->>AP: validate X-Access-Webhook-Token
  AP->>ERP: claim_access_request_notification
  ERP-->>AP: claimed + chat_id
  AP->>TG: sendMessage + inline_keyboard
  TG-->>AP: message_id
  AP->>ERP: mark_access_request_notified
  TG-->>F2: callback_query {id, from, message, data}
  F2->>F2: validate secret_token + approver + message id
  F2->>ERP: get_access_request_for_flow
  ERP-->>F2: request {approver_telegram_id,status,...}
  F2->>ERP: decide_access_request
  ERP->>DB: row lock + verify + status Approved/Rejected + history
  ERP-->>F2: success/idempotent/already-decided
  F2->>TG: answerCallbackQuery + editMessageText
```

### 3.3. Синхронизация read model

1. ERPNext `on_update`/`after_insert` → `http://integration-service:8080/webhooks/erpnext`.
2. Integration Service проверяет токен и `X-Frappe-Webhook-Signature` (HMAC SHA-256), считает hash тела.
3. Повторный hash игнорируется (`integration_events.payload_hash unique`).
4. Публикуется `erp.access-request.changed`.
5. Request Service consume → `GetErpAccessRequest` → upsert projection + outbox.
6. Дополнительно работает reconciler каждые 2 минуты и начальная синхронизация.

### 3.4. Решение при недоступном ERPNext

1. Flow 2 вызывает `decide_access_request`; при сетевой/5xx ошибке — fallback.
2. `POST /api/v1/fallback/decisions` с `X-Access-Integration-Token`.
3. Integration Service сохраняет `decision_intents` (unique `callback_id`) и отвечает `202`.
4. Worker повторяет вызов ERPNext с exponential backoff до 12 попыток.
5. При успехе ERPNext обновляет заявку; webhook синхронизирует read model.
6. При окончательной ошибке публикуется `integration.failed`, администратор получает алерт.

## 4. REST API Gateway

Все защищённые endpoints требуют `Authorization: Bearer <JWT>`.

| Метод | Путь | Роли | Комментарий |
|---|---|---|---|
| POST | `/api/v1/auth/login` | public | ERPNext login → JWT |
| GET | `/api/v1/auth/me` | any | claims |
| POST | `/api/v1/auth/logout` | any | Redis denylist jti |
| GET | `/api/v1/requests` | any | scoped by role |
| POST | `/api/v1/requests` | Requester/Approver/Admin | `Idempotency-Key` |
| GET | `/api/v1/requests/{id}` | any with access | `?refresh=true` |
| POST | `/api/v1/requests/{id}/sync` | any with access | refresh one |
| POST | `/api/v1/requests/sync` | Admin | full sync |
| GET | `/api/v1/dashboard` | any | scoped stats |
| GET | `/api/v1/analytics` | any | `days=7..90` |
| GET | `/api/v1/users` | any auth | directory |
| GET | `/api/v1/services` | any auth | directory |
| GET | `/healthz`, `/readyz` | public | probes |

Ошибки имеют единый формат:

```json
{"error":{"code":"VALIDATION","message":"...","request_id":"..."}}
```

## 5. gRPC контракты

Пакет `access.v1`; каждый сервис, использующий gRPC, хранит собственные `proto/access/v1/access.proto` и сгенерированный `gen/access/v1` внутри своего модуля. Общего контрактного модуля и общих `internal`-пакетов нет.

- `RequestService`:
  - `CreateAccessRequest`, `GetAccessRequest`, `ListAccessRequests`
  - `SyncAccessRequest`, `SyncAll`
  - `GetDashboardStats`, `GetAnalytics`
  - `ListUsers`, `ListServices`, `Health`
- `IntegrationService`:
  - `Authenticate`, `CreateErpAccessRequest`, `GetErpAccessRequest`
  - `ListErpAccessRequests`, `ListErpUsers`, `ListErpServices`, `Health`

Каждый вызов имеет deadline (8–120 с). Внутренняя аутентификация — metadata `x-internal-token`; PostgreSQL/Kafka/ERPNext недоступны снаружи контура.

## 6. Kafka

| Topic | Producer | Consumer | Ключ | Payload |
|---|---|---|---|---|
| `accessflow.erp.access-request.changed` | Integration Service | Request Service | request_id | `{request_id,status,source}` |
| `accessflow.access-request.created` | Request Service outbox | audit/integration | request_id | заявка |
| `accessflow.access-request.status-changed` | Request Service outbox | Notification Service | request_id | заявка |
| `accessflow.integration.failed` | Integration/Request | Notification Service | request_id/event id | ошибка |

- Consumer groups: `request-service`, `notification-service`, `notification-service-alerts`.
- At-least-once, commit после успешной обработки; 3 попытки с backoff.
- Outbox: `outbox_events` с `dedupe_key` и `published_at`; publisher запускается каждую секунду, выдаёт события через `FOR UPDATE SKIP LOCKED` + lease `locked_until/locked_by`, публикует и фиксирует `published_at` только владелец lease.
- Отдельный DLQ-topic не вводится: ошибки фиксируются в `integration_events`/`decision_intents`/`notification_attempts`, а Request Service умеет восстанавливаться периодической сверкой.

## 7. PostgreSQL

Один инстанс `postgres:16-alpine`, но три отдельные логические БД: `accessflow_request` (request-service), `accessflow_integration` (integration-service), `accessflow_notification` (notification-service). Каждый сервис имеет собственный URL, миграции и repository. Справочник пользователей/сервисов в request DB — проекция, полученная через gRPC Integration Service; notification получает заявку из Kafka payload, а Telegram ID — через gRPC. Cross-database JOIN отсутствует.

Read model можно удалить и восстановить из ERPNext. ERPNext использует MariaDB и не делит схему с Go.

## 8. Redis

- Rate limit Gateway: fixed window по пользователю/IP, ключ `rl:<scope>:<identity>:<minute>`.
- JWT logout denylist: `jwt:denied:<jti>` с TTL до exp.
- Если Redis недоступен, Gateway логирует degraded и пропускает rate limit/denylist (availability choice); `/readyz` показывает деградацию.

## 9. Сетевая топология Docker

```text
host :80    frontend/nginx ── /api/ ── api-gateway:8080
host :8080  erpnext-frontend (nginx Frappe)
host :18081 ap-app (UI/API)
host :18082 api-gateway (debug)
host :55432 postgres (debug, 127.0.0.1)
host :16379 redis (debug)
host :19092 kafka (debug)
```

Внутренние имена: `erpnext-frontend`, `ap-app`, `postgres`, `redis`, `kafka`, `request-service`, `integration-service`.

## 10. Отказоустойчивость по компонентам

| Сбой | Поведение |
|---|---|
| ERPNext webhook не дошёл | reconciler Request Service + повторный webhook; claim TTL |
| Activepieces недоступен | ERPNext webhook retry 3 раза; заявка остаётся Pending, reconciliation |
| Telegram недоступен | Flow 1 release claim; webhook может повториться; claim TTL 300 с |
| Руководитель не нажал | заявка остаётся Pending; TTL кнопки 72 ч, затем `EXPIRED` |
| Callback повторён | ERPNext возвращает idempotent success по `callback_id`; Flow 2 не меняет статус |
| Два разных callback | row lock + статус Pending: первый выигрывает, второй получает 409 |
| Неверный пользователь | Flow 2 и ERPNext проверяют `approver_telegram_id` и `approver` |
| ERPNext недоступен при решении | fallback `decision_intents` + retry worker |
| Kafka недоступен | outbox не теряет событие; publisher повторяет |
| PostgreSQL недоступен | сервис не ready; Gateway возвращает 503 |
| Сервис перезапущен | outbox/idempotency/DB state; reconciler |
| Рассинхронизация | `SyncAccessRequest`, `SyncAll`, `?refresh=true`, webhook |

## 11. Осознанные упрощения

- Один Kafka-брокер KRaft, replication factor 1 — для demo/теста; production требует ≥3 брокеров.
- Горизонтальное масштабирование: outbox publisher использует `FOR UPDATE SKIP LOCKED` и fencing по `locked_by`, поэтому несколько экземпляров не публикуют одно событие одновременно. Kafka consumer at-least-once, обработчики идемпотентны.
- Nginx в контейнере frontend; TLS-терминация в production выносится на внешний reverse proxy.
- Notification Service опционален и не участвует в approval-пути.
