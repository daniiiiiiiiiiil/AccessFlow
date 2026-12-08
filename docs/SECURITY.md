# Безопасность

## 1. Модель угроз (кратко)

| Угроза | Защита |
|---|---|
| Подделка JWT | HS256, 32+ байта секрет, issuer/audience/exp, denylist jti |
| Кража пароля | пароль не сохраняется AccessFlow; проверяется ERPNext login; не логируется |
| Подделка webhook ERPNext | `X-Access-Webhook-Token` + `X-Frappe-Webhook-Signature` HMAC SHA-256 |
| Повтор webhook | `integration_events.payload_hash unique`, claim в ERPNext |
| Повторное нажатие кнопки | callback_id + row lock + статус Pending + idempotent replay |
| Чужой Telegram user | `approver_telegram_id` + `from.id` + `approver` в ERPNext |
| Старая кнопка | `telegram_message_id`, TTL `ACCESS_REQUEST_TTL_HOURS` |
| SQL injection | параметризованные запросы pgx; whitelist сортировки |
| Огромный body | `LimitBody(1–2 MB)`, `MaxBytesReader` |
| Brute force login | Redis rate limit 10/min/IP + общий API limit |
| Утечка секретов | `.env` в `.gitignore`, `.env.example` без значений, секреты только в окружении |
| Прямой обход прав | ERPNext `permission_query_conditions` + `has_permission` + server method checks |
| Подделка callback | Telegram `secret_token` (заголовок) + проверка в Flow 2 |
| SSRF | фиксированные URL сервисов; нет пользовательских URL в запросах |

## 2. JWT

- `POST /api/v1/auth/login` → ERPNext `/api/method/login` + `get_user_profile`.
- Gateway выпускает HS256 JWT:
  - `iss=accessflow`;
  - `aud=accessflow-ui`;
  - `sub` / `uid` — ERPNext user;
  - `roles` — роли ERPNext;
  - `jti`, `iat`, `nbf`, `exp` (по умолчанию 8 ч).
- Токен хранится в `sessionStorage` (не localStorage), передаётся `Authorization: Bearer`.
- Logout добавляет `jwt:denied:<jti>` в Redis с TTL до exp; middleware проверяет denylist.
- Если Redis недоступен, denylist деградирует (токен остаётся валидным до exp); это отражено в `/readyz` и логах.
- Пароль никогда не сохраняется и не логируется. ERPNext session cookie используется только на время login и не сохраняется.

## 3. Роли и права

Роли ERPNext:

- `Access Requester`
- `Access Approver`
- `Access Admin`
- `Access Integration`
- `System Manager` / `Administrator` — административный доступ.

Правила:

- Requester видит только `requester`/owner.
- Approver видит назначенные + свои.
- Admin видит все.
- Integration — служебный, API-методы; ему не нужны Desk-права.
- Серверный метод `decide_access_request` дополнительно проверяет:
  - роль `Access Integration`;
  - `X-Access-Integration-Token`;
  - `doc.approver == approver`;
  - `doc.approver_telegram_id == telegram_user_id`;
  - `doc.telegram_message_id == telegram_message_id` (если задан);
  - статус `Pending`;
  - TTL;
  - `callback_id` для идемпотентности.

`permissions.py` содержит `permission_query_conditions` и `has_permission` для строкового уровня. UI-скрытие кнопок не считается защитой.

## 4. Webhook ERPNext → Activepieces

- `X-Access-Webhook-Token` — случайный секрет, хранится в site config/`.env`, не в Git.
- `Content-Type: application/json` обязателен; без него Activepieces возвращает 415.
- Flow 1 проверяет токен до любых действий.
- `claim_access_request_notification` атомарно резервирует отправку на 300 с. Два webhook не могут отправить две карточки.
- `reply_markup` содержит только `callback_data`, без URL и секретов.
- `callback_data` ≤ 64 байт: `ar:<AR-ID>:A|R`.

## 5. Webhook ERPNext → Go Integration Service

- Тот же `X-Access-Webhook-Token`.
- HMAC `X-Frappe-Webhook-Signature` = base64(HMAC-SHA256(rawBody, secret)).
- Проверка выполняется до парсинга.
- `payload_hash` unique защищает от replay.
- Сервис возвращает 401 на неверный токен/подпись, 400 на кривой JSON, 503 при недоступности ERPNext (Frappe повторит 3 раза).

## 6. Telegram Callback

- Flow 2 проверяет `X-Telegram-Bot-Api-Secret-Token` против `TELEGRAM_WEBHOOK_SECRET`.
- `from.id` должен совпасть с `approver_telegram_id` заявки.
- `message.message_id` должен совпасть с сохранённым `telegram_message_id`.
- `message.chat.id` должен совпасть с `telegram_chat_id` (если задан).
- `data` строго `ar:<id>:A` или `ar:<id>:R`.
- Повторный `callback_id` → ERPNext отдаёт `200 {idempotent:true}`, Flow 2 не меняет статус; другой callback при финальном статусе → 409.
- TTL: `created_at + 72h` по умолчанию; просроченная кнопка → 410 `EXPIRED`.
- В сообщении нет секретов; токен бота не хранится в callback_data.

