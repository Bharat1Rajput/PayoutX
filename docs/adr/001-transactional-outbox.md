# ADR 001: Transactional outbox for `payout.requested`

Status: Accepted (implemented)

## Context

`CreatePayout` must not lose the event that tells `processor-service` to call the bank, and it must not publish that event for a payout row that rolled back. Payout status and the ledger live in different databases, so this ADR covers only the payout DB → Kafka hop.

## Options Considered

1. Publish to Kafka inside the request, then insert the payout. A crash between the two loses or duplicates work with no durable intent.
2. Insert the payout, then publish. A crash after commit and before publish leaves `QUEUED` with no message.
3. Debezium (or similar) tails the WAL. Nothing in this repo runs a connector, and the sprint fence excludes extra platform components.
4. Insert `outbox_events` in the same transaction as `INITIATED → QUEUED`, and have a relay publish.

## Decision

Option 4. `advanceFromInitiated` writes the CAS transition and `CreateOutboxEvent` on one `pgx` transaction (`payout-service/internal/service/payout_service.go`). `Publisher.Start` polls every 5 seconds. `GetPending` claims at most 100 `PENDING` rows with `FOR UPDATE SKIP LOCKED`, sets them `CLAIMED`, then `PublishTo` uses `event.Topic` and key `aggregate_id` (the payout id). Success calls `MarkSent`. A publish error calls `RequeueClaimed`.

## Consequences / Trade-offs

The payout row and the intent to publish commit together. Two relays cannot claim the same row (`TestGetPending_ConcurrentClaim_NoDoublePublish`). Latency is the poll interval plus Kafka, not a log tail. The relay is at-least-once: a crash after a successful produce and before `MarkSent` publishes again. Consumers must tolerate that.

## Residual Risk

If the process dies after the claim transaction commits and before publish or `RequeueClaimed`, the row stays `CLAIMED`. No sweeper selects `CLAIMED`. That payout can sit in `QUEUED` until someone updates the row. `processed_events` will not collapse a later republish, because its id is `topic-partition-offset`.
