package main

import (
	"fmt"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

// -preset industry builds two RCL 7 starter colonies that sim-bench then runs, both keeping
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
		if ctrl := r.FindController(); ctrl.User != world.UserByName[c.owner] || ctrl.Level < presets.Industry.RCL || creeps < 3 {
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

// checkPresetLabs checks Develop built the planner's structures in each room: the labs of its
// stamp the preset's level allows, and the factory.
func checkPresetLabs(t *testing.T, w *engine.World, rooms ...string) {
	t.Helper()
	want := engine.ControllerStructures[engine.StructureLab][presets.Industry.RCL]
	for _, room := range rooms {
		if labs := countType(w, room, engine.StructureLab); labs != want {
			t.Errorf("%s has %d labs, want %d", room, labs, want)
		}
		if f := countType(w, room, engine.StructureFactory); f != 1 {
			t.Errorf("%s has %d factories, want 1", room, f)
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

// doneWhenTicks is how long TestIndustryDoneWhen plays: both colonies have worked a deposit,
// made commodities and sold some by then on its seeds.
const doneWhenTicks = 15000

// Phase 3's Done when (docs/industry.md): on the industry preset the starter harvests a highway
// deposit and turns what it brings home into a level-0 commodity it sells, and a merchant rival
// contests the same deposits and orders: its harvesters work a deposit the starter's have
// worked, and the starter buys from its sell orders.
func TestIndustryDoneWhen(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a whole match")
	}
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 42, presets.WorldShape{}) // the whole sector, so it has deposits
	rival := "W9N8"
	script := applyPreset(world, "industry", false, "", "W9N7", &rival, 42, "merchant")
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, other, err := attachBots(world, runner, "W9N7", rival, "starter", script, false)
	if err != nil {
		t.Fatal(err)
	}
	world.TrackOutput()
	starter, merchant := world.UserByName[home], world.UserByName[other]
	workers := map[string]map[string]bool{} // deposit id to the users whose creeps stood by it
	for i := 1; i <= doneWhenTicks; i++ {
		runner.StepTick()
		for _, vm := range runner.Bots() {
			if vm.LastError != "" {
				t.Fatalf("tick %d: %s: %s", i, vm.Username, vm.LastError)
			}
		}
		if i%50 == 0 {
			noteDepositWorkers(world, workers)
		}
	}
	checkDoneWhen(t, world, starter, merchant, workers)
}

// checkDoneWhen checks what TestIndustryDoneWhen's match left: the starter's deposit harvest,
// commodities made and sold, the merchant's harvest, a deposit both worked (workers, deposit
// id to the users whose creeps stood by it), and the starter's purchases from the merchant.
func checkDoneWhen(t *testing.T, world *engine.World, starter, merchant string, workers map[string]map[string]bool) {
	t.Helper()
	s, m := world.ColonyOutput(starter), world.ColonyOutput(merchant)
	if s.DepositsHarvested <= 0 || s.CommoditiesProduced <= 0 || s.CommoditiesSold <= 0 {
		t.Errorf("starter: harvested %d from deposits, made %d, sold %d deposit commodities",
			s.DepositsHarvested, s.CommoditiesProduced, s.CommoditiesSold)
	}
	if m.DepositsHarvested <= 0 {
		t.Errorf("merchant harvested nothing from deposits")
	}
	shared := 0
	for _, users := range workers {
		if users[starter] && users[merchant] {
			shared++
		}
	}
	if shared == 0 {
		t.Errorf("no deposit worked by both: %v", workers)
	}
	bought := 0
	for _, tr := range world.UserTransactions(starter, false, engine.TransactionHistoryMax) {
		if tr.Sender == merchant && tr.Order != nil {
			bought += tr.Amount
		}
	}
	if bought == 0 {
		t.Errorf("the starter bought nothing from the merchant's orders")
	}
	t.Logf("starter %+v; merchant %+v; %d deposits worked by both; starter bought %d from the merchant",
		s, m, shared, bought)
}

// noteDepositWorkers adds to workers, for each deposit, the owners of the creeps beside it.
func noteDepositWorkers(w *engine.World, workers map[string]map[string]bool) {
	w.RLock()
	defer w.RUnlock()
	for _, room := range w.Rooms {
		for _, d := range room.Entities {
			if d.Type != engine.TypeDeposit {
				continue
			}
			for _, c := range room.Entities {
				if c.Type == engine.TypeCreep && max(abs(c.X-d.X), abs(c.Y-d.Y)) <= 1 {
					if workers[d.ID] == nil {
						workers[d.ID] = map[string]bool{}
					}
					workers[d.ID][c.User] = true
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// powerDoneWhenTicks caps TestPowerDoneWhen: one pair cracks the bank in about 3,300 ticks and
// GPL 2 takes 4,000 units processed, a unit a tick.
const powerDoneWhenTicks = 12000

// Phase 4's Done when (docs/industry.md): the starter on the industry preset at RCL 8 cracks a
// power bank, brings its power home, processes it to GPL 2 and keeps a power creep generating
// ops. A highway room's first bank comes 37,500 ticks or more into a world, so the test places
// one of 4,500 power in the highway room beside home at the start.
func TestPowerDoneWhen(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a whole match")
	}
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 42, presets.WorldShape{})
	rcl8 := presets.Industry
	rcl8.RCL = 8
	// Processing 4,000 power for GPL 2 takes 200,000 energy, beyond what one room's sources
	// bring in over the test besides the bank party.
	rcl8.StorageEnergy = 500000
	rival := developIndustry(world, "W9N7", 42, rcl8)
	x, y := openTile(t, world, "W10N7")
	if _, err := world.AddFixturePowerBank("W10N7", x, y, 4500, engine.PowerBankHits); err != nil {
		t.Fatal(err)
	}
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, _, err := attachBots(world, runner, "W9N7", rival, "starter", "merchant", false)
	if err != nil {
		t.Fatal(err)
	}
	world.TrackOutput()
	starter := world.UserByName[home]
	for i := 1; i <= powerDoneWhenTicks; i++ {
		runner.StepTick()
		for _, vm := range runner.Bots() {
			if vm.LastError != "" {
				t.Fatalf("tick %d: %s: %s", i, vm.Username, vm.LastError)
			}
		}
		if i%100 == 0 && powerDone(world, starter) {
			t.Logf("done at tick %d: %+v", i, world.ColonyOutput(starter))
			return
		}
	}
	world.RLock()
	gpl, _, _ := world.UserGPLInfoLocked(starter)
	world.RUnlock()
	t.Errorf("after %d ticks: harvested %d power, processed %d, GPL %d, %d ops held", powerDoneWhenTicks,
		world.ColonyOutput(starter).PowerHarvested, world.ColonyOutput(starter).PowerProcessed, gpl,
		world.UserStock(starter)[engine.ResourceOps])
}

// powerDone is whether user has met Phase 4's Done when: power harvested from a bank, processed
// to GPL 2, and ops made by a power creep.
func powerDone(w *engine.World, user string) bool {
	out := w.ColonyOutput(user)
	w.RLock()
	gpl, _, _ := w.UserGPLInfoLocked(user)
	w.RUnlock()
	return out.PowerHarvested > 0 && gpl >= 2 && w.UserStock(user)[engine.ResourceOps] > 0
}

// openTile is the tile nearest the middle of room with no wall on or around it and nothing on it.
func openTile(t *testing.T, w *engine.World, room string) (x, y int) {
	t.Helper()
	r := w.GetRoom(room)
	if r == nil {
		t.Fatalf("no room %s", room)
	}
	open := func(x, y int) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if r.TerrainAt(x+dx, y+dy) == engine.TerrainMaskWall {
					return false
				}
			}
		}
		for _, e := range r.Entities {
			if e.X == x && e.Y == y {
				return false
			}
		}
		return true
	}
	for d := 0; d < 20; d++ {
		for y := 25 - d; y <= 25+d; y++ {
			for x := 25 - d; x <= 25+d; x++ {
				if max(abs(x-25), abs(y-25)) == d && open(x, y) {
					return x, y
				}
			}
		}
	}
	t.Fatalf("no open tile in %s", room)
	return 0, 0
}

// factoryLevelDoneWhenTicks caps TestFactoryLevelDoneWhen: on seed 42 the starter sells its first
// phlegm, made from biomass it harvested, at about tick 9,800.
const factoryLevelDoneWhenTicks = 15000

// Phase 5's Done when (docs/industry.md): the starter on the industry preset at RCL 8 and GPL 3
// operates its factory at level 1 and sells a level-1 commodity made from deposit resources it
// harvested. GPL 3 takes 9,000 power processed, so the test gives the starter that total at the
// start, and 1,000 ops in its storage: an operator generating ops at level 1 makes enough for one
// operation in 5,000 ticks.
func TestFactoryLevelDoneWhen(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a whole match")
	}
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 42, presets.WorldShape{}) // the whole sector, so it has deposits
	rcl8 := presets.Industry
	rcl8.RCL = 8
	rcl8.StorageEnergy = 500000
	rival := developIndustry(world, "W9N7", 42, rcl8)
	runner := lua.NewLocalRunner(world, "W9N7")
	defer runner.Close()
	home, _, err := attachBots(world, runner, "W9N7", rival, "starter", "merchant", false)
	if err != nil {
		t.Fatal(err)
	}
	starter := world.UserByName[home]
	giveGPL3AndOps(t, world, starter, "W9N7")
	world.TrackOutput()
	for i := 1; i <= factoryLevelDoneWhenTicks; i++ {
		runner.StepTick()
		for _, vm := range runner.Bots() {
			if vm.LastError != "" {
				t.Fatalf("tick %d: %s: %s", i, vm.Username, vm.LastError)
			}
		}
		if out := world.ColonyOutput(starter); i%100 == 0 && out.DepositsHarvested > 0 && out.LevelledSold > 0 {
			t.Logf("done at tick %d: %+v", i, out)
			return
		}
	}
	t.Errorf("after %d ticks: %+v; holds %v", factoryLevelDoneWhenTicks, world.ColonyOutput(starter), commoditiesHeld(world, starter))
}

// giveGPL3AndOps sets user's power processed to 9,000 (GPL 3) and puts 1,000 ops in its storage in
// room.
func giveGPL3AndOps(t *testing.T, world *engine.World, user, room string) {
	t.Helper()
	world.Lock()
	defer world.Unlock()
	if world.UserPower == nil {
		world.UserPower = map[string]int{}
	}
	world.UserPower[user] = 9000
	for _, e := range world.Rooms[room].Entities {
		if e.Type == engine.StructureStorage && e.User == user {
			e.AddStore(engine.ResourceOps, 1000)
			return
		}
	}
	t.Fatalf("the starter has no storage in %s", room)
}

// commoditiesHeld is what user holds of factory products and components.
func commoditiesHeld(world *engine.World, user string) map[string]int {
	held := map[string]int{}
	for res, n := range world.UserStock(user) {
		if _, ok := engine.Commodities[res]; ok && n > 0 {
			held[res] = n
		}
	}
	return held
}
