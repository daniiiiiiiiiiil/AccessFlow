# План задач и фактический статус

Статусы: `Backlog`, `Todo`, `In Progress`, `Review`, `Testing`, `Done`.
«Done» ставится только там, где есть проверка; внешние зависимости отмечены явно.

| ID | Этап | Задача | Приоритет | Критерии готовности | Статус | Зависимости | Результат |
|---|---|---|---|---|---|---|---|
| T-01 | 1. Анализ | Изучить HTML-ТЗ и схему процесса | Critical | Выписаны участники, шаги, инварианты, ограничения | Done | — | `docs/REQUIREMENTS.md`, схема разобрана |
| T-02 | 1. Анализ | Зафиксировать риски и внешние зависимости | High | Риски Telegram/HTTPS/ERPNext описаны | Done | T-01 | `REQUIREMENTS.md`, `ADR.md` |
| T-03 | 2. Проектирование | ADR по источнику истины и границам сервисов | Critical | Решения обоснованы, альтернативы указаны | Done | T-01 | `ADR-001..014` |
| T-04 | 2. Проектирование | Спроектировать REST/gRPC/Kafka/PostgreSQL | High | Контракты и потоки описаны | Done | T-03 | `ARCHITECTURE.md`, `access.proto` |
| T-05 | 3. Инфраструктура | Docker Compose для ERPNext/MariaDB/Redis | Critical | `docker compose config` OK, ERPNext healthy | Done | T-04 | `docker-compose.yml` |
| T-06 | 3. Инфраструктура | Activepieces + PostgreSQL/pgvector + Redis | Critical | AP UI/health 200, worker healthy | Done | T-05 | compose, AP 0.94.0 |
| T-07 | 3. Инфраструктура | Kafka KRaft + topics | High | broker healthy, 4 topics созданы | Done | T-05 | `kafka-init` |
| T-08 | 3. Инфраструктура | Nginx/frontend + gateway proxy | High | UI 200, `/api` проксируется | Done | T-05 | `frontend/nginx.conf` |
| T-09 | 4. ERPNext | Развернуть site `frontend` | Critical | `/api/method/ping` = pong | Done | T-05 | сайт создан |
| T-10 | 4. ERPNext | Custom app + Docker image | Critical | `install-app` успешен, app в образе | Done | T-09 | `erpnext/Dockerfile` |
| T-11 | 4. ERPNext | DocTypes Access Request/Service/History | Critical | таблицы и формы созданы | Done | T-10 | 4 DocType |
| T-12 | 4. ERPNext | Роли и права | Critical | Requester/Approver/Admin/Integration | Done | T-10 | bootstrap |
| T-13 | 4. ERPNext | Server-side state machine + history | Critical | Pending→Approved/Rejected, запрет обхода | Done | T-11,T-12 | `access_request.py` |
| T-14 | 4. ERPNext | `decide_access_request` | Critical | row lock, approver, TTL, idempotency | Done | T-13 | API + тесты |
| T-15 | 4. ERPNext | Webhooks + заголовки Content-Type/token/HMAC | Critical | 4 webhook, повтор не дублирует | Done | T-14 | bootstrap |
| T-16 | 4. ERPNext | Отчёт/ERPNext dashboard | Medium | Отчёт виден в Desk | Done | T-11 | Query Report Access Requests Summary + React dashboard |
| T-17 | 5. Activepieces | Развернуть и создать администратора | Critical | UI/API доступны, admin создан | Done | T-06 | `admin@example.com` |
| T-18 | 5. Activepieces | Flow 1: webhook → claim → Telegram | Critical | отправка в mock, mark notified | Done | T-15,T-17 | `AR-2026-00007`, msg 701 |
| T-19 | 5. Activepieces | Flow 2: callback → decide_access_request | Critical | Approve/Reject меняют исходную заявку | Done | T-14,T-18 | `AR-2026-00004/5` |
| T-20 | 5. Activepieces | Импортируемые шаблоны Flow | High | sanitized JSON + setup script | Done | T-18,T-19 | `activepieces/flows`, `setup-flows.mjs` |
| T-21 | 5. Activepieces | Реальный Telegram webhook + token | Critical | сообщение и callback из Telegram | Testing | T-19, token, HTTPS | synthetic проверен; реальный E2E ожидает данные |
| T-22 | 5. Activepieces | Защита от повторной отправки | Critical | claim TTL, duplicate run skip | Done | T-18 | claim + тест |
| T-23 | 6. Backend | Go module + shared core/pkg | High | `go build ./...` OK | Done | T-04 | backend |
| T-24 | 6. Backend | API Gateway REST/JWT/RBAC/rate limit | Critical | login, requests, dashboard | Done | T-23 | gateway |
| T-25 | 6. Backend | Request Service + read model | Critical | list/create/dashboard/analytics | Done | T-23 | request-service |
| T-26 | 6. Backend | Integration Service + ERPNext client | Critical | login/create/webhook/fallback | Done | T-23 | integration-service |
| T-27 | 6. Backend | Notification Service | Medium | итоговые чеки, идемпотентность | Testing | T-23 | код/тест; реальный Telegram не отправлен |
| T-28 | 6. Backend | gRPC контракты и кодогенерация | High | `protoc` + вызовы | Done | T-04 | `proto/gen` |
| T-29 | 6. Backend | PostgreSQL миграции/индексы | High | миграции применяются при старте сервисов, exit 0 | Done | T-25 | `0001_init.sql` в каждом DB-сервисе |
| T-30 | 6. Backend | Outbox + Kafka producer/consumer | High | события не теряются при сбое | Review | T-25,T-07 | outbox реализован; consumer errors на demo-брокере |
| T-31 | 6. Backend | Idempotency-Key создания | High | повтор возвращает ту же заявку | Done | T-25 | `idempotency_keys` + ERP key |
| T-32 | 6. Backend | Durable fallback decision | High | 202 + retry worker | Done | T-26 | `decision_intents` |
| T-33 | 6. Backend | Redis rate limit/JWT denylist | High | 429 и logout | Done | T-24 | gateway middleware |
| T-34 | 7. Frontend | React/Vite/Tailwind/shadcn UI | High | build OK, responsive | Done | T-24 | `frontend/dist` |
| T-35 | 7. Frontend | Dashboard + charts | High | реальные KPI/графики | Done | T-25 | UI |
| T-36 | 7. Frontend | Requests list/filter/pagination | High | реальные данные | Done | T-25 | UI |
| T-37 | 7. Frontend | Create request + Zod validation | High | создаёт заявку через API | Done | T-25 | UI |
| T-38 | 7. Frontend | Detail + history + decision | High | показывает историю | Done | T-25 | UI |
| T-39 | 7. Frontend | Users/Analytics | Medium | реальные users/аналитика | Done | T-25 | UI |
| T-40 | 7. Frontend | UI-скриншоты/визуальная проверка | Medium | login + dashboard + requests | Done | T-34 | docs/screenshots/*.png, Chrome headless |
| T-41 | 8. Надёжность | Retry/timeout/backoff | High | настройки в клиентах | Done | T-26 | ERP/worker |
| T-42 | 8. Надёжность | Обработка duplicate/wrong user/expired | High | тесты и коды 409/403/410 | Done | T-14,T-19 | duplicate/wrong user проверены; expired — код |
| T-43 | 8. Надёжность | Kafka failure/reconciliation | High | падение брокера не теряет events | Testing | T-30 | outbox; consumer issue |
| T-44 | 9. Тестирование | Go unit tests | High | `go test ./...` | Done | T-23 | все пакеты ok |
| T-45 | 9. Тестирование | Approve/Reject E2E | Critical | исходная заявка Approved/Rejected | Done | T-19 | synthetic callback |
| T-46 | 9. Тестирование | Telegram real E2E | Critical | реальное сообщение + кнопка | Testing | T-21, token, HTTPS | ожидает внешние данные |
| T-47 | 10. DevOps | Health checks/graceful shutdown | High | `/healthz`,`/readyz` | Done | T-24..27 | compose |
| T-48 | 10. DevOps | GitHub Actions CI | High | go/frontend/compose jobs | Review | T-23,T-34 | `.github/workflows/ci.yml` |
| T-49 | 10. DevOps | Backup/restore runbook | Medium | команды и проверка | Todo | T-05 | в DEPLOYMENT |
| T-50 | 11. Документация | README/ARCHITECTURE/BUSINESS/INTEGRATIONS | High | документы соответствуют коду | Done | все | готово |
| T-51 | 11. Документация | DATABASE/SECURITY/TESTING/DEPLOYMENT | High | схема/защита/тесты/деплой | Done | все | готово |
| T-52 | 11. Документация | PROJECT_REPORT/INTERVIEW_PREPARATION | High | подробный отчёт и Q&A | Done | T-50,T-51 | готово |
| T-53 | 12. Сдача | GitHub publish + secrets | High | repo/Projects созданы пользователем | Todo | T-52 | внешнее действие |
| T-54 | 12. Сдача | Финальный аудит секретов и структуры | High | нет `.env`/токенов в Git | Done | T-50 | git history clean, secret scan OK |

## GitHub Projects

CSV для импорта: `docs/github-projects.csv` (те же поля). Рекомендуемые колонки Project: `Status`, `Priority`, `Stage`, `Acceptance Criteria`, `Dependencies`, `Result`.

## Критический путь

`T-05 → T-09/T-10 → T-14/T-15 → T-18/T-19 → T-21 (внешний токен) → T-46 → T-53`

## Что требует данных пользователя

- `TELEGRAM_BOT_TOKEN`, username, URL.
- Публичный HTTPS-домен для Activepieces.
- Telegram numeric user id руководителя.
- GitHub Repository URL / GitHub Projects URL после создания.
- (Опционально) Ubuntu VM с root для production-развёртывания.

| ID | Раздел | Задача | Приоритет | Критерий готовности | Статус | Зависимость | Результат |
|---|---|---|---|---|---|---|---|
| T-55 | 13. Рефакторинг | Разделить Backend на независимые Go-модули | Critical | У каждого сервиса свои go.mod/go.sum/Dockerfile/Makefile/README; нет общих internal | Done | T-54 | 4 модуля, независимые build/test OK |
| T-56 | 13. Рефакторинг | Исправить mojibake в Activepieces Flow | Critical | Русский текст корректен, автоматическая проверка | Done | T-20 | `scripts/check-mojibake.mjs` |
| T-57 | 13. Рефакторинг | Добавить дату создания в Telegram-карточку | High | Карточка содержит номер, сотрудника, ресурс, причину, дату, кнопки | Done | T-18 | шаблон Flow 1 |
| T-58 | 13. Рефакторинг | Независимые Dockerfile и Compose build contexts | Critical | `docker compose build` из каждой директории | Review | T-55 | первичная сборка 4 образов PASS; повторная BuildKit-сборка зависла на Windows |
| T-59 | 13. Рефакторинг | Чистая установка Frontend | High | `npm ci` + `npm run build` с нуля | Done | T-34 | build PASS |
| T-60 | 13. Рефакторинг | Повторный E2E после рефакторинга | Critical | UI/API/Flow работают на новых образах | Done | T-55 | smoke PASS, Flow 2 PASS |
| T-61 | 13. Рефакторинг | FINAL_AUDIT и чистый ZIP | High | Аудит, ограничения, архив без секретов | Done | T-55 | `FINAL_AUDIT.md`, `AccessFlow-source.zip` |
| T-62 | 13. Рефакторинг | Secret/architecture final scan | High | Нет .env, кросс-импортов, общих модулей | Done | T-55 | secret scan OK, cross-import scanner OK |
| T-63 | 13. Рефакторинг | Обновить GitHub Projects CSV | Medium | Задачи refactor/encoding включены | Done | T-55 | docs/github-projects.csv |
| T-64 | 14. Безопасность | Отдельная PostgreSQL БД каждому DB-сервису | Critical | request/integration/notification используют разные DATABASE_URL | Done | T-55 | 3 БД, миграции применены |
| T-65 | 14. Безопасность | Закрыть IDOR в sync request | Critical | Чужой requestID → 403 | Done | T-64 | AR-2026-00013 → 403 |
| T-66 | 14. Безопасность | `/users` только admin, отдельный directory | High | requester 403, admin 200, форма работает | Done | T-64 | проверено |
| T-67 | 14. Безопасность | Outbox lease + SKIP LOCKED | Critical | Нет одновременной публикации, нет потери | Done | T-64 | `0002_outbox_leases.sql` |
| T-68 | 14. Безопасность | Kafka consumer без commit при ошибке | Critical | Ошибка handler → redelivery, не потеря | Done | T-67 | consumer code |
| T-69 | 14. Безопасность | Документация DB/IDOR/admin/outbox | High | README/SECURITY/DATABASE/FINAL_AUDIT обновлены | Done | T-64 | готово |
| T-70 | 15. Пользователи | Стартовый admin независимо от SEED_DEMO_DATA | Critical | admin@example.com создаётся/активен | Done | T-64 | bootstrap обновлён |
| T-71 | 15. Пользователи | ERPNext upsert_user | Critical | create/update User, роли, Telegram, password | Done | T-70 | метод добавлен |
| T-72 | 15. Пользователи | gRPC/API POST /users | Critical | Integration + Request + Gateway | Done | T-71 | контракты обновлены |
| T-73 | 15. Пользователи | Frontend форма create/edit | High | модалка, роли, Telegram ID, пароль | Done | T-72 | UsersPage обновлён |
| T-74 | 15. Пользователи | E2E создание/логин нового пользователя | Critical | API + UI + login | Done | T-72, T-73 | — |
| T-75 | 16. Telegram | Deno Code action через ap-proxy | Critical | sendMessage из Flow, сообщение в Telegram | Done | T-18 | AR-2026-00027, message_id 12 |
| T-76 | 16. Telegram | Callback-кнопки без публичного webhook | Critical | нажатие применяет решение | Done | T-75 | AR-2026-00028 Approved |
| T-77 | 17. Install | Первый setup ERPNext без country=None | Critical | setup_complete=1, company создана | Done | T-70 | Russian Federation, RUB |
| T-78 | 18. Demo | ERPNext Project + 7 Task + Access Request Overview | High | реальные записи, без дублей, отчёт работает | Done | T-77 | PROJ-0001, 7 tasks, Report |
| T-79 | 19. UI | 5 открытых задач в ERPNext | High | Task list показывает 5 Open, проект 58% | Done | T-78 | TASK-2026-00008..00012 |
| T-80 | 19. UI | Activepieces notranslate (removeChild) | Medium | Google Translate не ломает React DOM | Done | T-76 | web-index.html |
| T-81 | 19. Tools | Print Format + Notification | Medium | сервисные разделы не пустые | Done | T-78 | Print Format, Notification |

