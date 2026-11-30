package engine

import "testing"

// After a downgrade the structures beyond the new allowance stop working, the
// ones nearest the controller kept (utils.js checkStructureAgainstController,
// _calc_spawns.js).
func TestStructuresBeyondAllowanceStopWorking(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	ctrl := claimTestController(room, user, 3)
	cx, cy := ctrl.X, ctrl.Y
	dir := 1 // lay structures out toward the middle of the room
	if cx > RoomSize/2 {
		dir = -1
	}
	// Ten extensions fit RCL 3. Distances from the controller: 1..10 along a row.
	var exts []*Entity
	for i := range 10 {
		e := addTestExtension(room, user, "ext_"+string(rune('a'+i)), cx+dir*(1+i), cy)
		exts = append(exts, e)
	}
	w.Step()
	if room.EnergyCapacityAvailable(user) != spawn.Capacity(ResourceEnergy)+10*50 {
		t.Fatalf("RCL 3: capacity %d, want spawn + 10 extensions", room.EnergyCapacityAvailable(user))
	}

	ctrl.Level = 2 // five allowed
	w.Step()
	for i, e := range exts {
		if want := i >= 5; e.Off != want {
			t.Fatalf("RCL 2: extension %d off=%v, want %v (nearest five stay on)", i, e.Off, want)
		}
	}
	if got, want := room.EnergyCapacityAvailable(user), spawn.Capacity(ResourceEnergy)+5*50; got != want {
		t.Fatalf("RCL 2: capacity %d, want %d (off extensions excluded)", got, want)
	}
	if !structureActive(room, exts[4]) || structureActive(room, exts[5]) {
		t.Fatal("structureActive must agree with the off flags for extensions")
	}
	if !w.StructureActive(exts[0].ID) || w.StructureActive(exts[9].ID) {
		t.Fatal("StructureActive (isActive) disagrees")
	}

	// A tower at RCL 2 is not allowed at all.
	x, y := openRow(t, room, user, 1)
	tower := &Entity{
		ID: "tower_off", Type: StructureTower, Room: room.Name, X: x, Y: y, User: user, Hits: 3000, HitsMax: 3000,
		Store: map[string]int{ResourceEnergy: 1000}, StoreCapacityResource: map[string]int{ResourceEnergy: TowerCapacity},
	}
	room.Entities[tower.ID] = tower
	foe := addTestCreep(w, room, "foe", "Foe", x+2, y, []string{PartMove})
	if code := w.QueueTowerAction(user, TowerAttackRequest{ActorID: tower.ID, TargetID: foe.ID}); code != ErrRCLNotEnough {
		t.Fatalf("tower at RCL 2: %d, want ERR_RCL_NOT_ENOUGH", code)
	}

	// A spawn that is off cannot spawn, and its energy is not drawn.
	ctrl.Level = 1
	farDist := ChebyshevDist(spawn.X, spawn.Y, cx, cy) + 1
	far := &Entity{
		ID: "spawn_far", Type: StructureSpawn, Room: room.Name, X: cx + dir*farDist, Y: cy, User: user, Hits: 5000, HitsMax: 5000,
		Store: map[string]int{ResourceEnergy: 300}, StoreCapacityResource: map[string]int{ResourceEnergy: SpawnEnergyCapacity},
	}
	room.Entities[far.ID] = far
	w.Step()
	if !far.Off || spawn.Off {
		t.Fatalf("RCL 1 with two spawns: near off=%v, far off=%v; want only the far one off", spawn.Off, far.Off)
	}
	if code := w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: far.ID, CreepName: "x", Body: []string{PartMove}}); code != ErrRCLNotEnough {
		t.Fatalf("spawnCreep on an off spawn: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
}

// movement.js: each step wears the road by ROAD_WEAROUT per body part.
func TestRoadWearsWithTraffic(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 3)
	road := &Entity{ID: "road_w", Type: StructureRoad, Room: room.Name, X: x + 1, Y: y, Hits: 5000, HitsMax: 5000, NextDecayTime: w.GameTime + RoadDecayTime}
	room.Entities[road.ID] = road
	c := addTestCreep(w, room, user, "Walker", x, y, []string{PartMove, PartMove, PartMove, PartCarry, PartWork})
	before := road.NextDecayTime
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Right}), "move")
	w.Step()
	if c.X != x+1 {
		t.Fatalf("creep did not step onto the road: at %d,%d", c.X, c.Y)
	}
	if got := before - road.NextDecayTime; got != 5 {
		t.Fatalf("road decay timer moved %d ticks earlier, want 5 (one per body part)", got)
	}
}

// Roads on swamp cost, hold and lose five times as much (create-construction-site.js,
// creeps/build.js, roads/tick.js).
func TestSwampRoadsTakeTheTerrainRatio(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 1)
	room.Terrain[y*RoomSize+x] = TerrainMaskSwamp
	id, code := w.CreateConstructionSite(user, room.Name, x, y, StructureRoad)
	if code != OK {
		t.Fatalf("road site on swamp: %d", code)
	}
	site := room.Entities[id]
	if site.ProgressTotal != ConstructionCost[StructureRoad]*ConstructionCostRoadSwampRatio {
		t.Fatalf("swamp road site cost %d, want %d", site.ProgressTotal, ConstructionCost[StructureRoad]*ConstructionCostRoadSwampRatio)
	}
	w.mu.Lock()
	site.Progress = site.ProgressTotal
	completeConstructionSite(w, room, site)
	w.mu.Unlock()
	road := room.RoadAt(x, y)
	if road == nil || road.Hits != 5000*ConstructionCostRoadSwampRatio || road.HitsMax != road.Hits {
		t.Fatalf("swamp road built with %+v, want 25000/25000 hits", road)
	}
	road.NextDecayTime = w.GameTime + 1
	w.Step()
	if road.Hits != 25000-RoadDecayAmount*ConstructionCostRoadSwampRatio {
		t.Fatalf("swamp road decayed to %d, want %d", road.Hits, 25000-RoadDecayAmount*ConstructionCostRoadSwampRatio)
	}
}
