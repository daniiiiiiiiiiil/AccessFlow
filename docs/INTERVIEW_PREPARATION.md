# Подготовка к техническому собеседованию

Ниже — ответы по фактически реализованному проекту. Где функциональность не проверена (реальный Telegram, Kafka disaster recovery), это сказано прямо.

---

## Бизнес-процессы

### 1. Что такое ERP?

1. **Просто.** ERP — единая система учёта ресурсов компании: сотрудники, заявки, финансы, закупки, проекты. Вместо десяти таблиц в разных отделах — один контур с правами и историей.
2. **Технически.** ERP — транзакционная система с общей моделью данных, ролями, workflow и отчётностью. В нашем проекте ERPNext хранит заявки, права и историю; Go-сервисы — только быстрый read model.
3. **Пример.** `Access Request` в ERPNext — не просто запись, а документ с владельцем, статусом, историей и правами. Go не создаёт вторую заявку, а проецирует её.
4. **Доп. вопрос.** Почему не хранить всё в PostgreSQL Go?
5. **Ответ.** Потерялись бы ERP-права, workflow, аудит и единый источник истины; появилась бы вторая ERP.

### 2. Зачем нужен ERPNext, если есть Telegram?

1. **Просто.** Telegram — интерфейс руководителя, а не система учёта. Заявка должна жить там, где есть права, история и отчёты.
2. **Технически.** ERPNext — source of truth; Telegram — только канал принятия решения. Решение возвращается в ERPNext server method.
3. **Пример.** `AR-2026-00004` существует в ERPNext; Telegram-сообщение лишь ссылается на неё через callback_data.
4. **Доп. вопрос.** Что будет, если Telegram удалит сообщение?
5. **Ответ.** Заявка останется Pending; её можно найти в ERPNext/UI, а кнопка просто перестанет работать.

### 3. Что такое Activepieces?

1. **Просто.** Это self-hosted автоматизатор: «webhook → шаги → Telegram → HTTP».
2. **Технически.** Flow-движок с триггерами, действиями, Code steps, публикацией версий и worker'ами.
3. **Пример.** Flow 1 принимает webhook ERPNext, делает claim, отправляет `sendMessage`; Flow 2 принимает callback и вызывает `decide_access_request`.
4. **Доп. вопрос.** Почему не n8n?
5. **Ответ.** ТЗ допускает Activepieces; выбран он, чтобы показать именно требуемый стек. n8n не хуже технически.

### 4. Где источник истины?

1. **Просто.** В ERPNext.
2. **Технически.** Все записи создаются/меняются в ERPNext; PostgreSQL хранит проекцию, журналы, outbox и idempotency. При рассинхроне проекция перезаписывается из ERPNext.
3. **Пример.** `access_requests` можно удалить; `SyncAll` восстановит её из ERPNext.
4. **Доп. вопрос.** А если ERPNext недоступен?
5. **Ответ.** UI показывает последнюю проекцию с `last_synced_at`; решения сохраняются в `decision_intents` и ретраятся.

### 5. Как работает процесс согласования?

1. **Просто.** Инициатор создаёт заявку → ERPNext Pending → Activepieces → Telegram → кнопка → Activepieces → ERPNext → Approved/Rejected.
2. **Технически.** `create_access_request` → webhook → Flow 1 claim/send/mark → callback → Flow 2 validation → `decide_access_request` → row lock/history → webhook → read model.
3. **Пример.** AR-2026-00007: claim → mock sendMessage → callback → Approved.
4. **Доп. вопрос.** Где может потеряться заявка?
5. **Ответ.** Webhook не дошёл → reconciler; Telegram упал → release claim; ERPNext упал → durable fallback; Kafka упала → outbox.

---

## Backend

### 6. Почему Go?

1. **Просто.** Быстрый, простой деплой, отличные gRPC/Kafka клиенты.
2. **Технически.** Статический бинарник, низкий overhead, хорошая конкурентность, строгая типизация.
3. **Пример.** Один Dockerfile собирает 5 бинарников; runtime — alpine ~15 МБ.
4. **Доп. вопрос.** Почему не Python?
5. **Ответ.** Python хорош для ERPNext, но мастер-ТЗ требует Go для собственных сервисов; Go лучше для gRPC/consumer'ов.

