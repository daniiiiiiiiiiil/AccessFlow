# PostgreSQL: схема и решения

PostgreSQL используется **только Go-сервисами**. ERPNext остаётся в MariaDB и является источником истины. Каждый сервис, которому нужна БД, имеет **свою логическую базу PostgreSQL**; прямых cross-database JOIN нет.

| База | Владелец | Назначение |
|---|---|---|
| `accessflow_request` | request-service | заявки, read model, пользователи/сервисы (проекция), outbox, idempotency |
| `accessflow_integration` | integration-service | integration events, decision intents, directory users/services |
| `accessflow_notification` | notification-service | notification attempts |

`accessflow_request` получает справочник пользователей/сервисов через gRPC Integration Service. Notification получает заявку из тела Kafka-события, а Telegram ID заявителя — через gRPC `ListErpUsers`. Это исключает чтение чужой БД.

## 1. ER-диаграмма

```mermaid
erDiagram
    USERS ||--o{ ACCESS_REQUESTS : requester
    USERS ||--o{ ACCESS_REQUESTS : approver
    ACCESS_REQUESTS ||--o{ ACCESS_REQUEST_SERVICES : has
    ACCESS_SERVICES ||--o{ ACCESS_REQUEST_SERVICES : referenced_by
    ACCESS_REQUESTS ||--o{ REQUEST_EVENTS : audit
    ACCESS_REQUESTS ||--o{ NOTIFICATION_ATTEMPTS : notifies
    ACCESS_REQUESTS ||--o{ DECISION_INTENTS : fallback
    IDEMPOTENCY_KEYS
    OUTBOX_EVENTS
    INTEGRATION_EVENTS
```

## 2. Таблицы

### `users`

Кэш профилей ERPNext, нужный для UI, выбора approver и уведомлений.

| Поле | Тип | Ограничения | Назначение |
|---|---|---|---|
| `name` | text | PK | имя пользователя ERPNext (email) |
| `email` | text | not null, unique | email |
| `full_name` | text | not null, default '' | отображаемое имя |
| `enabled` | boolean | not null | активен ли пользователь |
| `roles` | text[] | not null, default '{}' | роли ERPNext |
| `telegram_user_id` | text | null | числовой Telegram ID |
| `telegram_chat_id` | text | null | chat id |
| `synced_at` | timestamptz | not null | время синхронизации |

Индекс: `GIN(roles)` для фильтра по роли.

### `access_services`

Справочник сервисов, синхронизируется из DocType `Access Service`.

| Поле | Тип | Ограничения |
|---|---|---|
| `code` | text | PK |
| `name` | text | not null |
| `category` | text | not null |
| `active` | boolean | not null |
| `synced_at` | timestamptz | not null |

### `access_requests`

Read model заявки. **Не является** вторым источником истины: любое расхождение исправляется синхронизацией из ERPNext.

| Поле | Тип | Ограничения/индекс | Назначение |
|---|---|---|---|
| `id` | text | PK | ERPNext docname = request_id |
| `request_id` | text | not null, unique | публичный неизменяемый ID |
| `employee` | text | not null | сотрудник |
| `employee_name` | text | not null | имя |
| `requester` | text | not null | инициатор |
| `requester_name` | text | not null | имя |
| `approver` | text | not null | руководитель |
| `approver_name` | text | not null | имя |
| `reason` | text | not null | причина |
| `start_date` | date | not null | начало |
| `end_date` | date | not null | окончание |
| `status` | text | check Draft/Pending/Approved/Rejected | статус |
| `created_at` | timestamptz | not null | создание |
| `approved_at` | timestamptz | null | согласование |
| `rejected_at` | timestamptz | null | отклонение |
| `decision_comment` | text | not null default '' | комментарий |
| `decision_by` | text | not null default '' | кто решил |
| `decision_source` | text | not null default '' | Telegram |
| `telegram_message_id` | text | not null default '' | id сообщения |
| `telegram_chat_id` | text | not null default '' | chat id |
| `approver_telegram_id` | text | not null default '' | ID руководителя |
| `notification_sent_at` | timestamptz | null | когда отправлено |
| `history` | jsonb | not null default '[]' | история из ERPNext |
| `erp_updated_at` | timestamptz | not null | `modified` ERPNext |
| `synced_at` | timestamptz | not null | последняя синхронизация |
| `last_event_status` | text | not null default '' | служебное состояние |

Индексы:

- `(status, created_at DESC)` — список и dashboard;
- `(approver, created_at DESC)`, `(requester, created_at DESC)`, `(employee)` — ролевые фильтры;
- `(created_at DESC)` — сортировка;
- GIN trigram по `request_id`, `reason`, `employee_name` — ILIKE-поиск.

### `access_request_services`

Связь many-to-many, упрощённая до строк заявки.

| Поле | Тип | Ограничения |
|---|---|---|
| `request_id` | text | FK → access_requests(id) ON DELETE CASCADE |
| `service_code` | text | not null |
| `service_name` | text | not null default '' |

PK `(request_id, service_code)`. Индекс `service_code` для аналитики.

### `request_events`

Append-only журнал локальных действий (sync, full_sync, ошибки проекции). Не заменяет историю ERPNext.

### `integration_events`

