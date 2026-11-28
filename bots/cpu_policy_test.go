package bots

import (
	"testing"

	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// StarterBot follows the Screeps bucket idiom: with a drained bucket it
// sheds background room planning, and picks it up again once CPU is banked.
func TestStarterDefersPlanningOnLowBucket(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W5N5", 5)
	runner := botlua.NewLocalRunner(w, "W5N5")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Starter", "W5N5", StarterFS, "starter"); err != nil {
		t.Fatal(err)
	}
	vm := runner.Bots()[0]

	planned := func() bool {
		rooms, _ := vm.ExportMemory()["rooms"].(map[string]any)
		room, _ := rooms["W5N5"].(map[string]any)
		return room["plan"] != nil || room["layoutDraft"] != nil
	}
	step := func(bucket float64) {
		t.Helper()
		vm.Bucket = bucket
		runner.StepTick()
		if vm.LastError != "" {
			t.Fatalf("Lua error: %s", vm.LastError)
		}
	}

	for range 30 {
		step(100)
	}
	if planned() {
		t.Fatal("room planning ran with the bucket at 100")
	}
	for range 30 {
		step(botlua.DefaultCPUConfig().BucketMax)
		if planned() {
			return
		}
	}
	t.Fatal("room planning did not resume with a full bucket")
}
