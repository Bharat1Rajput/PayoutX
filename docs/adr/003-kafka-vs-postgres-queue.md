# ADR 003: Kafka instead of a Postgres work queue

Status: Accepted (implemented)

## Context

Something has to take a durable `QUEUED` payout and call mock-bank on another process. Volume in this repo is a local compose stack and a 5000-row prove script, not a measured production rate. No benchmark report is checked in.

## Options Considered

1. Postgres queue: `SELECT … FROM jobs FOR UPDATE SKIP LOCKED`, worker in `processor-service`, no broker. One less moving part. The outbox table is already that pattern. At one node and modest throughput this is the smaller system.
2. Kafka, as implemented: topics created by `kafka-init` with 12 partitions and replication factor 1, consumer groups, manual commit, a retry topic, and a DLQ topic.
3. Both: outbox in Postgres and Kafka as the bus. This is the current design. The outbox exists because the payout transaction cannot also commit a Kafka ack.

## Decision

Option 3. Kafka is the bus between `payout-service` and `processor-service` so the bank worker can scale on a consumer group, retry with `payout.retry` without holding a database row lock during backoff, and park poison messages on `payout-dlq`. The partition key is the payout id. Commit is manual (`CommitInterval: 0`).

## Consequences / Trade-offs

The design shows a real outbox-to-log handoff, consumer groups, and a retry topic that a single `SKIP LOCKED` loop would fold into `not_before`. The cost is ZooKeeper, a broker, a topic-init container, and failure modes Postgres would not have (offset commit vs database claim). Replication factor 1 means the broker is a single point of failure. Twelve partitions do not add throughput on one broker; they only spread keys.

## Residual Risk

A Postgres-backed queue would have been a smaller place to get `SKIP LOCKED` right, and this repo already depends on that SQL for the outbox, the webhook inbox, and the `INITIATED` sweeper. Kafka does not buy durability beyond one disk here. Ordering is per topic, per key, not across `payout.processing` and `payout.bank_*`. The result consumer has no `processed_events` row; it relies on CAS in `Transition`.
