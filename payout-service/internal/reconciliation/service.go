package reconciliation

import (
	"context"
	"log/slog"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
)

type Service struct {
	payouts    *service.PayoutService
	bankClient *bank.Client
}

func NewService(payouts *service.PayoutService, bankClient *bank.Client) *Service {
	return &Service{
		payouts:    payouts,
		bankClient: bankClient,
	}
}

func (s *Service) Reconcile(ctx context.Context) error {
	payouts, err := s.payouts.GetProcessing(ctx)
	if err != nil {
		return err
	}

	slog.Info("reconciliation scan", "count", len(payouts))

	for _, payout := range payouts {
		// Always enquire by payout_id (B4), never require bank_reference.
		bankPayout, err := s.bankClient.GetPayout(ctx, payout.ID)
		if err != nil {
			slog.Warn("bank enquiry failed",
				"payout_id", payout.ID,
				"error", err,
			)
			continue
		}

		if payout.Status == bankPayout.Status {
			continue
		}

		slog.Info("reconciliation transition",
			"payout_id", payout.ID,
			"from", payout.Status,
			"to", bankPayout.Status,
		)

		// Always through Transition + ledger (never raw UpdateStatus).
		err = s.payouts.UpdatePayoutStatus(
			ctx,
			payout.ID,
			bankPayout.Status,
			"reconciliation",
			"bank status enquiry",
		)
		if err != nil {
			slog.Warn("reconciliation transition failed",
				"payout_id", payout.ID,
				"error", err,
			)
		}
	}

	return nil
}
