$ErrorActionPreference = "Stop"
$Compose = if ($env:COMPOSE) { $env:COMPOSE } else { "docker compose" }
$PayoutUrl = if ($env:PAYOUT_URL) { $env:PAYOUT_URL } else { "http://localhost:8080" }
$MockBankUrl = if ($env:MOCK_BANK_URL) { $env:MOCK_BANK_URL } else { "http://localhost:8081" }
$BurstCount = if ($env:BURST_COUNT) { $env:BURST_COUNT } else { "5000" }
$DrainWindow = if ($env:AUDITOR_DRAIN_WINDOW) { $env:AUDITOR_DRAIN_WINDOW } else { "3m" }

Write-Host "==> bring up stack"
Invoke-Expression "$Compose up -d --build"

Write-Host "==> wait for health"
for ($i = 0; $i -lt 40; $i++) {
  try {
    Invoke-WebRequest -Uri "$PayoutUrl/healthz" -UseBasicParsing | Out-Null
    Invoke-WebRequest -Uri "$MockBankUrl/healthz" -UseBasicParsing | Out-Null
    break
  } catch {
    Start-Sleep -Seconds 3
  }
}

Write-Host "==> fund merchant"
go run ./scripts/fund_merchant.go

Write-Host "==> enable faults"
Invoke-RestMethod -Method Post -Uri "$MockBankUrl/admin/faults" -ContentType "application/json" `
  -Body '{"timeout_after_execute":0.3,"duplicate_webhook":0.2,"drop_webhook":0.2,"timeout_sleep_seconds":2}' | Out-Null

Write-Host "==> burst + chaos"
$env:BURST_COUNT = $BurstCount
$env:PAYOUT_URL = $PayoutUrl
$burst = Start-Process -FilePath "go" -ArgumentList @("run","./scripts/burst_payouts.go") -PassThru -NoNewWindow
Start-Sleep -Seconds 5
Invoke-Expression "$Compose kill processor-service"
Start-Sleep -Seconds 2
Invoke-Expression "$Compose start processor-service"
Start-Sleep -Seconds 8
Invoke-Expression "$Compose kill processor-service"
Start-Sleep -Seconds 2
Invoke-Expression "$Compose start processor-service"
Wait-Process -Id $burst.Id -ErrorAction SilentlyContinue

Write-Host "==> wait drain"
for ($i = 0; $i -lt 40; $i++) {
  $pending = (& docker compose exec -T postgres psql -U admin -d payoutx -tAc "SELECT COUNT(*) FROM outbox_events WHERE status <> 'SENT'").Trim()
  $stuck = (& docker compose exec -T postgres psql -U admin -d payoutx -tAc "SELECT COUNT(*) FROM payouts WHERE status IN ('INITIATED','QUEUED','PROCESSING','PENDING_CONFIRMATION') AND updated_at < now() - interval '90 seconds'").Trim()
  Write-Host "pending_outbox=$pending stuck=$stuck"
  if ($pending -eq "0" -and $stuck -eq "0") { break }
  Start-Sleep -Seconds 10
}

Write-Host "==> auditor"
$env:AUDITOR_DRAIN_WINDOW = $DrainWindow
go run ./cmd/auditor
Write-Host "PROVE PASS"
