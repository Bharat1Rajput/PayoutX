package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Payout struct {
	PayoutID      string
	Status        string
	BankReference string
	Amount        int64
}

type Store struct {
	db *pgxpool.Pool
	mu sync.Mutex
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
CREATE TABLE IF NOT EXISTS bank_payouts (
  payout_id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  bank_reference TEXT NOT NULL,
  amount BIGINT NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS executions (
  id BIGSERIAL PRIMARY KEY,
  payout_id TEXT NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE bank_payouts ADD COLUMN IF NOT EXISTS amount BIGINT NOT NULL DEFAULT 0;
`)
	return err
}

func (s *Store) GetByPayoutID(ctx context.Context, payoutID string) (Payout, bool, error) {
	var p Payout
	err := s.db.QueryRow(ctx, `
		SELECT payout_id, status, bank_reference, COALESCE(amount, 0)
		FROM bank_payouts WHERE payout_id = $1
	`, payoutID).Scan(&p.PayoutID, &p.Status, &p.BankReference, &p.Amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payout{}, false, nil
	}
	if err != nil {
		return Payout{}, false, err
	}
	return p, true, nil
}

func (s *Store) GetByBankReference(ctx context.Context, ref string) (Payout, bool, error) {
	var p Payout
	err := s.db.QueryRow(ctx, `
		SELECT payout_id, status, bank_reference, COALESCE(amount, 0)
		FROM bank_payouts WHERE bank_reference = $1
	`, ref).Scan(&p.PayoutID, &p.Status, &p.BankReference, &p.Amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payout{}, false, nil
	}
	if err != nil {
		return Payout{}, false, err
	}
	return p, true, nil
}

func (s *Store) SavePayout(ctx context.Context, p Payout) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO bank_payouts (payout_id, status, bank_reference, amount)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (payout_id) DO UPDATE SET
			status = EXCLUDED.status,
			bank_reference = EXCLUDED.bank_reference,
			amount = CASE WHEN EXCLUDED.amount > 0 THEN EXCLUDED.amount ELSE bank_payouts.amount END
	`, p.PayoutID, p.Status, p.BankReference, p.Amount)
	return err
}

func (s *Store) RecordExecution(ctx context.Context, payoutID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, err := s.db.Exec(ctx, `
		INSERT INTO executions (payout_id) VALUES ($1)
		ON CONFLICT (payout_id) DO NOTHING
	`, payoutID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ExecutionCount(ctx context.Context, payoutID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM executions WHERE payout_id = $1`, payoutID).Scan(&n)
	return n, err
}

func (s *Store) ListExecuted(ctx context.Context) ([]Payout, error) {
	rows, err := s.db.Query(ctx, `
		SELECT b.payout_id, b.status, b.bank_reference, COALESCE(b.amount, 0)
		FROM bank_payouts b
		INNER JOIN executions e ON e.payout_id = b.payout_id
		WHERE b.status IN ('SUCCESS', 'REVERSED')
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Payout
	for rows.Next() {
		var p Payout
		if err := rows.Scan(&p.PayoutID, &p.Status, &p.BankReference, &p.Amount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Close() {
	s.db.Close()
}

func Lookup(ctx context.Context, s *Store, idOrRef string) (Payout, error) {
	if p, ok, err := s.GetByPayoutID(ctx, idOrRef); err != nil {
		return Payout{}, err
	} else if ok {
		return p, nil
	}
	if p, ok, err := s.GetByBankReference(ctx, idOrRef); err != nil {
		return Payout{}, err
	} else if ok {
		return p, nil
	}
	return Payout{}, fmt.Errorf("payout not found")
}

func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.db.Ping(ctx)
}
