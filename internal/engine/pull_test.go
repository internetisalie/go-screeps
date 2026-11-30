package engine

import "testing"

// Creep.pull (creeps/pull.js, movement.js): a creep with no MOVE part follows its puller
// onto the puller's old tile, and its fatigue lands on the puller.
func TestPullTowsACreepWithoutMoveParts(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 3)
	for i := range 3 {
		room.Terrain[y*RoomSize+x+i] = TerrainMaskPlain
	}
	towed := addTestCreep(w, room, user, "Miner", x, y, []string{PartWork, PartWork, PartWork})
	puller := addTestCreep(w, room, user, "Tug", x+1, y, []string{PartMove})

	// Without a pull the miner cannot move at all.
	if code := w.QueueMove(user, MoveRequest{ActorID: towed.ID, TargetID: puller.ID}); code != OK {
		t.Fatalf("move(puller): %d", code)
	}
	w.Step()
	if towed.X != x {
		t.Fatalf("unpulled miner moved to %d", towed.X)
	}

	mustQueue(t, w.QueueCreepAction(user, PullRequest{ActorID: puller.ID, TargetID: towed.ID}), "pull")
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: puller.ID, Direction: Right}), "puller move")
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: towed.ID, TargetID: puller.ID}), "towed move")
	w.Step()
	if puller.X != x+2 || towed.X != x+1 {
		t.Fatalf("after pull: puller at %d, miner at %d; want %d and %d", puller.X, towed.X, x+2, x+1)
	}
	// Three WORK parts on plain: 6 fatigue, carried by the tug, less its MOVE part's 2.
	if puller.Fatigue != 4 || towed.Fatigue != 0 {
		t.Fatalf("fatigue: tug %d, miner %d; want 4 and 0", puller.Fatigue, towed.Fatigue)
	}
}

// A towed creep cannot step onto its puller's tile while the puller stays put.
func TestPullNeedsThePullerToMove(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 2)
	towed := addTestCreep(w, room, user, "Miner", x, y, []string{PartWork})
	puller := addTestCreep(w, room, user, "Tug", x+1, y, []string{PartMove})
	mustQueue(t, w.QueueCreepAction(user, PullRequest{ActorID: puller.ID, TargetID: towed.ID}), "pull")
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: towed.ID, TargetID: puller.ID}), "towed move")
	w.Step()
	if towed.X != x || puller.X != x+1 {
		t.Fatalf("miner at %d, tug at %d; nobody should have moved", towed.X, puller.X)
	}
}

// pull rejects a target out of reach or the puller itself.
func TestPullValidation(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	x, y := openRow(t, room, user, 3)
	a := addTestCreep(w, room, user, "A", x, y, []string{PartMove})
	b := addTestCreep(w, room, user, "B", x+2, y, []string{PartMove})
	if code := w.QueueCreepAction(user, PullRequest{ActorID: a.ID, TargetID: b.ID}); code != ErrNotInRange {
		t.Fatalf("pull out of range: %d", code)
	}
	if code := w.QueueCreepAction(user, PullRequest{ActorID: a.ID, TargetID: a.ID}); code != ErrInvalidTarget {
		t.Fatalf("pull self: %d", code)
	}
	if code := w.QueueMove(user, MoveRequest{ActorID: a.ID, TargetID: b.ID}); code != ErrNotInRange {
		t.Fatalf("move to a distant creep: %d", code)
	}
}
