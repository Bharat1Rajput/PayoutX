package service

import (
	"context"
	"fmt"

	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type LedgerService struct {
	repo repository.LedgerRepo
}

func NewLedgerService(repo repository.LedgerRepo) *LedgerService {
	return &LedgerService{repo: repo}
}

func (s *LedgerService) Reserve(ctx context.Context, referenceID, merchantID string, amount int64) (*model.JournalResult, error) {
	if err := s.validate(referenceID, merchantID, amount); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureMerchantAccounts(ctx, merchantID); err != nil {
		return nil, err
	}
	available := model.MerchantAvailable(merchantID)
	onHold := model.MerchantOnHold(merchantID)
	return s.repo.PostJournal(ctx, referenceID, model.PostingReserve, []model.PostingLine{
		{AccountID: available, Direction: model.DirectionDebit, Amount: amount},
		{AccountID: onHold, Direction: model.DirectionCredit, Amount: amount},
	})
}

func (s *LedgerService) Settle(ctx context.Context, referenceID, merchantID string, amount int64) (*model.JournalResult, error) {
	if err := s.validate(referenceID, merchantID, amount); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureMerchantAccounts(ctx, merchantID); err != nil {
		return nil, err
	}
	onHold := model.MerchantOnHold(merchantID)
	return s.repo.PostJournal(ctx, referenceID, model.PostingSettle, []model.PostingLine{
		{AccountID: onHold, Direction: model.DirectionDebit, Amount: amount},
		{AccountID: model.BankSettlementAccount, Direction: model.DirectionCredit, Amount: amount},
	})
}

func (s *LedgerService) Release(ctx context.Context, referenceID, merchantID string, amount int64) (*model.JournalResult, error) {
	if err := s.validate(referenceID, merchantID, amount); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureMerchantAccounts(ctx, merchantID); err != nil {
		return nil, err
	}
	onHold := model.MerchantOnHold(merchantID)
	available := model.MerchantAvailable(merchantID)
	return s.repo.PostJournal(ctx, referenceID, model.PostingRelease, []model.PostingLine{
		{AccountID: onHold, Direction: model.DirectionDebit, Amount: amount},
		{AccountID: available, Direction: model.DirectionCredit, Amount: amount},
	})
}

func (s *LedgerService) Reverse(ctx context.Context, referenceID, merchantID string, amount int64) (*model.JournalResult, error) {
	if err := s.validate(referenceID, merchantID, amount); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureMerchantAccounts(ctx, merchantID); err != nil {
		return nil, err
	}
	available := model.MerchantAvailable(merchantID)
	return s.repo.PostJournal(ctx, referenceID, model.PostingReverse, []model.PostingLine{
		{AccountID: model.BankSettlementAccount, Direction: model.DirectionDebit, Amount: amount},
		{AccountID: available, Direction: model.DirectionCredit, Amount: amount},
	})
}

func (s *LedgerService) CreditAvailable(ctx context.Context, merchantID, referenceID string, amount int64) (*model.JournalResult, error) {
	if merchantID == "" || amount <= 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and positive amount required")
	}
	if referenceID == "" {
		referenceID = fmt.Sprintf("fund:%s", merchantID)
	}
	if err := s.repo.EnsureMerchantAccounts(ctx, merchantID); err != nil {
		return nil, err
	}
	available := model.MerchantAvailable(merchantID)
	// Balanced fund: credit merchant available, debit settlement (external inflow).
	return s.repo.PostJournal(ctx, referenceID, model.PostingFund, []model.PostingLine{
		{AccountID: model.BankSettlementAccount, Direction: model.DirectionDebit, Amount: amount},
		{AccountID: available, Direction: model.DirectionCredit, Amount: amount},
	})
}

func (s *LedgerService) GetBalance(ctx context.Context, accountID string) (int64, error) {
	return s.repo.GetBalance(ctx, accountID)
}

func (s *LedgerService) validate(referenceID, merchantID string, amount int64) error {
	if referenceID == "" || merchantID == "" {
		return status.Error(codes.InvalidArgument, "reference_id and merchant_id required")
	}
	if amount <= 0 {
		return status.Error(codes.InvalidArgument, "amount must be > 0")
	}
	return nil
}
