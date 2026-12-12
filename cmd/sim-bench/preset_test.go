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
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42, "")
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, other, err := attachBots(world, runner, "W9N7", rival, "starter", script, false)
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
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, seed, "")
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	if _, _, err := attachBots(world, runner, "W9N7", rival, "starter", script, false); err != nil {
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
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42, "")
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	if _, _, err := attachBots(world, runner, "W9N7", rival, "starter", script, false); err != nil {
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

// Phase 2's Done when, on the industry preset: each starter colony reacts KH from what it
// buys and boosts its haulers' CARRY with it, and every step a boosted hauler takes costs the
// fatigue the reference's movement.js gives it.
func TestStarterBoosts(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a whole match")
	}
	world := engine.NewWorld()
	rival := "W9N8"
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42, "")
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	if _, _, err := attachBots(world, runner, "W9N7", rival, "starter", script, false); err != nil {
		t.Fatal(err)
	}
	world.TrackOutput()
	rooms := []string{"W9N7", rival}
	boosted := map[string]int{}
	steps := 0
	for range 5000 {
		before := boostedHaulers(world, rooms)
		runner.StepTick()
		for _, b := range before {
			if checkBoostedStep(t, world, b) {
				steps++
			}
		}
		for _, b := range boostedHaulers(world, rooms) {
			boosted[b.Room] = max(boosted[b.Room], b.boostedParts)
		}
	}
	for _, room := range rooms {
		if boosted[room] == 0 {
			t.Errorf("%s boosted no hauler", room)
		}
	}
	if steps == 0 {
		t.Error("no boosted hauler took a loaded step")
	}
	checkLabOutput(t, world, rooms)
	t.Logf("boosted CARRY parts %v; %d loaded steps checked", boosted, steps)
}

// haulerState is a boosted hauler as a tick began.
type haulerState struct {
	ID, Room     string
	X, Y         int
	Fatigue      int
	Load         int
	boostedParts int
}

func boostedHaulers(w *engine.World, rooms []string) []haulerState {
	var out []haulerState
	for _, room := range rooms {
		for _, e := range w.GetRoom(room).Entities {
			if e.Type != engine.TypeCreep {
				continue
			}
			n := 0
			for _, p := range e.Body {
				if p.Type == engine.PartCarry && p.Boost != "" {
					n++
				}
			}
			if n > 0 {
				out = append(out, haulerState{e.ID, room, e.X, e.Y, e.Fatigue, e.UsedCapacity(""), n})
			}
		}
	}
	return out
}

// checkBoostedStep compares the fatigue of a boosted hauler that stepped within its room this
// tick, its load unchanged, with movement.js: (non-MOVE non-CARRY parts plus
// calcResourcesWeight) times the destination's rate, less 2 per MOVE part. It reports whether
// the hauler took such a step.
func checkBoostedStep(t *testing.T, w *engine.World, b haulerState) bool {
	t.Helper()
	room := w.GetRoom(b.Room)
	c := room.Entities[b.ID]
	if c == nil || (c.X == b.X && c.Y == b.Y) || b.Fatigue != 0 || c.UsedCapacity("") != b.Load || b.Load == 0 ||
		c.X <= 0 || c.X >= 49 || c.Y <= 0 || c.Y >= 49 {
		return false
	}
	heavy, moves := refHeavyParts(c.Body, b.Load)
	rate := refFatigueRate(room, c.X, c.Y)
	if want := max(0, heavy*rate-2*moves); c.Fatigue != want {
		t.Errorf("%s stepped to %d,%d carrying %d: fatigue %d, movement.js gives %d", c.Name, c.X, c.Y, b.Load, c.Fatigue, want)
	}
	return true
}

// refHeavyParts is movement.js's weight for body holding load: parts other than MOVE and
// CARRY, plus calcResourcesWeight's CARRY parts, taken from the back, each holding 50 times
// its boost's capacity until the load is held. moves is the active MOVE parts.
func refHeavyParts(body []engine.BodyPart, load int) (heavy, moves int) {
	for _, p := range body {
		switch p.Type {
		case engine.PartMove:
			if p.Hits > 0 {
				moves++
			}
		case engine.PartCarry:
		default:
			heavy++
		}
	}
	for i := len(body) - 1; i >= 0 && load > 0; i-- {
		p := body[i]
		if p.Type != engine.PartCarry || p.Hits <= 0 {
			continue
		}
		capacity := 50
		if p.Boost == "KH" {
			capacity = 100
		}
		load -= min(load, capacity)
		heavy++
	}
	return heavy, moves
}

// refFatigueRate is movement.js's fatigue per heavy part for a step onto x, y: 1 on a road,
// 10 on swamp, else 2.
func refFatigueRate(room *engine.Room, x, y int) int {
	if room.HasRoad(x, y) {
		return 1
	}
	if room.TerrainAt(x, y) == engine.TerrainMaskSwamp {
		return 10
	}
	return 2
}

// checkLabOutput checks that ColonyOutput counts each colony's reactions and boosts: at least
// what its labs and boosted creeps hold now.
func checkLabOutput(t *testing.T, w *engine.World, rooms []string) {
	t.Helper()
	for _, room := range rooms {
		var owner string
		parts := 0
		for _, e := range w.GetRoom(room).Entities {
			if e.Type == engine.StructureController {
				owner = e.User
			}
			for _, p := range e.Body {
				if p.Boost != "" {
					parts++
				}
			}
		}
		made := 0
		for _, n := range compoundsHeld(w, room) {
			made += n
		}
		out := w.ColonyOutput(owner)
		if out.CompoundsReacted < int64(made) || out.PartsBoosted < int64(parts) || out.PartsBoosted == 0 {
			t.Errorf("%s: reacted %d boosted %d; holds %d compound and %d boosted parts", room,
				out.CompoundsReacted, out.PartsBoosted, made, parts)
		}
	}
}
