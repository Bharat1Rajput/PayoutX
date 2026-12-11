# ADR 002: Bank failures, timeouts, and reconciliation

Status: Accepted (implemented, with gaps below)

## Context

A payout call can fail before the bank does anything (`503`, connection refused), fail for a business reason (`4xx`), or fail after the bank may have executed (timeout, `504`, other `5xx`). Treating the last class as `FAILED` and retrying it can pay twice or release funds the bank already moved.

## Options Considered

1. Retry every error up to N times, then `FAILED` and `payout-dlq`.
2. Mark every transport error `FAILED` immediately.
3. Split errors: retry only pre-execution failures; business rejects become `FAILED`; ambiguous results become `PENDING_CONFIRMATION` and are resolved by enquiry. This is what the code does.

## Decision

`processor-service/internal/bank/client.go` classifies `503` and `429` and `ECONNREFUSED` as retryable, other `4xx` as business reject, and timeouts / `504` / other `5xx` as ambiguous. `PayoutWorker.ExecutePayout` publishes `payout.retry` (backoff, cap 60s, `MaxRetryAttempts` 8), `payout.bank_rejected`, or `payout.bank_unknown`. It never publishes `FAILED` for an ambiguous error. The bank request sends `Idempotency-Key: payout_id`. Mock-bank records one execution per payout id.

`payout-service` applies those topics through `Transition`. Reconciliation (`reconciliation/runner.go`, every 5s) loads `PROCESSING` and `PENDING_CONFIRMATION` and calls `GET /payouts?payout_id=`. A status mismatch goes through `UpdatePayoutStatus`. Webhooks are HMAC-checked (`X-Bank-Timestamp`, `X-Bank-Signature`, 5 minute skew), inserted into `webhook_inbox` with `ON CONFLICT (bank_event_id) DO NOTHING`, and applied asynchronously.

## Consequences / Trade-offs

An ambiguous call does not release the hold and does not call the bank again from that error. Recovery depends on mock-bank having stored a status and on the enquiry loop. Pre-execution `503` is retried even though a careless upstream could use `503` after a commit. This mock uses `503` only for `fail_before_execute`.

## Residual Risk

`publishPoison` writes `payout-dlq` and does not emit `payout.bank_rejected`, so eight `503`s can leave the payout in `PROCESSING` with no bank row for reconciliation to read. `Settle` / `Release` run after the status commit, on another database; a crash there is not repaired when enquiry status already matches. Webhook rows are marked processed before the transition runs, and an illegal transition is not requeued. There is no Go test for HMAC, the inbox, or reconciliation. `cmd/auditor` plus `scripts/prove.ps1` are manual checks, not `go test`.
