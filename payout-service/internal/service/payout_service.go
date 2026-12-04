package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/port"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/repository"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/transaction"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PayoutService struct {
	repo         repository.PayoutRepository
	ledgerClient port.LedgerClient
	txManager    transaction.Manager
	outboxRepo   repository.OutboxRepository
}

func NewPayoutService(
	repo repository.PayoutRepository,
	ledgerClient port.LedgerClient,
	txManager transaction.Manager,
	outboxRepo repository.OutboxRepository,
) *PayoutService {
	return &PayoutService{
		repo:         repo,
		ledgerClient: ledgerClient,
		txManager:    txManager,
		outboxRepo:   outboxRepo,
	}
}

func RequestHash(beneficiaryID string, amount int64, currency, mode string) (string, error) {
	payload := map[string]any{
		"amount":         amount,
		"beneficiary_id": beneficiaryID,
		"currency":       currency,
		"mode":           mode,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s *PayoutService) CreatePayout(
	ctx context.Context,
	req model.CreatePayoutRequest,
) (*model.CreatePayoutResponse, bool, error) {
	if err := validateCreateRequest(req); err != nil {
		return nil, false, err
	}

	hash, err := RequestHash(req.BeneficiaryID, req.Amount, req.Currency, req.Mode)
	if err != nil {
		return nil, false, err
	}

	now := time.Now().UTC()
	payout := &model.Payout{
		ID:             uuid.NewString(),
		MerchantID:     req.MerchantID,
		BeneficiaryID:  req.BeneficiaryID,
		IdempotencyKey: req.IdempotencyKey,
		RequestHash:    hash,
		Amount:         req.Amount,
		Currency:       req.Currency,
		Mode:           req.Mode,
		Status:         model.PayoutInitiated,
		Version:        0,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	var claimed bool
	err = s.txManager.WithinTransaction(ctx, func(tx pgx.Tx) error {
		inserted, err := s.repo.TryInsertTx(ctx, tx, payout)
		if err != nil {
			return err
		}
		claimed = inserted
		return nil
	})
	if err != nil {
		return nil, false, err
	}

	if !claimed {
		existing, err := s.repo.GetByMerchantIdempotencyKey(ctx, req.MerchantID, req.IdempotencyKey)
		if err != nil {
			return nil, false, err
		}
		if existing.RequestHash != hash {
			return nil, false, model.ErrIdempotencyKeyReused
		}
		return &model.CreatePayoutResponse{
			ID:     existing.ID,
			Status: existing.Status,
		}, false, nil
	}

	if err := s.advanceFromInitiated(ctx, payout); err != nil {
		return nil, false, err
	}

	current, err := s.repo.GetByID(ctx, payout.ID)
	if err != nil {
		return nil, false, err
	}
	return &model.CreatePayoutResponse{
		ID:     current.ID,
		Status: current.Status,
	}, true, nil
}

// advanceFromInitiated runs Reserve then QUEUED+outbox, or REJECTED on insufficient funds.
func (s *PayoutService) advanceFromInitiated(ctx context.Context, payout *model.Payout) error {
	err := s.ledgerClient.Reserve(ctx, payout.ID, payout.MerchantID, payout.Amount)
	if err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			_ = s.Transition(ctx, nil, payout.ID, model.PayoutInitiated, model.PayoutRejected, "saga", "insufficient funds")
			return model.ErrInsufficientFunds
		}
		return err
	}

	event := kafka.PayoutCreatedEvent{
		PayoutID:      payout.ID,
		BeneficiaryID: payout.BeneficiaryID,
		Amount:        payout.Amount,
		Status:        model.PayoutQueued,
	}
	eventBytes, err := json.Marshal(event)
	if err != nil {
		return err
	}

	return s.txManager.WithinTransaction(ctx, func(tx pgx.Tx) error {
		if err := s.repo.TransitionTx(
			ctx,
			tx,
			payout.ID,
			model.PayoutInitiated,
			model.PayoutQueued,
			"saga",
			"reserved and queued",
		); err != nil {
			if errors.Is(err, model.ErrTransitionConflict) {
				return nil
			}
			return err
		}
		outboxEvent := &model.OutboxEvent{
			ID:          uuid.NewString(),
			AggregateID: payout.ID,
			Topic:       model.TopicPayoutRequested,
			Payload:     eventBytes,
			Status:      model.OutboxPending,
			CreatedAt:   time.Now().UTC(),
		}
		return s.outboxRepo.CreateOutboxEvent(ctx, tx, outboxEvent)
	})
}

