# Бизнес-процесс согласования доступов

## 1. Участники

| Роль | Кто это | Что делает |
|---|---|---|
| Инициатор / заявитель | Сотрудник или руководитель | создаёт заявку, указывает сотрудника, сервисы, причину и срок |
| Руководитель (approver) | Назначенный пользователь ERPNext с ролью `Access Approver` | получает карточку в Telegram, нажимает Approve / Reject |
| Администратор | `Access Admin` / System Manager | управляет справочниками, пользователями, смотрит историю и статистику |
| Access Integration | Служебный аккаунт | создаёт заявки из Go и вызывает защищённые методы |
| Activepieces | Автоматизация | передаёт заявку в Telegram, принимает callback, возвращает решение |
| ERPNext | Система учёта | хранит заявку, проверяет полномочия, фиксирует окончательный статус |
| Go-сервисы | Backend | read model, API для UI, синхронизация, аудит, retry |

## 2. Основной сценарий (как на схеме)

```mermaid
sequenceDiagram
    autonumber
    participant R as Руководитель
    participant E as ERPNext
    participant A as Activepieces
    participant T as Telegram

    R->>E: создаёт заявку (Pending)
    E-->>A: webhook: id, сотрудник, сервисы, срок
    A->>T: сообщение с кнопками Approve / Reject
    T-->>A: callback_query (Approve или Reject)
    A->>E: decide_access_request
    E->>E: проверка прав, статуса, TTL, идемпотентности
    E->>E: обновление ТОЙ ЖЕ заявки + history
    E-->>A: success / already_decided / expired
    A->>T: answerCallbackQuery + редактирование сообщения
```

Ключевые инварианты:

1. `request_id` не меняется от создания до решения.
2. Решение обновляет существующий документ ERPNext, а не создаёт новый.
3. Повторный callback не создаёт второе решение.
4. Проверка approver выполняется дважды: в Activepieces и в ERPNext.
5. В UI нет кнопок Approve/Reject — только Telegram.

## 3. Пошаговое описание

### Шаг 1. Создание заявки

Инициатор открывает `/requests/new` и заполняет:

- сотрудник (`employee`);
- руководитель (`approver`);
- сервисы (Jira, GitLab, почта, 1С, тестовый стенд, VPN);
- причина (5–2000 символов);
- дата начала и окончания.

UI отправляет `POST /api/v1/requests` с заголовком `Idempotency-Key`. API Gateway проверяет JWT и роль, Request Service валидирует данные и вызывает Integration Service. Integration Service вызывает ERPNext server method `create_access_request`.

ERPNext:

- проверяет обязательные поля, даты, approver ≠ requester, роли approver, активность сервисов;
- генерирует `AR-YYYY-NNNNN`;
- ставит `Pending`;
- добавляет запись в историю;
- сохраняет `approver_telegram_id` из профиля User;
- фиксирует `client_idempotency_key` (unique).

Если `Idempotency-Key` повторяется, возвращается исходная заявка. Если approver не имеет Telegram ID, заявка всё равно создаётся, но UI/Flow явно сообщает, что уведомление невозможно; это лучше, чем терять заявку.

### Шаг 2. Webhook в Activepieces

ERPNext Webhook `Access Request to Activepieces (insert)` срабатывает на `after_insert` при условии:

```text
doc.status == "Pending" and not doc.notification_sent_at
```

Он отправляет JSON с `Content-Type: application/json` и заголовком `X-Access-Webhook-Token`. Второй webhook на `on_update` покрывает случай, когда заявка была создана Draft и отправлена позже.

Flow 1:

1. Проверяет токен.
2. Проверяет `request_id`.
3. Вызывает `claim_access_request_notification` с уникальным `claim_id` и TTL 300 с.
4. Если claim не получен (`ALREADY_SENT`, `IN_PROGRESS`, `NO_TELEGRAM`) — завершается без отправки.
5. Формирует текст: номер, сотрудник, инициатор, руководитель, сервисы, причина, срок.
6. Отправляет `sendMessage` с `inline_keyboard`:
   - `✅ Согласовать` → `callback_data = ar:<request_id>:A`
   - `❌ Отклонить` → `callback_data = ar:<request_id>:R`
7. Получает `message_id`, вызывает `mark_access_request_notified` с `claim_id`, `telegram_message_id`, `telegram_chat_id`.
8. При ошибке Telegram вызывает `release_access_request_notification`, чтобы заявку можно было отправить повторно.

Claim защищает от двух одновременных доставок webhook: только один Flow получает право отправки.

### Шаг 3. Решение руководителя

Руководитель нажимает кнопку. Telegram отправляет `callback_query` на webhook Flow 2:

```json
{
  "update_id": 1001,
  "callback_query": {
    "id": "cb-...",
    "from": {"id": 100000001},
    "message": {"message_id": 900001, "chat": {"id": 100000001}, "text": "..."},
    "data": "ar:AR-2026-00004:A"
  }
}
```

Flow 2:

1. Проверяет `X-Telegram-Bot-Api-Secret-Token` (secret, установленный при `setWebhook`).
2. Извлекает `request_id` и решение.
3. Запрашивает заявку через `get_access_request_for_flow`.
4. Проверяет:
   - заявка существует;
   - `approver_telegram_id` совпадает с `from.id`;
   - `telegram_message_id` совпадает с `message.message_id`;
   - `telegram_chat_id` не противоречит;
   - статус `Pending`.
