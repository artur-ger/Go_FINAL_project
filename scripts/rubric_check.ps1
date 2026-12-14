$ErrorActionPreference = "Continue"
$env:GOTOOLCHAIN = "local"
$Base = if ($env:BASE) { $env:BASE } else { "http://localhost:18080" }
$tmp = Join-Path $PWD "scripts\_tmp"
New-Item -ItemType Directory -Force -Path $tmp | Out-Null

$results = @()
function Add-Result($id, $title, $ok, $detail) {
  $script:results += [pscustomobject]@{ Id = $id; Title = $title; OK = [bool]$ok; Detail = $detail }
  $mark = if ($ok) { "OK" } else { "FAIL" }
  Write-Host ("[{0}] {1}: {2} — {3}" -f $id, $mark, $title, $detail)
}

function Write-JsonFile($path, $obj) {
  ($obj | ConvertTo-Json -Compress -Depth 8) | Set-Content -Path $path -Encoding ascii -NoNewline
}

function Curl-Api {
  param($Method, $Path, $JsonFile, $Token, $RawFile, $OutFile)
  $args = @("-sS", "-w", "`n%{http_code}", "-X", $Method, "$Base$Path")
  if ($Token) { $args += @("-H", "Authorization: Bearer $Token") }
  if ($JsonFile) { $args += @("-H", "Content-Type: application/json", "--data-binary", "@$JsonFile") }
  if ($RawFile) { $args += @("-H", "Content-Type: text/csv", "--data-binary", "@$RawFile") }
  if ($OutFile) {
    $args = @("-sS", "-o", $OutFile, "-w", "%{http_code}", "-X", $Method, "$Base$Path")
    if ($Token) { $args += @("-H", "Authorization: Bearer $Token") }
    if ($JsonFile) { $args += @("-H", "Content-Type: application/json", "--data-binary", "@$JsonFile") }
    if ($RawFile) { $args += @("-H", "Content-Type: text/csv", "--data-binary", "@$RawFile") }
    $code = & curl.exe @args
    $body = if (Test-Path $OutFile) { Get-Content $OutFile -Raw -ErrorAction SilentlyContinue } else { "" }
    return @{ Status = [int]$code; Body = "$body" }
  }
  $out = & curl.exe @args 2>&1 | Out-String
  $lines = $out.TrimEnd().Split("`n")
  $code = [int]$lines[-1]
  $body = if ($lines.Length -gt 1) { ($lines[0..($lines.Length-2)] -join "`n") } else { "" }
  return @{ Status = $code; Body = $body }
}

# C1
$c1files = (Test-Path "README.md") -and (Test-Path ".env.example")
$ping = Curl-Api GET "/ping"
$readme = Get-Content "README.md" -Raw
$c1docs = ($readme -match "openapi|/docs") -and ($readme -match "/api/")
Add-Result 1 "Репозиторий и запуск" ($c1files -and $ping.Status -eq 200 -and $c1docs) "files=$c1files ping=$($ping.Status) docs=$c1docs"

# Auth
$email = "rubric_$([guid]::NewGuid().ToString('N').Substring(0,8))@example.com"
Write-JsonFile "$tmp\reg.json" @{ email = $email; password = "password1" }
$reg = Curl-Api POST "/api/auth/register" -JsonFile "$tmp\reg.json" -OutFile "$tmp\reg.out"
$token = $null
try { $token = (Get-Content "$tmp\reg.out" -Raw | ConvertFrom-Json).access_token } catch {}

# C2
Write-JsonFile "$tmp\bad.json" @{ amount = 0; category = "food"; date = "2026-01-01" }
$badTx = Curl-Api POST "/api/transactions" -JsonFile "$tmp\bad.json" -Token $token -OutFile "$tmp\bad.out"
Write-JsonFile "$tmp\budget.json" @{ category = "food"; limit = 100 }
$budgetPost = Curl-Api POST "/api/budgets" -JsonFile "$tmp\budget.json" -Token $token -OutFile "$tmp\budget.out"
$budgetGet = Curl-Api GET "/api/budgets" -Token $token -OutFile "$tmp\budgets.out"
Write-JsonFile "$tmp\tx.json" @{ amount = 25.5; category = "food"; description = "test"; date = "2026-01-15" }
$txPost = Curl-Api POST "/api/transactions" -JsonFile "$tmp\tx.json" -Token $token -OutFile "$tmp\tx.out"
$txGet = Curl-Api GET "/api/transactions" -Token $token -OutFile "$tmp\txs.out"
$badBody = Get-Content "$tmp\bad.out" -Raw -ErrorAction SilentlyContinue
$badHasError = "$badBody" -match '"error"'
$c2 = ($budgetPost.Status -eq 201) -and ($budgetGet.Status -eq 200) -and ($txPost.Status -eq 201) -and ($txGet.Status -eq 200) -and ($badTx.Status -eq 400) -and $badHasError
Add-Result 2 "Базовое API" $c2 "budgetPost=$($budgetPost.Status) txPost=$($txPost.Status) bad=$($badTx.Status) errorEnvelope=$badHasError"