### 7. Почему микросервисы, а не монолит?

1. **Просто.** Разные ответственности: вход, заявки, интеграции, уведомления.
2. **Технически.** Gateway изолирует auth/rate limit; Integration — единственный адаптер ERPNext; Request — read model; Notification — побочные уведомления.
3. **Пример.** ERPNext-клиент меняется только в Integration Service, UI не знает об этом.
4. **Доп. вопрос.** Не overengineering ли это?
5. **Ответ.** Для demo — да, можно было монолит; но ТЗ требует gRPC/сервисы. Мы не добавили Analytics-сервис и не стали дробить дальше.

### 8. Почему gRPC?

1. **Просто.** Быстрый типизированный контракт между сервисами.
2. **Технически.** Protobuf, HTTP/2, коды ошибок, deadlines, metadata; контракт версионируется.
3. **Пример.** Gateway → `CreateAccessRequest`; Request Service → Integration Service.
4. **Доп. вопрос.** Почему не REST внутренне?
5. **Ответ.** REST тоже возможен; gRPC даёт строгую схему и меньший overhead, плюс это требование ТЗ.

### 9. Почему Kafka?

1. **Просто.** Чтобы события не терялись и сервисы не зависели друг от друга.
2. **Технически.** Асинхронный лог, consumer groups, at-least-once, outbox.
3. **Пример.** ERPNext изменился → Integration публикует `erp.access-request.changed` → Request обновляет проекцию; Notification получает `status-changed`.
4. **Доп. вопрос.** Чем Kafka отличается от gRPC?
5. **Ответ.** gRPC — синхронный request/response; Kafka — асинхронный журнал событий с буферизацией и replay.

### 10. Для чего API Gateway?

1. **Просто.** Одна дверь для UI: auth, права, лимиты, ошибки.
2. **Технически.** JWT middleware, RBAC, CORS, rate limit, gRPC-клиенты, единый error envelope.
3. **Пример.** `/api/v1/requests` проверяет JWT и передаёт viewer/roles в Request Service.
4. **Доп. вопрос.** Почему не дать UI напрямую gRPC?
5. **Ответ.** Браузеру неудобен gRPC/HTTP2 и внутренние адреса; Gateway скрывает топологию.

### 11. Как устроен Request Service?

1. **Просто.** Хранит быстрый список заявок и статистику.
2. **Технически.** PostgreSQL read model, upsert + outbox в одной транзакции, gRPC, consumer Kafka, reconciler.
3. **Пример.** `Create` → Integration create → upsert projection → outbox `access-request.created`.
4. **Доп. вопрос.** Что если БД упала после ERPNext create?
5. **Ответ.** Idempotency key уже completed в ERPNext; повторный вызов вернёт заявку; проекция восстановится синхронизацией.

### 12. Как работает Integration Service?

1. **Просто.** Это адаптер к ERPNext и приёмник webhook.
2. **Технически.** REST-клиент с retry/timeout, HMAC, дедупликация, gRPC, `decision_intents` worker.
3. **Пример.** Webhook ERPNext → hash → `integration_events` unique → Kafka; fallback decision → retry `decide_access_request`.
4. **Доп. вопрос.** Почему не вызывать ERPNext из Request Service?
5. **Ответ.** Один адаптер, одна политика retry/auth, проще менять и тестировать.

### 13. Как обеспечивается согласованность данных?

1. **Просто.** ERPNext — истина, остальное — проекция и журналы.
2. **Технически.** Идемпотентные ключи, транзакции, outbox, webhook + reconciler, row locks в ERPNext.
3. **Пример.** `UpsertRequest` пишет заявку, сервисы и outbox одной транзакцией.
4. **Доп. вопрос.** Гарантируется ли exactly-once?
5. **Ответ.** Нет. Гарантия at-least-once + идемпотентность; это честнее, чем обещать exactly-once.

---

## ERPNext

### 14. Что такое DocType?

