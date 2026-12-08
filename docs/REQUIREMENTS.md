# Анализ требований

Статус: **зафиксировано перед разработкой**
Источники: `test-task-candidate.html` (техническое задание работодателя) и `Снимок экрана 2026-12-07 171525.png` (схема бизнес-процесса), а также расширенное мастер-ТЗ заказчика проекта.

## 1. Что требуется бизнесу

Нужен сквозной процесс выдачи сотруднику доступов к корпоративным сервисам (Jira, GitLab, корпоративная почта, 1С, тестовый стенд и т. п.), в котором:

1. Заявка является **учётным объектом ERPNext**, а не записью в самописной системе.
2. Руководитель согласует или отклоняет заявку **одной кнопкой в Telegram**.
3. Решение автоматически возвращается в ERPNext, обновляет **ту же самую** заявку и сохраняется в истории.
4. Человек участвует только в создании заявки и принятии решения; передача данных, уведомление и смена статуса выполняются автоматически.
5. Права соблюдаются на серверной стороне: заявитель не может согласовать сам себя, руководитель — чужую заявку, повторное решение невозможно.

## 2. Обязательный бизнес-процесс (по схеме)

```text
Руководитель / инициатор
        │ создаёт заявку (Pending)
        ▼
     ERPNext ───── webhook: id, сотрудник, сервисы, срок ─────► Activepieces
                                                                   │
                                                                   │ сообщение с кнопками
                                                                   ▼
                                                               Telegram
                                                                   │
                                                        Approve / Reject
                                                                   │
                                                                   ▼
     ERPNext ◄──────────── decide_access_request ──────────── Activepieces
        │
        └── обновляет первоначальную заявку: Approved / Rejected
```

Критичные инварианты:

- идентификатор заявки не меняется и не пересоздаётся;
- после решения обновляется существующая запись ERPNext;
- дубликаты webhook и повторные нажатия кнопок не создают вторую заявку/второе решение;
- проверка полномочий выполняется и в Activepieces, и **повторно** в ERPNext.

## 3. Функциональные требования

### 3.1. ERPNext

| ID | Требование | Приоритет |
|---|---|---|
| FR-ERP-01 | DocType `Access Request` с полями request_id, employee, requester, approver, services, reason, start_date, end_date, status, created_at, approved_at, rejected_at, decision_comment | Must |
| FR-ERP-02 | Статусы Draft → Pending → Approved / Rejected; переходы проверяются сервером | Must |
| FR-ERP-03 | Серверная валидация обязательных полей, дат, approver ≠ requester, существования пользователей и сервисов | Must |
| FR-ERP-04 | Роли Access Requester, Access Approver, Access Admin (+ служебная Access Integration) | Must |
| FR-ERP-05 | Заявитель видит только свои заявки; руководитель — назначенные; администратор — все | Must |
| FR-ERP-06 | Серверный метод `decide_access_request` с проверкой прав, статуса, Telegram identity, идемпотентности | Must |
| FR-ERP-07 | Webhook в Activepieces при переходе в Pending; защита общим секретом; повторная доставка безопасна | Must |
| FR-ERP-08 | Webhook в Go Integration Service для синхронизации проекции | Must |
| FR-ERP-09 | История решения: кто, когда, источник, Telegram user id, результат, комментарий | Must |
| FR-ERP-10 | Отчёты/представления и dashboard для администратора | Should |
| FR-ERP-11 | Пользователи и сервисы ведутся в ERPNext; Go-сервисы получают их через API | Must |

### 3.2. Activepieces

| ID | Требование | Приоритет |
|---|---|---|
| FR-AP-01 | Flow принимает webhook от ERPNext, валидирует структуру и секрет | Must |
| FR-AP-02 | Формирует и отправляет Telegram-сообщение с номером, сотрудником, инициатором, руководителем, сервисами, причиной, сроком | Must |
| FR-AP-03 | Inline Keyboard: Approve / Reject; callback_data содержит id заявки и решение | Must |
| FR-AP-04 | Второй Flow принимает Telegram update типа callback_query | Must |
| FR-AP-05 | Проверяет Telegram user id, заявку, сообщение, срок действия, повторность | Must |
| FR-AP-06 | Вызывает `decide_access_request` в ERPNext; при недоступности ERPNext использует durable fallback Go Integration Service | Must |
| FR-AP-07 | Отвечает на callback query и убирает клавиатуру у обработанного сообщения | Should |
| FR-AP-08 | Ошибки не теряются: retry, ветки ошибок, логирование/история | Must |
| FR-AP-09 | Повторный webhook не отправляет второе уведомление | Must |

### 3.3. Go Backend

| ID | Требование | Приоритет |
|---|---|---|
| FR-GO-01 | API Gateway: REST, JWT, RBAC, rate limit, валидация, таймауты, error envelope | Must |
| FR-GO-02 | Request Service: заявки, фильтры, пагинация, статистика, история, PostgreSQL, Kafka outbox | Must |
| FR-GO-03 | Integration Service: ERPNext REST, webhook, синхронизация, gRPC-контракты, retry, идемпотентность | Must |
| FR-GO-04 | Notification Service: финальные уведомления заявителю, БД-идемпотентность; **не дублирует** approval-сообщения Activepieces | Should |
| FR-GO-05 | gRPC между Gateway и внутренними сервисами, версионированные proto-контракты | Must |
| FR-GO-06 | Kafka для created/status-changed/ERP-changed/failed; consumer groups; DLQ/реконсиляция | Must |
| FR-GO-07 | PostgreSQL — только техническая БД/read model; источник истины ERPNext | Must |
| FR-GO-08 | Redis — rate limit и denylist JWT | Should |
| FR-GO-09 | Health/readiness endpoints, graceful shutdown, structured logs | Must |
| FR-GO-10 | Idempotency-Key при создании заявки | Must |

