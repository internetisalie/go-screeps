package lua

// FinanceSample is one bot's credits and stock after a tick, which the top bar's credit rate
// and the Colonies page's Finances tab chart.
type FinanceSample struct {
	Tick    int64
	Credits int64 // millicredits
	Stock   map[string]int
}

const (
	// financeEvery is how many ticks apart finance samples are taken.
	financeEvery = 10
	// financeWindow is how many ticks of samples the runner keeps.
	financeWindow = 2000
	// CreditRateWindow is how many ticks the top bar's credit rate looks back over.
	CreditRateWindow = 1000
)

// recordFinanceLocked samples every bot's credits and stock every financeEvery ticks (caller
// holds stepMu). A tick at or before the last sample means the world was replaced, and starts
// the samples over.
func (r *LocalRunner) recordFinanceLocked() {
	r.world.RLock()
	tick := r.world.GameTime
	r.world.RUnlock()
	if tick%financeEvery != 0 {
		return
	}
	samples := make(map[string]FinanceSample, len(r.bots))
	for _, vm := range r.bots {
		samples[vm.UserID] = FinanceSample{Tick: tick, Credits: r.world.Credits(vm.UserID), Stock: r.world.UserStock(vm.UserID)}
	}
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if r.finance == nil {
		r.finance = map[string][]FinanceSample{}
	}
	for user, s := range samples {
		h := r.finance[user]
		if n := len(h); n > 0 && h[n-1].Tick >= tick {
			h = h[:0]
		}
		h = append(h, s)
		if n := len(h) - financeWindow/financeEvery - 1; n > 0 {
			h = append(h[:0], h[n:]...)
		}
		r.finance[user] = h
	}
}

// FinanceHistory returns user's finance samples, oldest first, over the last financeWindow
// ticks. The slice is a copy; the stock maps are shared and must not be changed.
func (r *LocalRunner) FinanceHistory(user string) []FinanceSample {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	return append([]FinanceSample(nil), r.finance[user]...)
}

// CreditRate is how many millicredits user gained per 100 ticks over the last
// CreditRateWindow ticks of samples, and how many ticks that covers (0 before two samples).
func (r *LocalRunner) CreditRate(user string) (float64, int64) {
	h := r.FinanceHistory(user)
	if len(h) < 2 {
		return 0, 0
	}
	last := h[len(h)-1]
	first := h[0]
	for _, s := range h {
		if last.Tick-s.Tick <= CreditRateWindow {
			first = s
			break
		}
	}
	ticks := last.Tick - first.Tick
	if ticks <= 0 {
		return 0, 0
	}
	return float64(last.Credits-first.Credits) * 100 / float64(ticks), ticks
}
