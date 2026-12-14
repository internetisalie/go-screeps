package lua

import (
	"testing"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

// The runner counts a producer's state every tick and samples its counters every
// manufacturingEvery ticks; a world that goes back in time starts the samples over.
func TestManufacturingHistory(t *testing.T) {
	runner := NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	codes := map[string]ScenarioBot{"starter": {FS: bots.StarterFS, Subdir: "starter"}}
	src := `local sim = require("sim")
function scene_x()
    sim.room("W9N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 7, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 30, y = 30, type = "factory" }
end`
	got, err := BuildScene(runner, "x.lua", []byte(src), "scene_x", codes, nil)
	if err != nil {
		t.Fatal(err)
	}
	var user string
	for _, vm := range runner.Bots() {
		if vm.Username == got[0].User {
			user = vm.UserID
		}
	}
	start := runner.World().GameTime
	for range 25 {
		runner.StepTick()
	}
	hist := runner.ManufacturingHistory(user)
	if len(hist) != 1 || hist[0].Kind != engine.ProducerFactory {
		t.Fatalf("history %+v, want the factory", hist)
	}
	h := hist[0]
	ticks := checkSampleSpacing(t, h.Samples)
	last := h.Samples[len(h.Samples)-1].Tick
	if len(h.Samples) < 2 || int64(ticks) != last-start {
		t.Errorf("%d samples counting %d ticks of states, want one a tick from t%d to t%d", len(h.Samples), ticks, start, last)
	}
	if h.Samples[len(h.Samples)-1].States[engine.ProducerNotRun] != manufacturingEvery {
		t.Errorf("last sample's states %v, want %d ticks not run", h.Samples[len(h.Samples)-1].States, manufacturingEvery)
	}
	w := runner.World()
	w.Lock()
	w.GameTime = start
	w.Unlock()
	for range manufacturingEvery {
		runner.StepTick()
	}
	if h := runner.ManufacturingHistory(user)[0]; len(h.Samples) != 1 {
		t.Errorf("after the world went back: %d samples, want one fresh sample", len(h.Samples))
	}
}

// checkSampleSpacing checks samples come every manufacturingEvery ticks and returns the ticks
// of states they count.
func checkSampleSpacing(t *testing.T, samples []ManufacturingSample) int32 {
	t.Helper()
	var ticks int32
	for i, s := range samples {
		if s.Tick%manufacturingEvery != 0 || i > 0 && s.Tick-samples[i-1].Tick != manufacturingEvery {
			t.Errorf("sample at t%d, want every %d ticks", s.Tick, manufacturingEvery)
		}
		for _, n := range s.States {
			ticks += n
		}
	}
	return ticks
}
