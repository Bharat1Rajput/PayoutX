DROP INDEX IF EXISTS idx_outbox_events_aggregate_id;
ALTER TABLE outbox_events DROP COLUMN IF EXISTS aggregate_id;
