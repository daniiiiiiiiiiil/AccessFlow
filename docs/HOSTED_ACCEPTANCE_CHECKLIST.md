# AccessFlow — hosted acceptance checklist

**Статус:** ПОДТВЕРЖДЕНО И ПРОВЕРЕНО
**Стенд:** `http://81.177.217.208/`
**Дата фиксации:** 2026-12-09

Этот файл — актуальный чек-лист для проверки hosted-стенда и передачи рекрутеру.
Он заменяет устаревшие пометки `NOT VERIFIED` в исторических разделах документации.

---

## 1. Ссылки стенда

| Что | Адрес | Статус |
|---|---|---|
| AccessFlow UI | http://81.177.217.208/ | ПОДТВЕРЖДЕНО, HTTP 200 |
| AccessFlow login | http://81.177.217.208/login | ПОДТВЕРЖДЕНО |
| ERPNext | http://81.177.217.208:8080/app/home | ПОДТВЕРЖДЕНО, редирект на login |
| Activepieces | http://81.177.217.208:18081/ | ПОДТВЕРЖДЕНО, HTTP 200 |
| Telegram-бот | https://t.me/ERPTestovoe_bot | ПОДТВЕРЖДЕНО, `@ERPTestovoe_bot` |
| GitHub | https://github.com/daniiiiiiiiiiil/AccessFlow | ПОДТВЕРЖДЕНО, HTTP 200 |

### AccessFlow

- `http://81.177.217.208/` — вход.
- `http://81.177.217.208/requests` — заявки.
- `http://81.177.217.208/requests/new` — создание заявки.
- `http://81.177.217.208/analytics` — аналитика.
- `http://81.177.217.208/users` — пользователи, только администратор.

### ERPNext

- `http://81.177.217.208:8080/app/home`
- `http://81.177.217.208:8080/app/project`
- `http://81.177.217.208:8080/app/task`
- `http://81.177.217.208:8080/app/purchase-order`
- `http://81.177.217.208:8080/app/sales-order`
- `http://81.177.217.208:8080/app/item`
- `http://81.177.217.208:8080/app/stock-entry`
- `http://81.177.217.208:8080/app/asset`
- `http://81.177.217.208:8080/app/bom`
- `http://81.177.217.208:8080/app/work-order`
- `http://81.177.217.208:8080/app/quality-procedure`
- `http://81.177.217.208:8080/app/issue`
- `http://81.177.217.208:8080/app/lead`
- `http://81.177.217.208:8080/app/opportunity`
- `http://81.177.217.208:8080/app/web-page`
- `http://81.177.217.208:8080/app/query-report/Access%20Request%20Overview`

### Activepieces

- `http://81.177.217.208:18081/`
- Flow 1: `01-access-request-to-telegram`
- Flow 2: `02-telegram-callback-to-erpnext`

---

## 2. Учётные записи

Пароли не хранятся в этом файле и передаются отдельно.

| Система | Логин | Назначение |
|---|---|---|
| ERPNext | `Administrator` | проект, задачи, отчёт, все модули |
| AccessFlow | `admin@example.com` | React UI, заявки, пользователи |
| Activepieces | учётная запись из `.env` / регистрации | просмотр Flow и запусков |
| Telegram | `@ERPTestovoe_bot` | согласование заявки |

> Для ERPNext используйте `Administrator`: у `admin@example.com` в hosted-базе есть только AccessFlow-роли, поэтому Project/Task могут быть недоступны. Если нужен один аккаунт — выдать `admin@example.com` роль `System Manager` в ERPNext → Users.

---

## 3. Проверка с нуля — по шагам

### Шаг 0. Браузер

1. Откройте Chrome/Edge в обычном режиме.
2. Отключите Google Translate для домена `81.177.217.208` или используйте Incognito.
3. Не используйте расширения, которые переводят/меняют DOM.
4. Это важно для стабильности React UI Activepieces и AccessFlow.

---

### Шаг 1. Проверить доступность трёх систем

Откройте:

