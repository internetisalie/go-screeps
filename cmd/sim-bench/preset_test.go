package main

import (
	"fmt"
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
	checkPresetLabs(t, world, "W9N7", rival)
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

// tradeEnergyFloor is trade.lua's Trade.ENERGY_FLOOR: terminal energy no deal spends.
const tradeEnergyFloor = 5000

// On the industry preset each starter colony sells its mineral surplus for credits (and
// ColonyOutput counts the sales), and once
// its hub has stocked the terminal, the terminal never runs below the energy deals leave it.
func TestStarterTrades(t *testing.T) {
	if testing.Short() {
		t.Skip("plays whole matches")
	}
	for _, seed := range []int64{1, 2, 42} {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) {
			t.Parallel()
			playTrades(t, seed, 2000)
		})
	}
}

// minExtracted is what each colony's mineralHarvester must have mined by the end of
// playTrades: it spawns at about tick 900, so this is a few hundred ticks at the mineral.
const minExtracted = 500

func playTrades(t *testing.T, seed int64, ticks int) {
	t.Helper()
	world := engine.NewWorld()
	rival := "W9N8"
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, seed)
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	if _, _, err := attachBots(world, runner, "W9N7", rival, script, false); err != nil {
		t.Fatal(err)
	}
	world.TrackOutput()
	rooms := []string{"W9N7", rival}
	stocked := map[string]bool{}
	for i := 1; i <= ticks; i++ {
		runner.StepTick()
		for _, vm := range runner.Bots() {
			if vm.LastError != "" {
				t.Fatalf("tick %d: %s: %s", i, vm.Username, vm.LastError)
			}
		}
		for _, room := range rooms {
			energy, ok := terminalEnergy(world, room)
			switch {
			case !ok:
			case energy >= tradeEnergyFloor:
				stocked[room] = true
			case stocked[room]:
				t.Fatalf("tick %d: %s's terminal fell to %d energy", i, room, energy)
			}
		}
	}
	for _, room := range rooms {
		owner, _ := world.RoomOwner(room)
		if !stocked[room] || world.Credits(owner) <= 0 {
			t.Errorf("%s: terminal stocked %v, %s has %d millicredits", room, stocked[room], owner, world.Credits(owner))
		}
		if out := world.ColonyOutput(owner); out.MineralsSold <= 0 || out.MarketVolume <= 0 || out.MineralsExtracted < minExtracted {
			t.Errorf("%s: output %+v, want minerals sold, market volume and %d extracted", room, out, minExtracted)
		}
	}
}

// terminalEnergy is the energy in room's terminal, if it has one.
func terminalEnergy(w *engine.World, room string) (int, bool) {
	for _, e := range w.GetRoom(room).Entities {
		if e.Type == engine.StructureTerminal {
			return e.Store[engine.ResourceEnergy], true
		}
	}
	return 0, false
}

// countType is how many entities of type typ stand in room.
func countType(w *engine.World, room, typ string) int {
	n := 0
	for _, e := range w.GetRoom(room).Entities {
		if e.Type == typ {
			n++
		}
	}
	return n
}

// checkPresetLabs checks Develop built the planner's RCL 6 structures in each room, the first
// three labs of its stamp included.
func checkPresetLabs(t *testing.T, w *engine.World, rooms ...string) {
	t.Helper()
	for _, room := range rooms {
		if labs := countType(w, room, engine.StructureLab); labs != 3 {
			t.Errorf("%s has %d labs, want 3", room, labs)
		}
	}
}

// On the industry preset each starter colony buys the base minerals it lacks and reacts them
// in its three RCL 6 labs: some compound stands in its storage, terminal or labs by the end.
func TestStarterReacts(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a whole match")
	}
	world := engine.NewWorld()
	rival := "W9N8"
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42)
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	if _, _, err := attachBots(world, runner, "W9N7", rival, script, false); err != nil {
		t.Fatal(err)
	}
	for range 2000 {
		runner.StepTick()
	}
	for _, room := range []string{"W9N7", rival} {
		if made := compoundsHeld(world, room); len(made) == 0 {
			t.Errorf("%s holds no compound", room)
		} else {
			t.Logf("%s holds %v", room, made)
		}
	}
}

// compoundsHeld is what room's storage, terminal and labs hold of anything reacted.
func compoundsHeld(w *engine.World, room string) map[string]int {
	held := map[string]int{}
	for _, e := range w.GetRoom(room).Entities {
		if e.Type != engine.StructureStorage && e.Type != engine.StructureTerminal && e.Type != engine.StructureLab {
			continue
		}
		for res, n := range e.Store {
			if _, ok := engine.ReactionTime[res]; ok && n > 0 {
				held[res] += n
			}
		}
	}
	return held
}
