package bots

import (
	"testing"

	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// The top bar's energy rates: once the starter harvests and spawns, EmpireStats reports its
// energy in and out per tick, averaged over the last 100 ticks.
func TestEmpireEnergyRates(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	runner := botlua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Starter", "W1N1", StarterFS, "starter"); err != nil {
		t.Fatal(err)
	}
	if st := runner.EmpireStats(); st.EnergyTicks != 0 {
		t.Fatalf("rates before any tick: %+v", st)
	}
	vm := runner.Bots()[0]
	for range 300 {
		vm.Bucket = botlua.DefaultCPUConfig().BucketMax
		runner.StepTick()
		if vm.LastError != "" {
			t.Fatalf("Lua error: %s", vm.LastError)
		}
	}
	st := runner.EmpireStats()
	if st.EnergyTicks != 100 {
		t.Fatalf("window %d ticks, want 100", st.EnergyTicks)
	}
	if st.EnergyIn <= 0 || st.EnergyOut <= 0 {
		t.Fatalf("starter at tick 300: in %.2f out %.2f per tick", st.EnergyIn, st.EnergyOut)
	}
	if st.EnergyIn > 20 {
		t.Fatalf("in %.2f per tick is more than a young room's sources give", st.EnergyIn)
	}
}
