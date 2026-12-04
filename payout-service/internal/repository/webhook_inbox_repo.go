package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type WebhookInboxRow struct {
	BankEventID string
	PayoutID    string
	Payload     []byte
	ReceivedAt  time.Time
}

type WebhookInboxRepo struct {
	db *pgxpool.Pool
}

func NewWebhookInboxRepo(db *pgxpool.Pool) *WebhookInboxRepo {
	return &WebhookInboxRepo{db: db}
}

// Insert returns true if a new row was inserted.
func (r *WebhookInboxRepo) Insert(ctx context.Context, bankEventID, payoutID string, payload []byte) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO webhook_inbox (bank_event_id, payout_id, payload, received_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (bank_event_id) DO NOTHING
	`, bankEventID, payoutID, payload)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *WebhookInboxRepo) ClaimUnprocessed(ctx context.Context, limit int) ([]WebhookInboxRow, error) {
	if limit <= 0 {
		limit = 50
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT bank_event_id, payout_id, payload, received_at
		FROM webhook_inbox
		WHERE processed_at IS NULL
		ORDER BY received_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WebhookInboxRow
	var ids []string
	for rows.Next() {
		var row WebhookInboxRow
		if err := rows.Scan(&row.BankEventID, &row.PayoutID, &row.Payload, &row.ReceivedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
		ids = append(ids, row.BankEventID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE webhook_inbox
		SET processed_at = now()
		WHERE bank_event_id = ANY($1)
	`, ids)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *WebhookInboxRepo) Requeue(ctx context.Context, bankEventID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE webhook_inbox SET processed_at = NULL WHERE bank_event_id = $1
	`, bankEventID)
	return err
}
