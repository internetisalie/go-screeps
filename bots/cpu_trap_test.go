package bots

import (
	"testing"

	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// A turn the engine stops at the CPU limit loses its Memory changes, so a bot whose bucket has run
// out would do the same work every tick and never finish a turn. It holds its turns under the limit
// instead, and the bucket fills again.
func TestStarterRefillsEmptyBucket(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	runner := botlua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Starter", "W1N1", StarterFS, "starter"); err != nil {
		t.Fatal(err)
	}
	vm := runner.Bots()[0]
	// used is the mean CPU of n turns.
	used := func(n int) float64 {
		sum := 0.0
		for range n {
			runner.StepTick()
			sum += vm.LastTurn.Used
		}
		return sum / float64(n)
	}
	used(2500)
	need := used(100)

	// The colony needs more than its limit, and nothing is banked.
	vm.CPU.Limit, vm.CPU.PerGCL, vm.Bucket = 0.85*need, 0, 0
	before := vm.Interrupts
	used(500)
	if got := vm.Interrupts - before; got > 0 {
		t.Errorf("%d of 500 turns were interrupted", got)
	}
	if vm.Bucket < 10*vm.CPU.Limit {
		t.Errorf("the bucket holds %.1f after 500 turns, want it filling", vm.Bucket)
	}
}
