package engine

import "testing"

// build.js: an obstacle-type site makes no progress while a creep stands on it.
func TestBuildBlockedByCreepOnSite(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	room.FindController().SafeMode = 0
	room.FindController().Level = 2
	x, y := openRow(t, room, user, 3)
	siteID, code := w.CreateConstructionSite(user, room.Name, x+1, y, StructureExtension)
	mustQueue(t, code, "site")
	site := room.Entities[siteID]
	builder := addTestCreep(w, room, user, "B1", x, y, []string{PartWork, PartCarry, PartMove})
	builder.AddStore(ResourceEnergy, 50)
	sitter := addTestCreep(w, room, user, "S1", x+1, y, []string{PartMove})
	if code := w.QueueCreepAction(user, BuildRequest{ActorID: builder.ID, TargetID: siteID}); code != ErrInvalidTarget {
		t.Fatalf("build under a creep: %d, want ERR_INVALID_TARGET", code)
	}
	delete(room.Entities, sitter.ID)
	mustQueue(t, w.QueueCreepAction(user, BuildRequest{ActorID: builder.ID, TargetID: siteID}), "build")
	room.Entities[sitter.ID] = sitter // steps back on before the intent resolves
	w.Step()
	if site.Progress != 0 {
		t.Fatalf("site progressed %d under a creep", site.Progress)
	}
}

// harvest.js: no harvesting in a room another player owns or reserves.
func TestHarvestBlockedInOthersRoom(t *testing.T) {
	w, room, alice, _ := setupTestRoom(t)
	bob := w.EnsureUser("Bob")
	src := firstSource(t, room)
	mx, my, _, _ := besideSource(t, room, alice, src)
	raider := addTestCreep(w, room, bob, "R1", mx, my, []string{PartWork, PartCarry, PartMove})
	if code := w.QueueCreepAction(bob, HarvestRequest{ActorID: raider.ID, TargetID: src.ID}); code != ErrNotOwner {
		t.Fatalf("harvest in Alice's room: %d, want ERR_NOT_OWNER", code)
	}
}

// game/creeps.js and withdraw.js: another player's structure can be emptied unless a
// rampart that is not yours covers it.
func TestWithdrawFromOthersStructures(t *testing.T) {
	w, room, alice, _ := setupTestRoom(t)
	room.FindController().SafeMode = 0
	bob := w.EnsureUser("Bob")
	x, y := openRow(t, room, alice, 3)
	storage := &Entity{
		ID: "stor_a", Type: StructureStorage, Room: room.Name, X: x + 1, Y: y, User: alice, Hits: 10000, HitsMax: 10000,
		StoreCapacity: StorageCapacity, Store: map[string]int{ResourceEnergy: 500},
	}
	room.Entities[storage.ID] = storage
	thief := addTestCreep(w, room, bob, "T1", x, y, []string{PartCarry, PartMove})
	mustQueue(t, w.QueueCreepAction(bob, WithdrawRequest{ActorID: thief.ID, TargetID: storage.ID, ResourceType: ResourceEnergy}), "withdraw")
	w.Step()
	if thief.UsedCapacity(ResourceEnergy) != CarryCapacity {
		t.Fatalf("withdrew %d from an unprotected storage, want %d", thief.UsedCapacity(ResourceEnergy), CarryCapacity)
	}
	thief.SubStore(ResourceEnergy, CarryCapacity)
	room.Entities["rmp_s"] = &Entity{ID: "rmp_s", Type: StructureRampart, Room: room.Name, X: x + 1, Y: y, User: alice, Hits: 10000, HitsMax: RampartHitsMax[2]}
	if code := w.QueueCreepAction(bob, WithdrawRequest{ActorID: thief.ID, TargetID: storage.ID, ResourceType: ResourceEnergy}); code != ErrNotOwner {
		t.Fatalf("withdraw under Alice's rampart: %d, want ERR_NOT_OWNER", code)
	}
}

