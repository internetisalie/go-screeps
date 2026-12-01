package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

// deployedStronghold spawns bunker at (20, 20) of W4N4, deploys it, and opens the rest of the
// room.
func deployedStronghold(t *testing.T, bunker string) (*World, *Room, *Entity) {
	t.Helper()
	w := NewWorld()
	room, core := spawnStrongholdTest(t, w, bunker, 1)
	w.Step()
	if core.Core.DeployTime != 0 {
		t.Fatal("not deployed")
	}
	for i := range room.Terrain {
		room.Terrain[i] = 0
	}
	return w, room, core
}

func defender(room *Room, core *Entity, name string, x, y int, body ...string) *Entity {
	parts := make([]BodyPart, len(body))
	carry := 0
	for i, p := range body {
		parts[i] = BodyPart{Type: p, Hits: 100}
		if p == PartCarry {
			carry++
		}
	}
	e := &Entity{
		ID: "d_" + name, Type: TypeCreep, Room: room.Name, X: x, Y: y, User: InvaderUserID, Name: name,
		Body: parts, Hits: 100 * len(body), HitsMax: 100 * len(body), Store: map[string]int{},
		StoreCapacity: carry * CarryCapacity, StrongholdID: core.StrongholdID, AgeTime: core.DecayTime,
	}
	room.Entities[e.ID] = e
	return e
}

func repeat(part string, n int) []string { return repeatParts(part, n) }

func assertSpawningDefender(t *testing.T, room *Room, core *Entity) *Entity {
	t.Helper()
	info := core.SpawningInfo
	if info == nil || info.Name != "defender0" || info.NeedTime != 6*30 {
		t.Fatalf("spawning %+v", info)
	}
	c := room.Entities[info.CreepID]
	if c == nil || !c.Spawning || c.X != core.X || c.Y != core.Y || c.User != InvaderUserID {
		t.Fatalf("creep identity %+v", c)
	}
	if c.StrongholdID != core.StrongholdID || c.AgeTime != core.DecayTime || len(c.Body) != 30 {
		t.Fatalf("creep attrs %+v", c)
	}
	return c
}

// A core that can spawn orders its population's first missing defender, which comes out
// INVADER_CORE_CREEP_SPAWN_TIME a part later beside the core and lives until the collapse.
func TestCoreSpawnsDefender(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker2")
	w.Step()
	c := assertSpawningDefender(t, room, core)
	ordered := w.GameTime - 1
	stepUntil(w, ordered+int64(core.SpawningInfo.NeedTime)-1)
	if !c.Spawning {
		t.Fatal("born a tick early")
	}
	w.Step()
	if c.Spawning || ChebyshevDist(c.X, c.Y, core.X, core.Y) != 1 || core.SpawningInfo != nil || c.AgeTime != core.DecayTime {
		t.Fatalf("not born: %+v, core spawning %+v", c, core.SpawningInfo)
	}
	w.Step()
	if core.SpawningInfo != nil {
		t.Error("ordered another defender while defender0 lives")
	}
	delete(room.Entities, c.ID)
	w.Step()
	if core.SpawningInfo == nil || core.SpawningInfo.Name != "defender0" {
		t.Error("did not replace defender0")
	}
}

// bunker3 keeps two full defenders, one at a time.
func TestCorePopulationBunker3(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker3")
	defender(room, core, "defender0", 30, 30, fullDefenderBody...)
	w.Step()
	if core.SpawningInfo == nil || core.SpawningInfo.Name != "defender1" || core.SpawningInfo.NeedTime != 3*50 {
		t.Fatalf("spawning %+v", core.SpawningInfo)
	}
}

