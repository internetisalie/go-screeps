package engine

import "testing"

func openRoomWithExits(t *testing.T, w *World, name string, ctrl *[2]int) *Room {
	t.Helper()
	room, err := w.AddFixtureRoom(name, FixtureRoom{Controller: ctrl})
	if err != nil {
		t.Fatal(err)
	}
	// Open a small exit on every edge so BFS can traverse between adjacent fixture rooms.
	for i := 23; i <= 26; i++ {
		room.Terrain[i] = TerrainMaskPlain
		room.Terrain[(RoomSize-1)*RoomSize+i] = TerrainMaskPlain
		room.Terrain[i*RoomSize] = TerrainMaskPlain
		room.Terrain[i*RoomSize+(RoomSize-1)] = TerrainMaskPlain
	}
	return room
}

func TestStrongholdExpandSpreadsLevel0AndReserves(t *testing.T) {
	w, _, core := deployedStronghold(t, "bunker2")
	// Open exits on W4N4 so BFS can reach neighbour W4N3 (south).
	w4n4 := w.Rooms["W4N4"]
	for i := 23; i <= 26; i++ {
		w4n4.Terrain[(RoomSize-1)*RoomSize+i] = TerrainMaskPlain
	}
	neighbor := openRoomWithExits(t, w, "W4N3", &[2]int{25, 25})
	w.SetStrongholds(true)

	// Fast-forward to an expand interval tick after NextExpandTime.
	core.Core.NextExpandTime = StrongholdExpandInterval - 1
	w.GameTime = StrongholdExpandInterval - 1
	w.Step() // GameTime becomes 900 -> expandStrongholdsLocked runs

	cores := ofType(neighbor, StructureInvaderCore)
	if len(cores) != 1 {
		t.Fatalf("neighbor cores = %d, want 1", len(cores))
	}
	child := cores[0]
	if child.Level != 0 || child.StrongholdID != core.StrongholdID || child.DecayTime != core.DecayTime {
		t.Errorf("child core = %+v", child)
	}
	ctrl := neighbor.FindController()
	if ChebyshevDist(child.X, child.Y, ctrl.X, ctrl.Y) > 5 {
		t.Errorf("child core (%d,%d) too far from controller (%d,%d)", child.X, child.Y, ctrl.X, ctrl.Y)
	}
	if core.Core.NextExpandTime != StrongholdExpandInterval+InvaderCoreExpandTime[core.Level] {
		t.Errorf("NextExpandTime = %d, want %d", core.Core.NextExpandTime, StrongholdExpandInterval+InvaderCoreExpandTime[core.Level])
	}

	// Next tick: the level-0 core reserves the neighbor's controller.
	w.Step()
	if ctrl.ReservationUser != InvaderUserID || ctrl.ReservationEndTime <= w.GameTime-1 {
		t.Errorf("level-0 core did not reserve controller: user=%q end=%d", ctrl.ReservationUser, ctrl.ReservationEndTime)
	}
}

func TestStrongholdExpandSkipsOwnedAndTraversesThroughCores(t *testing.T) {
	w, _, core := deployedStronghold(t, "bunker2")
	w4n4 := w.Rooms["W4N4"]
	for i := 23; i <= 26; i++ {
		w4n4.Terrain[(RoomSize-1)*RoomSize+i] = TerrainMaskPlain
	}
	// W4N3 already has a core; W4N2 is an eligible unowned room behind it.
	mid := openRoomWithExits(t, w, "W4N3", &[2]int{25, 25})
	mid.Entities["c0"] = &Entity{ID: "c0", Type: StructureInvaderCore, Room: mid.Name, X: 24, Y: 25, User: InvaderUserID, Hits: InvaderCoreHits, HitsMax: InvaderCoreHits}
	far := openRoomWithExits(t, w, "W4N2", &[2]int{25, 25})
	// W3N3 is owned by a player and must not receive a core.
	owned := openRoomWithExits(t, w, "W3N3", &[2]int{25, 25})
	owned.FindController().User = "u1"
	owned.FindController().Level = 3

	w.SetStrongholds(true)
	core.Core.NextExpandTime = StrongholdExpandInterval - 1
	w.GameTime = StrongholdExpandInterval - 1
	w.Step()

	if len(ofType(owned, StructureInvaderCore)) != 0 {
		t.Error("expanded into a player-owned room")
	}
	if len(ofType(far, StructureInvaderCore)) != 1 {
		t.Errorf("did not traverse through W4N3 into W4N2: got %d cores", len(ofType(far, StructureInvaderCore)))
	}
}

func TestRaidGatedBySectorCoreWhenStrongholdsEnabled(t *testing.T) {
	w := NewWorld()
	room := openRoomWithExits(t, w, "W4N3", &[2]int{25, 25})
	room.Entities["s1"] = &Entity{ID: "s1", Type: TypeSource, Room: room.Name, X: 10, Y: 10, Energy: 3000, EnergyCapacity: 3000, InvaderHarvested: InvadersEnergyGoal + 100}
	w.SetInvaders(true)
	w.SetStrongholds(true)

	// No core in sector -> no raid spawns.
	w.GameTime = InvaderRaidInterval - 1
	w.Step()
	if invs := ofType(room, TypeCreep); len(invs) != 0 {
		t.Fatalf("raid spawned without a sector core: %d creeps", len(invs))
	}

	// Undeployed core or level-0 core -> still no raid.
	coreRoom := openRoomWithExits(t, w, "W4N4", nil)
	core := &Entity{
		ID: "core1", Type: StructureInvaderCore, Room: coreRoom.Name, X: 20, Y: 20,
		User: InvaderUserID, Level: 0, Hits: InvaderCoreHits, HitsMax: InvaderCoreHits,
		Core: &CoreInfo{},
	}
	coreRoom.Entities[core.ID] = core
	w.GameTime = 2*InvaderRaidInterval - 1
	w.Step()
	if invs := ofType(room, TypeCreep); len(invs) != 0 {
		t.Fatalf("raid spawned with only level-0 core: %d creeps", len(invs))
	}

	// Deployed core of level > 0 in the same sector -> raid spawns!
	core.Level = 2
	w.GameTime = 3*InvaderRaidInterval - 1
	w.Step()
	if invs := ofType(room, TypeCreep); len(invs) == 0 {
		t.Fatal("raid did not spawn once sector had a deployed level-2 core")
	}
}
