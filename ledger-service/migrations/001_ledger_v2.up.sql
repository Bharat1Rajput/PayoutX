CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    type TEXT NOT NULL,
    balance BIGINT NOT NULL DEFAULT 0,
    allow_negative BOOLEAN NOT NULL DEFAULT false,
    CHECK (allow_negative OR balance >= 0)
);

CREATE TABLE IF NOT EXISTS journals (
    id UUID PRIMARY KEY,
    reference_id TEXT NOT NULL,
    posting_type TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (reference_id, posting_type)
);

CREATE TABLE IF NOT EXISTS postings (
    id BIGSERIAL PRIMARY KEY,
    journal_id UUID NOT NULL REFERENCES journals (id),
    account_id TEXT NOT NULL REFERENCES accounts (id),
    direction TEXT NOT NULL CHECK (direction IN ('DEBIT', 'CREDIT')),
    amount BIGINT NOT NULL CHECK (amount > 0)
);

CREATE OR REPLACE FUNCTION check_journal_balanced()
RETURNS TRIGGER AS $$
DECLARE
    debit_sum BIGINT;
    credit_sum BIGINT;
BEGIN
    SELECT
        COALESCE(SUM(CASE WHEN direction = 'DEBIT' THEN amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount ELSE 0 END), 0)
    INTO debit_sum, credit_sum
    FROM postings
    WHERE journal_id = NEW.journal_id;

    IF debit_sum <> credit_sum THEN
        RAISE EXCEPTION 'journal % is unbalanced: debit=% credit=%',
            NEW.journal_id, debit_sum, credit_sum;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_postings_balanced ON postings;
CREATE CONSTRAINT TRIGGER trg_postings_balanced
    AFTER INSERT ON postings
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW
    EXECUTE PROCEDURE check_journal_balanced();

INSERT INTO accounts (id, type, balance, allow_negative)
VALUES ('bank:mock:settlement', 'SETTLEMENT', 0, true)
ON CONFLICT (id) DO NOTHING;
