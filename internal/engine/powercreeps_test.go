package engine

import "testing"

// powerCreepRoom is terminalRoom (W1N1) at RCL 8 with a power spawn at 20,20 and enough power
// for GPL level.
func powerCreepRoom(t *testing.T, gpl int) (*World, *Room, string, *Entity) {
	t.Helper()
	w, room, owner := terminalRoom(t, 8)
	s := newBuiltStructure(w, room, owner, StructurePowerSpawn, 20, 20)
	room.Entities[s.ID] = s
	w.UserPower[owner] = gpl * gpl * PowerLevelMultiply
	return w, room, owner, s
}

// newPowerCreep creates a power creep named name and returns its record.
func newPowerCreep(t *testing.T, w *World, owner, name string) *PowerCreep {
	t.Helper()
	mustQueue(t, w.QueueCreatePowerCreep(owner, name, PowerClassOperator), "create "+name)
	w.Step()
	pc := w.powerCreepNamedLocked(owner, name)
	if pc == nil {
		t.Fatalf("no power creep %q after create", name)
	}
	return pc
}

// spawnPowerCreepAt spawns pc at s and returns it in the world.
func spawnPowerCreepAt(t *testing.T, w *World, owner string, pc *PowerCreep, s *Entity) *Entity {
	t.Helper()
	mustQueue(t, w.QueueSpawnPowerCreep(owner, pc.ID, s.ID), "spawn")
	w.Step()
	e := w.getEntityLocked(pc.ID)
	if e == nil || e.Type != TypePowerCreep {
		t.Fatal("power creep not in the world after spawn")
	}
	return e
}

// PowerCreep.create's codes, and what a new power creep is; a GPL level makes one creep, and a
// second create in the same turn finds no level left.
func TestCreatePowerCreep(t *testing.T) {
	w, _, owner, _ := powerCreepRoom(t, 0)
	if got := w.QueueCreatePowerCreep(owner, "Op", PowerClassOperator); got != ErrNotEnoughResources {
		t.Errorf("create at GPL 0: %d, want ERR_NOT_ENOUGH_RESOURCES", got)
	}
	w.UserPower[owner] = 1000
	for _, c := range []struct {
		name, class string
		want        int
	}{
		{"", PowerClassOperator, ErrInvalidArgs},
		{string(make([]byte, 101)), PowerClassOperator, ErrInvalidArgs},
		{"Op", "warrior", ErrInvalidArgs},
		{"Op", PowerClassOperator, OK},
		{"Op2", PowerClassOperator, OK},
	} {
		if got := w.QueueCreatePowerCreep(owner, c.name, c.class); got != c.want {
			t.Errorf("create(%q, %q): %d, want %d", c.name, c.class, got, c.want)
		}
	}
	w.Step()
	if n := len(w.PowerCreepsOfLocked(owner)); n != 1 {
		t.Fatalf("%d power creeps from one free level, want 1", n)
	}
	pc := w.PowerCreepsOfLocked(owner)[0]
	if pc.Name != "Op" || pc.Level != 0 || pc.HitsMax != 1000 || pc.StoreCapacity != 100 || pc.Spawned || pc.ClassName != PowerClassOperator {
		t.Errorf("new power creep %+v", pc)
	}
	if got := w.QueueCreatePowerCreep(owner, "Op3", PowerClassOperator); got != ErrNotEnoughResources {
		t.Errorf("create with no free level: %d", got)
	}
	w.UserPower[owner] = 4000
	if got := w.QueueCreatePowerCreep(owner, "Op", PowerClassOperator); got != ErrNameExists {
		t.Errorf("create a taken name: %d, want ERR_NAME_EXISTS", got)
	}
}

