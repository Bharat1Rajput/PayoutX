package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PostgresLedgerRepo struct {
	db *pgxpool.Pool
}

func NewPostgresLedgerRepo(db *pgxpool.Pool) *PostgresLedgerRepo {
	return &PostgresLedgerRepo{db: db}
}

func (r *PostgresLedgerRepo) EnsureMerchantAccounts(ctx context.Context, merchantID string) error {
	available := model.MerchantAvailable(merchantID)
	onHold := model.MerchantOnHold(merchantID)
	_, err := r.db.Exec(ctx, `
		INSERT INTO accounts (id, type, balance, allow_negative) VALUES
			($1, 'AVAILABLE', 0, false),
			($2, 'ON_HOLD', 0, false)
		ON CONFLICT (id) DO NOTHING
	`, available, onHold)
	return err
}

func (r *PostgresLedgerRepo) PostJournal(
	ctx context.Context,
	referenceID string,
	postingType string,
	lines []model.PostingLine,
) (*model.JournalResult, error) {
	if err := validateBalanced(lines); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	journalID := uuid.NewString()
	var insertedID string
	err = tx.QueryRow(ctx, `
		INSERT INTO journals (id, reference_id, posting_type, created_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (reference_id, posting_type) DO NOTHING
		RETURNING id
	`, journalID, referenceID, postingType).Scan(&insertedID)

	if errors.Is(err, pgx.ErrNoRows) {
		var existing string
		if err := tx.QueryRow(ctx, `
			SELECT id FROM journals WHERE reference_id = $1 AND posting_type = $2
		`, referenceID, postingType).Scan(&existing); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return &model.JournalResult{JournalID: existing, Replayed: true}, nil
	}
	if err != nil {
		return nil, err
	}

	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO postings (journal_id, account_id, direction, amount)
			VALUES ($1, $2, $3, $4)
		`, insertedID, line.AccountID, line.Direction, line.Amount); err != nil {
			return nil, err
		}

		var affected int64
		switch line.Direction {
		case model.DirectionDebit:
			t, err := tx.Exec(ctx, `
				UPDATE accounts
				SET balance = balance - $1
				WHERE id = $2 AND (allow_negative OR balance >= $1)
			`, line.Amount, line.AccountID)
			if err != nil {
				return nil, err
			}
			affected = t.RowsAffected()
		case model.DirectionCredit:
			t, err := tx.Exec(ctx, `
				UPDATE accounts
				SET balance = balance + $1
				WHERE id = $2
			`, line.Amount, line.AccountID)
			if err != nil {
				return nil, err
			}
			affected = t.RowsAffected()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "invalid direction %s", line.Direction)
		}
		if affected == 0 {
			return nil, status.Error(codes.FailedPrecondition, "insufficient funds or missing account")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &model.JournalResult{JournalID: insertedID, Replayed: false}, nil
}

func validateBalanced(lines []model.PostingLine) error {
	var debit, credit int64
	for _, line := range lines {
		if line.Amount <= 0 {
			return fmt.Errorf("amount must be > 0")
		}
		switch line.Direction {
		case model.DirectionDebit:
			debit += line.Amount
		case model.DirectionCredit:
			credit += line.Amount
		default:
			return fmt.Errorf("invalid direction")
		}
	}
	if debit != credit {
		return fmt.Errorf("unbalanced journal debit=%d credit=%d", debit, credit)
	}
	return nil
}

func (r *PostgresLedgerRepo) GetBalance(ctx context.Context, accountID string) (int64, error) {
	var bal int64
	err := r.db.QueryRow(ctx, `SELECT balance FROM accounts WHERE id = $1`, accountID).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, status.Error(codes.NotFound, "account not found")
	}
	return bal, err
}

func (r *PostgresLedgerRepo) CountJournals(ctx context.Context, referenceID, postingType string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM journals WHERE reference_id = $1 AND posting_type = $2
	`, referenceID, postingType).Scan(&n)
	return n, err
}
