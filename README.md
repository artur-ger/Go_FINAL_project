# Система аналитики личных трат

Автор: Чепурных Артур

Микросервисы на Go: Gateway (HTTP + JWT), Auth и Ledger (gRPC), PostgreSQL, Redis. UI — Google Таблицы.

```
Клиент → Gateway :8080 → Auth :9091 / Ledger :9090
                              ↓
                         PostgreSQL + Redis
```

## Ссылки

- Репозиторий: https://github.com/artur-ger/Go_FINAL_project
- Google Таблица: https://docs.google.com/spreadsheets/d/1ETOR7JUDgBBCbkyiyGBpu_oFADpPmygXD_-7yK-7D3g/edit?usp=sharing
- Swagger: `http://localhost:18080/docs`

## Быстрый старт

```bash
cp .env.example .env
docker compose up --build
curl -s http://localhost:18080/ping
```

Gateway: **http://localhost:18080** (в контейнере `:8080`).

Сервисы: `postgres`, `redis`, `migrate`, `auth`, `ledger`, `gateway`.

- Swagger: http://localhost:18080/docs
- OpenAPI: http://localhost:18080/openapi.yaml (`docs/openapi.yaml`)
- Конфиг: `.env.example`

## API

```bash
BASE=http://localhost:18080

curl -s -X POST $BASE/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"demo@example.com","password":"password1"}'

TOKEN=$(curl -s -X POST $BASE/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"demo@example.com","password":"password1"}' | jq -r .access_token)

curl -i $BASE/api/transactions

curl -s -X POST $BASE/api/budgets \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"category":"food","limit":100}'

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":40,"category":"food","description":"lunch","date":"2026-01-12"}'

curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":70,"category":"food","date":"2026-01-12"}'

curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"
curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"
curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s http://localhost:19093/metrics

curl -s $BASE/api/transactions/export.csv -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions/import.csv \
  -H "Authorization: Bearer $TOKEN" --data-binary @testdata/transactions.csv

curl -s -X POST $BASE/api/transactions/bulk \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"items":[{"amount":5,"category":"misc","date":"2026-01-20"}]}'
```

В PowerShell JSON удобно класть в файл: `curl.exe --data-binary "@file.json"`.

```json
{"error":{"code":"VALIDATION_ERROR","message":"..."}}
```

Коды: `201`, `400`, `401`, `409`, `500`.

## Тесты

```bash
go test ./... -count=1 -coverprofile=cover.out
go tool cover -func=cover.out
```

## Google Таблицы

Скрипт: `google-sheets/Code.gs`. Инструкция: `google-sheets/SETUP.md`.

1. Листы `Transactions`, `Budgets`, `Report`.
2. Шапка `Transactions`: `amount | category | description | date`.
3. Apps Script → вставить `Code.gs`.
4. `docker compose up`, затем туннель: `ngrok http 18080` или `cloudflared tunnel --url http://localhost:18080`.
5. Меню Spendwise: URL API → Login → отправить транзакцию → Load report.

## Redis

- env: `REDIS_ADDR`, `REDIS_DB`, `REDIS_PASSWORD`
- старт: `redis connected` / `redis unavailable, starting without cache`
- отчёт: `report:summary:v<n>:<user>:<from>:<to>`, TTL `REPORT_CACHE_TTL` (30s)
- бюджеты: `budgets:<user>`, TTL `BUDGETS_CACHE_TTL` (20s), `DEL` после upsert
- инвалидация отчёта: `INCR report:ver:<user>`
- таймауты: dial 2s, read/write 500ms, `MaxRetries` 1
- метрики: `http://localhost:19093/metrics`

## Без Compose

Нужны PostgreSQL, Redis, Go 1.22+.

```bash
export DATABASE_URL=postgres://spendwise:spendwise@localhost:5432/spendwise?sslmode=disable
export REDIS_ADDR=localhost:6379
export REDIS_DB=0
export JWT_SECRET=change-me-to-a-long-random-secret
go run ./cmd/migrate
go run ./cmd/auth
go run ./cmd/ledger
go run ./cmd/gateway
```

Protobuf: `buf generate` (сгенерированное в `gen/`).