# C3
Write-JsonFile "$tmp\budget2.json" @{ category = "food"; limit = 150 }
$budgetUpsert = Curl-Api POST "/api/budgets" -JsonFile "$tmp\budget2.json" -Token $token -OutFile "$tmp\budget2.out"
$budgetGet2 = Curl-Api GET "/api/budgets" -Token $token -OutFile "$tmp\budgets2.out"
$foodCount = 0
try { $foodCount = @(((Get-Content "$tmp\budgets2.out" -Raw | ConvertFrom-Json).items) | Where-Object { $_.category -eq "food" }).Count } catch {}
$goose = (Test-Path "migrations\00001_init.sql") -and ((Get-Content "migrations\00001_init.sql" -Raw) -match "goose")
$migratePkg = Select-String -Path "internal\migrate\migrate.go" -Pattern "goose" -Quiet
$c3 = $goose -and $migratePkg -and ($budgetUpsert.Status -eq 201) -and ($foodCount -eq 1)
Add-Result 3 "PostgreSQL + миграции" $c3 "goose=$goose upsert=$($budgetUpsert.Status) foodBudgets=$foodCount"

# C4
$before = 0
try { $before = @((Get-Content "$tmp\txs.out" -Raw | ConvertFrom-Json).items).Count } catch {}
Write-JsonFile "$tmp\over.json" @{ amount = 200; category = "food"; date = "2026-01-16" }
$over = Curl-Api POST "/api/transactions" -JsonFile "$tmp\over.json" -Token $token -OutFile "$tmp\over.out"
$overBody = Get-Content "$tmp\over.out" -Raw -ErrorAction SilentlyContinue
$overOk = ($over.Status -eq 409) -and ("$overBody" -match "BUDGET_EXCEEDED|error")
$report = Curl-Api GET "/api/reports/summary?from=2026-01-01&to=2026-01-31" -Token $token -OutFile "$tmp\report.out"
$csv = Curl-Api GET "/api/transactions/export.csv" -Token $token -OutFile "$tmp\export.csv"
$txGet2 = Curl-Api GET "/api/transactions" -Token $token -OutFile "$tmp\txs2.out"
$after = 0
try { $after = @((Get-Content "$tmp\txs2.out" -Raw | ConvertFrom-Json).items).Count } catch {}
$csvBody = Get-Content "$tmp\export.csv" -Raw -ErrorAction SilentlyContinue
$c4 = $overOk -and ($report.Status -eq 200) -and ($csv.Status -eq 200) -and ("$csvBody" -match "category") -and ($before -eq $after)
Add-Result 4 "Бизнес-правило + отчёт + CSV" $c4 "over=$($over.Status) report=$($report.Status) csv=$($csv.Status) stable=$($before -eq $after)"

# C5
$testOut = & go test ./internal/domain ./internal/gateway ./internal/ledger ./internal/auth -count=1 "-coverprofile=cover.out" 2>&1 | Out-String
$testOk = $LASTEXITCODE -eq 0
$domainTable = Select-String -Path "internal\domain\domain_test.go" -Pattern "cases := \[\]struct" -Quiet
$httpTests = Select-String -Path "internal\gateway\handlers_test.go" -Pattern "httptest" -Quiet
$coverExists = Test-Path "cover.out"
Add-Result 5 "Тестирование" ($testOk -and $domainTable -and $httpTests -and $coverExists) "goTest=$testOk table=$domainTable http=$httpTests cover=$coverExists"

