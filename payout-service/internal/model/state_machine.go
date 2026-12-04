package model

var AllowedTransitions = map[string][]string{
	PayoutInitiated: {
		PayoutQueued,
		PayoutRejected,
	},
	PayoutQueued: {
		PayoutProcessing,
	},
	PayoutProcessing: {
		PayoutPendingConfirmation,
		PayoutFailed,
		PayoutQueued,
		PayoutSuccess, // webhook may beat bank_accepted under race
	},
	PayoutPendingConfirmation: {
		PayoutSuccess,
		PayoutFailed,
	},
	PayoutSuccess: {
		PayoutReversed,
	},
}

func IsValidTransition(current string, next string) bool {
	allowedStates, exists := AllowedTransitions[current]
	if !exists {
		return false
	}
	for _, state := range allowedStates {
		if state == next {
			return true
		}
	}
	return false
}