5. Вызывает `decide_access_request` с `approver`, `telegram_user_id`, `telegram_message_id`, `telegram_chat_id`, `callback_id`, `comment`.
6. На success: `answerCallbackQuery`, `editMessageText` с результатом (убирает клавиатуру).
7. На 403/409/410/422: отвечает понятным текстом, убирает клавиатуру.
8. На сетевую/5xx ошибку ERPNext: отправляет решение в fallback Integration Service.

### Шаг 4. Серверная проверка в ERPNext

`decide_access_request`:

- требует роль `Access Integration` и заголовок `X-Access-Integration-Token`;
- валидирует `decision ∈ {approve, reject}`, `callback_id`, длину комментария;
- берёт строку `SELECT ... FOR UPDATE` (защита от гонки);
- если статус уже финальный:
  - тот же `callback_id` → `200 {idempotent:true}`;
  - другой callback → `409 ALREADY_DECIDED`;
- проверяет `status == Pending`;
- проверяет `approver` и `approver_telegram_id` / `telegram_message_id` / `telegram_chat_id`;
- проверяет TTL (`created_at + ACCESS_REQUEST_TTL_HOURS`, по умолчанию 72 ч);
- ставит `Approved` или `Rejected`;
- сохраняет `decision_by`, `decision_source=Telegram`, `telegram_user_id`, `decision_callback_id`, дату, комментарий;
- добавляет запись в `history`;
- коммитит.

Метод не использует прямой `UPDATE` в обход Frappe: документ сохраняется через `doc.save(ignore_permissions=True)` с флагом `access_decision`, а `validate`-хук запрещает любую смену статуса без этого флага.

### Шаг 5. Обновление read model и уведомление

После сохранения ERPNext вызывает webhook в Integration Service. Тот публикует `erp.access-request.changed`, Request Service обновляет проекцию. Notification Service получает `access-request.status-changed` и отправляет заявителю короткий итоговый чек (если Telegram ID заполнен). Это **не** дублирует approval-карточку Activepieces.

## 4. Статусы и переходы

```text
Draft ──submit──► Pending ──approve──► Approved
                    │
                    └──reject───────► Rejected
```

- `Draft` — создан в Desk, ещё не отправлен.
- `Pending` — создан через API/Flow или отправлен из Draft.
- `Approved` / `Rejected` — терминальные, изменить нельзя.
- Повторное открытие/создание новой заявки с тем же request_id невозможно.
- `Draft → Approved` и `Rejected → Pending` запрещены.

## 5. Роли и видимость

| Роль | Список | Детали | Решение |
|---|---|---|---|
| Access Requester | только свои (`requester`/owner) | свои | нет |
| Access Approver | назначенные + свои | назначенные + свои | только в Telegram, только Pending |
| Access Admin | все | все | нет UI-кнопок; аудит |
| Access Integration | служебный доступ | через API | вызов метода от имени подтверждённого approver |

Права ERPNext реализованы двумя механизмами: role permissions + `permission_query_conditions`/`has_permission` в `permissions.py`. Go дополнительно проверяет `viewer`/`roles` при чтении.

## 6. Нестандартные ситуации

| Ситуация | Что происходит |
|---|---|
| Webhook доставлен дважды | Flow 1 claim не даёт отправить второе сообщение; ERPNext webhook hash дедуплицирует Go-событие |
| Руководитель нажал две кнопки | row lock + Pending: одно решение, второе получает 409 |
| Callback повторён | тот же `callback_id` → idempotent success; статус не меняется |
| Нажал не тот пользователь | Flow 2 и ERPNext возвращают 403, статус не меняется |
| Кнопка просрочена | `410 EXPIRED`; клавиатура убирается |
| ERPNext лежит | Flow 2 → fallback `decision_intents` → retry worker |
| Telegram лежит | Flow 1 release claim; webhook/периодическая сверка может повторить |
| Kafka лежит | outbox хранит событие, publisher повторяет |
| PostgreSQL лежит | сервис не ready, Gateway 503; ERPNext остаётся источником истины |
| Сервис перезапущен | idempotency/outbox/decision_intents в БД; reconciler |
| Заявка уже решена, а сообщение осталось | callback отклоняется 409; сообщение редактируется, кнопки убираются |

## 7. Что видит пользователь

- В UI — аккуратный статус, история, причина, сервисы, решение.
- В Telegram — карточка с кнопками; после решения кнопки исчезают, появляется текст решения.
- В ERPNext — исходная заявка со статусом, решением, Telegram-идентификаторами и историей.
- В аудите PostgreSQL — `integration_events`, `request_events`, `notification_attempts`, `decision_intents`.

## 8. Границы ответственности

| Вопрос | Ответ |
|---|---|
| Кто источник истины? | ERPNext |
| Кто отправляет approval-карточку? | Activepieces |
| Кто может принять решение? | Только назначенный approver через Telegram callback, проверенный дважды |
| Кто меняет статус? | Только `decide_access_request` в ERPNext |
| Кто хранит read model? | Request Service в PostgreSQL |
| Кто ретраит решение при падении ERPNext? | Integration Service fallback-worker |
| Кто отправляет итоговый чек? | Notification Service (опционально) |
