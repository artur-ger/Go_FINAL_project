# Система аналитики личных трат

Автор: Чепурных Артур

Микросервисы на Go: Gateway (HTTP + JWT), Auth и Ledger (gRPC), PostgreSQL, Redis. UI — Google Таблицы.

```
Клиент → Gateway :8080 → Auth :9091 / Ledger :9090
                              ↓
                         PostgreSQL + Redis
```

## Ссылки для сдачи

- Репозиторий: _(вставить URL GitHub)_
- Google Таблица (пример + демо сценария): _(вставить ссылку, доступ «все у кого есть ссылка»)_
- OpenAPI / Swagger после запуска: `http://localhost:18080/docs`

## Быстрый старт (для проверки преподавателем)

```bash
cp .env.example .env
docker compose up --build
curl -s http://localhost:18080/ping
# {"status":"ok"}
```

Gateway снаружи: **http://localhost:18080** (порт задан в `docker-compose.yml`; внутри контейнера слушаем `:8080`).

Сервисы в compose: `postgres`, `redis`, `migrate`, `auth`, `ledger`, `gateway`.

Swagger: http://localhost:18080/docs  
OpenAPI: http://localhost:18080/openapi.yaml и файл `docs/openapi.yaml`  
Конфиг: `.env.example`

## API (JWT) — примеры curl

```bash
BASE=http://localhost:18080

curl -s -X POST $BASE/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"demo@example.com","password":"password1"}'

TOKEN=$(curl -s -X POST $BASE/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"demo@example.com","password":"password1"}' | jq -r .access_token)

# без токена → 401
curl -i $BASE/api/transactions

curl -s -X POST $BASE/api/budgets \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"category":"food","limit":100}'

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":40,"category":"food","description":"lunch","date":"2026-01-12"}'

# превышение бюджета → 409, запись не создаётся
curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":70,"category":"food","date":"2026-01-12"}'

# отчёт: первый вызов cache_hit=false, повтор — true (логи: docker compose logs ledger)
curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"

curl -s $BASE/api/transactions/export.csv -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions/import.csv \
  -H "Authorization: Bearer $TOKEN" --data-binary @testdata/transactions.csv

curl -s -X POST $BASE/api/transactions/bulk \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"items":[{"amount":5,"category":"misc","date":"2026-01-20"}]}'
```

На Windows PowerShell удобнее писать JSON в файл и вызывать `curl.exe --data-binary "@file.json"`.

Формат ошибок:

```json
{"error":{"code":"VALIDATION_ERROR","message":"..."}}
```

Коды: `201` создание, `400` валидация, `401` без JWT, `409` бюджет превышен, `500` внутренняя ошибка.

## Тесты

```bash
go test ./... -count=1 -coverprofile=cover.out
go tool cover -func=cover.out
```

## Google Таблицы

Скрипт: `google-sheets/Code.gs`. Краткая инструкция: `google-sheets/SETUP.md`.

### Подключение (повторить сценарий)

1. Открыть пример таблицы по ссылке выше **или** создать свою с листами `Transactions`, `Budgets`, `Report`.
2. Шапка `Transactions`: `amount | category | description | date`.
3. Расширения → Apps Script → вставить `google-sheets/Code.gs` → сохранить.
4. Поднять Gateway **локально** (`docker compose up` → `http://localhost:18080`).  
   Google Sheets не ходит на localhost, поэтому на том же компе поднимают **туннель** — он даёт временный публичный URL на ваш локальный Gateway:
   - `ngrok http 18080` **или**
   - `cloudflared tunnel --url http://localhost:18080`  
   Пока туннель и Docker запущены — таблица работает. Это не отдельный облачный сервер.
5. В таблице меню **Spendwise**:
   - Save API settings → этот публичный URL из туннеля (без `/` в конце)
   - Login → email/пароль пользователя API (например `demo@example.com` / `password1` после register)
   - заполнить строку транзакции → **Send selected transaction** (в колонке E появится `id`)
   - **Load report** → лист `Report` заполнится сводкой

### Демонстрация сценария

В приложенной таблице уже выполнен сценарий: транзакция отправлена в API (есть `id`), отчёт загружен на лист `Report`.

## Локально без Compose

Нужны PostgreSQL, Redis, Go 1.22+.

```bash
export DATABASE_URL=postgres://spendwise:spendwise@localhost:5432/spendwise?sslmode=disable
export REDIS_ADDR=localhost:6379
export JWT_SECRET=change-me-to-a-long-random-secret
go run ./cmd/migrate
go run ./cmd/auth
go run ./cmd/ledger
go run ./cmd/gateway
```

Protobuf: `buf generate` (готовые файлы в `gen/`).
