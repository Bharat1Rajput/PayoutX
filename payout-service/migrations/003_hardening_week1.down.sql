DROP TABLE IF EXISTS payout_status_history;

DROP INDEX IF EXISTS idx_payouts_status_updated_at;

ALTER TABLE payouts DROP CONSTRAINT IF EXISTS payouts_merchant_id_fkey;
ALTER TABLE payouts DROP CONSTRAINT IF EXISTS payouts_amount_check;
ALTER TABLE payouts DROP CONSTRAINT IF EXISTS payouts_merchant_id_idempotency_key_key;

ALTER TABLE payouts
    DROP COLUMN IF EXISTS merchant_id,
    DROP COLUMN IF EXISTS request_hash,
    DROP COLUMN IF EXISTS currency,
    DROP COLUMN IF EXISTS mode,
    DROP COLUMN IF EXISTS failure_reason,
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS updated_at;

ALTER TABLE payouts
    ADD CONSTRAINT payouts_idempotency_key_key UNIQUE (idempotency_key);

DROP TABLE IF EXISTS merchants;
