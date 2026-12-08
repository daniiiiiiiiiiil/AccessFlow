# Архитектурные решения (ADR)

Формат: контекст → решение → последствия. Все решения можно защитить на собеседовании; альтернативы указаны явно.

## ADR-001. ERPNext — единственный источник истины

**Контекст.** Нужны заявка, статус, история и права. Собственная БД Go могла бы стать второй ERP, что противоречит ТЗ.

**Решение.** Все бизнес-заявки создаются и изменяются только в ERPNext. PostgreSQL Go-сервисов хранит read model (`access_requests`), журналы интеграций, идемпотентность, outbox и очередь уведомлений. Read model можно удалить и полностью восстановить из ERPNext.

**Последствия.** UI/аналитика быстрые, но возможна задержка синхронизации. Она компенсируется webhook-событиями, периодической сверкой и кнопкой Sync. Никакой код не пишет финальный статус в обход `decide_access_request`.

## ADR-002. Activepieces владеет approval-уведомлениями

**Контекст.** Мастер-ТЗ разрешает Notification Service, но запрещает дублировать отправку, уже выполняемую Activepieces.

**Решение.** Карточку согласования с Inline Keyboard отправляет только Activepieces. Go Notification Service отправляет **другой** тип сообщения — короткий итоговый чек заявителю (Approved/Rejected) и алерты администратору. Он не отправляет кнопки Approve/Reject и не участвует в основной цепочке.

**Последствия.** Основной процесс остаётся ровно таким, как на схеме. Notification Service можно не включать (`TELEGRAM_BOT_TOKEN` пуст) без остановки процесса.

## ADR-003. API Gateway + три внутренних сервиса

**Контекст.** Нужно показать микросервисное разделение, но не создать сервисы ради количества.

**Решение.**
- `api-gateway` — REST, JWT, RBAC, rate limit, CORS, агрегация.
- `request-service` — read model, запросы, статистика, outbox, gRPC.
- `integration-service` — ERPNext REST, webhook, синхронизация, durable fallback решений, gRPC.
- `notification-service` — итоговые уведомления и алерты (опциональный).

Analytics отдельным сервисом не выносится: агрегаты считаются в `request-service` по read model. Пользователи и сервисы синхронизируются Integration Service в те же таблицы.

**Последствия.** 4 деплоя, но чёткие границы. gRPC используется только там, где есть межсервисный вызов; внутри сервиса — обычные Go-вызовы.

## ADR-004. gRPC для синхронного inter-service, Kafka для асинхронного

**Контекст.** REST frontend → gateway, внутренние вызовы, события.

**Решение.** Frontend → Gateway: REST/JSON. Gateway → Request/Integration: gRPC с таймаутами, metadata `x-internal-token`, версионированным пакетом `access.v1`. Kafka — только для событий, где допустима задержка: `erp.access-request.changed`, `access-request.created`, `access-request.status-changed`, `integration.failed`.

**Последствия.** Контракты строгие, ошибки маппятся в gRPC status codes. Kafka не используется как RPC.

## ADR-005. Outbox Pattern в Request Service

**Контекст.** Нельзя потерять доменное событие между коммитом проекции и публикацией в Kafka; Kafka может быть временно недоступна.

**Решение.** В одной транзакции с изменением `access_requests` пишется `outbox_events`. Фоновый publisher забирает пачку `FOR UPDATE SKIP LOCKED`, публикует и помечает `published_at`. Повторная публикация безопасна благодаря `event_id` и идемпотентным consumer'ам.

**Последствия.** At-least-once, не exactly-once. Дубликаты отсекаются на стороне consumer'а (event_id/статус). Это честная гарантия, которую можно защитить.

## ADR-006. Kafka: 4 используемых topic'а, без «topic ради topic'а»

| Topic | Producer | Consumer | Зачем |
|---|---|---|---|
| `erp.access-request.changed` | integration-service | request-service | ERPNext изменился → обновить read model |
| `access-request.created` | request-service (outbox) | integration-service/audit | новая заявка, аудит и метрики |
| `access-request.status-changed` | request-service (outbox) | notification-service | итоговое уведомление заявителю |
| `integration.failed` | integration/request | notification-service | алерт администратору, разбор инцидента |

DLQ как отдельный topic не вводится: для `request-service` есть периодическая сверка с ERPNext, для уведомлений — таблица `notification_attempts` с retry, для fallback-решений — `decision_intents`. Ошибочные сообщения не теряются, а получают durable состояние в PostgreSQL. Это осознанный выбор вместо пятого инфраструктурного механизма.

## ADR-007. Двухфазная защита webhook и уведомлений

**Контекст.** ERPNext Webhook может доставиться повторно; Telegram/webhook может прийти дважды; два экземпляра Flow могут обработать одно событие.

**Решение.**
1. ERPNext → Activepieces: статический заголовок `X-Access-Webhook-Token` + проверка структуры.
2. ERPNext → Go: тот же заголовок, дополнительно hash тела в `integration_events` (unique).
3. Перед отправкой Telegram Activepieces вызывает `claim_access_request_notification` в ERPNext. Атомарный claim с TTL 300 с. Только один Flow получает право отправки. После успеха — `mark_access_request_notified`; при ошибке — `release...`.
4. Telegram callback: ERPNext сверяет approver, telegram user/chat/message id, TTL и `callback_query.id`. Повторный callback с тем же id возвращает идемпотентный успех; другой callback при финальном статусе — 409.

