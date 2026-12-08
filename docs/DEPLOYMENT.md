# Развёртывание

## 1. Требования

- Ubuntu 22.04 LTS (рекомендуется) или Windows + Docker Desktop для локального demo.
- Docker Engine 24+ / Docker Compose v2.
- 4 CPU, 8 ГБ RAM, 20 ГБ диска (ERPNext + Activepieces + Kafka + Go).
- Свободные порты: 80, 8080, 18081, 18082 (и 55432/16379/19092 для debug).
- Публичный DNS-домен и TLS-сертификат — для Telegram webhook.
- Доступ к `registry.npmjs.org` и Docker Hub/GHCR при сборке.

## 2. Клонирование и настройка

```bash
git clone <YOUR_REPOSITORY_URL> access-management-system
cd access-management-system
cp .env.example .env
```

Заполните `.env`:

- `ERPNEXT_ADMIN_PASSWORD`, `ERPNEXT_DB_ROOT_PASSWORD`;
- `ERPNEXT_API_KEY` / `ERPNEXT_API_SECRET` (случайные, не из Git);
- `ERPNEXT_INTEGRATION_TOKEN`, `ERPNEXT_WEBHOOK_SECRET`;
- `JWT_SECRET` (≥32 символа), `INTERNAL_API_TOKEN`;
- `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_FULL_NAME` — стартовый администратор, создаётся всегда, независимо от `SEED_DEMO_DATA`;
- `ERP_SETUP_COUNTRY` (по умолчанию `Russian Federation`), `ERP_SETUP_CURRENCY`, `ERP_SETUP_TIMEZONE`, `ERP_SETUP_COMPANY_NAME`, `ERP_SETUP_COMPANY_ABBR`, `ERP_SETUP_DOMAIN` — первый setup ERPNext выполняется bootstrap-скриптом, без ручного wizard и без потери поля страны;
- `POSTGRES_PASSWORD`, `REDIS_PASSWORD`;
- `REQUEST_DATABASE_URL`, `INTEGRATION_DATABASE_URL`, `NOTIFICATION_DATABASE_URL` — отдельные логические PostgreSQL-базы;
- `ACTIVEPIECES_*` (JWT secret ≥32, encryption key 32 hex, passwords);
- `TELEGRAM_*` (после создания бота);
- `SEED_DEMO_DATA=true` для demo, `false` для production.

Генерация секретов:

```bash
openssl rand -hex 32
openssl rand -hex 16   # encryption key
```

### Существующий volume PostgreSQL

На чистом volume `deployments/postgres/init-databases.sql` создаёт три БД автоматически. Если volume уже существовал до этого изменения, создайте их один раз:

```bash
docker compose exec postgres psql -U access -d postgres \
  -c 'CREATE DATABASE accessflow_request OWNER access' \
  -c 'CREATE DATABASE accessflow_integration OWNER access' \
  -c 'CREATE DATABASE accessflow_notification OWNER access'
```

## 3. Запуск

```bash
docker compose up -d
docker compose ps
docker compose logs -f erpnext-bootstrap
```

Ожидаемые этапы:

1. MariaDB/Redis ERPNext healthy.
2. `erpnext-configurator` пишет common config.
3. `erpnext-create-site` создаёт site `frontend` (идемпотентно).
4. `erpnext-bootstrap` устанавливает `access_management`, создаёт роли/пользователей/сервисы/webhooks.
5. Каждый сервис с PostgreSQL применяет встроенные миграции при старте (advisory lock исключает гонку).
6. `kafka-init` создаёт топики.
7. Go-сервисы становятся healthy.
8. `frontend` поднимает Nginx.

Проверка:

```bash
curl -s http://localhost:8080/api/method/ping
curl -s http://localhost:18081/api/v1/health
curl -s http://localhost:18082/healthz
curl -s http://localhost/healthz
```

## 4. ERPNext

