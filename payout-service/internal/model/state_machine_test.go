package model

import "testing"

func TestStateMachine_AllPairs(t *testing.T) {
	legal := map[[2]string]bool{
		{PayoutInitiated, PayoutQueued}:                        true,
		{PayoutInitiated, PayoutRejected}:                      true,
		{PayoutQueued, PayoutProcessing}:                       true,
		{PayoutProcessing, PayoutPendingConfirmation}:          true,
		{PayoutProcessing, PayoutFailed}:                       true,
		{PayoutProcessing, PayoutQueued}:                       true,
		{PayoutProcessing, PayoutSuccess}:                      true,
		{PayoutPendingConfirmation, PayoutSuccess}:             true,
		{PayoutPendingConfirmation, PayoutFailed}:              true,
		{PayoutSuccess, PayoutReversed}:                        true,
	}

	states := []string{
		PayoutInitiated,
		PayoutQueued,
		PayoutProcessing,
		PayoutPendingConfirmation,
		PayoutSuccess,
		PayoutFailed,
		PayoutRejected,
		PayoutReversed,
	}

	for _, from := range states {
		for _, to := range states {
			got := IsValidTransition(from, to)
			want := legal[[2]string{from, to}]
			if got != want {
				t.Fatalf("IsValidTransition(%s, %s)=%v want %v", from, to, got, want)
			}
		}
	}
}
