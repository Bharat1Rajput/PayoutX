package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ProcessedStore struct {
	db *pgxpool.Pool
}

func NewProcessedStore(db *pgxpool.Pool) *ProcessedStore {
	return &ProcessedStore{db: db}
}

// TryMark returns true if this is the first time seeing the event (inserted).
func (s *ProcessedStore) TryMark(ctx context.Context, consumer, eventID string) (bool, error) {
	tag, err := s.db.Exec(ctx, `
		INSERT INTO processed_events (consumer, event_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, consumer, eventID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *ProcessedStore) Delete(ctx context.Context, consumer, eventID string) error {
	_, err := s.db.Exec(ctx, `
		DELETE FROM processed_events WHERE consumer = $1 AND event_id = $2
	`, consumer, eventID)
	return err
}
