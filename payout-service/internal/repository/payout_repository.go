package repository

import (
	"context"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/jackc/pgx/v5"
)

type PayoutRepository interface {
	Create(ctx context.Context, payout *model.Payout) error
	GetByID(ctx context.Context, id string) (*model.Payout, error)
	GetByMerchantIdempotencyKey(ctx context.Context, merchantID, key string) (*model.Payout, error)
	TryInsertTx(ctx context.Context, tx pgx.Tx, payout *model.Payout) (bool, error)
	TransitionTx(
		ctx context.Context,
		tx pgx.Tx,
		payoutID string,
		expectedFrom string,
		to string,
		source string,
		reason string,
	) error
	UpdateBankReference(ctx context.Context, payoutID string, bankReference string) error
	GetProcessing(ctx context.Context) ([]model.Payout, error)
	CountByMerchantIdempotencyKey(ctx context.Context, merchantID, key string) (int, error)
	ClaimStaleInitiated(ctx context.Context, olderThan time.Duration, limit int) ([]model.Payout, error)
}
