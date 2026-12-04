ALTER TABLE outbox_events
    ADD COLUMN IF NOT EXISTS aggregate_id TEXT;

CREATE INDEX IF NOT EXISTS idx_outbox_events_aggregate_id
    ON outbox_events (aggregate_id);
