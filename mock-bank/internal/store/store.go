package store

import "sync"

type Payout struct {
	PayoutID      string
	Status        string
	BankReference string
}

var (
	byRef = make(map[string]Payout)
	byID  = make(map[string]Payout)
	mu    sync.RWMutex
)

func Save(payout Payout) {
	mu.Lock()
	defer mu.Unlock()
	byRef[payout.BankReference] = payout
	byID[payout.PayoutID] = payout
}

func Get(idOrRef string) (Payout, bool) {
	mu.RLock()
	defer mu.RUnlock()
	if payout, ok := byRef[idOrRef]; ok {
		return payout, true
	}
	payout, ok := byID[idOrRef]
	return payout, ok
}