## 7. Секреты и конфигурация

- `.env` в `.gitignore`; в Git только `.env.example` с `CHANGE_ME`.
- Секреты передаются через environment; не печатаются в логи.
- `TELEGRAM_BOT_TOKEN` не попадает в Flow JSON в репозитории: в шаблонах placeholder, в рабочем экземпляре — input/секрет Activepieces.
- API key ERPNext и integration token — только в `.env`/site config.
- В production рекомендуется Docker secrets / vault, а не plain `.env`; текущая реализация — компромисс для demo.
- `.env.example` содержит все обязательные переменные; приложение падает с понятной ошибкой, если обязательные отсутствуют (кроме опционального Telegram token в Notification Service).

## 8. Rate limiting и таймауты

- Redis fixed window:
  - login: 10/мин на IP;
  - API: 120/мин на пользователя (настраивается).
- HTTP: `ReadHeaderTimeout 10s`, `ReadTimeout 30s`, `WriteTimeout 130s`.
- gRPC: deadline на каждый вызов; ERPNext client 20–30 с.
- Kafka consumer: 3 попытки, backoff; decision worker — 12 попыток с exponential backoff.
- PostgreSQL pool: max 12 соединений, healthcheck.

## 9. Валидация

- Gateway: JSON, unknown fields запрещены, тело ≤1 МБ.
- Domain: employee/approver/requester, approver ≠ requester, services 1–20, reason 5–2000, даты, длина комментария.
- ERPNext: повторная серверная валидация, роли, даты, активные сервисы, уникальность request_id/idempotency key.
- SQL: параметры, белый список `sort_by`.
- Telegram: длина callback_data, парсинг strict regex.

## 9.1. IDOR и административные endpoints

- `POST /api/v1/requests/{id}/sync` передаёт `viewer` и `roles` в Request Service; после чтения заявки из ERPNext выполняется `domain.CanView`. Чужую заявку нельзя синхронизировать/раскрыть, даже зная `requestID`.
- `GET /api/v1/users` закрыт `requireAdmin`; полный справочник с email/Telegram доступен только администратору.
- `GET /api/v1/directory/users` — отдельный минимальный справочник для формы создания: имя, роли, Telegram-признак; без email и служебных полей.

## 9.1.1. Управление пользователями

- `POST /api/v1/users` защищён `requireAdmin`; обычный пользователь получает 403.
- ERPNext `upsert_user` защищён integration token и разрешает только роли `Access Requester` / `Access Approver` / `Access Admin`.
- Пароль передаётся только по TLS, не логируется и не сохраняется в Go; для существующего пользователя пустой пароль означает «не менять».
- Начальный администратор создаётся bootstrap-скриптом из `ADMIN_EMAIL`/`ADMIN_PASSWORD`; `SEED_DEMO_DATA=false` не отключает его.

## 9.2. Изоляция баз данных

- `accessflow_request`, `accessflow_integration`, `accessflow_notification` — отдельные логические PostgreSQL-базы.
- Request Service не читает `users` из базы Integration Service: справочник синхронизируется через gRPC.
- Notification Service получает заявку из тела Kafka-события, а Telegram ID заявителя — через gRPC Integration Service.
- Cross-database JOIN и общий `DATABASE_URL` запрещены.

## 9.3. Outbox и Kafka

- Outbox-события выдаются пачкой через `FOR UPDATE SKIP LOCKED` и lease (`locked_until`, `locked_by`); два экземпляра сервиса не публикуют одно событие одновременно.
- Публикация считается успешной только после fencing-update по `locked_by`; при сбое lease освобождается и событие повторяется.
- Kafka consumer не коммитит offset, если handler упал и DLQ-публикация не удалась; сообщение будет доставлено повторно (at-least-once).
- Потребители идемпотентны по состоянию/уникальным ключам.

## 10. Логирование

- JSON-логи (`slog`), request_id, method/path/status/duration.
- Не логируются Authorization, токены, пароли, body целиком.
- Ошибки интеграций сохраняются в `integration_events`, `decision_intents`, `notification_attempts`.
- `X-Request-ID` возвращается клиенту для корреляции.

## 11. Что не реализовано / ограничения

- Нет mTLS между Go-сервисами; используется Docker network + shared internal token. Для production — mTLS/service mesh.
- Нет WAF и полноценного audit log всех HTTP-запросов; есть прикладной аудит.
- JWT в sessionStorage уязвим к XSS; CSP настроен на Nginx, но для production лучше httpOnly cookie + CSRF.
- `AP_EXECUTION_MODE=UNSANDBOXED` у Activepieces: код Flow доверенный; для production нужен sandbox/ограничение сети.
- Реальный Telegram E2E не проверен без токена/HTTPS; проверены secret/token/approver/TTL проверки на synthetic update.
- Пароли demo-пользователей задаются через `.env`; production должен использовать SSO/ERPNext password policy.