Журнал входящих webhook и фоновых операций.

| Поле | Тип | Ограничения |
|---|---|---|
| `id` | uuid | PK |
| `source` | text | not null |
| `event_type` | text | not null |
| `external_id` | text | not null |
| `payload_hash` | text | not null, **unique** |
| `payload` | jsonb | not null |
| `status` | text | received/processed/ignored/failed |
| `attempts` | int | not null |
| `last_error` | text | not null |
| `received_at` | timestamptz | not null |
| `processed_at` | timestamptz | null |

Unique `payload_hash` — дедупликация повторной доставки webhook.

### `notification_attempts`

Идемпотентная отправка итоговых сообщений Notification Service.

| Поле | Тип | Ограничения |
|---|---|---|
| `id` | uuid | PK |
| `request_id` | text | not null |
| `kind` | text | status_receipt/admin_alert |
| `recipient` | text | not null |
| `status` | text | pending/sent/failed/skipped |
| `attempts` | int | not null |
| `last_error` | text | not null |
| `payload` | jsonb | not null |
| `created_at` | timestamptz | not null |
| `sent_at` | timestamptz | null |

Unique `(request_id, kind, recipient)` — не отправлять один и тот же чек дважды.

### `idempotency_keys`

Защита `POST /requests` от двойного создания при timeout/retry.

| Поле | Тип | Ограничения |
|---|---|---|
| `scope` | text | PK part |
| `key` | text | PK part |
| `request_hash` | text | not null |
| `status` | text | in_progress/completed/failed |
| `response` | jsonb | null |
| `created_at` | timestamptz | not null |
| `expires_at` | timestamptz | not null (24h) |

PK `(scope, key)`. Тот же ключ с другим payload → `409`. `failed` можно повторить; `in_progress` возвращает `409/Aborted`.

### `outbox_events`

Гарантированная публикация доменных событий в Kafka.

| Поле | Тип | Ограничения |
|---|---|---|
| `id` | uuid | PK |
| `aggregate_type` | text | not null |
| `aggregate_id` | text | not null |
| `event_type` | text | not null |
| `dedupe_key` | text | not null, **unique** |
| `payload` | jsonb | not null |
| `created_at` | timestamptz | not null |
| `published_at` | timestamptz | null |
| `attempts` | int | not null |
| `last_error` | text | not null |

Индекс `(created_at) WHERE published_at IS NULL`. Publisher работает каждую секунду, помечает `published_at`; сбой Kafka не теряет событие.

### `decision_intents`

Durable fallback на случай, когда Activepieces не смог вызвать ERPNext.

| Поле | Тип | Ограничения |
|---|---|---|
| `id` | uuid | PK |
| `request_id` | text | not null |
| `decision` | text | approve/reject |
| `approver` | text | not null |
| `telegram_user_id` | text | not null |
| `telegram_message_id` | text | not null |
| `telegram_chat_id` | text | not null |
| `callback_id` | text | not null, **unique** |
| `comment` | text | not null |
| `status` | text | pending/processing/applied/failed |
| `attempts` | int | not null |
| `next_attempt_at` | timestamptz | not null |
| `last_error` | text | not null |
| `payload` | jsonb | not null |
| `created_at/updated_at` | timestamptz | not null |

Worker Integration Service забирает до 20 intents с `FOR UPDATE SKIP LOCKED`, повторяет `decide_access_request` с backoff до 12 попыток. Это защищает решение от временной недоступности ERPNext.

## 3. Транзакции и целостность

- `UpsertRequest` выполняет upsert заявки, replace сервисов и вставку outbox **в одной транзакции**.
- `decide_access_request` использует `SELECT ... FOR UPDATE` в ERPNext MariaDB; PostgreSQL read model обновляется позже.
- `idempotency` и `decision_intents` имеют unique-ключи; повторный запрос не создаёт дубль.
- `integration_events.payload_hash` unique — повтор webhook отбрасывается.
- `outbox_events.dedupe_key` unique — повторная проекция не публикует второе событие.

## 4. Восстановление

1. Удалить read model (кроме технических таблиц) → `POST /api/v1/requests/sync` или рестарт Request Service.
2. Пропущенный webhook → reconciler каждые 2 минуты + `SyncAll`.
3. Потерянное событие Kafka → outbox + повторная публикация.
4. Зависший claim → TTL 300 с в ERPNext; повторный webhook/Flow.
5. Зависший decision intent → worker `next_attempt_at`; после 12 попыток `failed` + `integration.failed`.

## 5. Почему не дублируем ERPNext

- В PostgreSQL нет паролей, DocType-полей, прав и workflow ERPNext.
- `access_requests` — проекция для быстрых выборок и UI; она не принимает решений.
- История хранится в ERPNext; `history` в read model — копия для UI, а `request_events` — локальный аудит.
- Если PostgreSQL полностью потерян, ERPNext продолжает работать; read model восстанавливается.

## 6. Миграции

`backend/<service>/migrations/sql/*.sql`; каждый DB-сервис имеет собственный embed-runner и применяет миграции при старте под advisory lock `721337401`. Отдельного общего `migrate`-контейнера больше нет. Request Service дополнительно применяет `0002_outbox_leases.sql` (lease-колонки outbox).