1. **Просто.** Описание таблицы и формы в Frappe.
2. **Технически.** JSON-схема полей + Python-контроллер; Frappe генерирует таблицу, REST, права, формы.
3. **Пример.** `Access Request` с полями request_id, employee, approver, services, status, history.
4. **Доп. вопрос.** Где хранится логика?
5. **Ответ.** В контроллере `access_request.py` и server methods; JSON — схема.

### 15. Как создаётся заявка?

1. **Просто.** Через `create_access_request` в ERPNext.
2. **Технически.** Integration Service вызывает whitelisted method; проверяются поля/роли, ставится Pending, пишется history, commit.
3. **Пример.** `POST /api/method/...create_access_request` с `idempotency_key`.
4. **Доп. вопрос.** Можно ли создать напрямую через REST resource?
5. **Ответ.** Технически да, но статус/права проверяются в методе; UI/Go идут через метод.

### 16. Как работают роли?

1. **Просто.** Роли ERPNext дают базовые права, а hooks ограничивают строки.
2. **Технически.** Role permissions + `permission_query_conditions` + `has_permission`; server method дополнительно проверяет approver.
3. **Пример.** Approver видит `approver = user` или `requester = user`; чужую заявку — нет.
4. **Доп. вопрос.** Можно ли обойти права через API?
5. **Ответ.** `decide_access_request` проверяет роль integration, approver, Telegram identity и статус; прямое изменение статуса запрещено validate-хуком.

### 17. Как работает Workflow?

1. **Просто.** У нас статусная модель Draft→Pending→Approved/Rejected, а не отдельный Frappe Workflow.
2. **Технически.** `validate` + флаги `access_submit`/`access_decision`; решение приходит из Telegram.
3. **Пример.** Обычный пользователь не может сохранить Approved; только метод с флагом.
4. **Доп. вопрос.** Почему не включили стандартный Frappe Workflow?
5. **Ответ.** Он создал бы второй путь смены статуса через Desk в обход Telegram-проверок. Это осознанное отклонение, описано в ADR-011.

### 18. Как реализован Webhook?

1. **Просто.** ERPNext при сохранении заявки отправляет JSON в Activepieces/Go.
2. **Технически.** Webhook DocType с condition, JSON headers, `Content-Type`, token/HMAC, 3 retry; логирование в Webhook Request Log.
3. **Пример.** `doc.status=="Pending" and not doc.notification_sent_at` → Flow 1.
4. **Доп. вопрос.** Что если webhook продублируется?
5. **Ответ.** Flow claim + `integration_events.payload_hash unique`.

### 19. Как работает decide_access_request?

1. **Просто.** Проверяет, что это тот руководитель, заявка Pending и кнопка не устарела, затем меняет статус.
2. **Технически.** `_require_integration`, `SELECT FOR UPDATE`, проверки approver/telegram/message/chat/TTL, `callback_id`, history, save с флагом.
3. **Пример.** AR-2026-00004 → Approved; повтор того же callback → idempotent success.
4. **Доп. вопрос.** Почему не сделать это в Activepieces?
5. **Ответ.** Activepieces — недоверенный внешний контур; полномочия должны проверяться в ERPNext.

---

## Telegram и Activepieces

### 20. Как устроен Flow?

1. **Просто.** Webhook trigger + Code step.
2. **Технически.** `@activepieces/piece-webhook` catch_webhook; Code step получает `trigger.output` (body/headers), вызывает ERPNext/Telegram через `fetch`.
3. **Пример.** Flow 1: claim → sendMessage → mark. Flow 2: validate → decide → answer/edit.
4. **Доп. вопрос.** Почему Code, а не Telegram piece?
5. **Ответ.** В self-hosted 0.94 каталог pieces зависит от cloud registry; Code+webhook воспроизводимее, но Telegram API вызывается реально.

### 21. Как отправляется сообщение?

1. **Просто.** `sendMessage` с текстом и `inline_keyboard`.
2. **Технически.** POST `https://api.telegram.org/bot<token>/sendMessage`, body `chat_id`, `text`, `reply_markup`.
3. **Пример.** Две кнопки с `callback_data=ar:AR-2026-00007:A|R`.
4. **Доп. вопрос.** Что если Telegram вернул 429?
5. **Ответ.** Flow завершится ошибкой; claim release; повторный webhook/реконсиляция. В production можно добавить retry-after.

