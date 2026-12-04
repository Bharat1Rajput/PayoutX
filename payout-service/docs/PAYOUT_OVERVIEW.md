# Payout Service Overview

HTTP payout API with Postgres persistence, transactional outbox → Kafka, ledger debit via gRPC, and bank webhook/status updates.

## Services

| Service | Role |
| --- | --- |
| `payout-service` | Create/get payouts, outbox publish, webhooks, reconciliation |
| `processor-service` | Consumes `payout.created`, calls mock bank, updates status |
| `ledger-service` | gRPC ledger postings |
| `mock-bank` | Simulated bank + delayed webhook |

## Create payout (saga)

1. Claim row as `INITIATED` (`ON CONFLICT` idempotency)
2. `ledger.Reserve` (available → on_hold)
3. On success: `INITIATED → QUEUED` + outbox `payout.requested`
4. On insufficient funds: `INITIATED → REJECTED` → `422 insufficient_funds`

Stale `INITIATED` rows are recovered by a sweeper (re-runs Reserve; journal is idempotent).

`POST /payouts`

Headers:

- `X-Merchant-ID` (UUID, required)
- `X-Request-ID` (optional)
- `Content-Type: application/json`

Body:

```json
{
  "beneficiary_id": "ben_123",
  "idempotency_key": "idem-001",
  "amount": 12500,
  "currency": "INR",
  "mode": "IMPS"
}
```

- `amount` is int64 paise (must be > 0)
- `idempotency_key` is required
- `currency` defaults to `INR` if omitted by clients that still send mode
- Same merchant + key + payload → replay (`200`)
- Same key, different payload → `422 idempotency_key_reused`
- Missing key / merchant → `400`

Errors use `{ "code", "message", "request_id" }`.

## Status lifecycle

```
INITIATED → QUEUED → PROCESSING → PENDING_CONFIRMATION → SUCCESS
                              ↘ FAILED
INITIATED → REJECTED
SUCCESS → REVERSED
```

All status writes go through CAS `Transition()` and `payout_status_history`.

## Other routes

| Method | Path | Notes |
| --- | --- | --- |
| `GET` | `/payouts/:id` | Fetch payout |
| `PATCH` | `/payouts/:id/status` | Used by processor (temporary; still public) |
| `PATCH` | `/payouts/:id/bank-reference` | Processor saves bank ref |
| `POST` | `/webhooks/bank` | Bank callback |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Postgres ping |

## Local demo merchant

Migration seeds merchant `11111111-1111-1111-1111-111111111111`.
