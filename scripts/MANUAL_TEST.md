# Ручная проверка (для тебя и преподавателя)

Автор: Чепурных Артур

Базовый URL: `http://localhost:18080`

## 0. Поднять

```bash
cp .env.example .env
docker compose up --build
curl http://localhost:18080/ping
```

Ожидание: `{"status":"ok"}`

## 1. JWT

```bash
BASE=http://localhost:18080

curl -s -X POST $BASE/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"password1"}'

TOKEN=$(curl -s -X POST $BASE/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"password1"}' | jq -r .access_token)

# без токена → 401
curl -i $BASE/api/transactions
```

## 2. Бюджеты и транзакции

```bash
curl -s -X POST $BASE/api/budgets \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"category":"food","limit":100}'

curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":40,"category":"food","description":"lunch","date":"2026-01-12"}'

# валидация → 400
curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":0,"category":"food","date":"2026-01-12"}'
```

## 3. Превышение бюджета → 409

```bash
curl -i -X POST $BASE/api/transactions \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"amount":70,"category":"food","date":"2026-01-12"}'
```

Потом `GET /api/transactions` — лишней записи быть не должно.

## 4. Отчёт и кеш Redis

```bash
curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"
# cache_hit: false

curl -s "$BASE/api/reports/summary?from=2026-01-01&to=2026-01-31" \
  -H "Authorization: Bearer $TOKEN"
# cache_hit: true

docker compose logs ledger --tail=30
# report cache miss / report cache hit
```

## 5. CSV

```bash
curl -s $BASE/api/transactions/export.csv -H "Authorization: Bearer $TOKEN"

curl -s -X POST $BASE/api/transactions/import.csv \
  -H "Authorization: Bearer $TOKEN" --data-binary @testdata/transactions.csv
```

## 6. Данные переживают рестарт

```bash
docker compose restart ledger gateway
curl -s $BASE/api/transactions -H "Authorization: Bearer $TOKEN"
curl -s $BASE/api/budgets -H "Authorization: Bearer $TOKEN"
```

## 7. Google Таблицы

1. Создать таблицу, листы `Transactions`, `Budgets`, `Report`.
2. Вставить `google-sheets/Code.gs`.
3. `ngrok http 18080` → в меню Spendwise указать URL.
4. Login → отправить транзакцию → Load report.

## 8. Автотест рубрики

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\rubric_check.ps1
```