// spawn's codes; the creep appears on the power spawn with full hits and 5,000 ticks to live, and
// renew at the spawn gives them back.
func TestSpawnAndRenewPowerCreep(t *testing.T) {
	w, room, owner, s := powerCreepRoom(t, 1)
	pc := newPowerCreep(t, w, owner, "Op")
	other := w.EnsureUser("Other")
	if got := w.QueueSpawnPowerCreep(other, pc.ID, s.ID); got != ErrNotOwner {
		t.Errorf("spawn someone else's creep: %d", got)
	}
	ctrl := room.FindController()
	ctrl.Level = 7
	if got := w.QueueSpawnPowerCreep(owner, pc.ID, s.ID); got != ErrRCLNotEnough {
		t.Errorf("spawn at RCL 7: %d", got)
	}
	ctrl.Level = 8
	e := spawnPowerCreepAt(t, w, owner, pc, s)
	if e.X != s.X || e.Y != s.Y || e.Hits != 1000 || e.HitsMax != 1000 || e.StoreCapacity != 100 || !pc.Spawned {
		t.Errorf("spawned %+v", e)
	}
	if ttl := e.AgeTime - w.GameTime; ttl != PowerCreepLifeTime-1 {
		t.Errorf("ticksToLive %d the turn after spawning, want %d", ttl, PowerCreepLifeTime-1)
	}
	if got := w.QueueSpawnPowerCreep(owner, pc.ID, s.ID); got != ErrBusy {
		t.Errorf("spawn a spawned creep: %d, want ERR_BUSY", got)
	}
	if got := w.QueueRenamePowerCreep(owner, pc.ID, "X"); got != ErrBusy {
		t.Errorf("rename a spawned creep: %d", got)
	}

	// Step off the spawn, age, then renew.
	mustQueue(t, w.QueueMove(owner, MoveRequest{ActorID: e.ID, Direction: Right}), "move")
	w.Step()
	if e.X != s.X+1 {
		t.Fatalf("power creep at %d,%d after moving right", e.X, e.Y)
	}
	e.AgeTime = w.GameTime + 100
	if got := w.QueueCreepAction(owner, RenewRequest{ActorID: e.ID, TargetID: ctrl.ID}); got != ErrInvalidTarget {
		t.Errorf("renew at a controller: %d", got)
	}
	mustQueue(t, w.QueueCreepAction(owner, RenewRequest{ActorID: e.ID, TargetID: s.ID}), "renew")
	w.Step()
	if ttl := e.AgeTime - w.GameTime; ttl != PowerCreepLifeTime-1 {
		t.Errorf("ticksToLive %d after renew, want %d", ttl, PowerCreepLifeTime-1)
	}
}

// suicide leaves a 500-tick tombstone with what the creep carried, and the creep cannot spawn
// again until the cooldown is over.
func TestPowerCreepSuicide(t *testing.T) {
	w, room, owner, s := powerCreepRoom(t, 1)
	pc := newPowerCreep(t, w, owner, "Op")
	e := spawnPowerCreepAt(t, w, owner, pc, s)
	e.Store[ResourceEnergy] = 40
	mustQueue(t, w.QueueSuicidePowerCreep(owner, pc.ID), "suicide")
	w.Step()
	if w.getEntityLocked(pc.ID) != nil || pc.Spawned {
		t.Fatal("power creep still in the world after suicide")
	}
	var tomb *Entity
	for _, o := range room.Entities {
		if o.Type == TypeTombstone {
			tomb = o
		}
	}
	if tomb == nil || !tomb.PowerCreepTomb || tomb.Store[ResourceEnergy] != 40 || tomb.DecayTime-tomb.DeathTime != TombstoneDecayPowerCreep || tomb.CreepName != "Op" {
		t.Fatalf("tombstone %+v", tomb)
	}
	if got := w.QueueSpawnPowerCreep(owner, pc.ID, s.ID); got != ErrTired {
		t.Errorf("spawn during the cooldown: %d, want ERR_TIRED", got)
	}
	pc.SpawnCooldownTime = w.GameTime
	mustQueue(t, w.QueueSpawnPowerCreep(owner, pc.ID, s.ID), "spawn after the cooldown")
}