// A level-1 core cannot spawn, a spawning core starts nothing else, and the body is cut to
// MAX_CREEP_SIZE without unknown parts.
func TestCoreCreateCreep(t *testing.T) {
	w, room := coreFixtureRoom(t)
	core := addCore(room)
	var queue []CoreAction
	w.corePretick = func(v *NPCView, _ *Entity) {
		for _, a := range queue {
			v.CoreDo(a)
		}
		queue = nil
	}
	queue = []CoreAction{CoreCreateCreepRequest{CoreID: core.ID, Name: "x", Body: []string{PartAttack}}}
	w.Step()
	if core.SpawningInfo != nil {
		t.Fatal("level 1 spawned")
	}
	core.Level = 2
	body := append(repeat(PartCarry, 48), "laser", PartMove, PartMove, PartMove) // cut to 50, then filtered
	queue = []CoreAction{CoreCreateCreepRequest{CoreID: core.ID, Name: "x", Body: body}}
	w.Step()
	info := core.SpawningInfo
	if info == nil || info.NeedTime != 6*49 || info.SpawnTime != w.GameTime-1+6*49 {
		t.Fatalf("spawning %+v", info)
	}
	c := room.Entities[info.CreepID]
	if len(c.Body) != 49 || c.Body[48].Type != PartMove || c.StoreCapacity != 48*CarryCapacity || c.Store[ResourceEnergy] != 0 {
		t.Fatalf("creep %d parts, capacity %d", len(c.Body), c.StoreCapacity)
	}
	queue = []CoreAction{CoreCreateCreepRequest{CoreID: core.ID, Name: "y", Body: []string{PartMove}}}
	w.Step()
	if core.SpawningInfo.Name != "x" {
		t.Error("a spawning core started another creep")
	}
}

func coreFixtureRoom(t *testing.T) (*World, *Room) {
	w, room, _ := coreFixture(t)
	return w, room
}

// Every tower shoots the hostile nearest the core; defenders beside it hit it.
func TestStrongholdFocusClosest(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker1")
	near := placeIn(t, w, "near", 24, 20, repeat(PartMove, 20)...)
	far := placeIn(t, w, "far", 20, 26, repeat(PartMove, 20)...)
	keeper := &Entity{ID: "sk", Type: TypeCreep, Room: room.Name, X: 21, Y: 26, User: KeeperUserID, Body: []BodyPart{{Type: PartMove, Hits: 100}}, Hits: 100, HitsMax: 100}
	room.Entities[keeper.ID] = keeper
	melee := defender(room, core, "m", 23, 20, PartAttack, PartMove)
	ranger := defender(room, core, "r", 23, 21, PartRangedAttack, PartMove)
	far2 := defender(room, core, "far", 30, 30, PartRangedAttack, PartMove)
	w.Step()
	if near.Hits >= 2000 || far.Hits != 2000 || keeper.Hits != 100 {
		t.Fatalf("hits near %d far %d keeper %d", near.Hits, far.Hits, keeper.Hits)
	}
	tower := ofType(room, StructureTower)[0]
	if tower.ActionLog["attack"] != (ActionTarget{X: 24, Y: 20}) || melee.ActionLog["attack"] == (ActionTarget{}) {
		t.Errorf("tower %v melee %v", tower.ActionLog, melee.ActionLog)
	}
	if ranger.ActionLog["rangedMassAttack"] == (ActionTarget{}) && ranger.ActionLog["rangedAttack"] == (ActionTarget{}) {
		t.Errorf("ranger %v", ranger.ActionLog)
	}
	if len(far2.ActionLog) != 0 {
		t.Errorf("out-of-range defender acted: %v", far2.ActionLog)
	}
	_ = core
}

// A level that always refills tops up a tower on a rampart at 20 energy or less.
func TestStrongholdRefillTowers(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker1")
	core.Level = 5 // towerRefillChance 1
	tower := ofType(room, StructureTower)[0]
	tower.Store[ResourceEnergy] = 21
	w.Step()
	if tower.Store[ResourceEnergy] != 21 {
		t.Fatalf("refilled a tower at 21: %d", tower.Store[ResourceEnergy])
	}
	tower.Store[ResourceEnergy] = 20
	w.Step()
	if tower.Store[ResourceEnergy] != TowerCapacity {
		t.Fatalf("tower at %d", tower.Store[ResourceEnergy])
	}
	core.Level = 0 // chance 0
	tower.Store[ResourceEnergy] = 0
	w.Step()
	if tower.Store[ResourceEnergy] != 0 {
		t.Fatal("refilled at chance 0")
	}
}