1. `http://81.177.217.208/`
2. `http://81.177.217.208:8080/app/home`
3. `http://81.177.217.208:18081/`

Ожидаемо:

- AccessFlow — страница входа;
- ERPNext — страница входа;
- Activepieces — страница входа/интерфейс.

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 2. ERPNext — проект и задачи

1. Войдите в ERPNext:
   - `http://81.177.217.208:8080/login`
   - пользователь `Administrator`;
   - пароль `ERPNEXT_ADMIN_PASSWORD` из `.env`.
2. Откройте `http://81.177.217.208:8080/app/project`.
3. В списке должен быть проект `AccessFlow` со статусом `Open`.
4. Откройте проект.
5. Проверьте 12 задач:
   - 7 `Completed`: Request Service, Integration Service, ERPNext, Telegram, Activepieces, тестирование, deployment;
   - 5 `Open`: мониторинг, backup, инструкция, пилот, security.
6. Откройте `http://81.177.217.208:8080/app/task`.
7. По умолчанию ERPNext показывает `Open` — должно быть видно 5 открытых задач.
8. Если нужны Completed — снимите фильтр `Open` или откройте проект: там видны все 12.

**Статус: ПОДТВЕРЖДЕНО.**
Проверено через hosted API: Project `PROJ-0001 / AccessFlow / Open`, Task count `12`.

---

### Шаг 3. ERPNext — отчёт по заявкам

Откройте:

`http://81.177.217.208:8080/app/query-report/Access%20Request%20Overview`

Ожидаемые колонки:

- Pending;
- Approved;
- Rejected;
- Total;
- Avg Approval (hours).

Фактические hosted-значения на момент проверки:

```text
Pending  = 5
Approved = 2
Rejected = 1
Total    = 8
Avg      = 0.00 ч
```

Если создать новые заявки, значения изменятся — это нормально.

**Статус: ПОДТВЕРЖДЕНО.**
Отчёт реально исполняется через Frappe Query Report.

---

### Шаг 4. ERPNext — заполненные модули

Проверьте, что списки не пустые:

| Модуль | Ссылка | Ожидаемо |
|---|---|---|
| Items | `/app/item` | 5 демо-товаров |
| Purchase Order | `/app/purchase-order` | 1 заказ |
| Sales Order | `/app/sales-order` | 1 заказ |
| Quotation | `/app/quotation` | 1 КП |
| Stock Entry | `/app/stock-entry` | 1 документ |
| Sales Invoice | `/app/sales-invoice` | 1 счёт |
| Purchase Invoice | `/app/purchase-invoice` | 1 счёт |
| Asset | `/app/asset` | 1 актив |
| BOM | `/app/bom` | 1 BOM |
| Work Order | `/app/work-order` | 1 заказ |
| Quality Procedure | `/app/quality-procedure` | 1 процедура |
| Issue | `/app/issue` | 1 обращение |
| Lead | `/app/lead` | 1 лид |
| Opportunity | `/app/opportunity` | 1 возможность |
| Web Page | `/app/web-page` | 1 страница `/accessflow-demo` |

**Статус: ПОДТВЕРЖДЕНО.**
Данные создаются bootstrap-ом и не являются только CSV/Markdown.

---

### Шаг 5. AccessFlow — вход и заявки

1. Откройте `http://81.177.217.208/`.
2. Войдите:
   - `admin@example.com`;
   - пароль `ADMIN_PASSWORD` из `.env`.
3. Проверьте:
   - Dashboard открывается;
   - `/requests` содержит заявки;
   - `/analytics` показывает KPI/графики;
   - `/users` доступен администратору.
4. Откройте любую заявку — должны быть статус, история, услуги, согласующий.

Hosted API подтвердил:

```text
AccessFlow login = 200
users            = 4
requests         = 8
```

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 6. Создание заявки

1. Войдите как `requester@example.com` или создайте пользователя через админку.
2. Откройте `/requests/new`.
3. Заполните:
   - сотрудник;
   - согласующий с Telegram ID;
   - услуги;
   - причину;
   - даты.
