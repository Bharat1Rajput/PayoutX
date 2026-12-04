package model

import "errors"

var (
	ErrInvalidRequest       = errors.New("invalid_request")
	ErrIdempotencyKeyReused = errors.New("idempotency_key_reused")
	ErrInvalidTransition    = errors.New("invalid_transition")
	ErrTransitionConflict   = errors.New("transition_conflict")
	ErrPayoutNotFound       = errors.New("payout_not_found")
	ErrMerchantRequired     = errors.New("merchant_required")
	ErrInsufficientFunds    = errors.New("insufficient_funds")
)
