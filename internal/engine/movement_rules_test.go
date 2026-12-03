package engine

import "testing"

// blankMoveRoom is an all-plain room with no objects, for movement tests.
func blankMoveRoom(w *World) *Room {
	room := &Room{Name: "W0N0", Entities: make(map[string]*Entity)}
	w.Rooms[room.Name] = room
	return room
}

func queueMoves(t *testing.T, w *World, user string, moves map[*Entity]int) {
	t.Helper()
	for c, dir := range moves {
		if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: dir}); code != OK {
			t.Fatalf("move %s: %d", c.Name, code)
		}
	}
}

// movement.js check, rate1: a creep with others queued behind it wins a contested tile.
func TestContestedTileFavoursCreepWithQueue(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	u := w.EnsureUser("Bob")
	a := addTestCreep(w, room, u, "A", 10, 10, []string{PartMove}) // lowest ID
	b := addTestCreep(w, room, u, "B", 12, 10, []string{PartMove})
	q := addTestCreep(w, room, u, "Q", 13, 10, []string{PartMove})
	queueMoves(t, w, u, map[*Entity]int{a: Right, b: Left, q: Left})
	w.Step()
	if a.X != 10 || b.X != 11 || q.X != 12 {
		t.Fatalf("want B to win (11,10) and Q to follow; got A=%d B=%d Q=%d", a.X, b.X, q.X)
	}
}

// movement.js check, rate1 = 100: a swap partner beats a creep with a queue.
func TestContestedTileFavoursSwap(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	u := w.EnsureUser("Bob")
	b := addTestCreep(w, room, u, "B", 12, 10, []string{PartMove}) // lowest ID, has a queue
	q := addTestCreep(w, room, u, "Q", 13, 10, []string{PartMove})
	a := addTestCreep(w, room, u, "A", 10, 10, []string{PartMove})
	x := addTestCreep(w, room, u, "X", 11, 10, []string{PartMove})
	queueMoves(t, w, u, map[*Entity]int{b: Left, q: Left, a: Right, x: Left})
	w.Step()
	if a.X != 11 || x.X != 10 || b.X != 12 || q.X != 13 {
		t.Fatalf("want A and X to swap, B and Q to stay; got A=%d X=%d B=%d Q=%d", a.X, x.X, b.X, q.X)
	}
}

// movement.js check, rate4: with no queue, the creep with more MOVE power per weight wins.
func TestContestedTileFavoursFasterCreep(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	u := w.EnsureUser("Bob")
	slow := addTestCreep(w, room, u, "slow", 10, 10, []string{PartWork, PartWork, PartMove}) // lowest ID, 1/2
	fast := addTestCreep(w, room, u, "fast", 12, 10, []string{PartWork, PartMove})           // 1/1
	queueMoves(t, w, u, map[*Entity]int{slow: Right, fast: Left})
	w.Step()
	if slow.X != 10 || fast.X != 11 {
		t.Fatalf("want the faster creep to win (11,10); got slow=%d fast=%d", slow.X, fast.X)
	}
}

// movement.js checkObstacleAtXY: under safe mode the owner's creeps pass hostile creeps, but
// not their own; hostile creeps still cannot pass the owner's.
func TestSafeModeOwnerPassesHostileCreeps(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	ctrl := claimTestController(room, alice, 3)
	ctrl.SafeMode = w.GameTime + 100

	mine := addTestCreep(w, room, alice, "mine", 10, 10, []string{PartMove})
	addTestCreep(w, room, bob, "foe", 11, 10, []string{PartWork})
	mine2 := addTestCreep(w, room, alice, "mine2", 10, 20, []string{PartMove})
	addTestCreep(w, room, alice, "friend", 11, 20, []string{PartWork})
	foe2 := addTestCreep(w, room, bob, "foe2", 10, 30, []string{PartMove})
	addTestCreep(w, room, alice, "guard", 11, 30, []string{PartWork})
	queueMoves(t, w, alice, map[*Entity]int{mine: Right, mine2: Right})
	queueMoves(t, w, bob, map[*Entity]int{foe2: Right})
	w.Step()
	if mine.X != 11 {
		t.Fatalf("owner's creep should share the hostile creep's tile; at x=%d", mine.X)
	}
	if mine2.X != 10 {
		t.Fatalf("owner's creep should be blocked by its own creep; at x=%d", mine2.X)
	}
	if foe2.X != 10 {
		t.Fatalf("hostile creep should be blocked by the owner's creep; at x=%d", foe2.X)
	}

	// Once safe mode ends the hostile creep blocks again.
	ctrl.SafeMode = 0
	queueMoves(t, w, alice, map[*Entity]int{mine2: Bottom})
	addTestCreep(w, room, bob, "foe3", 10, 21, []string{PartWork})
	w.Step()
	if mine2.Y != 20 {
		t.Fatalf("without safe mode a hostile creep blocks; mine2 at y=%d", mine2.Y)
	}
}

