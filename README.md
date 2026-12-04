# personal-task-tracker

Трекер задач для себя и пары знакомых: проекты, канбан, напоминания и утренний список дел в Telegram. 

Регистрации нет, пользователей заводит админ.

## Стек

- `backend/` — Go, PostgreSQL 16. В одном процессе API, Telegram-бот (long polling) и планировщик напоминаний. Миграции накатываются при старте.
- `frontend/` — React, TypeScript, Tailwind.
- `deploy/` — Caddyfile и скрипт бэкапа.

В проде всё крутится в docker compose: `postgres`, `app` и `caddy`, который раздаёт фронт, проксирует `/api` и сам получает сертификат.

## Локально

Нужны Go, Node.js, Docker и make.

```bash
cp .env.example .env
```

В `.env` заполнить `SESSION_SECRET` (`openssl rand -base64 48`), `ADMIN_LOGIN`, `ADMIN_PASSWORD` и пароль базы — он же в `DATABASE_URL`.

Если 5432 занят локальным постгресом, поставить `DEV_DB_PORT=5433` и тот же порт в `DATABASE_URL`.

```bash
make dev-db        # postgres в докере
make dev-backend   # API на :8080
make dev-frontend  # http://localhost:5173
```

Админ создаётся при первом запуске, только если в базе ещё нет ни одного админа. Потом `ADMIN_*` можно не трогать.

Ещё:

```bash
make test    # интеграционные тесты идут на базе из DATABASE_URL, каждый в своей схеме
make lint
make build
```

### Бот

Без `BOT_TOKEN` всё работает, просто без Telegram.

Для локальной проверки лучше завести отдельного бота: один токен нельзя одновременно слушать с ноута и с сервера. Токен и username (без `@`) — в `BOT_TOKEN` и `BOT_USERNAME`. Пока `APP_URL` смотрит на localhost, ссылки бот шлёт текстом: кнопки с localhost Telegram не принимает.

## Деплой

1. A-запись `task` → IP сервера. Проверить, что `ping task.asmanlabs.com` отвечает нужным IP, иначе Caddy не получит сертификат.
2. Docker: `curl -fsSL https://get.docker.com | sh`
3. Склонировать репозиторий, `cp .env.example .env`, заполнить:

   ```
   APP_ENV=production
   APP_URL=https://task.asmanlabs.com
   DOMAIN=task.asmanlabs.com
   POSTGRES_USER=tracker
   POSTGRES_PASSWORD=...
   POSTGRES_DB=tracker
   SESSION_SECRET=...
   BOT_TOKEN=...
   BOT_USERNAME=...
   ADMIN_LOGIN=...
   ADMIN_PASSWORD=...
   DEFAULT_TIMEZONE=Asia/Bishkek
   ```

   `DATABASE_URL` и `HTTP_ADDR` в проде не нужны, их задаёт compose. `chmod 600 .env`.

4. `docker compose up -d --build`
5. https://task.asmanlabs.com/healthz должен вернуть `{"status":"ok"}`. Логи: `docker compose logs -f app caddy`.

Обновление:

```bash
git pull && docker compose up -d --build
```

## Бэкапы

`deploy/backup.sh` делает `pg_dump` в `backups/` и чистит копии старше 7 дней. В cron:

```
30 3 * * * cd /path/to/personal-task-tracker && ./deploy/backup.sh >> backups/backup.log 2>&1
```

Восстановить:

```bash
gunzip -c backups/tracker-YYYYMMDD-HHMMSS.sql.gz | docker compose exec -T postgres psql -U tracker -d tracker
```

Копии иногда забирать к себе, на том же сервере от них мало толку.
