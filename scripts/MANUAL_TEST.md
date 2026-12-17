# Ручные проверки

Автор: Чепурных Артур

Base: `http://localhost:18080`

## Старт

```bash
cp .env.example .env
docker compose up --build
curl http://localhost:18080/ping
```

## Auth

```bash
BASE=http://localhost:18080

curl -s -X POST $BASE/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"password1"}'

TOKEN=$(curl -s -X POST $BASE/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"password1"}' | jq -r .access_token)

curl -i $BASE/api/transactions
```

## Бюджеты и транзакции

```bash
curl -s -X POST $BASE/api/budgets \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"category":"food","limit":100}'

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":40,"category":"food","description":"lunch","date":"2026-01-12"}'

curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":0,"category":"food","date":"2026-01-12"}'
```

## Превышение бюджета (409)

```bash
curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":70,"category":"food","date":"2026-01-12"}'
```

## Отчёт и Redis

```bash
curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"

curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"
curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s http://localhost:19093/metrics
docker compose logs ledger --tail=40
```

Ключи: `report:summary:v<n>:<user>:<from>:<to>`, `budgets:<user>`.  
Инвалидация отчёта: `INCR report:ver:<user>`.

## CSV

```bash
curl -s $BASE/api/transactions/export.csv -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions/import.csv \
  -H "Authorization: Bearer $TOKEN" --data-binary @testdata/transactions.csv
```

## Рестарт

```bash
docker compose restart ledger gateway
curl -s $BASE/api/transactions -H "Authorization: Bearer $TOKEN"
curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"
```

## Google Таблицы

1. Листы `Transactions`, `Budgets`, `Report`.
2. Apps Script: `google-sheets/Code.gs`.
3. Туннель: `ngrok http 18080`.
4. Spendwise: URL API → Login → транзакция / отчёт.