// movement.js checkObstacleAtXY: a creep cannot step onto its owner's site of an obstacle
// type; other sites do not block.
func TestOwnObstacleSiteBlocksMovement(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	u := w.EnsureUser("Bob")
	room.Entities["s1"] = &Entity{ID: "s1", Type: TypeConstructionSite, StructureType: StructureExtension, User: u, X: 11, Y: 10}
	room.Entities["s2"] = &Entity{ID: "s2", Type: TypeConstructionSite, StructureType: StructureRoad, User: u, X: 11, Y: 20}
	c1 := addTestCreep(w, room, u, "c1", 10, 10, []string{PartMove})
	c2 := addTestCreep(w, room, u, "c2", 10, 20, []string{PartMove})
	queueMoves(t, w, u, map[*Entity]int{c1: Right, c2: Right})
	w.Step()
	if c1.X != 10 {
		t.Fatalf("own extension site should block; c1 at x=%d", c1.X)
	}
	if c2.X != 11 || room.Entities["s2"] == nil {
		t.Fatalf("own road site should not block or be trampled; c2 at x=%d, site %v", c2.X, room.Entities["s2"] != nil)
	}
}

// movement.js execute: stepping onto another user's site removes it and drops
// floor(progress/2) energy, unless someone else's safe mode covers the room.
func TestCreepTramplesHostileSite(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	ctrl := claimTestController(room, alice, 3)

	room.Entities["site"] = &Entity{ID: "site", Type: TypeConstructionSite, StructureType: StructureExtension, User: alice, X: 11, Y: 10, Progress: 41}
	foe := addTestCreep(w, room, bob, "foe", 10, 10, []string{PartMove})
	queueMoves(t, w, bob, map[*Entity]int{foe: Right})
	w.Step()
	if foe.X != 11 || room.Entities["site"] != nil {
		t.Fatalf("hostile creep should trample the site; foe at x=%d, site present %v", foe.X, room.Entities["site"] != nil)
	}
	var dropped int
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == 11 && e.Y == 10 && e.ResourceType == ResourceEnergy {
			dropped += e.Amount
		}
	}
	// floor(41/2) = 20 dropped, less this tick's decay of ceil(20/1000) = 1.
	if dropped != 19 {
		t.Fatalf("want 19 energy on the tile, got %d", dropped)
	}

	// Under Alice's safe mode Bob's creep walks over her site without destroying it.
	ctrl.SafeMode = w.GameTime + 100
	room.Entities["site2"] = &Entity{ID: "site2", Type: TypeConstructionSite, StructureType: StructureRoad, User: alice, X: 12, Y: 10, Progress: 10}
	queueMoves(t, w, bob, map[*Entity]int{foe: Right})
	w.Step()
	if foe.X != 12 || room.Entities["site2"] == nil {
		t.Fatalf("safe mode should protect the site; foe at x=%d, site present %v", foe.X, room.Entities["site2"] != nil)
	}
}

// rooms.js makePathfindingGrid2: in a room under the mover's own safe mode only the mover's
// own creeps block a path.
func TestPathCostsUnderOwnSafeMode(t *testing.T) {
	w := NewWorld()
	w.GameTime = 500
	room := blankMoveRoom(w)
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	ctrl := claimTestController(room, alice, 3)
	ctrl.SafeMode = w.GameTime + 100
	addTestCreep(w, room, bob, "foe", 11, 10, []string{PartWork})
	addTestCreep(w, room, alice, "friend", 12, 10, []string{PartWork})

	opts := PathOpts{MoverUser: alice, GameTime: w.GameTime}
	costs := RoomCosts(room, opts)
	if costs[10*RoomSize+11] == 255 || costs[10*RoomSize+12] != 255 {
		t.Fatalf("own safe mode: hostile creep cost %d (want passable), own creep cost %d (want 255)", costs[10*RoomSize+11], costs[10*RoomSize+12])
	}
	cm := ObjectCostMatrix(room, opts)
	if cm.Get(11, 10) == 255 || cm.Get(12, 10) != 255 {
		t.Fatalf("findPath grid: hostile %d, own %d", cm.Get(11, 10), cm.Get(12, 10))
	}
	if bobCosts := RoomCosts(room, PathOpts{MoverUser: bob, GameTime: w.GameTime}); bobCosts[10*RoomSize+12] != 255 {
		t.Fatal("another user's safe mode must not open a path through creeps")
	}
	ctrl.SafeMode = 0
	if costs := RoomCosts(room, opts); costs[10*RoomSize+11] != 255 {
		t.Fatal("without safe mode a hostile creep blocks")
	}
}