func validateCreateRequest(req model.CreatePayoutRequest) error {
	if req.MerchantID == "" {
		return fmt.Errorf("%w: merchant_id required", model.ErrInvalidRequest)
	}
	if req.IdempotencyKey == "" {
		return fmt.Errorf("%w: idempotency_key required", model.ErrInvalidRequest)
	}
	if req.BeneficiaryID == "" {
		return fmt.Errorf("%w: beneficiary_id required", model.ErrInvalidRequest)
	}
	if req.Amount <= 0 {
		return fmt.Errorf("%w: amount must be > 0", model.ErrInvalidRequest)
	}
	if req.Currency == "" {
		return fmt.Errorf("%w: currency required", model.ErrInvalidRequest)
	}
	if req.Mode == "" {
		return fmt.Errorf("%w: mode required", model.ErrInvalidRequest)
	}
	return nil
}

func (s *PayoutService) GetPayout(ctx context.Context, id string) (*model.Payout, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *PayoutService) Transition(
	ctx context.Context,
	tx pgx.Tx,
	payoutID string,
	expectedFrom string,
	to string,
	source string,
	reason string,
) error {
	if expectedFrom == to {
		return nil
	}
	if !model.IsValidTransition(expectedFrom, to) {
		return fmt.Errorf("%w: %s -> %s", model.ErrInvalidTransition, expectedFrom, to)
	}

	apply := func(tx pgx.Tx) error {
		return s.repo.TransitionTx(ctx, tx, payoutID, expectedFrom, to, source, reason)
	}

	if tx != nil {
		return apply(tx)
	}
	return s.txManager.WithinTransaction(ctx, apply)
}

func (s *PayoutService) UpdatePayoutStatus(
	ctx context.Context,
	payoutID string,
	newStatus string,
	source string,
	reason string,
) error {
	payout, err := s.repo.GetByID(ctx, payoutID)
	if err != nil {
		return err
	}

	if payout.Status == newStatus {
		return nil
	}

	if !model.IsValidTransition(payout.Status, newStatus) {
		return fmt.Errorf("%w: %s -> %s", model.ErrInvalidTransition, payout.Status, newStatus)
	}

	err = s.Transition(ctx, nil, payoutID, payout.Status, newStatus, source, reason)
	if errors.Is(err, model.ErrTransitionConflict) {
		current, getErr := s.repo.GetByID(ctx, payoutID)
		if getErr != nil {
			return getErr
		}
		if current.Status == newStatus {
			return s.applyLedgerForStatus(ctx, current, newStatus)
		}
		return err
	}
	if err != nil {
		return err
	}

	updated, err := s.repo.GetByID(ctx, payoutID)
	if err != nil {
		return err
	}
	return s.applyLedgerForStatus(ctx, updated, newStatus)
}

func (s *PayoutService) applyLedgerForStatus(ctx context.Context, payout *model.Payout, newStatus string) error {
	if s.ledgerClient == nil {
		return nil
	}
	var err error
	switch newStatus {
	case model.PayoutSuccess:
		err = s.ledgerClient.Settle(ctx, payout.ID, payout.MerchantID, payout.Amount)
	case model.PayoutFailed:
		err = s.ledgerClient.Release(ctx, payout.ID, payout.MerchantID, payout.Amount)
	case model.PayoutReversed:
		err = s.ledgerClient.Reverse(ctx, payout.ID, payout.MerchantID, payout.Amount)
	}
	if err != nil {
		slog.Error("ledger side-effect failed",
			"payout_id", payout.ID,
			"status", newStatus,
			"error", err,
		)
	}
	return nil
}

func (s *PayoutService) UpdateBankReference(
	ctx context.Context,
	payoutID string,
	bankReference string,
) error {
	return s.repo.UpdateBankReference(ctx, payoutID, bankReference)
}

func (s *PayoutService) GetProcessing(ctx context.Context) ([]model.Payout, error) {
	return s.repo.GetProcessing(ctx)
}

func (s *PayoutService) SweepStaleInitiated(ctx context.Context, olderThan time.Duration) (int, error) {
	payouts, err := s.repo.ClaimStaleInitiated(ctx, olderThan, 50)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range payouts {
		p := payouts[i]
		if err := s.advanceFromInitiated(ctx, &p); err != nil && !errors.Is(err, model.ErrInsufficientFunds) {
			slog.Warn("sweeper advance failed", "payout_id", p.ID, "error", err)
			continue
		}
		n++
	}
	return n, nil
}