// A power creep dies at the end of the tick its ticksToLive is 1, and when its hits reach 0.
func TestPowerCreepDies(t *testing.T) {
	w, _, owner, s := powerCreepRoom(t, 2)
	a := spawnPowerCreepAt(t, w, owner, newPowerCreep(t, w, owner, "A"), s)
	a.AgeTime = w.GameTime + 2 // ticksToLive 2: it lives this tick, and dies at the end of the next
	w.Step()
	if w.getEntityLocked(a.ID) == nil {
		t.Fatal("died with two ticks to live")
	}
	w.Step()
	if w.getEntityLocked(a.ID) != nil {
		t.Fatal("alive past its time")
	}
	w.PowerCreeps[a.ID].SpawnCooldownTime = 0
	b := spawnPowerCreepAt(t, w, owner, w.PowerCreeps[a.ID], s)
	d := newCombatDeltas(w)
	d.addDamage(b, 999)
	d.apply(w)
	if b.Hits != 1 || b.StoreCapacity != 100 {
		t.Fatalf("after 999 damage: hits %d, capacity %d", b.Hits, b.StoreCapacity)
	}
	d = newCombatDeltas(w)
	d.addDamage(b, 1)
	d.apply(w)
	w.Step()
	if w.getEntityLocked(b.ID) != nil {
		t.Fatal("alive at 0 hits")
	}
}

// upgrade's codes; a level adds 1,000 hits and 100 capacity, at once to a creep in the world.
func TestUpgradePowerCreep(t *testing.T) {
	w, _, owner, s := powerCreepRoom(t, 1)
	pc := newPowerCreep(t, w, owner, "Op")
	if got := w.QueueUpgradePowerCreep(owner, pc.ID, PwrGenerateOps); got != ErrNotEnoughResources {
		t.Errorf("upgrade with no free level: %d", got)
	}
	w.UserPower[owner] = 9 * PowerLevelMultiply // GPL 3: two free levels
	for _, c := range []struct {
		power, want int
	}{
		{99, ErrInvalidArgs},
		{PwrRegenSource, ErrFull}, // needs level 10
		{PwrGenerateOps, OK},
	} {
		if got := w.QueueUpgradePowerCreep(owner, pc.ID, c.power); got != c.want {
			t.Errorf("upgrade(%d): %d, want %d", c.power, got, c.want)
		}
	}
	w.Step()
	if pc.Level != 1 || pc.HitsMax != 2000 || pc.StoreCapacity != 200 || pc.Powers[PwrGenerateOps].Level != 1 {
		t.Fatalf("after one upgrade %+v", pc)
	}
	e := spawnPowerCreepAt(t, w, owner, pc, s)
	mustQueue(t, w.QueueUpgradePowerCreep(owner, pc.ID, PwrOperateFactory), "upgrade in the world")
	w.Step()
	if e.HitsMax != 3000 || e.StoreCapacity != 300 || e.Hits != 2000 {
		t.Errorf("upgraded in the world: hits %d/%d, capacity %d", e.Hits, e.HitsMax, e.StoreCapacity)
	}
	if got := w.QueueUpgradePowerCreep(owner, pc.ID, PwrOperateFactory); got != ErrNotEnoughResources {
		t.Errorf("upgrade past GPL: %d", got)
	}
	pc.Level = PowerCreepMaxLevel
	w.UserPower[owner] = 100 * 100 * PowerLevelMultiply
	if got := w.QueueUpgradePowerCreep(owner, pc.ID, PwrOperateFactory); got != ErrFull {
		t.Errorf("upgrade at level 25: %d", got)
	}
}

