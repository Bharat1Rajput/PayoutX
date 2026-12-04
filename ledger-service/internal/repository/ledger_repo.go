package repository

import (
	"context"

	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/model"
)

type LedgerRepo interface {
	EnsureMerchantAccounts(ctx context.Context, merchantID string) error
	PostJournal(
		ctx context.Context,
		referenceID string,
		postingType string,
		lines []model.PostingLine,
	) (*model.JournalResult, error)
	GetBalance(ctx context.Context, accountID string) (int64, error)
	CountJournals(ctx context.Context, referenceID, postingType string) (int, error)
}
