package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// The runner samples every bot's credits and stock every financeEvery ticks; CreditRate is the
// gain per 100 ticks over the last CreditRateWindow ticks, and EmpireStats carries it for the
// primary bot.
func TestFinanceSamples(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	runner := NewLocalRunner(w, "W1N1")
	defer runner.Close()
	idle := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte("return function() end")}}
	if err := runner.AddEmbeddedBot("Idle", "W1N1", idle, "bot"); err != nil {
		t.Fatal(err)
	}
	user := runner.Bots()[0].UserID
	if st := runner.EmpireStats(); st.CreditTicks != 0 {
		t.Fatalf("a rate before any sample: %+v", st)
	}
	for range 1500 {
		w.AddCredits(user, 10) // 1 credit per 100 ticks
		runner.StepTick()
	}
	h := runner.FinanceHistory(user)
	if len(h) != 150 || h[len(h)-1].Tick%financeEvery != 0 || h[1].Tick-h[0].Tick != financeEvery {
		t.Fatalf("%d samples, last at %d", len(h), h[len(h)-1].Tick)
	}
	if h[len(h)-1].Stock == nil {
		t.Error("no stock in the sample")
	}
	st := runner.EmpireStats()
	if st.CreditTicks != CreditRateWindow || st.CreditRate != 1000 || st.Credits != w.Credits(user) {
		t.Errorf("credits %d, %.1f per 100 ticks over %d ticks", st.Credits, st.CreditRate, st.CreditTicks)
	}
	for range financeWindow + 100 {
		runner.StepTick()
	}
	if n := len(runner.FinanceHistory(user)); n != financeWindow/financeEvery+1 {
		t.Errorf("%d samples kept, want %d", n, financeWindow/financeEvery+1)
	}
}