// delete waits a day and takes the power formula's share of the owner's power; cancel stops it;
// rename changes the name.
func TestDeleteAndRenamePowerCreep(t *testing.T) {
	w, _, owner, _ := powerCreepRoom(t, 2)
	pc := newPowerCreep(t, w, owner, "Op")
	mustQueue(t, w.QueueRenamePowerCreep(owner, pc.ID, "Renamed"), "rename")
	w.Step()
	if pc.Name != "Renamed" {
		t.Errorf("name %q after rename", pc.Name)
	}
	mustQueue(t, w.QueueDeletePowerCreep(owner, pc.ID, false), "delete")
	w.Step()
	if pc.DeleteTime != w.GameTime-1+PowerCreepDeleteCooldown {
		t.Fatalf("deleteTime %d at tick %d", pc.DeleteTime, w.GameTime)
	}
	mustQueue(t, w.QueueDeletePowerCreep(owner, pc.ID, true), "cancel")
	w.Step()
	if pc.DeleteTime != 0 {
		t.Fatal("cancel left the deletion")
	}
	mustQueue(t, w.QueueDeletePowerCreep(owner, pc.ID, false), "delete")
	w.Step()
	pc.DeleteTime = w.GameTime - 2
	w.Step()
	if w.PowerCreeps[pc.ID] != nil {
		t.Fatal("not deleted when due")
	}
	// Power 4,000 (GPL 2): change = round(4000 - 1000 - 0) = 3000.
	if got := w.UserPower[owner]; got != 1000 {
		t.Errorf("power %d after the deletion, want 1000", got)
	}
}

// A power creep has no fatigue, wears roads by 100 a step, carries up to its capacity, and has
// only its own actions.
func TestPowerCreepMovesAndCarries(t *testing.T) {
	w, room, owner, s := powerCreepRoom(t, 1)
	e := spawnPowerCreepAt(t, w, owner, newPowerCreep(t, w, owner, "Op"), s)
	road := newBuiltStructure(w, room, "", StructureRoad, s.X+1, s.Y)
	road.NextDecayTime = w.GameTime + 1000
	room.Entities[road.ID] = road
	before := road.NextDecayTime
	mustQueue(t, w.QueueMove(owner, MoveRequest{ActorID: e.ID, Direction: Right}), "move")
	w.Step()
	if e.X != s.X+1 || e.Fatigue != 0 || before-road.NextDecayTime != RoadWearoutPowerCreep {
		t.Fatalf("at %d,%d fatigue %d, road worn by %d", e.X, e.Y, e.Fatigue, before-road.NextDecayTime)
	}
	st := newBuiltStructure(w, room, owner, StructureStorage, e.X+1, e.Y)
	st.Store = map[string]int{ResourceEnergy: 500}
	room.Entities[st.ID] = st
	mustQueue(t, w.QueueCreepAction(owner, WithdrawRequest{ActorID: e.ID, TargetID: st.ID, ResourceType: ResourceEnergy}), "withdraw")
	w.Step()
	if e.Store[ResourceEnergy] != 100 {
		t.Fatalf("withdrew %d, want the capacity 100", e.Store[ResourceEnergy])
	}
	if got := w.QueueCreepAction(owner, HarvestRequest{ActorID: e.ID, TargetID: st.ID}); got != ErrInvalidTarget {
		t.Errorf("harvest by a power creep: %d", got)
	}
	mustQueue(t, w.QueueCreepAction(owner, TransferRequest{ActorID: e.ID, TargetID: st.ID, ResourceType: ResourceEnergy, Amount: 30}), "transfer")
	mustQueue(t, w.QueueCreepAction(owner, DropRequest{ActorID: e.ID, ResourceType: ResourceEnergy, Amount: 20}), "drop")
	w.Step()
	if e.Store[ResourceEnergy] != 50 || st.Store[ResourceEnergy] != 430 {
		t.Errorf("after transfer 30 and drop 20: holds %d, storage %d", e.Store[ResourceEnergy], st.Store[ResourceEnergy])
	}
}

// Power creeps and their records survive a save and load.
func TestPowerCreepsRoundTrip(t *testing.T) {
	w, _, owner, s := powerCreepRoom(t, 2)
	pc := newPowerCreep(t, w, owner, "Op")
	mustQueue(t, w.QueueUpgradePowerCreep(owner, pc.ID, PwrGenerateOps), "upgrade")
	w.Step()
	spawnPowerCreepAt(t, w, owner, pc, s)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	pc2 := w2.PowerCreeps[pc.ID]
	if pc2 == nil || pc2.Level != 1 || !pc2.Spawned || pc2.Powers[PwrGenerateOps] == nil || pc2.Powers[PwrGenerateOps].Level != 1 {
		t.Fatalf("loaded record %+v", pc2)
	}
	if e := w2.getEntityLocked(pc.ID); e == nil || e.Type != TypePowerCreep || e.HitsMax != 2000 {
		t.Fatalf("loaded entity %+v", e)
	}
}

