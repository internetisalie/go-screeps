package engine

import "testing"

// flowsOf are the flows recorded so far of kind.
func flowsOf(w *World, kind string) []EnergyFlow {
	var out []EnergyFlow
	for _, f := range w.flows {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}

// Energy is followed from the source to the storage: a drop miner's
// overflow goes into the container under it, and a hauler's delivery runs
// from that container to the storage; a new tick starts afresh.
func TestEnergyFlows(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	var src *Entity
	for _, e := range room.Entities {
		if e.Type == TypeSource && src == nil {
			src = e
		}
	}
	at := func(x, y int) [2]int { return [2]int{x, y} }
	miner := addTestCreep(w, room, user, "miner", src.X, src.Y+1, []string{PartWork, PartWork, PartMove})
	box := newBuiltStructure(w, room, user, StructureContainer, miner.X, miner.Y)
	room.Entities[box.ID] = box
	tiles := openTiles(t, room, 2)
	store := newBuiltStructure(w, room, user, StructureStorage, tiles[0][0], tiles[0][1])
	room.Entities[store.ID] = store

	harvest(w, room, miner, src) // no carry: all of it overflows
	h := flowsOf(w, FlowHarvest)
	if len(h) != 1 || h[0].From.Type != TypeSource || h[0].To.Type != StructureContainer || h[0].Amount != 4 {
		t.Fatalf("drop mining: %+v", h)
	}

	hauler := addTestCreep(w, room, user, "hauler", box.X+1, box.Y, []string{PartCarry, PartMove})
	WithdrawRequest{ActorID: hauler.ID, TargetID: box.ID}.apply(creepContext{w: w, room: room, actor: hauler})
	hauler.X, hauler.Y = store.X+1, store.Y
	TransferRequest{ActorID: hauler.ID, TargetID: store.ID}.apply(creepContext{w: w, room: room, actor: hauler})
	m := flowsOf(w, FlowMove)
	if len(m) != 1 || at(m[0].From.X, m[0].From.Y) != at(box.X, box.Y) || m[0].To.Type != StructureStorage || m[0].Amount != 4 {
		t.Fatalf("haul: %+v", m)
	}
	w.Step()
	if len(w.EnergyFlows()) != 0 {
		t.Errorf("a new tick kept the old flows: %+v", w.EnergyFlows())
	}
}

// An upgrader fed from the storage upgrades from the storage, and hands that
// origin on with any energy it gives another creep.
func TestEnergyFlowUpgrade(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	ctrl := claimTestController(room, user, 4)
	tiles := openTiles(t, room, 1)
	store := newBuiltStructure(w, room, user, StructureStorage, tiles[0][0], tiles[0][1])
	room.Entities[store.ID] = store
	store.Store[ResourceEnergy] = 1000
	up := addTestCreep(w, room, user, "up", ctrl.X+1, ctrl.Y+1, []string{PartWork, PartCarry, PartMove})
	up.X, up.Y = store.X, store.Y+1
	WithdrawRequest{ActorID: up.ID, TargetID: store.ID}.apply(creepContext{w: w, room: room, actor: up})
	up.X, up.Y = ctrl.X+1, ctrl.Y+1
	UpgradeControllerRequest{ActorID: up.ID, TargetID: ctrl.ID}.apply(creepContext{w: w, room: room, actor: up})
	u := flowsOf(w, FlowUpgrade)
	if len(u) != 1 || u[0].From.Type != StructureStorage || u[0].To.Type != StructureController || u[0].Amount != 1 {
		t.Fatalf("upgrade: %+v", u)
	}

	// A creep handed energy by another carries the giver's origin.
	up2 := addTestCreep(w, room, user, "up2", up.X+1, up.Y, []string{PartWork, PartCarry, PartMove})
	TransferRequest{ActorID: up.ID, TargetID: up2.ID}.apply(creepContext{w: w, room: room, actor: up})
	if up2.energyFrom.Type != StructureStorage {
		t.Errorf("handed energy came from %+v", up2.energyFrom)
	}
}

// Spawning a creep records its cost against the spawn.
func TestEnergyFlowSpawn(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	spawn.Store = map[string]int{ResourceEnergy: 300}
	startSpawn(w, user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "c1", Body: []string{PartWork, PartCarry, PartMove}})
	s := flowsOf(w, FlowSpawn)
	if len(s) != 1 || s[0].Amount != 200 || s[0].To.Type != StructureSpawn || s[0].Room != room.Name {
		t.Fatalf("spawn: %+v", s)
	}
}

// Energy a creep carries into another room comes from the edge it entered
// on, not from the tile of the room it left where it picked the energy up.
func TestEnergyFlowFromAnotherRoom(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	other := &Room{Name: "other", Entities: map[string]*Entity{}}
	hauler := addTestCreep(w, room, user, "hauler", 49, 20, []string{PartCarry, PartMove})
	hauler.energyFrom = FlowEnd{X: 30, Y: 30, Type: TypeResource}
	idle := addTestCreep(w, room, user, "idle", 10, 10, []string{PartMove})
	commitTransfers(w, []transfer{
		{creep: hauler, fromRoom: room, toRoom: other, nx: 0, ny: 20},
		{creep: idle, fromRoom: room, toRoom: other, nx: 0, ny: 10},
	})
	if got := carried(hauler, ResourceEnergy); got != (FlowEnd{X: 0, Y: 20, Type: EndExit}) {
		t.Errorf("energy carried in comes from %+v", got)
	}
	if idle.energyFrom.Type != "" {
		t.Errorf("a creep with no energy got an origin: %+v", idle.energyFrom)
	}
}
