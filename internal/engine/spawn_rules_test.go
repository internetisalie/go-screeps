package engine

import (
	"slices"
	"testing"
)

// addTestExtension adds a full extension.
func addTestExtension(room *Room, user, id string, x, y int) *Entity {
	e := &Entity{
		ID: id, Type: StructureExtension, Room: room.Name, X: x, Y: y,
		User: user, Hits: 1000, HitsMax: 1000,
		Store:                 map[string]int{ResourceEnergy: 50},
		StoreCapacityResource: map[string]int{ResourceEnergy: 50},
	}
	room.Entities[id] = e
	return e
}

// spawnAndWait queues a one-MOVE creep and steps until the spawn would have finished it.
func spawnAndWait(t *testing.T, w *World, user string, spawn *Entity, r SpawnCreepRequest) {
	t.Helper()
	r.ActorID = spawn.ID
	if r.Body == nil {
		r.Body = []string{PartMove}
	}
	mustQueue(t, w.QueueSpawnCreep(user, r), "spawnCreep")
	for range len(r.Body) * CreepSpawnTime {
		w.Step()
	}
}

// spawnedCreep finds the creep spawnAndWait tests spawn, named "c".
func spawnedCreep(room *Room) *Entity {
	for _, e := range room.Entities {
		if e.Type == TypeCreep && e.Name == "c" {
			return e
		}
	}
	return nil
}

// _charge-energy.js: with no energyStructures the spawn draws from spawns nearest first,
// then extensions nearest first; with a list it draws in the listed order.
func TestSpawnEnergyDrawOrder(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	claimTestController(room, user, 2)
	spawn.Store[ResourceEnergy] = 0
	far := addTestExtension(room, user, "ext_a", spawn.X+5, spawn.Y)
	near := addTestExtension(room, user, "ext_b", spawn.X+2, spawn.Y)

	mustQueue(t, w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "a", Body: []string{PartMove}}), "spawnCreep")
	w.Step()
	if near.Store[ResourceEnergy] != 0 || far.Store[ResourceEnergy] != 50 {
		t.Fatalf("default order: near=%d far=%d, want the nearer extension drained", near.Store[ResourceEnergy], far.Store[ResourceEnergy])
	}

	w2, room2, user2, spawn2 := setupTestRoom(t)
	claimTestController(room2, user2, 2)
	spawn2.Store[ResourceEnergy] = 300
	far2 := addTestExtension(room2, user2, "ext_a", spawn2.X+5, spawn2.Y)
	addTestExtension(room2, user2, "ext_b", spawn2.X+2, spawn2.Y)
	if code := w2.QueueSpawnCreep(user2, SpawnCreepRequest{ActorID: spawn2.ID, CreepName: "none", Body: []string{PartMove}, EnergyStructures: []string{}}); code != ErrNotEnoughEnergy {
		t.Fatalf("empty energyStructures = %d, want ERR_NOT_ENOUGH_ENERGY", code)
	}
	mustQueue(t, w2.QueueSpawnCreep(user2, SpawnCreepRequest{ActorID: spawn2.ID, CreepName: "b", Body: []string{PartMove}, EnergyStructures: []string{far2.ID, spawn2.ID}}), "spawnCreep")
	w2.Step()
	if far2.Store[ResourceEnergy] != 0 || spawn2.Store[ResourceEnergy] != 300 {
		t.Fatalf("listed order: far=%d spawn=%d, want only the listed far extension drained", far2.Store[ResourceEnergy], spawn2.Store[ResourceEnergy])
	}
}

// spawns/tick.js: when a room holds more spawns than its level allows, only the ones nearest
// the controller regenerate.
func TestSpawnRegenOnlyAllowedSpawns(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	ctrl := room.FindController()
	ctrl.Level = 1
	spawn.Store[ResourceEnergy] = 0
	second := &Entity{
		ID: "spawn_zz", Type: StructureSpawn, Room: room.Name, User: user, Hits: 5000, HitsMax: 5000,
		Store:                 map[string]int{ResourceEnergy: 0},
		StoreCapacityResource: map[string]int{ResourceEnergy: SpawnEnergyCapacity},
	}
	// Put the second spawn on whichever side of the first is farther from the controller.
	second.X, second.Y = spawn.X+3, spawn.Y
	if ChebyshevDist(spawn.X-3, spawn.Y, ctrl.X, ctrl.Y) > ChebyshevDist(second.X, second.Y, ctrl.X, ctrl.Y) {
		second.X = spawn.X - 3
	}
	if ChebyshevDist(second.X, second.Y, ctrl.X, ctrl.Y) <= ChebyshevDist(spawn.X, spawn.Y, ctrl.X, ctrl.Y) {
		t.Skip("no tile farther from the controller than the spawn")
	}
	room.Entities[second.ID] = second
	w.Step()
	if spawn.Store[ResourceEnergy] != 1 || second.Store[ResourceEnergy] != 0 {
		t.Fatalf("regen: nearer=%d farther=%d, want 1 and 0", spawn.Store[ResourceEnergy], second.Store[ResourceEnergy])
	}
}