### 3.4. Frontend

React + TypeScript + Vite + Tailwind + shadcn/ui + TanStack Query + Zustand + React Hook Form + Zod + Recharts. Страницы: Dashboard, Заявки, Создание, Детали, Пользователи, Аналитика. Только реальные API, состояния загрузки/ошибки, роли, адаптивность. Без Next.js.

### 3.5. Инфраструктура

Ubuntu 22.04, Docker, Docker Compose, Nginx, MariaDB (ERPNext), PostgreSQL (Go), Redis, Apache Kafka, GitHub Actions. ERPNext и Activepieces разворачиваются штатными способами, не заменяются самописными аналогами.

## 4. Роли и права

| Роль | Создание | Просмотр | Решение | Администрирование |
|---|---|---|---|---|
| Access Requester | свои заявки | только свои | нет | нет |
| Access Approver | может инициировать | назначенные + свои | только назначенные, только Pending | нет |
| Access Admin | да | все | нет (решение — в Telegram) / аудит | пользователи, сервисы, отчёты |
| Access Integration | API-создание от имени пользователя | служебное | вызов метода от имени подтверждённого approver | нет |

Решение в UI не дублируется: кнопка Approve/Reject существует только в Telegram, чтобы не появился второй путь обхода процесса. Администратор может инициировать повторную синхронизацию, но не менять финальный статус.

## 5. Нефункциональные требования

- **Надёжность:** at-least-once Kafka + идемпотентные потребители; outbox; БД-очередь fallback-решений; retry с exponential backoff; таймауты.
- **Безопасность:** JWT, RBAC, защита webhook, проверка Telegram `secret_token`, сверка approver/Telegram id, защита от SSRF (фиксированные URL), ограничение размера тела, rate limit, секреты только в env.
- **Сопровождаемость:** независимые Go-модули на каждый сервис, слоистая структура, собственные миграции, README, ADR, тесты.
- **Наблюдаемость без переусложнения:** JSON-логи, request id, `/healthz`, `/readyz`, таблицы `integration_events`, `notification_attempts`. Без OpenTelemetry/Jaeger/Loki.
- **Производительность:** индексы под фильтры и сортировку, пагинация, кэш не обязателен.

## 6. Границы проекта

Входит: согласование доступов, ERPNext, Activepieces, Telegram, Go-сервисы, React UI, Docker/Nginx, документация, тесты.

Не входит: реальная выдача доступов в Jira/GitLab/1С (процесс завершается согласованием), биллинг, мультитенантность, мобильное приложение, замена ERPNext собственной ERP, сложная observability-платформа.

## 7. Внешние зависимости и неизвестные

| Зависимость | Состояние | Влияние |
|---|---|---|
| Telegram Bot Token / Username / URL | предоставляет заказчик | без них нельзя выполнить реальный E2E с Telegram |
| Публичный HTTPS-домен для Activepieces | предоставляет заказчик/инфраструктура | Telegram webhook требует HTTPS; локальный localhost не подходит |
| Ubuntu 22.04 VM с root | у заказчика | локально разворачиваем Docker Compose на Windows/Docker Desktop, на VM — по DEPLOYMENT.md |
| ERPNext admin password | генерируется локально | входит в `.env`, не коммитится |
| Реальный Telegram user id руководителя | вводится после `/start` | без него заявка создаётся, но approval-сообщение не уйдёт |

## 8. Критерии приёмки

1. `docker compose up -d` поднимает ERPNext, MariaDB, Activepieces, PostgreSQL, Redis, Kafka, Go-сервисы, frontend и Nginx.
2. В ERPNext есть DocType, роли, пользователи, сервисы, webhook и метод `decide_access_request`.
3. Создание заявки через UI/API даёт Pending в ERPNext и запись в read model Go.
4. Webhook доходит до Activepieces; Flow отправляет сообщение (при наличии токена).
5. Approve/Reject обновляет **исходную** заявку, история сохраняется, повторное решение запрещено.
6. Go unit tests проходят; проверены валидация, переходы, RBAC, идемпотентность, retry.
7. Frontend собирается, работает с реальным API, не содержит mock-данных.
8. Документация соответствует фактическому состоянию; непроверенное явно помечено.

## 9. Трассировка на исходное ТЗ

| Требование ТЗ | Реализация |
|---|---|
| Заявка — объект учёта ERPNext | `Access Request` DocType, ERPNext source of truth |
| Webhook id/сотрудник/сервисы/срок | ERPNext Webhook → Activepieces |
| Сообщение с кнопками | Activepieces Flow + Telegram Bot API |
| Approve/Reject одной кнопкой | callback_query + `decide_access_request` |
| Обновление первоначальной заявки | метод обновляет документ по неизменному `request_id` |
| Права | ERPNext roles/permissions + server-side approver check |
| Нестандартные кейсы | idempotency, claim, TTL, fallback inbox, retry, outbox, DLQ/реконсиляция |
| Задачи и статусы | `docs/TASKS.md` + GitHub Projects CSV |