// _die.js: a dying creep's body energy and cargo fill a container on its tile first.
func TestDeathOnContainerFillsIt(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 1)
	container := &Entity{
		ID: "cont_d", Type: StructureContainer, Room: room.Name, X: x, Y: y, Hits: 250000, HitsMax: 250000,
		StoreCapacity: ContainerCapacity, Store: map[string]int{}, NextDecayTime: w.GameTime + 1000,
	}
	room.Entities[container.ID] = container
	c := addTestCreep(w, room, user, "D1", x, y, []string{PartWork, PartCarry, PartMove})
	c.AddStore(ResourceEnergy, 30)
	c.AgeTime = w.GameTime + 751 // ticksToLive 751 this turn; it dies of damage instead
	c.Hits = 0
	w.Step()
	// lifeRate = 0.2 * 751/1500; body (100+50+50) * lifeRate = 20.03 -> 20.
	if got := container.UsedCapacity(ResourceEnergy); got != 30+20 {
		t.Fatalf("container holds %d, want 50 (30 cargo + 20 body)", got)
	}
}

// containers/tick.js: a container that decays away spills its store.
func TestDecayedContainerSpillsStore(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 1)
	container := &Entity{
		ID: "cont_e", Type: StructureContainer, Room: room.Name, X: x, Y: y, Hits: ContainerDecay, HitsMax: 250000,
		StoreCapacity: ContainerCapacity, Store: map[string]int{ResourceEnergy: 1000}, NextDecayTime: w.GameTime + 1,
	}
	room.Entities[container.ID] = container
	w.Step()
	if room.Entities[container.ID] != nil {
		t.Fatal("container still standing")
	}
	// The new pile is not ticked on the tick it appears.
	if got := groundEnergyAt(room, x, y); got != 1000 {
		t.Fatalf("spilled %d, want 1000", got)
	}
}

// storages/tick.js: a storage takes resources only while its owner controls the room at
// RCL 4 or more; below that, or in a room another player holds, its capacity is 0 and it
// keeps what it holds. A room without a controller leaves it alone.
func TestStorageTickCapacity(t *testing.T) {
	w := NewWorld()
	ctrlAt := [2]int{40, 40}
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{Controller: &ctrlAt})
	if err != nil {
		t.Fatal(err)
	}
	ctrl := room.FindController()
	owner := w.ensureUserLocked("Owner")
	ctrl.User, ctrl.Level = owner, 4
	st := &Entity{
		ID: "st", Type: StructureStorage, Room: "W1N1", X: 25, Y: 25, User: owner, Hits: 10000, HitsMax: 10000,
		Store: map[string]int{ResourceEnergy: 900000}, StoreCapacity: StorageCapacity,
	}
	room.Entities["st"] = st
	for _, step := range []struct {
		name  string
		user  string
		level int
		want  int
	}{
		{"owner at RCL 4", owner, 4, StorageCapacity},
		{"downgraded to RCL 3", owner, 3, 0},
		{"back at RCL 8", owner, 8, StorageCapacity},
		{"room lost to another player", "someone", 8, 0},
		{"room unowned", "", 0, 0},
	} {
		ctrl.User, ctrl.Level = step.user, step.level
		tickBulkStore(st, ctrl)
		if st.StoreCapacity != step.want {
			t.Errorf("%s: capacity %d, want %d", step.name, st.StoreCapacity, step.want)
		}
		if st.Store[ResourceEnergy] != 900000 {
			t.Errorf("%s: holds %d, want 900000 kept", step.name, st.Store[ResourceEnergy])
		}
	}
	st.StoreCapacity = 123
	tickBulkStore(st, nil)
	if st.StoreCapacity != 123 {
		t.Errorf("no controller: capacity %d, want it left at 123", st.StoreCapacity)
	}
	// Through Step: a downgraded room's full storage refuses a creep's transfer.
	ctrl.User, ctrl.Level, st.StoreCapacity = owner, 3, StorageCapacity
	w.Step()
	if st.StoreCapacity != 0 {
		t.Errorf("after Step at RCL 3: capacity %d, want 0", st.StoreCapacity)
	}
}