func TestRenewCreep(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	x, y := spawn.X+DirDX[Right], spawn.Y+DirDY[Right]
	c := addTestCreep(w, room, user, "old", x, y, []string{PartWork, PartCarry, PartMove})
	c.AgeTime = w.GameTime + 1000

	mustQueue(t, w.QueueSpawnAction(user, RenewCreepRequest{ActorID: spawn.ID, TargetID: c.ID}), "renewCreep")
	before := c.AgeTime
	w.Step()
	// floor(1.2*1500/3/3) = 200 ticks for ceil(1.2*200/3/3) = 27 energy; the room is then
	// under 300, so the spawn regains 1.
	if c.AgeTime-before != 200 {
		t.Fatalf("renew added %d ticks, want 200", c.AgeTime-before)
	}
	if got := spawn.Store[ResourceEnergy]; got != SpawnEnergyStart-27+1 {
		t.Fatalf("spawn energy %d, want %d", got, SpawnEnergyStart-27+1)
	}

	c.AgeTime = w.GameTime + 1400
	if code := w.QueueSpawnAction(user, RenewCreepRequest{ActorID: spawn.ID, TargetID: c.ID}); code != ErrFull {
		t.Fatalf("renew past 1500 = %d, want ERR_FULL", code)
	}
	claimer := addTestCreep(w, room, user, "claimer", spawn.X+DirDX[Left], spawn.Y+DirDY[Left], []string{PartClaim, PartMove})
	if code := w.QueueSpawnAction(user, RenewCreepRequest{ActorID: spawn.ID, TargetID: claimer.ID}); code != ErrInvalidTarget {
		t.Fatalf("renew CLAIM creep = %d, want ERR_INVALID_TARGET", code)
	}
}

// recycle-creep.js kills the creep with drop rate 1.0: its tombstone gets the body cost scaled
// by the life left, plus its cargo.
func TestRecycleCreep(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	x, y := spawn.X+DirDX[Right], spawn.Y+DirDY[Right]
	c := addTestCreep(w, room, user, "old", x, y, []string{PartWork, PartCarry, PartMove})
	c.AgeTime = w.GameTime + 750
	c.Store[ResourceEnergy] = 30

	mustQueue(t, w.QueueSpawnAction(user, RecycleCreepRequest{ActorID: spawn.ID, TargetID: c.ID}), "recycleCreep")
	w.Step()
	if room.Entities[c.ID] != nil {
		t.Fatal("recycled creep still alive")
	}
	var tomb *Entity
	for _, e := range room.Entities {
		if e.Type == TypeTombstone && e.CreepID == c.ID {
			tomb = e
		}
	}
	// 0.5 of life left: WORK 50 + CARRY 25 + MOVE 25, plus 30 cargo.
	if tomb == nil || tomb.Store[ResourceEnergy] != 130 {
		t.Fatalf("tombstone %+v, want 130 energy", tomb)
	}
}

func TestCancelSpawning(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	mustQueue(t, w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "c", Body: []string{PartMove, PartMove}}), "spawnCreep")
	w.Step()
	energy := spawn.Store[ResourceEnergy]
	mustQueue(t, w.QueueSpawnAction(user, CancelSpawningRequest{ActorID: spawn.ID}), "cancel")
	w.Step()
	if spawn.SpawningInfo != nil || spawnedCreep(room) != nil {
		t.Fatal("cancel left the spawn busy or the unborn creep in the room")
	}
	if spawn.Store[ResourceEnergy] > energy+1 {
		t.Fatalf("cancel refunded energy: %d -> %d", energy, spawn.Store[ResourceEnergy])
	}
}

// openDirs lists the directions a newborn could take around the spawn.
func openDirs(room *Room, spawn *Entity) []int {
	var out []int
	for d := Top; d <= TopLeft; d++ {
		if !bornTileBlocked(room, spawn.X+DirDX[d], spawn.Y+DirDY[d], true) {
			out = append(out, d)
		}
	}
	return out
}

