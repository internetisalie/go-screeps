package engine

import (
	"testing"
)

func TestMovementFatigueAndCollisions(t *testing.T) {
	w := NewWorld()
	room := &Room{Name: "W0N0", Entities: make(map[string]*Entity)}
	w.Rooms["W0N0"] = room
	user := w.EnsureUser("Bob")

	// Set (12,10) to swamp and (13,10) to road.
	room.Terrain[10*RoomSize+12] = TerrainMaskSwamp
	room.Entities["road1"] = &Entity{ID: "road1", Type: StructureRoad, Room: "W0N0", X: 13, Y: 10}

	// Creep with 1 PartWork, 1 PartCarry (empty), 1 PartMove -> 1 heavy part when empty, 2 heavy parts when carrying energy.
	c := addTestCreep(w, room, user, "worker", 10, 10, []string{PartWork, PartCarry, PartMove})

	// Move onto plain (11,10): heavy=1 * plain(2) - 2*move(1) = 0 fatigue.
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Right}); code != OK {
		t.Fatalf("move onto plain failed: %d", code)
	}
	w.Step()
	if c.X != 11 || c.Y != 10 || c.Fatigue != 0 {
		t.Fatalf("expected (11,10) fatigue 0, got (%d,%d) fatigue %d", c.X, c.Y, c.Fatigue)
	}

	// Load energy so PartCarry part becomes heavy (heavy=2), move onto swamp (12,10): 2*10 - 2 = 18 fatigue.
	c.AddStore(ResourceEnergy, 10)
	checkSwampFatigueRecovery(t, w, user, c)

	// Move onto road (13,10) with heavy=2: 2*1 - 2 = 0 fatigue!
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Right}); code != OK {
		t.Fatalf("move onto road failed: %d", code)
	}
	w.Step()
	if c.X != 13 || c.Y != 10 || c.Fatigue != 0 {
		t.Fatalf("expected (13,10) fatigue 0 on road, got (%d,%d) fatigue %d", c.X, c.Y, c.Fatigue)
	}

	// Test swap between two creeps A(20,20) and B(21,20).
	a := addTestCreep(w, room, user, "A", 20, 20, []string{PartMove})
	b := addTestCreep(w, room, user, "B", 21, 20, []string{PartMove})
	w.QueueMove(user, MoveRequest{ActorID: a.ID, Direction: Right})
	w.QueueMove(user, MoveRequest{ActorID: b.ID, Direction: Left})
	w.Step()
	if a.X != 21 || b.X != 20 {
		t.Fatalf("expected swap A->21, B->20; got A=%d, B=%d", a.X, b.X)
	}

	// Test collision: two creeps targeting same empty tile (25,25).
	c1 := addTestCreep(w, room, user, "C1", 24, 25, []string{PartMove})
	c2 := addTestCreep(w, room, user, "C2", 26, 25, []string{PartMove})
	w.QueueMove(user, MoveRequest{ActorID: c1.ID, Direction: Right})
	w.QueueMove(user, MoveRequest{ActorID: c2.ID, Direction: Left})
	w.Step()
	if c1.X != 25 || c2.X != 26 {
		t.Fatalf("expected c1 (lower ID) to win (25,25) and c2 stay at 26; got c1=%d c2=%d", c1.X, c2.X)
	}
}

func checkSwampFatigueRecovery(t *testing.T, w *World, user string, c *Entity) {
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Right}); code != OK {
		t.Fatalf("move onto swamp failed: %d", code)
	}
	w.Step()
	if c.X != 12 || c.Y != 10 || c.Fatigue != 18 {
		t.Fatalf("expected (12,10) fatigue 18, got (%d,%d) fatigue %d", c.X, c.Y, c.Fatigue)
	}
	// Attempting to move while tired returns ErrTired.
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Right}); code != ErrTired {
		t.Fatalf("expected ERR_TIRED, got %d", code)
	}

	// Step 9 ticks to clear 18 fatigue (2 per tick).
	for range 9 {
		w.Step()
	}
	if c.Fatigue != 0 {
		t.Fatalf("expected fatigue 0 after decay, got %d", c.Fatigue)
	}
}

func TestCrossRoomMovement(t *testing.T) {
	w := NewWorld()
	south := &Room{Name: "W9N7", Entities: make(map[string]*Entity)}
	north := &Room{Name: "W9N8", Entities: make(map[string]*Entity)}
	w.Rooms["W9N7"] = south
	w.Rooms["W9N8"] = north

	user := w.EnsureUser("ScoutUser")
	c := addTestCreep(w, south, user, "S1", 25, 1, []string{PartMove})

	// Move north onto y=0 -> should transition to W9N8 at (25, 49).
	if code := w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Top}); code != OK {
		t.Fatalf("queue move failed: %d", code)
	}
	w.Step()

	if c.Room != "W9N8" || c.X != 25 || c.Y != RoomSize-1 {
		t.Fatalf("expected creep in W9N8@(25,49), got %s@(%d,%d)", c.Room, c.X, c.Y)
	}
	if _, inSouth := south.Entities[c.ID]; inSouth {
		t.Fatal("creep should have been removed from W9N7")
	}
	if _, inNorth := north.Entities[c.ID]; !inNorth {
		t.Fatal("creep should exist in W9N8")
	}

	// creeps/tick.js: a creep left on an exit tile crosses back the next tick.
	w.Step()
	if c.Room != "W9N7" || c.X != 25 || c.Y != 0 {
		t.Fatalf("idle creep on the exit did not bounce back: %s@(%d,%d)", c.Room, c.X, c.Y)
	}
	// Stepping inward off the exit tile keeps it in the room.
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Bottom}), "move")
	w.Step()
	w.Step()
	if c.Room != "W9N7" || c.X != 25 || c.Y != 1 {
		t.Fatalf("creep that stepped inward moved on: %s@(%d,%d)", c.Room, c.X, c.Y)
	}
}
