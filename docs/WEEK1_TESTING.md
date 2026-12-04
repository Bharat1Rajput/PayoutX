# Week 1 testing guide

Use this once Docker Desktop is working. Week 1 proves atomic idempotency and CAS status transitions.

## 0. Prerequisites

- Docker Desktop running (Linux containers)
- Ports free: `5432`, `8080`, `8081`, `9092`, `2181`, `50051`
- Go 1.25+ on the host (for `go test`)

From repo root.

## 1. Automated tests (preferred)

### Option A — Postgres via Compose + `TEST_DATABASE_URL`

```bash
docker compose up -d postgres
```

Wait until healthy, then:

```powershell
$env:TEST_DATABASE_URL = "postgres://admin:admin@localhost:5432/payoutx?sslmode=disable"
go test -race -count=1 -timeout 10m ./payout-service/internal/model/ ./payout-service/internal/service/
```

On Linux/macOS CI-style:

```bash
export TEST_DATABASE_URL='postgres://admin:admin@localhost:5432/payoutx?sslmode=disable'
go test -race -count=1 -timeout 10m ./payout-service/internal/model/ ./payout-service/internal/service/
```

### Option B — testcontainers (no Compose DB needed)

If the Docker daemon is healthy, omit `TEST_DATABASE_URL` and let tests start Postgres themselves:

```bash
go test -race -count=1 -timeout 10m ./payout-service/internal/model/ ./payout-service/internal/service/
```

### What must pass

| Test | Asserts |
| --- | --- |
| `TestStateMachine_AllPairs` | Legal/illegal transition matrix |
| `TestCreatePayout_EmptyKey` | Empty idempotency key → `ErrInvalidRequest` |
| `TestCreatePayout_KeyReuseDifferentAmount` | Same key, different amount → `ErrIdempotencyKeyReused` |
| `TestCreatePayout_200ConcurrentSameKey` | 200 goroutines → exactly 1 payout row |
| `TestTransition_ConcurrentCAS` | Two CAS writers → one wins, version bumped |
| `TestUpdatePayoutStatus_RejectsIllegalTransition` | `QUEUED → SUCCESS` rejected |

Full suite (CI equivalent):

```bash
go vet ./...
go test -race ./...
```

Windows note: `-race` needs CGO (e.g. MinGW). Without CGO, run `go test ./...` first; run `-race` in CI or WSL.

## 2. Manual API checks (full stack)

```bash
docker compose up --build
```

Demo merchant (seeded by migration):

`11111111-1111-1111-1111-111111111111`

### Health

```bash
curl.exe http://localhost:8080/healthz
curl.exe http://localhost:8080/readyz
```

### Create payout

```bash
curl.exe -X POST http://localhost:8080/payouts ^
  -H "Content-Type: application/json" ^
  -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" ^
  -H "X-Request-ID: req-1" ^
  -d "{\"beneficiary_id\":\"ben-001\",\"idempotency_key\":\"idem-001\",\"amount\":1000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

Expect `201` and status `QUEUED`.

### Idempotent replay (same payload)

Repeat the same request. Expect `200` and the same payout `id`.

### Key reuse with different amount → 422

```bash
curl.exe -X POST http://localhost:8080/payouts ^
  -H "Content-Type: application/json" ^
  -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" ^
  -d "{\"beneficiary_id\":\"ben-001\",\"idempotency_key\":\"idem-001\",\"amount\":2000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

Expect `422` with `"code":"idempotency_key_reused"`.

### Empty key → 400

```bash
curl.exe -X POST http://localhost:8080/payouts ^
  -H "Content-Type: application/json" ^
  -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" ^
  -d "{\"beneficiary_id\":\"ben-001\",\"idempotency_key\":\"\",\"amount\":1000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

### Get payout

```bash
curl.exe http://localhost:8080/payouts/<PAYOUT_ID>
```

### Status path (happy path)

After create, processor should move `QUEUED → PROCESSING → PENDING_CONFIRMATION`. Mock-bank webhook then moves to `SUCCESS`.

```bash
docker compose logs -f payout-service processor-service mock-bank
```

Illegal jump (should fail):

```bash
curl.exe -X PATCH http://localhost:8080/payouts/<PAYOUT_ID>/status ^
  -H "Content-Type: application/json" ^
  -d "{\"status\":\"SUCCESS\"}"
```

If the payout is still `QUEUED`/`PROCESSING`, expect `409` / `invalid_transition`.

## 3. Fresh DB / migration reset

If an old volume breaks migration `003`:

```bash
docker compose down -v
docker compose up --build
```

## 4. Without Docker right now

You can still compile and run non-DB unit tests:

```bash
go build ./payout-service/cmd/server/ ./processor-service/cmd/ ./mock-bank/cmd/ ./ledger-service/cmd/server/
go test ./payout-service/internal/model/
go test ./payout-service/internal/service/ -run TestCreatePayout_EmptyKey
```

DB-backed service tests will `SKIP` until Docker or `TEST_DATABASE_URL` is available.
