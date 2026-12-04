package faults

import "sync"

type Config struct {
	mu sync.RWMutex

	FailBeforeExecute     float64 `json:"fail_before_execute"`
	TimeoutAfterExecute   float64 `json:"timeout_after_execute"`
	RejectInvalidAccount  float64 `json:"p_reject_invalid_account"`
	DropWebhook           bool    `json:"drop_webhook"`
	DuplicateWebhook      bool    `json:"duplicate_webhook"`
	OutOfOrderWebhook     bool    `json:"out_of_order_webhook"`
	ReverseAfterSuccess   bool    `json:"reverse_after_success"`
	TimeoutSleepSeconds   int     `json:"timeout_sleep_seconds"`
}

func New() *Config {
	return &Config{TimeoutSleepSeconds: 5}
}

func (c *Config) Update(in Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.FailBeforeExecute = in.FailBeforeExecute
	c.TimeoutAfterExecute = in.TimeoutAfterExecute
	c.RejectInvalidAccount = in.RejectInvalidAccount
	c.DropWebhook = in.DropWebhook
	c.DuplicateWebhook = in.DuplicateWebhook
	c.OutOfOrderWebhook = in.OutOfOrderWebhook
	c.ReverseAfterSuccess = in.ReverseAfterSuccess
	if in.TimeoutSleepSeconds > 0 {
		c.TimeoutSleepSeconds = in.TimeoutSleepSeconds
	}
}

func (c *Config) Snapshot() Config {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return Config{
		FailBeforeExecute:    c.FailBeforeExecute,
		TimeoutAfterExecute:  c.TimeoutAfterExecute,
		RejectInvalidAccount: c.RejectInvalidAccount,
		DropWebhook:          c.DropWebhook,
		DuplicateWebhook:     c.DuplicateWebhook,
		OutOfOrderWebhook:    c.OutOfOrderWebhook,
		ReverseAfterSuccess:  c.ReverseAfterSuccess,
		TimeoutSleepSeconds:  c.TimeoutSleepSeconds,
	}
}
