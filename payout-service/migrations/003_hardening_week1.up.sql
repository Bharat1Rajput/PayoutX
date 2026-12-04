CREATE TABLE IF NOT EXISTS merchants (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    api_key_hash TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO merchants (id, name, api_key_hash, created_at)
VALUES (
    '11111111-1111-1111-1111-111111111111',
    'demo-merchant',
    'demo-key-hash',
    now()
)
ON CONFLICT (id) DO NOTHING;

ALTER TABLE payouts
    ADD COLUMN IF NOT EXISTS merchant_id UUID,
    ADD COLUMN IF NOT EXISTS request_hash TEXT,
    ADD COLUMN IF NOT EXISTS currency CHAR(3) NOT NULL DEFAULT 'INR',
    ADD COLUMN IF NOT EXISTS mode TEXT,
    ADD COLUMN IF NOT EXISTS failure_reason TEXT,
    ADD COLUMN IF NOT EXISTS version INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

UPDATE payouts
SET merchant_id = '11111111-1111-1111-1111-111111111111'
WHERE merchant_id IS NULL;

UPDATE payouts
SET request_hash = 'migrated'
WHERE request_hash IS NULL;

UPDATE payouts
SET mode = 'IMPS'
WHERE mode IS NULL OR mode = '';

UPDATE payouts
SET status = 'INITIATED'
WHERE status = 'CREATED';

ALTER TABLE payouts
    ALTER COLUMN merchant_id SET NOT NULL,
    ALTER COLUMN request_hash SET NOT NULL,
    ALTER COLUMN mode SET NOT NULL,
    ALTER COLUMN idempotency_key SET NOT NULL,
    ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC';

ALTER TABLE payouts
    DROP CONSTRAINT IF EXISTS payouts_idempotency_key_key;

ALTER TABLE payouts
    DROP CONSTRAINT IF EXISTS payouts_merchant_id_idempotency_key_key;

ALTER TABLE payouts
    ADD CONSTRAINT payouts_merchant_id_idempotency_key_key UNIQUE (merchant_id, idempotency_key);

ALTER TABLE payouts
    DROP CONSTRAINT IF EXISTS payouts_amount_check;

ALTER TABLE payouts
    ADD CONSTRAINT payouts_amount_check CHECK (amount > 0);

ALTER TABLE payouts
    DROP CONSTRAINT IF EXISTS payouts_merchant_id_fkey;

ALTER TABLE payouts
    ADD CONSTRAINT payouts_merchant_id_fkey
    FOREIGN KEY (merchant_id) REFERENCES merchants (id);

CREATE INDEX IF NOT EXISTS idx_payouts_status_updated_at
    ON payouts (status, updated_at);

CREATE TABLE IF NOT EXISTS payout_status_history (
    id BIGSERIAL PRIMARY KEY,
    payout_id UUID NOT NULL REFERENCES payouts (id),
    from_status TEXT,
    to_status TEXT NOT NULL,
    source TEXT NOT NULL,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