- URL: `http://SERVER:8080`.
- Логин: `Administrator` / `ERPNEXT_ADMIN_PASSWORD`.
- Demo-пользователи: `requester@example.com`, `approver@example.com`, `admin@example.com` (пароль `DEMO_PASSWORD`).
- Роли: Access Requester/Approver/Admin/Integration.
- DocType: Access Request.
- Webhooks: 4 записи; URL Activepieces обновляется bootstrap-скриптом после создания Flow.
- API key integration-пользователя записывается в `__Auth`; секрет не хранится в Git.

Если нужно пересоздать demo-данные:

```bash
docker compose run --rm --no-deps erpnext-bootstrap
```

Bootstrap идемпотентен: роли/пользователи/сервисы обновляются, заявки не дублируются (проверка `count(Access Request) > 0`).

## 5. Activepieces

- URL: `http://SERVER:18081`.
- Первый администратор создаётся скриптом/вручную; логин `ACTIVEPIECES_ADMIN_EMAIL`.
- Flow-шаблоны: `activepieces/flows/01-access-request-to-telegram.json`, `02-telegram-callback-to-erpnext.json`.
- Импорт/обновление:

```bash
node activepieces/scripts/setup-flows.mjs
```

Скрипт подставляет секреты из `.env`, создаёт/обновляет Flow, публикует и включает. Он печатает ID и webhook URL.

После этого обновите ERPNext webhook:

```bash
docker compose run --rm --no-deps \
  -e ACTIVEPIECES_WEBHOOK_URL=http://ap-app/api/v1/webhooks/<FLOW1_ID> \
  erpnext-bootstrap
```

> `AP_PIECES_SYNC_MODE=NONE` отключает тяжёлую облачную синхронизацию 12k pieces. В образе/БД уже есть webhook piece. Если каталог пуст, временно включите `OFFICIAL_AUTO`, дождитесь синхронизации или установите нужный piece вручную.

## 6. Telegram

1. BotFather → `/newbot` → token, username.
2. `.env`:
   ```env
   TELEGRAM_BOT_TOKEN=...
   TELEGRAM_BOT_USERNAME=...
   TELEGRAM_BOT_URL=https://t.me/...
   TELEGRAM_WEBHOOK_SECRET=$(openssl rand -hex 32)
   ```
3. Заполните `telegram_user_id`/`telegram_chat_id` у approver в ERPNext.
4. Перезапустите AP app/worker, чтобы Code steps получили новый токен:
   ```bash
   docker compose up -d --force-recreate ap-app ap-worker
   ```
5. Установите webhook:
   ```bash
   curl -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/setWebhook" \
     -H "Content-Type: application/json" \
     -d "{\"url\":\"https://YOUR_DOMAIN/api/v1/webhooks/<FLOW2_ID>\",\"secret_token\":\"${TELEGRAM_WEBHOOK_SECRET}\",\"allowed_updates\":[\"callback_query\"]}"
   ```
6. Проверьте:
   ```bash
   curl "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getWebhookInfo"
   ```
7. Нажмите Start у бота от имени approver; создайте заявку.

## 7. Nginx и HTTPS

В комплекте frontend-Nginx обслуживает SPA и проксирует `/api/` на `api-gateway:8080`. Он не терминирует TLS.

Рекомендуемая production-схема:

- внешний Nginx/Caddy/Traefik на 443;
- `app.example.com` → `127.0.0.1:80` (Frontend);
- `erp.example.com` → `127.0.0.1:8080` (ERPNext);
- `flows.example.com` → `127.0.0.1:18081` (Activepieces);
- TLS Let's Encrypt;
- HSTS, security headers;
- ограничение доступа к ERPNext/Activepieces по IP/VPN.

Пример внешнего Nginx:

```nginx
server {
  listen 443 ssl http2;
  server_name app.example.com;
  ssl_certificate /etc/letsencrypt/live/app.example.com/fullchain.pem;
  ssl_certificate_key /etc/letsencrypt/live/app.example.com/privkey.pem;
  location / {
    proxy_pass http://127.0.0.1:80;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
  }
}

server {
  listen 443 ssl http2;
  server_name flows.example.com;
  client_max_body_size 4m;
  location / {
    proxy_pass http://127.0.0.1:18081;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
  }
}
```