// bunker1 refills the emptiest defender at half capacity or less when it refills no tower.
func TestStrongholdRefillCreeps(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker1")
	half := defender(room, core, "half", 30, 30, PartCarry, PartCarry, PartMove)
	empty := defender(room, core, "empty", 31, 30, PartCarry, PartCarry, PartMove)
	half.Store[ResourceEnergy] = 50
	empty.Store[ResourceEnergy] = 10
	w.Step()
	if empty.Store[ResourceEnergy] != 100 || half.Store[ResourceEnergy] != 50 {
		t.Fatalf("empty %d half %d", empty.Store[ResourceEnergy], half.Store[ResourceEnergy])
	}
	w.Step()
	if half.Store[ResourceEnergy] != 100 {
		t.Fatalf("half %d", half.Store[ResourceEnergy])
	}
	empty.Store[ResourceEnergy] = 51
	half.Store[ResourceEnergy] = 51
	w.Step()
	if empty.Store[ResourceEnergy] != 51 || half.Store[ResourceEnergy] != 51 {
		t.Error("refilled a creep over half full")
	}
}

// A simple-melee defender keeps to the stronghold's ramparts on its way to a hostile.
func TestSimpleMeleeKeepsToRamparts(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker2")
	ramps := map[[2]int]bool{}
	for _, r := range ofType(room, StructureRampart) {
		ramps[[2]int{r.X, r.Y}] = true
	}
	for _, tw := range ofType(room, StructureTower) {
		delete(room.Entities, tw.ID) // so the hostile lives
	}
	d := defender(room, core, "defender0", 19, 21, weakDefenderBody...)
	h := placeIn(t, w, "h", 23, 19, repeat(PartMove, 50)...)
	for range 3 {
		w.Step()
		if d.X != 19 || d.Y != 21 {
			t.Fatalf("defender went for a hostile no rampart reaches: %d,%d", d.X, d.Y)
		}
	}
	h.X = 22 // beside the ramparts at (21,19) and (21,20)
	for range 3 {
		w.Step()
		if !ramps[[2]int{d.X, d.Y}] {
			t.Fatalf("defender left the ramparts: %d,%d", d.X, d.Y)
		}
	}
	if ChebyshevDist(d.X, d.Y, h.X, h.Y) != 1 || d.ActionLog["attack"] != (ActionTarget{X: 22, Y: 19}) {
		t.Errorf("no attack: %v at %d,%d", d.ActionLog, d.X, d.Y)
	}
}

// walkTo makes a creep of the same user in the way step back, unless it moved a tick ago.
func TestWalkToSwaps(t *testing.T) {
	for _, moved := range []bool{false, true} {
		t.Run(fmt.Sprint("moved=", moved), func(t *testing.T) {
			w, room := coreFixtureRoom(t)
			core := addCore(room)
			a := defender(room, core, "a", 30, 30, PartMove)
			b := defender(room, core, "b", 31, 30, PartMove)
			if moved {
				b.NPC = &NPCMemory{Move: &NPCMoveMemory{LastMove: w.GameTime}}
			}
			w.corePretick = func(v *NPCView, core *Entity) {
				ctx := &strongholdContext{v: v, core: core, now: w.GameTime - 1}
				obj, _ := v.Object(a.ID)
				ctx.walkTo(obj, 35, 30, NPCPathOpts{IgnoreCreeps: true})
				ctx.issue()
			}
			w.Step()
			if moved {
				if a.X != 30 || b.X != 31 {
					t.Errorf("a %d b %d, want 30 31", a.X, b.X)
				}
				return
			}
			if a.X != 31 || b.X != 30 || b.NPC.Move.LastMove != w.GameTime {
				t.Errorf("a %d b %d, memory %+v", a.X, b.X, b.NPC.Move)
			}
		})
	}
}