### 22. Как работают Inline Keyboard?

1. **Просто.** Кнопки привязаны к сообщению, нажатие приходит как callback.
2. **Технически.** `reply_markup.inline_keyboard[][]`, `callback_data` ≤64 байт.
3. **Пример.** `ar:AR-2026-00004:A`.
4. **Доп. вопрос.** Можно ли подделать callback?
5. **Ответ.** Telegram secret token + проверка from/message/chat + ERPNext проверки.

### 23. Как обрабатывается Callback Query?

1. **Просто.** Flow 2 получает update, проверяет пользователя и вызывает ERPNext.
2. **Технически.** secret header, regex data, get request, approver/message/status checks, decide, answerCallbackQuery, editMessage.
3. **Пример.** AR-2026-00005 Reject.
4. **Доп. вопрос.** Что если callback пришёл дважды?
5. **Ответ.** Flow видит финальный статус и не вызывает decide; ERPNext тоже идемпотентен по callback_id.

### 24. Как проверяются права руководителя?

1. **Просто.** Сверяем Telegram ID с назначенным approver.
2. **Технически.** Flow 2: `from.id == approver_telegram_id`; ERPNext: `approver`, `approver_telegram_id`, `telegram_message_id/chat_id`.
3. **Пример.** from=999999 по AR-00007 → отказ, статус Pending.
4. **Доп. вопрос.** Достаточно ли проверки в Flow?
5. **Ответ.** Нет; ERPNext повторяет её, потому что Flow — внешний контур.

---

## Надёжность

### 25. Что такое Idempotency?

1. **Просто.** Повторный запрос не создаёт второй результат.
2. **Технически.** Idempotency-Key + unique constraint + сохранённый response; callback_id + row lock.
3. **Пример.** Двойной клик «Создать» → одна заявка.
4. **Доп. вопрос.** Где хранится ключ?
5. **Ответ.** `idempotency_keys` в PostgreSQL и `client_idempotency_key` в ERPNext; TTL 24 ч.

### 26. Как работает Retry?

1. **Просто.** При временной ошибке повторяем с паузой.
2. **Технически.** ERPNext client: 3 попытки/backoff для GET/idempotent; decision worker: 12 попыток, exponential backoff до 15 мин; Kafka consumer: 3.
3. **Пример.** ERPNext 503 при decide → intent → повтор.
4. **Доп. вопрос.** Почему не retry create вслепую?
5. **Ответ.** Можно создать дубль; create защищён idempotency key, но клиент не ретраит без него.

### 27. Что произойдёт при повторном событии?

1. **Просто.** Оно будет проигнорировано.
2. **Технически.** Webhook hash unique; outbox dedupe_key; callback_id; notification unique.
3. **Пример.** Повторный webhook AR-00007 → Flow claim false, сообщение не отправлено.
4. **Доп. вопрос.** А если событие Kafka повторится?
5. **Ответ.** Consumer делает upsert/идемпотентную обработку; дубликат не меняет результат.

### 28. Как избежать двойного согласования?

1. **Просто.** Блокируем строку и проверяем статус.
2. **Технически.** `SELECT FOR UPDATE`, статус Pending, callback_id, финальный статус → 409.
3. **Пример.** Два callback одновременно: один Approved, второй 409.
4. **Доп. вопрос.** Что если два разных Activepieces worker'а?
5. **Ответ.** Блокировка в MariaDB ERPNext, не в Activepieces; второй ждёт/получает 409.

### 29. Что произойдёт при недоступности ERPNext?

1. **Просто.** Решение не потеряется: сохраним и повторим.
2. **Технически.** Flow 2 → `/api/v1/fallback/decisions` → `decision_intents` → worker retry.
3. **Пример.** ERPNext 503 → 202 → later applied.
4. **Доп. вопрос.** А если ERPNext недоступен при создании заявки?
5. **Ответ.** Create вернёт ошибку, idempotency key failed; пользователь повторит; дубля не будет.

