# PayoutX

[![CI](https://github.com/Bharat1Rajput/PayoutX/actions/workflows/ci.yml/badge.svg)](https://github.com/Bharat1Rajput/PayoutX/actions/workflows/ci.yml)

PayoutX is a single-module Go system that takes an HTTP payout, reserves integer paise on a ledger, and drives the payout to a terminal status through a Postgres outbox, Kafka, and a fault-injectable mock bank.

The correctness problem it models is: a duplicate request, a crashed worker, or a bank timeout must not create a second debit or mark an ambiguous bank call `FAILED`.

## PayoutX is / is not

| PayoutX is | PayoutX is not |
| --- | --- |
| Idempotent create on `UNIQUE (merchant_id, idempotency_key)` plus a SHA-256 request hash | NPCI, IMPS, NEFT, or any live bank rail |
| A double-entry ledger (`journals` / `postings`) with Reserve, Settle, Release, Reverse | A general ledger, multi-currency book, or PCI-DSS / RBI control set |
| Transactional outbox, manual Kafka commit, and CAS status writes | Exactly-once delivery or a multi-region deployment |
| Retry, DLQ, HMAC webhook inbox, and status enquiry for `PROCESSING` / `PENDING_CONFIRMATION` | A system that has served production traffic |

## Architecture

```mermaid
flowchart LR
  client[Client] -->|POST /payouts :8080| payout[payout-service]
  payout -->|gRPC Reserve Settle Release :50051| ledger[ledger-service]
  ledger --> ledgerDB[(Postgres payoutx_ledger)]
  payout --> payoutDB[(Postgres payoutx)]
  payout -->|outbox every 5s key=payout_id| req[payout.requested]
  req --> proc[processor-service]
  proc -->|POST /payouts Idempotency-Key| bank[mock-bank :8081]
  bank --> bankDB[(Postgres mockbank)]
  proc --> retry[payout.retry]
  proc --> dlq[payout-dlq]
  proc --> results[payout.processing / payout.bank_accepted / payout.bank_rejected / payout.bank_unknown]
  results --> payout
  bank -->|POST /webhooks/bank HMAC| payout
  payout -->|GET /payouts?payout_id=| bank
```

`payout-service` inserts the payout as `INITIATED`, calls ledger `Reserve`, then commits `QUEUED` and an `outbox_events` row in one transaction. A relay claims up to 100 pending rows with `FOR UPDATE SKIP LOCKED` and publishes `payout.requested` (12 partitions, replication factor 1). `processor-service` consumes `payout.requested` and `payout.retry` with `FetchMessage`, calls mock-bank, then `CommitMessages`. It does not update `payouts`. Result topics are consumed by `payout-service`, which is the only writer of payout status, through `Transition()`. Mock-bank stores executions in Postgres and posts an HMAC webhook to `/webhooks/bank`. A separate loop enquires `GET /payouts?payout_id=` for rows in `PROCESSING` or `PENDING_CONFIRMATION`.

| Process | Port | Store |
| --- | --- | --- |
| payout-service | 8080 | `payoutx` |
| mock-bank | 8081 | `mockbank` |
| ledger-service | 50051 | `payoutx_ledger` |
| Postgres 16 | 5432 | all three databases |
| Kafka 7.5 + ZooKeeper | 9092 / 2181 | topics listed above |

Kafka consumer groups: `processor-group`, `payout-result-group`.

## Quick start

Docker Desktop, Go 1.26 or newer (this repo's `go.mod` says `go 1.26.0`), and host ports `5432`, `8080`, `8081`, `9092`, `2181`, `50051` free. `docker-compose.yml` inlines the same defaults as `.env.example`. Copying `.env` is for host commands (`go test`, `go run`). Editing `.env` does not change the compose stack.

```powershell
cp .env.example .env
docker compose up --build
```

The demo merchant row exists after migrations. Its ledger balance starts at 0, so fund it before creating a payout (`FUND_AMOUNT` defaults to `1000000000` paise):

```powershell
go run ./scripts/fund_merchant.go
```

Create (amount is paise; `1000` = ₹10.00). First insert returns `201`. The same merchant, key, and payload returns `200` and the same `id`.

```powershell
curl.exe -X POST http://localhost:8080/payouts -H "Content-Type: application/json" -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" -H "X-Request-ID: demo-1" -d "{\"beneficiary_id\":\"beneficiary-001\",\"idempotency_key\":\"demo-payout-001\",\"amount\":1000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

```powershell
curl.exe http://localhost:8080/payouts/<PAYOUT_ID>
curl.exe http://localhost:8080/healthz
curl.exe http://localhost:8080/readyz
```

`currency` defaults to `INR` when omitted. A reused key with a different amount, beneficiary, currency, or mode returns `422` and `"code":"idempotency_key_reused"`. An unfunded merchant returns `422` `"insufficient_funds"`.

Tests:

```powershell
go vet ./...
go test -race ./...
```

Postgres-backed tests start Postgres with testcontainers, or skip when Docker is down unless `TEST_DATABASE_URL` is set. Saga tests also need `TEST_LEDGER_DATABASE_URL` or they skip. `-race` on Windows needs CGO.

## Key flows

Happy path:

```mermaid
sequenceDiagram
  participant C as Client
  participant P as payout-service
  participant L as ledger-service
  participant K as Kafka
  participant W as processor-service
  participant B as mock-bank
  C->>P: POST /payouts
  P->>P: INSERT INITIATED ON CONFLICT DO NOTHING
  P->>L: Reserve available to on_hold
  P->>P: CAS INITIATED to QUEUED + outbox row
  P->>K: payout.requested
  W->>K: payout.processing
  P->>P: CAS QUEUED to PROCESSING
  W->>B: POST /payouts Idempotency-Key=payout_id
  B-->>W: 200 bank_reference
  W->>K: payout.bank_accepted
  P->>P: CAS PROCESSING to PENDING_CONFIRMATION
  B->>P: POST /webhooks/bank status=SUCCESS
  P->>P: inbox then CAS to SUCCESS
  P->>L: Settle on_hold to settlement
```

Ambiguous bank timeout (the failure path this code actually implements):

1. Mock-bank can record the execution, sleep, and return `504` (`timeout_after_execute`), or the processor HTTP client can time out (`HTTP_CLIENT_TIMEOUT`, default `3s`).
2. `processor-service` classifies that as ambiguous. It publishes `payout.bank_unknown`. It does not publish another bank attempt and it does not emit `FAILED`.
3. `payout-service` moves `PROCESSING` to `PENDING_CONFIRMATION`.
4. Every 5 seconds, reconciliation calls `GET http://mock-bank:8081/payouts?payout_id=<id>`. If the bank row is `SUCCESS`, `UpdatePayoutStatus` moves the payout to `SUCCESS` and settles the ledger.

A duplicate `POST /payouts` with the same merchant and key does not insert a second row and does not call `Reserve` again.

## Guarantees and non-guarantees

Guaranteed by the current code and schema:

- At most one `payouts` row per `(merchant_id, idempotency_key)`.
- Same key with a different request hash returns `ErrIdempotencyKeyReused` (`422`).
- Status changes that go through `Transition` update `payouts` only when `status` still equals the expected value, and insert `payout_status_history` in that same transaction.
- A ledger journal is inserted with `ON CONFLICT (reference_id, posting_type) DO NOTHING`, so Reserve / Settle / Release / Reverse for one payout id do not post twice.
- A debit updates `accounts` with `balance >= amount` unless `allow_negative` is set (`bank:mock:settlement` allows it). A deferred constraint trigger rejects an unbalanced journal.
- Kafka consumers use `CommitInterval: 0` and commit only after the handler returns nil. A crash before commit redelivers the message.
- Mock-bank execution is inserted once per `payout_id`.

Not guaranteed:

- Exactly-once side effects. Delivery is at-least-once. `processed_events` dedupes a Kafka message by `topic-partition-offset`, not by `payout_id`. A second publish of the same payout is a new offset. The bank call is made safe by mock-bank's idempotency key, and the status write is made safe by CAS.
- Ordering across topics. The key is `payout_id`, so one topic keeps that payout on one partition. `payout.processing` and `payout.bank_accepted` are different topics and can be applied out of order. The applier steps `QUEUED` through `PROCESSING` when the accepted event arrives first.
- One atomic commit across payout status and the ledger. They are different databases. `Settle` / `Release` / `Reverse` run after the status transaction commits.
- Recovery of an outbox row left in `CLAIMED` if the process dies after the claim commits and before publish or `RequeueClaimed`.
- A terminal status when retries are exhausted onto `payout-dlq`. That publish does not change `payouts.status`.

## Failure audit

| Failure mode | Status | Where | Test |
| --- | --- | --- | --- |
| 200 concurrent creates, same idempotency key | Fixed & Tested | `payout-service/internal/repository/postgres_payout_repo.go` `TryInsertTx` | `TestCreatePayout_200ConcurrentSameKey` |
| Same key, different amount | Fixed & Tested | `payout-service/internal/service/payout_service.go` `RequestHash` | `TestCreatePayout_KeyReuseDifferentAmount` |
| Empty idempotency key | Fixed & Tested | `payout-service/internal/service/payout_service.go` `validateCreateRequest` | `TestCreatePayout_EmptyKey` |
| Illegal status jump | Fixed & Tested | `payout-service/internal/model/state_machine.go` | `TestStateMachine_AllPairs`, `TestUpdatePayoutStatus_RejectsIllegalTransition` |
| Two writers, same CAS transition | Fixed & Tested | `payout-service/internal/repository/postgres_payout_repo.go` `TransitionTx` | `TestTransition_ConcurrentCAS` |
| One Reserve journal under duplicate create | Fixed & Tested (skips without `TEST_DATABASE_URL` and `TEST_LEDGER_DATABASE_URL`) | `payout-service/internal/service/payout_service.go` `advanceFromInitiated` | `TestCreatePayout_200SameKey_SingleReserve` |
| 1000 parallel payouts against 500 funded | Fixed & Tested (same skip) | `ledger-service/internal/repository/postgres_ledger_repo.go` `PostJournal` | `TestWallet_1000ParallelPayouts_500Funded` |
| Crash after Reserve, before `QUEUED` | Fixed & Tested (same skip) | `payout-service/internal/sweeper/runner.go` | `TestSaga_CrashAfterReserve_SweeperRecovers` |
| Two outbox relays claim the same row | Fixed & Tested (skips without Postgres) | `payout-service/internal/repository/postgres_outbox_repo.go` `GetPending` | `TestGetPending_ConcurrentClaim_NoDoublePublish` |
| HTTP timeout / 5xx classified ambiguous, not `FAILED` | Fixed & Tested | `processor-service/internal/bank/client.go` `classifyHTTPStatus` | `TestClassify_AmbiguousTimeout`, `TestClassify_Ambiguous5xx`, `TestWorker_AmbiguousEmitsBankUnknown` |
| `503` retried, not failed | Fixed & Tested | `processor-service/internal/worker/payout_worker.go` `publishRetry` | `TestClassify_Retryable503`, `TestWorker_RetryablePublishesRetry` |
| Business `4xx` | Fixed & Tested | `processor-service/internal/worker/payout_worker.go` | `TestClassify_BusinessReject4xx`, `TestWorker_BusinessRejectEmitsRejected` |
| Bank `200` | Fixed & Tested (worker unit only) | `processor-service/internal/worker/payout_worker.go` | `TestWorker_SuccessEmitsAccepted` |
| HMAC webhook + `webhook_inbox` | Implemented (Needs Test) | `payout-service/internal/webhook/hmac.go`, `payout-service/internal/repository/webhook_inbox_repo.go` | none |
| Reconciliation by `payout_id` | Implemented (Needs Test) | `payout-service/internal/reconciliation/service.go` | none |
| Manual Kafka commit + `processed_events` | Implemented (Needs Test) | `processor-service/internal/kafka/consumer.go` | none |
| Ledger effect in the same transaction as status | Known Gap / Next | `payout-service/internal/service/payout_service.go` `applyLedgerForStatus` | none |
| Outbox row stuck `CLAIMED` after a crash | Known Gap / Next | `payout-service/internal/repository/postgres_outbox_repo.go` `GetPending` | none |
| Retry exhaustion moves the payout to `FAILED` | Known Gap / Next | `processor-service/internal/worker/payout_worker.go` `publishPoison` | none |

`cmd/auditor` checks I1–I8 (balanced journals, account balances, no negative merchant wallets, single bank execution, stuck payouts, ledger vs payout status, bank vs payout, money conservation). It is a `go run` program, not a `go test`. `scripts/prove.ps1` and `scripts/prove.sh` run a 5000-payout burst with faults and kill `processor-service` twice. That script is not part of `go test`.

## Architecture decision records

- [001 Transactional outbox](docs/adr/001-transactional-outbox.md)
- [002 Bank failures and reconciliation](docs/adr/002-bank-failures-and-reconciliation.md)
- [003 Kafka vs a Postgres queue](docs/adr/003-kafka-vs-postgres-queue.md)

Other docs: [architecture](docs/architecture.md), [setup](docs/setup-and-testing.md), [package guide](docs/package-guide.md), [prove script](docs/prove.md).

## Known limits

- One Postgres container and one Kafka broker. Topic replication factor is 1. Losing that disk loses the only copy.
- Outbox, reconciliation, and the `INITIATED` sweeper are timers (5 seconds). They are not a CDC stream. Outbox claims 100 rows per tick.
- Reconciliation loads every `PROCESSING` and `PENDING_CONFIRMATION` row with no `LIMIT`.
- Each merchant has one `AVAILABLE` row. Concurrent debits serialize on that row (`balance >= amount`).
- `processor-service` default pool size is 8 (`WORKER_POOL_SIZE`).
- `X-Merchant-ID` is a UUID header. `merchants.api_key_hash` is stored and not checked.
- Services log JSON with `log/slog`. They do not export metrics or traces. OpenTelemetry packages appear only as transitive dependencies.
- Local compose uses `admin` / `admin` and `BANK_WEBHOOK_SECRET=dev-bank-webhook-secret`.
- An empty `BANK_WEBHOOK_SECRET` makes `webhook.Verify` succeed without a signature.

Reset local data:

```powershell
docker compose down -v
docker compose up --build
```
