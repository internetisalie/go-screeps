package engine

import "testing"

func twoRooms(t *testing.T) (*World, *Room, *Room, string) {
	t.Helper()
	w := NewWorld()
	south := &Room{Name: "W9N7", Entities: make(map[string]*Entity)}
	north := &Room{Name: "W9N8", Entities: make(map[string]*Entity)}
	w.Rooms[south.Name] = south
	w.Rooms[north.Name] = north
	return w, south, north, w.EnsureUser("Walker")
}

// movement.js: a step from inside a room onto an exit tile costs no fatigue, so the creep
// arrives in the next room able to move.
func TestExitStepHasNoFatigue(t *testing.T) {
	w, south, _, user := twoRooms(t)
	c := addTestCreep(w, south, user, "heavy", 25, 1, []string{PartWork, PartWork, PartMove})
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Top}), "move")
	w.Step()
	if c.Room != "W9N8" || c.Fatigue != 0 {
		t.Fatalf("crossed to %s with fatigue %d, want W9N8 with 0", c.Room, c.Fatigue)
	}
}

// global.js moves a creep to the next room whoever stands on the arrival tile.
func TestExitArrivalTileNotChecked(t *testing.T) {
	w, south, north, user := twoRooms(t)
	mover := addTestCreep(w, south, user, "mover", 25, 1, []string{PartMove})
	other := addTestCreep(w, north, user, "other", 25, 48, []string{PartMove})
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: mover.ID, Direction: Top}), "move")
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: other.ID, Direction: Bottom}), "move")
	w.Step()
	if mover.Room != "W9N8" || mover.X != 25 || mover.Y != RoomSize-1 {
		t.Fatalf("mover at %s@(%d,%d), want W9N8@(25,49)", mover.Room, mover.X, mover.Y)
	}
	if other.Room != "W9N7" || other.X != 25 || other.Y != 0 {
		t.Fatalf("other at %s@(%d,%d), want W9N7@(25,0)", other.Room, other.X, other.Y)
	}
}

func TestSearchPathRoomsCrossesBorderStraight(t *testing.T) {
	w, _, _, _ := twoRooms(t)
	var costs RoomCostsFunc = func(name string) (*[RoomSize * RoomSize]uint8, error) {
		r := w.Rooms[name]
		if r == nil {
			return nil, nil
		}
		c := RoomCosts(r, PathOpts{})
		return &c, nil
	}
	res, err := SearchPathRooms("W9N7", 10, 5, []RoomGoal{{Room: "W9N8", X: 40, Y: 40}}, RoomsPathOpts{MaxOps: 20000}, costs)
	if err != nil || res.Incomplete || len(res.Path) == 0 {
		t.Fatalf("search: %+v, %v", res, err)
	}
	last := res.Path[len(res.Path)-1]
	if last.Room != "W9N8" || last.X != 40 || last.Y != 40 {
		t.Fatalf("path ends at %+v", last)
	}
	if crossings := northwardCrossings(t, RoomPathStep{Room: "W9N7", X: 10, Y: 5}, res.Path); crossings != 1 {
		t.Fatalf("%d crossings, want 1", crossings)
	}
	if steps := LeadingRoomSteps(res.Path, "W9N7", 10, 5); len(steps) == 0 || steps[len(steps)-1].Y != 0 {
		t.Fatalf("leading steps %+v should end on the exit", steps)
	}

	if res, _ := SearchPathRooms("W9N7", 10, 5, []RoomGoal{{Room: "W9N8", X: 40, Y: 40}}, RoomsPathOpts{MaxOps: 20000, MaxRooms: 1}, costs); !res.Incomplete {
		t.Fatal("maxRooms 1 reached another room")
	}
	blocked := func(name string) (*[RoomSize * RoomSize]uint8, error) {
		if name == "W9N8" {
			return nil, nil
		}
		return costs(name)
	}
	if res, _ := SearchPathRooms("W9N7", 10, 5, []RoomGoal{{Room: "W9N8", X: 40, Y: 40}}, RoomsPathOpts{MaxOps: 20000}, blocked); !res.Incomplete {
		t.Fatal("search entered a blocked room")
	}
}

// northwardCrossings checks that path, walked from prev, moves one adjacent tile at a time,
// never runs along a north or south exit, and crosses rooms only straight north over the
// border; it returns the number of room crossings.
func northwardCrossings(t *testing.T, prev RoomPathStep, path []RoomPathStep) int {
	t.Helper()
	crossings := 0
	for _, p := range path {
		switch {
		case p.Room != prev.Room:
			crossings++
			if prev.Y != 0 || p.Y != RoomSize-1 || p.X != prev.X {
				t.Fatalf("crossing %+v -> %+v is not straight across the border", prev, p)
			}
		case ChebyshevDist(p.X, p.Y, prev.X, prev.Y) != 1:
			t.Fatalf("step %+v -> %+v is not adjacent", prev, p)
		case (prev.Y == 0 || prev.Y == RoomSize-1) && p.Y == prev.Y:
			t.Fatalf("step %+v -> %+v runs along an exit", prev, p)
		}
		prev = p
	}
	return crossings
}

// pf.cc: a path never runs along an exit edge, in one room as across rooms.
func TestSearchPathNotAlongExit(t *testing.T) {
	_, south, _, _ := twoRooms(t)
	res := SearchPath(south, 49, 10, []Goal{{X: 49, Y: 7}}, PathOpts{})
	if res.Incomplete || len(res.Path) == 0 {
		t.Fatalf("search: %+v", res)
	}
	px, py := 49, 10
	for _, p := range res.Path {
		if px == RoomSize-1 && p.X == px {
			t.Fatalf("step (%d,%d) -> (%d,%d) runs along the exit", px, py, p.X, p.Y)
		}
		px, py = p.X, p.Y
	}
}