// One power spawn puts out one power creep a tick, and none onto a power creep; a container on a
// dying power creep's tile takes what it carried before the tombstone does.
func TestPowerCreepSpawnTileAndContainer(t *testing.T) {
	w, room, owner, s := powerCreepRoom(t, 2)
	a, b := newPowerCreep(t, w, owner, "A"), newPowerCreep(t, w, owner, "B")
	mustQueue(t, w.QueueSpawnPowerCreep(owner, a.ID, s.ID), "spawn A")
	mustQueue(t, w.QueueSpawnPowerCreep(owner, b.ID, s.ID), "spawn B")
	w.Step()
	if !a.Spawned || b.Spawned {
		t.Fatalf("spawned A %v, B %v: want A only", a.Spawned, b.Spawned)
	}
	mustQueue(t, w.QueueSpawnPowerCreep(owner, b.ID, s.ID), "spawn B onto A")
	w.Step()
	if b.Spawned {
		t.Fatal("B spawned onto A")
	}

	e := w.getEntityLocked(a.ID)
	c := newBuiltStructure(w, room, "", StructureContainer, e.X, e.Y)
	c.Store = map[string]int{ResourceEnergy: ContainerCapacity - 30}
	room.Entities[c.ID] = c
	e.Store[ResourceEnergy] = 100
	mustQueue(t, w.QueueSuicidePowerCreep(owner, a.ID), "suicide")
	w.Step()
	var tomb *Entity
	for _, o := range room.Entities {
		if o.Type == TypeTombstone {
			tomb = o
		}
	}
	if c.Store[ResourceEnergy] != ContainerCapacity || tomb == nil || tomb.Store[ResourceEnergy] != 70 {
		t.Errorf("container %d, tombstone %+v: want the container full and 70 in the tombstone", c.Store[ResourceEnergy], tomb)
	}
}

// A power creep on an exit tile crosses into the next room, as a creep does.
func TestPowerCreepCrossesRooms(t *testing.T) {
	w, room, owner, s := powerCreepRoom(t, 1)
	if _, err := w.AddFixtureRoom("W2N1", FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	e := spawnPowerCreepAt(t, w, owner, newPowerCreep(t, w, owner, "Op"), s)
	delete(room.Entities, e.ID)
	e.X, e.Y = 1, 25
	room.Entities[e.ID] = e
	mustQueue(t, w.QueueMove(owner, MoveRequest{ActorID: e.ID, Direction: Left}), "move onto the exit")
	w.Step()
	if e.Room != "W2N1" || e.X != RoomSize-1 || e.Y != 25 {
		t.Errorf("in %s at %d,%d, want W2N1 at 49,25", e.Room, e.X, e.Y)
	}
}

// A keeper attacks a power creep beside it, as keepers/pretick.js takes power creeps for
// targets.
func TestKeeperAttacksPowerCreep(t *testing.T) {
	w, room, _, src := lairWorld(t)
	k := placeNPC(t, w, KeeperUserID, "W5N4", "K", 15, 10, PartAttack, PartMove)
	k.NPC = &NPCMemory{SourceID: src.ID}
	owner := w.EnsureUser("Bob")
	pc := &Entity{
		ID: "pc1", Type: TypePowerCreep, Room: "W5N4", X: 16, Y: 10, User: owner, Name: "Op",
		Hits: 1000, HitsMax: 1000, Store: map[string]int{}, StoreCapacity: 100, AgeTime: w.GameTime + 100,
	}
	room.Entities[pc.ID] = pc
	w.Step()
	if pc.Hits != 1000-AttackPower {
		t.Errorf("power creep hits %d, want %d", pc.Hits, 1000-AttackPower)
	}
}
