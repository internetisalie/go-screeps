package main

import (
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// -preset industry builds two RCL 6 starter colonies that sim-bench then runs, both keeping
// their rooms and spawning creeps.
func TestIndustryPresetRuns(t *testing.T) {
	world := engine.NewWorld()
	rival := "W9N8"
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42)
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, other, err := attachBots(world, runner, "W9N7", rival, script, false)
	if err != nil {
		t.Fatal(err)
	}
	if home != "Hivemind" || other != "Hivemind 2" || script != "starter" || rival == "W9N8" {
		t.Fatalf("owners %q and %q, rival %s on %s", home, other, rival, script)
	}
	for range 300 {
		runner.StepTick()
	}
	for _, c := range []struct{ room, owner string }{{"W9N7", home}, {rival, other}} {
		r := world.GetRoom(c.room)
		creeps := 0
		for _, e := range r.Entities {
			if e.Type == engine.TypeCreep && e.User == world.UserByName[c.owner] {
				creeps++
			}
		}
		if ctrl := r.FindController(); ctrl.User != world.UserByName[c.owner] || ctrl.Level < 6 || creeps < 3 {
			t.Errorf("%s: controller of %q at RCL %d, %d creeps of %s", c.room, ctrl.User, ctrl.Level, creeps, c.owner)
		}
	}
}