`ACTIVEPIECES_PUBLIC_URL=https://flows.example.com`, `ERPNEXT_PUBLIC_URL=https://erp.example.com`, `APP_BASE_URL=https://app.example.com`.

Telegram webhook URL: `https://flows.example.com/api/v1/webhooks/<FLOW2_ID>`.

## 8. Health checks

```bash
curl -s http://localhost/healthz
curl -s http://localhost:18082/healthz
curl -s http://localhost:18082/readyz
curl -s http://localhost:18081/api/v1/health
curl -s http://localhost:8080/api/method/ping
```

`readyz` Gateway проверяет Redis, Request Service, Integration Service. Notification `/readyz` вернёт 503 без Telegram token — это ожидаемо; `/healthz` остаётся 200.

## 9. Логи и диагностика

```bash
docker compose logs -f api-gateway request-service integration-service
docker compose logs -f erpnext-bootstrap erpnext-queue-short
docker compose logs -f ap-app ap-worker
```

Типовые проблемы:

| Проблема | Решение |
|---|---|
| `port 5432 already allocated` | не публикуйте 5432; используйте 55432 |
| ERPNext bootstrap `Module import failed` | у DocType нет `.py` контроллера / app не установлен в образ |
| AP 415 | добавьте `Content-Type: application/json` в Webhook Headers |
| AP Flow не включается | worker не подключён к Socket.IO; `AP_FRONTEND_URL=http://ap-app:80` для worker |
| Telegram webhook не ставится | нет HTTPS/публичного домена |
| `approver has no Telegram` | заполните `telegram_user_id` |
| `callback 403` | from.id не равен approver_telegram_id |
| Kafka reader errors | проверьте `KAFKA_ADVERTISED_LISTENERS` и `kafka-init` |

## 10. Обновление

```bash
git pull
docker compose build
docker compose up -d
node activepieces/scripts/setup-flows.mjs
```

Перед обновлением:

```bash
docker compose exec -T erpnext-db mariadb-dump -uroot -p"$ERPNEXT_DB_ROOT_PASSWORD" --all-databases > backup-erp.sql
docker compose exec -T postgres pg_dump -U access accessflow_request > backup-request.sql
docker compose exec -T postgres pg_dump -U access accessflow_integration > backup-integration.sql
docker compose exec -T postgres pg_dump -U access accessflow_notification > backup-notification.sql
docker compose exec -T ap-postgres pg_dump -U activepieces activepieces > backup-ap.sql
```

## 11. Публикация на GitHub

Репозиторий и GitHub Projects создаёт пользователь самостоятельно.

```bash
git init
git add .
git commit -m "feat: AccessFlow ERPNext + Activepieces + Telegram + Go + React"
git branch -M main
git remote add origin <YOUR_REPOSITORY_URL>
git push -u origin main
```

Проверьте, что `.env` не добавлен:

```bash
git status --short
git ls-files | findstr /i ".env"
```

В GitHub Actions Secrets добавьте (если планируете интеграционные job'ы):

- `ERPNEXT_API_KEY`
- `ERPNEXT_API_SECRET`
- `TELEGRAM_BOT_TOKEN`
- `JWT_SECRET`
- `POSTGRES_PASSWORD`

Базовый CI не требует секретов: gofmt, `go vet`, `go test`, сборка, frontend build, `docker compose config`.

Оставьте ссылки:

```text
GITHUB_REPOSITORY_URL=
GITHUB_PROJECTS_URL=
```

## 12. Остановка

```bash
docker compose down          # сохранить volumes
docker compose down -v       # удалить данные (только для чистого demo!)
```

## 13. Ограничения текущего окружения

- Локальная разработка велась на Windows/Docker Desktop; целевой сервер — Ubuntu 22.04.
- Полноценный Telegram E2E требует публичного HTTPS-домена; в локальной проверке использован mock + synthetic callback.
- Один Kafka-брокер и один экземпляр каждого сервиса — demo-конфигурация.