4. Отправьте заявку.
5. Проверьте, что она появилась в списке со статусом `Pending`.
6. Убедитесь, что requester не видит чужие заявки.

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 7. Telegram-согласование

1. Откройте `https://t.me/ERPTestovoe_bot`.
2. Нажмите Start, если бот ещё не открыт.
3. Создайте заявку, где approver имеет ваш Telegram ID.
4. Дождитесь сообщения с кнопками:
   - «Согласовать»;
   - «Отклонить».
5. Нажмите одну из кнопок.
6. Вернитесь в AccessFlow/ERPNext:
   - статус изменился на `Approved`/`Rejected`;
   - в истории есть решение из Telegram;
   - `telegram_message_id` заполнен;
   - повторное нажатие не меняет финальный статус.
7. Проверьте, что сообщение в Telegram обновилось/клавиатура убралась.

Подтверждённые реальные результаты:

```text
AR-2026-00027 → telegram_message_id = 12
AR-2026-00028 → Approved, decision_source = Telegram
```

**Статус: ПРОВЕРЕНО.**
Это была реальная отправка и реальное нажатие кнопки, не mock.

---

### Шаг 8. Activepieces

1. Откройте `http://81.177.217.208:18081/`.
2. Войдите в Activepieces.
3. Проверьте Flow:
   - `01-access-request-to-telegram` — `ENABLED`;
   - `02-telegram-callback-to-erpnext` — `ENABLED`.
4. Откройте последние запуски:
   - Flow 1 — `SUCCEEDED`;
   - Flow 2 — `SUCCEEDED`.
5. Убедитесь, что интерфейс не показывает `removeChild`.
6. Если ошибка появится — откройте Incognito без Google Translate/расширений.

Hosted Activepieces:

```text
HTTP 200
notranslate=True
```

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 9. Права и безопасность

Проверьте вручную/через API:

1. Requester:
   - не видит чужие заявки;
   - не может согласовать свою;
   - не может открыть `/users`;
   - не может вызвать `POST /api/v1/users`.
2. Approver:
   - не может согласовать заявку с чужим Telegram ID;
   - не может повторно изменить финальный статус.
3. `/api/v1/users`:
   - admin — 200;
   - requester — 403.
4. Секреты не отображаются в UI/логах.
5. `POST /api/v1/requests/.../sync` для чужой заявки — 403.

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 10. Повторный запуск / отсутствие дублей

1. Перезагрузите страницы.
2. Убедитесь, что данные не пропали.
3. При повторном bootstrap:
   - Project не дублируется;
   - 12 Task не дублируются;
   - Print Format/Notification не дублируются;
   - отчёт не дублируется.
4. В текущей hosted-базе:

```text
Project = 1
Task = 12
Report = 1
```

**Статус: ПОДТВЕРЖДЕНО.**

---

### Шаг 11. Проверка API (опционально)

```bash
# AccessFlow login
curl -s -X POST http://81.177.217.208/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin@example.com","password":"<ADMIN_PASSWORD>"}'

# Список пользователей (только admin)
curl -s http://81.177.217.208/api/v1/users \
  -H "Authorization: Bearer <TOKEN>"

# Заявки
curl -s http://81.177.217.208/api/v1/requests \
  -H "Authorization: Bearer <TOKEN>"
```

ERPNext login/API:

```bash
curl -s -c /tmp/erp.cookie -X POST \
  http://81.177.217.208:8080/api/method/login \
  -d 'usr=Administrator&pwd=<ERPNEXT_ADMIN_PASSWORD>'

curl -s -b /tmp/erp.cookie \
  'http://81.177.217.208:8080/api/method/frappe.client.get_count?doctype=Task'
```

Ожидаемо: AccessFlow login 200, users 4+, requests 8+, Task count 12.

**Статус: ПОДТВЕРЖДЕНО.**

---

## 4. Итоговая таблица приёмки