// A destroyed core's ruin holds the first 1+rewardLevel commodities of its deposit's chain.
func TestCoreLoot(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker2")
	chain := coreRewards[core.Core.DepositType]
	w.Lock()
	core.Hits = 0
	destroyStructure(w, room, core)
	w.Unlock()
	ruins := ruinsIn(room)
	if len(ruins) != 1 || ruins[0].Ruin.Type != StructureInvaderCore {
		t.Fatalf("ruins %v", ruins)
	}
	if len(ruins[0].Store) == 0 {
		t.Fatal("no loot")
	}
	for res := range ruins[0].Store {
		if !slices.Contains(chain[:3], res) {
			t.Errorf("loot %s not in %v", res, chain[:3])
		}
	}
}

// calcReward divides the last share by the density at its position in the list, as the
// reference does: with one item of two drawn, it comes out at target / densities[0].
func TestCalcRewardLastDensity(t *testing.T) {
	rewards := []rewardDensity{{"a", 1}, {"b", 1000}}
	seen := map[string]bool{}
	for i := range 40 {
		got := calcReward(&strongholdRandom{key: fmt.Sprint(i)}, rewards, 1000, 1)
		if len(got) != 1 {
			t.Fatalf("%v", got)
		}
		for res, n := range got {
			seen[res] = true
			if n != 1000 {
				t.Errorf("%s: %d, want 1000", res, n)
			}
		}
	}
	if !seen["a"] || !seen["b"] {
		t.Errorf("order never shuffled: %v", seen)
	}
	all := calcReward(&strongholdRandom{key: "x"}, containerRewards, 360000, 3)
	if len(all) == 0 || len(all) > 3 {
		t.Errorf("limit 3: %v", all)
	}
}

// The invaders' controller does not drive a stronghold's creeps.
func TestInvaderAISkipsStrongholdCreeps(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker1")
	d := defender(room, core, "x", 30, 30, PartAttack, PartMove)
	placeIn(t, w, "h", 35, 30, PartMove)
	ran := false
	w.SetNPCController(InvaderUserID, npcFunc{InvaderUserID, func(v *NPCView) {
		ran = true
		if len(v.Creeps()) != 0 {
			t.Error("stronghold creep among the invaders'")
		}
	}})
	w.Step()
	if ran {
		t.Error("invader controller ran in a room with only stronghold creeps")
	}
	_ = d
}

func assertStrongholdSnapshot(t *testing.T, w *World, roomName string, core *Entity) {
	t.Helper()
	for _, o := range w.Snapshot(roomName).Objects {
		switch o.ID {
		case core.ID:
			if o.Raw["strongholdId"] != core.StrongholdID || o.Raw["strongholdBehavior"] != "bunker2" {
				t.Errorf("core snapshot %v", o.Raw)
			}
		case "pub":
			if o.Raw["isPublic"] != true {
				t.Errorf("rampart snapshot %v", o.Raw)
			}
		}
	}
}

// Stronghold fields survive a save, and show in the snapshot.
func TestStrongholdPersist(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker2")
	w.Step()
	w.SetStrongholds(true)
	room.Entities["pub"] = &Entity{ID: "pub", Type: StructureRampart, Room: room.Name, X: 40, Y: 40, User: InvaderUserID, Hits: 1, HitsMax: 1, IsPublic: true}
	data, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	var st WorldState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	w2 := NewWorld()
	if err := w2.ImportState(st); err != nil {
		t.Fatal(err)
	}
	r2 := w2.Rooms[room.Name]
	c2 := r2.Entities[core.ID]
	if !w2.Strongholds || c2.StrongholdID != core.StrongholdID || c2.DecayTime != core.DecayTime || !reflect.DeepEqual(c2.Core, core.Core) {
		t.Errorf("core %+v", c2)
	}
	if c2.SpawningInfo == nil || c2.SpawningInfo.CreepID != core.SpawningInfo.CreepID {
		t.Errorf("core spawning %+v", c2.SpawningInfo)
	}
	if cr := r2.Entities[core.SpawningInfo.CreepID]; cr == nil || cr.StrongholdID != core.StrongholdID {
		t.Error("creep's strongholdId lost")
	}
	if !r2.Entities["pub"].IsPublic {
		t.Error("isPublic lost")
	}
	assertStrongholdSnapshot(t, w, room.Name, core)
}