# C6
$r1 = Curl-Api GET "/api/reports/summary?from=2026-01-01&to=2026-01-31" -Token $token -OutFile "$tmp\r1.out"
$r2 = Curl-Api GET "/api/reports/summary?from=2026-01-01&to=2026-01-31" -Token $token -OutFile "$tmp\r2.out"
$j1 = $null; $j2 = $null
try { $j1 = Get-Content "$tmp\r1.out" -Raw | ConvertFrom-Json } catch {}
try { $j2 = Get-Content "$tmp\r2.out" -Raw | ConvertFrom-Json } catch {}
$logs = docker compose logs ledger --tail=80 2>&1 | Out-String
$c6 = ($r1.Status -eq 200) -and ($r2.Status -eq 200) -and ($j2.cache_hit -eq $true) -and ($logs -match "cache hit|cache miss")
Add-Result 6 "Redis кеш отчёта" $c6 "first=$($j1.cache_hit) second=$($j2.cache_hit) logs=$($logs -match 'cache')"

# C7
$compose = Get-Content "docker-compose.yml" -Raw
$hasLedger = $compose -match "(?m)^\s*ledger:"
$grpcServer = (Get-Content "cmd\ledger\main.go" -Raw) -match "grpc.NewServer"
$grpcClient = (Get-Content "cmd\gateway\main.go" -Raw) -match "NewLedgerServiceClient|grpc.NewClient"
$map = (Get-Content "internal\gateway\httperr.go" -Raw) -match "FailedPrecondition|MapGRPC"
Add-Result 7 "gRPC-разделение" ($hasLedger -and $grpcServer -and $grpcClient -and $map) "ledger=$hasLedger server=$grpcServer client=$grpcClient map=$map"

# C8
$noAuth = Curl-Api GET "/api/transactions" -OutFile "$tmp\noauth.out"
$jwtFlow = $token -and $token.Length -gt 20
$envCfg = ((Get-Content "internal\config\config.go" -Raw) -match "JWT_SECRET") -and (Test-Path ".env.example")
$readmeJwt = $readme -match "Bearer"
Add-Result 8 "JWT-авторизация" (($noAuth.Status -eq 401) -and $jwtFlow -and $envCfg -and $readmeJwt) "noAuth=$($noAuth.Status) token=$jwtFlow env=$envCfg readme=$readmeJwt"

# C9
$gs = Get-Content "google-sheets\Code.gs" -Raw
$ops = ($gs -match "/api/transactions") -and ($gs -match "/api/reports/summary")
$readmeGs = $readme -match "Google|Apps Script|Code.gs"
Add-Result 9 "Google Таблицы" ($ops -and $readmeGs) "twoOps=$ops readme=$readmeGs (живая таблица — вручную у преподавателя)"

# C10
@"
amount,category,description,date
3.00,food,a,2026-01-17
bad,food,b,2026-01-17
"@ | Set-Content "$tmp\import.csv" -Encoding ascii
$imp = Curl-Api POST "/api/transactions/import.csv" -RawFile "$tmp\import.csv" -Token $token -OutFile "$tmp\imp.out"
$impJson = $null
try { $impJson = Get-Content "$tmp\imp.out" -Raw | ConvertFrom-Json } catch {}
Write-JsonFile "$tmp\bulk.json" @{ items = @(@{ amount = 2; category = "misc"; date = "2026-01-18" }) }
$bulk = Curl-Api POST "/api/transactions/bulk" -JsonFile "$tmp\bulk.json" -Token $token -OutFile "$tmp\bulk.out"
$hasBulkCode = Select-String -Path "internal\ledger\service.go" -Pattern "BulkCreate|ctx.Done" -Quiet
$impOk = ($imp.Status -eq 200) -and $impJson -and ($null -ne $impJson.errors)
$bulkOk = $bulk.Status -eq 200
Add-Result 10 "CSV-импорт / bulk" (($impOk -or $bulkOk) -and $hasBulkCode) "import=$($imp.Status) imported=$($impJson.imported) failed=$($impJson.failed) bulk=$($bulk.Status)"

$okCount = @($results | Where-Object { $_.OK }).Count
Write-Host ""
Write-Host ("SCORE: {0}/10" -f $okCount)
$results | ConvertTo-Json -Depth 3 | Set-Content "scripts\rubric_result.json" -Encoding UTF8
exit $(if ($okCount -eq 10) { 0 } else { 1 })
