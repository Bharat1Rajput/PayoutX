# Week 2 testing guide

Covers ledger v2 (Reserve/Settle/Release), Create-Payout saga + INITIATED sweeper, and mock-bank fault injection (Postgres `mockbank` DB for `bank_payouts` / `executions`).

## Prerequisites

- Docker Desktop healthy (or CI Postgres)
- Go 1.25+

## Automated saga / ledger tests

```powershell
docker compose up -d postgres
# wait until healthy, then ensure ledger DB exists (init script runs only on fresh volume):
docker compose exec postgres psql -U admin -d payoutx -c "CREATE DATABASE payoutx_ledger" 2>$null

$env:TEST_DATABASE_URL = "postgres://admin:admin@localhost:5432/payoutx?sslmode=disable"
$env:TEST_LEDGER_DATABASE_URL = "postgres://admin:admin@localhost:5432/payoutx_ledger?sslmode=disable"

go test -count=1 -timeout 15m ./payout-service/internal/service/ ./ledger-service/internal/service/
```

With race (Linux/WSL/CI; needs CGO on Windows):

```bash
go test -race -count=1 -timeout 15m ./payout-service/internal/service/ ./ledger-service/internal/service/
```

### Must-pass cases

| Test | Asserts |
| --- | --- |
| `TestCreatePayout_200SameKey_SingleReserve` | 1 payout, 1 RESERVE journal |
| `TestWallet_1000ParallelPayouts_500Funded` | 500 QUEUED / 500 REJECTED, available balance 0 |
| `TestSaga_CrashAfterReserve_SweeperRecovers` | sweeper → QUEUED, 1 outbox, 1 RESERVE |

## Mock-bank faults

```bash
docker compose up --build
```

Toggle faults:

```bash
curl.exe -X POST http://localhost:8081/admin/faults -H "Content-Type: application/json" -d "{\"timeout_after_execute\":1,\"timeout_sleep_seconds\":5}"
```

Fund merchant via ledger CreditAvailable (or use tests). Create payout with `X-Merchant-ID`.

Idempotent bank execute proof (after a successful bank call):

```bash
docker compose exec postgres psql -U admin -d mockbank -c "SELECT COUNT(*) FROM executions WHERE payout_id = '<id>';"
# must be 1
```

Enquiry:

```bash
curl.exe "http://localhost:8081/payouts?payout_id=<PAYOUT_ID>"
```

## Topic rename

Processor consumes `payout.requested` (was `payout.created`).
