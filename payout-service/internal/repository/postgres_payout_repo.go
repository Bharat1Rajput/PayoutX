package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresPayoutRepo struct {
	db *pgxpool.Pool
}

func NewPostgresPayoutRepo(db *pgxpool.Pool) *PostgresPayoutRepo {
	return &PostgresPayoutRepo{db: db}
}

func payoutSelectColumns() string {
	return `
		id,
		merchant_id,
		beneficiary_id,
		idempotency_key,
		request_hash,
		bank_reference,
		amount,
		currency,
		mode,
		status,
		failure_reason,
		version,
		created_at,
		updated_at
	`
}

func scanPayout(row pgx.Row) (*model.Payout, error) {
	var payout model.Payout
	var bankRef *string
	var failureReason *string
	err := row.Scan(
		&payout.ID,
		&payout.MerchantID,
		&payout.BeneficiaryID,
		&payout.IdempotencyKey,
		&payout.RequestHash,
		&bankRef,
		&payout.Amount,
		&payout.Currency,
		&payout.Mode,
		&payout.Status,
		&failureReason,
		&payout.Version,
		&payout.CreatedAt,
		&payout.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if bankRef != nil {
		payout.BankReference = *bankRef
	}
	if failureReason != nil {
		payout.FailureReason = *failureReason
	}
	return &payout, nil
}

func (r *PostgresPayoutRepo) Create(ctx context.Context, payout *model.Payout) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	inserted, err := r.TryInsertTx(ctx, tx, payout)
	if err != nil {
		return err
	}
	if !inserted {
		return fmt.Errorf("payout already exists")
	}
	return tx.Commit(ctx)
}

func (r *PostgresPayoutRepo) TryInsertTx(
	ctx context.Context,
	tx pgx.Tx,
	payout *model.Payout,
) (bool, error) {
	query := `
		INSERT INTO payouts (
			id,
			merchant_id,
			beneficiary_id,
			idempotency_key,
			request_hash,
			amount,
			currency,
			mode,
			status,
			version,
			created_at,
			updated_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (merchant_id, idempotency_key) DO NOTHING
		RETURNING id
	`

	var id string
	err := tx.QueryRow(
		ctx,
		query,
		payout.ID,
		payout.MerchantID,
		payout.BeneficiaryID,
		payout.IdempotencyKey,
		payout.RequestHash,
		payout.Amount,
		payout.Currency,
		payout.Mode,
		payout.Status,
		payout.Version,
		payout.CreatedAt,
		payout.UpdatedAt,
	).Scan(&id)

	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *PostgresPayoutRepo) TransitionTx(
	ctx context.Context,
	tx pgx.Tx,
	payoutID string,
	expectedFrom string,
	to string,
	source string,
	reason string,
) error {
	query := `
		UPDATE payouts
		SET status = $2,
		    version = version + 1,
		    updated_at = now(),
		    failure_reason = CASE WHEN $2 = 'FAILED' AND $4 <> '' THEN $4 ELSE failure_reason END
		WHERE id = $1 AND status = $3
	`

	tag, err := tx.Exec(ctx, query, payoutID, to, expectedFrom, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrTransitionConflict
	}

	_, err = tx.Exec(
		ctx,
		`
		INSERT INTO payout_status_history (
			payout_id, from_status, to_status, source, reason, created_at
		) VALUES ($1, $2, $3, $4, $5, now())
		`,
		payoutID,
		expectedFrom,
		to,
		source,
		reason,
	)
	return err
}

func (r *PostgresPayoutRepo) GetByID(ctx context.Context, id string) (*model.Payout, error) {
	query := `SELECT ` + payoutSelectColumns() + ` FROM payouts WHERE id = $1`
	payout, err := scanPayout(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrPayoutNotFound
	}
	return payout, err
}

func (r *PostgresPayoutRepo) GetByMerchantIdempotencyKey(
	ctx context.Context,
	merchantID string,
	key string,
) (*model.Payout, error) {
	query := `
		SELECT ` + payoutSelectColumns() + `
		FROM payouts
		WHERE merchant_id = $1 AND idempotency_key = $2
	`
	payout, err := scanPayout(r.db.QueryRow(ctx, query, merchantID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrPayoutNotFound
	}
	return payout, err
}

func (r *PostgresPayoutRepo) UpdateBankReference(
	ctx context.Context,
	payoutID string,
	bankReference string,
) error {
	query := `
		UPDATE payouts
		SET bank_reference = $1,
		    updated_at = now()
		WHERE id = $2
	`
	_, err := r.db.Exec(ctx, query, bankReference, payoutID)
	return err
}

func (r *PostgresPayoutRepo) GetProcessing(ctx context.Context) ([]model.Payout, error) {
	query := `
		SELECT ` + payoutSelectColumns() + `
		FROM payouts
		WHERE status IN ($1, $2)
		ORDER BY updated_at ASC
	`

	rows, err := r.db.Query(
		ctx,
		query,
		model.PayoutProcessing,
		model.PayoutPendingConfirmation,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payouts []model.Payout
	for rows.Next() {
		payout, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		payouts = append(payouts, *payout)
	}
	return payouts, rows.Err()
}

func (r *PostgresPayoutRepo) CountByMerchantIdempotencyKey(
	ctx context.Context,
	merchantID string,
	key string,
) (int, error) {
	var count int
	err := r.db.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM payouts WHERE merchant_id = $1 AND idempotency_key = $2`,
		merchantID,
		key,
	).Scan(&count)
	return count, err
}

func (r *PostgresPayoutRepo) ClaimStaleInitiated(
	ctx context.Context,
	olderThan time.Duration,
	limit int,
) ([]model.Payout, error) {
	if limit <= 0 {
		limit = 50
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT `+payoutSelectColumns()+`
		FROM payouts
		WHERE status = $1
		  AND updated_at < now() - ($2 * interval '1 second')
		ORDER BY updated_at ASC
		LIMIT $3
		FOR UPDATE SKIP LOCKED
	`, model.PayoutInitiated, int(olderThan.Seconds()), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payouts []model.Payout
	for rows.Next() {
		payout, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		payouts = append(payouts, *payout)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return payouts, nil
}