**Последствия.** Дубликаты не создают второе сообщение/решение; «зависший» claim автоматически истекает.

## ADR-008. Durable fallback для решения при недоступности ERPNext

**Контекст.** Telegram доставляет callback один раз. Если ERPNext лежит, нельзя терять нажатие.

**Решение.** Основной путь — прямой вызов Activepieces → ERPNext `decide_access_request`. Если HTTP-вызов не удался после коротких retry, Flow отправляет payload в `POST /api/v1/fallback/decisions` Integration Service. Тот сохраняет `decision_intents` (unique callback id), отвечает 202 и фоновый worker повторяет вызов ERPNext с exponential backoff. После успеха ERPNext обновляет заявку, а webhook синхронизирует read model.

**Последствия.** Процесс остаётся прямым в нормальном режиме; fallback — страховка, а не замена. Дубликаты отсекаются unique-ключом и идемпотентным методом ERPNext.

## ADR-009. JWT выдаётся после аутентификации в ERPNext

**Контекст.** Не хотим вторую базу паролей и расхождение пользователей.

**Решение.** Gateway `POST /auth/login` → Integration Service → Frappe `/api/method/login` (username/password) → получить пользователя и роли → Gateway выпускает HS256 JWT (sub, email, roles, jti, exp). Пароль не логируется и не сохраняется. JWT живёт 8 часов; logout добавляет `jti` в Redis-denylist.

**Последствия.** Один источник identities. Если ERPNext недоступен, новый логин невозможен (осознанно), но существующие JWT работают до истечения. Для production обязателен HTTPS.

## ADR-010. Один PostgreSQL для Go, отдельный PostgreSQL для Activepieces

**Контекст.** Activepieces 0.94 требует PostgreSQL + pgvector; ERPNext — MariaDB.

**Решение.** ERPNext использует MariaDB 11.8 (официальный образ). Activepieces — отдельный `pgvector/pgvector:0.8.0-pg14`. Go-сервисы — `postgres:16-alpine` с отдельными БД `accessflow_request`, `accessflow_integration`, `accessflow_notification`. Смешивать схемы нельзя: разные жизненные циклы и права.

**Последствия.** Три СУБД-контура, зато никаких конфликтов версий. Бэкапы описаны отдельно.

## ADR-011. Frappe Workflow не является арбитром статуса

**Контекст.** В ТЗ упомянут Workflow, но решение приходит из Telegram через серверный метод. Если включить стандартный Frappe Workflow, появится второй путь смены статуса через Desk, который может обойти проверку Telegram identity.

**Решение.** Статусная модель реализована явным серверным state machine в `Access Request` + `decide_access_request`. `validate`-хук запрещает любую смену статуса, кроме как через флаг `flags.access_decision` / `flags.access_submit`. В Desk доступна кнопка «Submit for approval» для черновика. Это и есть workflow в смысле бизнес-процесса; стандартный Frappe Workflow не включается как параллельный арбитр.

**Последствия.** Один защищённый путь принятия решения. Если заказчику нужен именно Frappe Workflow для визуальных переходов, его можно добавить как представление, но не как источник полномочий. Решение зафиксировано в TESTING/PROJECT_REPORT как сознательное отклонение от буквального «включить Workflow».

## ADR-012. Версии и совместимость

| Компонент | Версия | Причина |
|---|---|---|
| ERPNext / Frappe | `frappe/erpnext:v15.128.0` | актуальная v15, MariaDB, Python 3.11; стабильнее v16 для кастомного app |
| MariaDB | `11.8` | рекомендована официальным `pwd.yml` v15 |
| Activepieces | `0.94.0` | актуальный self-hosted, есть Telegram New Update trigger с callback_query и secret_token |
| PostgreSQL (Go) | `16-alpine` | LTS, pgx |
| PostgreSQL (AP) | `pgvector/pgvector:0.8.0-pg14` | требование Activepieces |
| Redis | `7.x` | Go/AP; ERPNext — 6.2 |
| Kafka | `apache/kafka:3.9.1` | KRaft, без Zookeeper |
| Go | `1.26` | установлен в окружении |
| Node | `24` | сборка frontend |
| Nginx | `1.27-alpine` | статический frontend + reverse proxy |

Версии зафиксированы в `docker-compose.yml`; обновление — отдельная задача с прогоном E2E.

## ADR-013. Frontend не предлагает согласование

Кнопка Approve/Reject есть только в Telegram. UI показывает статус, историю, может инициировать заявку и синхронизацию. Это сохраняет требование «решение одной кнопкой в Telegram» и исключает второй путь обхода.

## ADR-014. Ограничения локального окружения

Проект разрабатывается на Windows + Docker Desktop, а целевая среда — Ubuntu 22.04. `docker-compose.yml` и Nginx-конфиги переносимы. Полный E2E с Telegram требует публичного HTTPS-домена; без него проверяются все внутренние звенья и callback-flow на уровне HTTP, а факт реальной доставки Telegram помечается как непроверенный.