func TestSetSpawnDirections(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	open := openDirs(room, spawn)
	if len(open) < 2 {
		t.Skip("spawn needs two open sides")
	}
	mustQueue(t, w.QueueSpawnCreep(user, SpawnCreepRequest{ActorID: spawn.ID, CreepName: "c", Body: []string{PartMove}, Directions: []int{open[0]}}), "spawnCreep")
	w.Step()
	if code := w.QueueSpawnAction(user, SetSpawnDirectionsRequest{ActorID: spawn.ID, Directions: []int{}}); code != ErrInvalidArgs {
		t.Fatalf("empty setDirections = %d, want ERR_INVALID_ARGS", code)
	}
	mustQueue(t, w.QueueSpawnAction(user, SetSpawnDirectionsRequest{ActorID: spawn.ID, Directions: []int{open[1], open[1]}}), "setDirections")
	w.Step()
	if !slices.Equal(spawn.SpawningInfo.Directions, []int{open[1]}) {
		t.Fatalf("directions %v, want [%d]", spawn.SpawningInfo.Directions, open[1])
	}
	w.Step()
	c := spawnedCreep(room)
	if c == nil || c.Spawning || c.X != spawn.X+DirDX[open[1]] || c.Y != spawn.Y+DirDY[open[1]] {
		t.Fatalf("creep %+v not born in direction %d", c, open[1])
	}
}

// _born-creep.js: an obstacle-type construction site blocks the tile; a rampart does not.
func TestBornCreepTileRules(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	open := openDirs(room, spawn)
	if len(open) < 2 {
		t.Skip("spawn needs two open sides")
	}
	sx, sy := spawn.X+DirDX[open[0]], spawn.Y+DirDY[open[0]]
	room.Entities["site_x"] = &Entity{ID: "site_x", Type: TypeConstructionSite, Room: room.Name, X: sx, Y: sy, User: user, StructureType: StructureExtension}
	rx, ry := spawn.X+DirDX[open[1]], spawn.Y+DirDY[open[1]]
	room.Entities["rampart_x"] = &Entity{ID: "rampart_x", Type: StructureRampart, Room: room.Name, X: rx, Y: ry, User: "Mallory", Hits: 1000, HitsMax: 1000}
	spawnAndWait(t, w, user, spawn, SpawnCreepRequest{CreepName: "c"})
	c := spawnedCreep(room)
	if c == nil || c.Spawning || c.X != rx || c.Y != ry {
		t.Fatalf("creep %+v: want it on the hostile rampart tile, past the site", c)
	}
}

// _born-creep.js: a spawn boxed in with a hostile creep beside it kills that creep and puts
// the newborn on its tile, unless a direction the bot left out is open.
func TestSpawnStomp(t *testing.T) {
	for _, leaveGap := range []bool{false, true} {
		w, room, user, spawn := setupTestRoom(t)
		open := openDirs(room, spawn)
		if len(open) < 2 {
			t.Skip("spawn needs two open sides")
		}
		var hostile *Entity
		var dirs []int
		for i, d := range open {
			x, y := spawn.X+DirDX[d], spawn.Y+DirDY[d]
			switch {
			case i == 0:
				hostile = addTestCreep(w, room, "Mallory", "intruder", x, y, []string{PartMove})
				dirs = append(dirs, d)
			case leaveGap && i == len(open)-1:
				// Left open, but not among the spawn's directions.
			default:
				addTestCreep(w, room, user, "blocker"+string(rune('a'+i)), x, y, []string{PartMove})
				dirs = append(dirs, d)
			}
		}
		spawnAndWait(t, w, user, spawn, SpawnCreepRequest{CreepName: "c", Directions: dirs})
		c := spawnedCreep(room)
		if leaveGap {
			if room.Entities[hostile.ID] == nil || !c.Spawning {
				t.Fatal("stomped although an unchosen direction was open")
			}
			continue
		}
		if room.Entities[hostile.ID] != nil {
			t.Fatal("hostile not stomped")
		}
		if c == nil || c.Spawning || c.X != hostile.X || c.Y != hostile.Y {
			t.Fatalf("newborn %+v not on the stomped tile", c)
		}
	}
}

// processor.js leaves structures past the RCL allowance (off) out of the energy total that
// spawns/tick.js regenerates against: an extension a level-1 room may not have does not count.
func TestSpawnRegenIgnoresOffExtensions(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	claimTestController(room, user, 1)
	spawn.Store[ResourceEnergy] = SpawnEnergyCapacity - 40
	ext := addTestExtension(room, user, "ext_off", spawn.X+2, spawn.Y+2)
	w.Step()
	if !ext.Off {
		t.Fatal("extension at RCL 1 is not off")
	}
	// Counting the off extension the room holds 310 >= 300 and the spawn would not regen.
	if got := spawn.Store[ResourceEnergy]; got != SpawnEnergyCapacity-40+1 {
		t.Fatalf("spawn energy %d, want %d", got, SpawnEnergyCapacity-40+1)
	}
}