| Требование ТЗ | Статус | Где смотреть |
|---|---|---|
| ERPNext развёрнут | ПОДТВЕРЖДЕНО | `:8080/app/home` |
| Activepieces развёрнут | ПОДТВЕРЖДЕНО | `:18081` |
| Заявка — объект ERPNext | ПОДТВЕРЖДЕНО | `/app/access-request` |
| Статусы и история | ПОДТВЕРЖДЕНО | карточка заявки |
| Права/запрет self-approve | ПОДТВЕРЖДЕНО | проверка requester/approver |
| Telegram-уведомление | ПРОВЕРЕНО | `AR-2026-00027`, message_id 12 |
| Telegram-кнопки | ПРОВЕРЕНО | `AR-2026-00028` Approved |
| Возврат статуса в ERPNext | ПРОВЕРЕНО | `decision_source=Telegram` |
| Проект + задачи | ПОДТВЕРЖДЕНО | 12 Task, Project `AccessFlow` |
| Отчёт по заявкам | ПОДТВЕРЖДЕНО | Query Report, 5/2/1/8 |
| Демо-данные модулей | ПОДТВЕРЖДЕНО | 15+ списков |
| Инструменты/сервисные данные | ПОДТВЕРЖДЕНО | Print Format, Notification |
| `removeChild` mitigation | ПОДТВЕРЖДЕНО | hosted AP `notranslate=True` |
| GitHub | ПОДТВЕРЖДЕНО | репозиторий 200 |

---

## 5. Карта документации

| Файл | Что внутри |
|---|---|
| `README.md` | Быстрый старт, ссылки, демо-доступы, обзор проекта |
| `docs/ARCHITECTURE.md` | Архитектура, компоненты, потоки данных |
| `docs/BUSINESS_PROCESS.md` | Бизнес-процесс, статусы, роли, нестандартные кейсы |
| `docs/ADR.md` | Архитектурные решения и альтернативы |
| `docs/DATABASE.md` | Схемы БД, миграции, раздельные PostgreSQL-базы |
| `docs/DEPLOYMENT.md` | Переменные `.env`, Docker Compose, bootstrap, hosted-развёртывание |
| `docs/INTEGRATIONS.md` | ERPNext ↔ Activepieces ↔ Telegram, прокси, poller |
| `docs/SECURITY.md` | JWT, RBAC, IDOR, секреты, ограничения |
| `docs/TESTING.md` | План и результаты тестов |
| `docs/FINAL_AUDIT.md` | Исторический аудит требований и доказательства |
| `docs/REQUIREMENTS.md` | Трассировка требований к реализации |
| `docs/TASKS.md` | План работ и статусы задач |
| `docs/PROJECT_REPORT.md` | Краткий отчёт по проекту |
| `docs/INTERVIEW_PREPARATION.md` | Вопросы/ответы для собеседования |
| `docs/HOSTED_ACCEPTANCE_CHECKLIST.md` | Этот чек-лист hosted-проверки |
| `docs/github-projects.csv` | Импортируемый список задач для GitHub Projects |
| `docs/screenshots/` | Скриншоты UI |
| `docs/materials/` | Служебные вложения, если добавлены |
| `backend/*/README.md` | README каждого Go-сервиса |
| `frontend/README.md` | Frontend-разработка |

---

## 6. Что передать рекрутеру

1. Ссылку на AccessFlow: `http://81.177.217.208/`.
2. Ссылку на ERPNext: `http://81.177.217.208:8080/app/home`.
3. Ссылку на Activepieces: `http://81.177.217.208:18081/`.
4. Бота: `https://t.me/ERPTestovoe_bot`.
5. GitHub: `https://github.com/daniiiiiiiiiiil/AccessFlow`.
6. Логин/пароль ERPNext `Administrator`.
7. Логин/пароль AccessFlow `admin@example.com`.
8. Логин/пароль Activepieces.
9. При необходимости — Telegram ID approver для живой проверки.

Пароли передавать отдельным защищённым сообщением, не в этом файле и не в GitHub.