---

## Безопасность

### 30. Как работает JWT?

1. **Просто.** После логина выдаётся подписанный токен с ролями.
2. **Технически.** HS256, iss/aud/exp/jti, роли; Gateway проверяет подпись и denylist.
3. **Пример.** Logout → jti в Redis → токен отклоняется.
4. **Доп. вопрос.** Где хранить токен в SPA?
5. **Ответ.** Сейчас sessionStorage; для production лучше httpOnly cookie + CSRF.

### 31. Как устроена авторизация?

1. **Просто.** Роли + проверка владельца/approver.
2. **Технически.** Gateway RBAC, Request Service viewer/roles, ERPNext role permissions + row-level hooks.
3. **Пример.** Requester не видит чужие заявки; Approver — только назначенные.
4. **Доп. вопрос.** Где проверять права — на клиенте или сервере?
5. **Ответ.** На сервере; клиент лишь скрывает недоступные действия.

### 32. Как защищён Webhook?

1. **Просто.** Секретный заголовок + HMAC.
2. **Технически.** `X-Access-Webhook-Token`, `X-Frappe-Webhook-Signature`, timing-safe compare, unique hash.
3. **Пример.** Неверный токен → 401, запись в Webhook Request Log.
4. **Доп. вопрос.** Зачем HMAC, если есть токен?
5. **Ответ.** Токен может утечь; HMAC подтверждает целостность тела.

---

## DevOps

### 33. Как работает Docker Compose?

1. **Просто.** Описывает контейнеры, сети, volumes, healthchecks.
2. **Технически.** Build contexts, env_file, depends_on conditions, named volumes, bridge network.
3. **Пример.** Request Service и Integration Service применяют свои миграции при старте; frontend ждёт gateway healthy.
4. **Доп. вопрос.** Почему ERPNext отдельный образ?
5. **Ответ.** Нужно установить Python-app в bench env; mount не гарантирует импорт.

### 34. Зачем нужен Nginx?

1. **Просто.** Отдаёт SPA и проксирует API.
2. **Технически.** `try_files` для React Router, `/api` → gateway, gzip/security headers, resolver Docker DNS.
3. **Пример.** `/api/v1/auth/login` → `api-gateway:8080`.
4. **Доп. вопрос.** Почему не отдавать frontend через Vite?
5. **Ответ.** Vite dev-сервер не production; Nginx — статика, кэш, proxy.

### 35. Как развёртывается проект?

1. **Просто.** Копируем `.env`, `docker compose up -d`, ждём bootstrap.
2. **Технически.** Compose поднимает ERPNext/MariaDB/Redis, AP/Postgres, Kafka, Go, frontend; bootstrap создаёт site/app/roles/webhooks.
3. **Пример.** `docs/DEPLOYMENT.md`.
4. **Доп. вопрос.** Как обновлять?
5. **Ответ.** `git pull`, build, up, setup-flows; миграции применяются сервисами при старте; бэкапы MariaDB/Postgres/AP.

### 36. Как работают Health Checks?

1. **Просто.** Контейнеры проверяют HTTP endpoints.
2. **Технически.** `/healthz` liveness, `/readyz` DB/Redis/ERP; Compose `depends_on` conditions.
3. **Пример.** gateway не стартует, пока request/integration не healthy.
4. **Доп. вопрос.** Чем liveness отличается от readiness?
5. **Ответ.** Liveness — процесс жив; readiness — готов принимать трафик (зависимости).

---

## «Что бы улучшили»

1. **Реальный Telegram E2E** в CI с тестовым ботом и HTTPS (сейчас mock).
2. **Kafka DLQ + chaos-тест** падения брокера.
3. **mTLS/Vault** вместо internal token/`.env`.
4. **Frappe Dashboard Chart** (Query Report уже есть).
5. **Code splitting** frontend (сейчас один bundle ~1.1 МБ).
6. **Playwright E2E** в CI.
7. **Выдача доступов** в Jira/GitLab/1С как следующий шаг.
8. **Multi-instance** outbox publisher с SKIP LOCKED и лидер-локом.
