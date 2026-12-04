package repository

import (
	"context"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresOutboxRepo struct {
	db *pgxpool.Pool
}

func NewPostgresOutboxRepo(db *pgxpool.Pool) *PostgresOutboxRepo {
	return &PostgresOutboxRepo{db: db}
}

func (r *PostgresOutboxRepo) Create(ctx context.Context, event *model.OutboxEvent) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO outbox_events (id, aggregate_id, topic, payload, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, event.ID, event.AggregateID, event.Topic, event.Payload, event.Status, event.CreatedAt)
	return err
}

func (r *PostgresOutboxRepo) CreateOutboxEvent(ctx context.Context, tx pgx.Tx, event *model.OutboxEvent) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (id, aggregate_id, topic, payload, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, event.ID, event.AggregateID, event.Topic, event.Payload, event.Status, event.CreatedAt)
	return err
}

// GetPending batch-claims PENDING rows with FOR UPDATE SKIP LOCKED so concurrent
// relays cannot publish the same event twice.
func (r *PostgresOutboxRepo) GetPending(ctx context.Context) ([]model.OutboxEvent, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id, COALESCE(aggregate_id, ''), topic, payload, status, created_at
		FROM outbox_events
		WHERE status = $1
		ORDER BY created_at ASC
		LIMIT 100
		FOR UPDATE SKIP LOCKED
	`, model.OutboxPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []model.OutboxEvent
	var ids []string
	for rows.Next() {
		var event model.OutboxEvent
		if err := rows.Scan(
			&event.ID,
			&event.AggregateID,
			&event.Topic,
			&event.Payload,
			&event.Status,
			&event.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
		ids = append(ids, event.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE outbox_events
		SET status = $1
		WHERE id = ANY($2)
	`, model.OutboxClaimed, ids)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	for i := range events {
		events[i].Status = model.OutboxClaimed
	}
	return events, nil
}

func (r *PostgresOutboxRepo) MarkSent(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE outbox_events SET status = $1 WHERE id = $2
	`, model.OutboxSent, id)
	return err
}

// RequeueClaimed returns a claimed event to PENDING so a failed publish can retry.
func (r *PostgresOutboxRepo) RequeueClaimed(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE outbox_events
		SET status = $1
		WHERE id = $2 AND status = $3
	`, model.OutboxPending, id, model.OutboxClaimed)
	return err
}

func (r *PostgresOutboxRepo) CountByAggregate(ctx context.Context, aggregateID string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox_events WHERE aggregate_id = $1
	`, aggregateID).Scan(&n)
	return n, err
}
