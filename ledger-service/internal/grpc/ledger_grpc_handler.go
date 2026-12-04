package grpc

import (
	"context"

	pb "github.com/Bharat1Rajput/payoutX/proto/ledger"

	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/service"
)

type LedgerGRPCHandler struct {
	pb.UnimplementedLedgerServiceServer
	service *service.LedgerService
}

func NewLedgerGRPCHandler(service *service.LedgerService) *LedgerGRPCHandler {
	return &LedgerGRPCHandler{service: service}
}

func (h *LedgerGRPCHandler) Reserve(ctx context.Context, req *pb.LedgerPostingRequest) (*pb.LedgerPostingResponse, error) {
	res, err := h.service.Reserve(ctx, req.GetReferenceId(), req.GetMerchantId(), req.GetAmount())
	if err != nil {
		return nil, err
	}
	return &pb.LedgerPostingResponse{JournalId: res.JournalID, Replayed: res.Replayed}, nil
}

func (h *LedgerGRPCHandler) Settle(ctx context.Context, req *pb.LedgerPostingRequest) (*pb.LedgerPostingResponse, error) {
	res, err := h.service.Settle(ctx, req.GetReferenceId(), req.GetMerchantId(), req.GetAmount())
	if err != nil {
		return nil, err
	}
	return &pb.LedgerPostingResponse{JournalId: res.JournalID, Replayed: res.Replayed}, nil
}

func (h *LedgerGRPCHandler) Release(ctx context.Context, req *pb.LedgerPostingRequest) (*pb.LedgerPostingResponse, error) {
	res, err := h.service.Release(ctx, req.GetReferenceId(), req.GetMerchantId(), req.GetAmount())
	if err != nil {
		return nil, err
	}
	return &pb.LedgerPostingResponse{JournalId: res.JournalID, Replayed: res.Replayed}, nil
}

func (h *LedgerGRPCHandler) Reverse(ctx context.Context, req *pb.LedgerPostingRequest) (*pb.LedgerPostingResponse, error) {
	res, err := h.service.Reverse(ctx, req.GetReferenceId(), req.GetMerchantId(), req.GetAmount())
	if err != nil {
		return nil, err
	}
	return &pb.LedgerPostingResponse{JournalId: res.JournalID, Replayed: res.Replayed}, nil
}

func (h *LedgerGRPCHandler) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	bal, err := h.service.GetBalance(ctx, req.GetAccountId())
	if err != nil {
		return nil, err
	}
	return &pb.GetBalanceResponse{AccountId: req.GetAccountId(), Balance: bal}, nil
}

func (h *LedgerGRPCHandler) CreditAvailable(ctx context.Context, req *pb.CreditAvailableRequest) (*pb.LedgerPostingResponse, error) {
	res, err := h.service.CreditAvailable(ctx, req.GetMerchantId(), req.GetReferenceId(), req.GetAmount())
	if err != nil {
		return nil, err
	}
	return &pb.LedgerPostingResponse{JournalId: res.JournalID, Replayed: res.Replayed}, nil
}
