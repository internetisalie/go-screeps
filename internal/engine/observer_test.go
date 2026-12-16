package engine

import "testing"

// An observer can be placed at RCL 8 only, one per room, for 8,000 energy; built, it has 500 hits
// and blocks creeps.
func TestObserverStructure(t *testing.T) {
	w, room, owner := terminalRoom(t, 7)
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureObserver); code != ErrRCLNotEnough {
		t.Errorf("observer site at RCL 7: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	room.FindController().Level = 8
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureObserver); code != OK {
		t.Errorf("observer site at RCL 8: %d, want OK", code)
	}
	if _, code := w.CreateConstructionSite(owner, "W1N1", 22, 20, StructureObserver); code != ErrRCLNotEnough {
		t.Errorf("second observer site: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	if ConstructionCost[StructureObserver] != 8000 {
		t.Errorf("cost %d, want 8000", ConstructionCost[StructureObserver])
	}
	o := newBuiltStructure(w, room, owner, StructureObserver, 25, 25)
	if o.Hits != 500 || o.HitsMax != 500 || !o.IsStructure() || o.User != owner || !o.IsObstacle(owner) {
		t.Errorf("built observer: hits %d/%d, owner %q", o.Hits, o.HitsMax, o.User)
	}
}

// observerRoom is terminalRoom (W1N1) at RCL 8 with a built observer.
func observerRoom(t *testing.T) (*World, *Room, string, *Entity) {
	t.Helper()
	w, room, owner := terminalRoom(t, 8)
	o := newBuiltStructure(w, room, owner, StructureObserver, 20, 20)
	room.Entities[o.ID] = o
	return w, room, owner, o
}

// game/structures.js observeRoom's codes, in its order: owner, the name, the RCL, the range.
func TestObserveRoomCodes(t *testing.T) {
	w, room, owner, o := observerRoom(t)
	q := func(user, name string) int {
		return w.QueueObserveRoom(user, ObserveRoomRequest{ObserverID: o.ID, RoomName: name})
	}
	for _, c := range []struct {
		user, name string
		want       int
	}{
		{w.EnsureUser("Other"), "W1N2", ErrNotOwner},
		{owner, "w1n2", ErrInvalidArgs},
		{owner, "W1N2x", ErrInvalidArgs},
		{owner, "", ErrInvalidArgs},
		{owner, "W11N1", OK},
		{owner, "W1N11", OK},
		{owner, "W12N1", ErrNotInRange},
		{owner, "E8N1", OK}, // roomNameToXY puts W1 at -2 and E8 at 8: 10 apart
		{owner, "E9N1", ErrNotInRange},
		{owner, "W1S9", ErrNotInRange},
	} {
		if got := q(c.user, c.name); got != c.want {
			t.Errorf("observeRoom(%q) by %s: %d, want %d", c.name, c.user, got, c.want)
		}
	}
	room.FindController().Level = 7
	if got := q(owner, "W1N2"); got != ErrRCLNotEnough {
		t.Errorf("at RCL 7: %d, want ERR_RCL_NOT_ENOUGH", got)
	}
}

// An observer watches the room it was told on the tick it was told, for the turn after only; the
// last call in a tick wins, and the room survives a save and load.
func TestObserveRoomLastsOneTurn(t *testing.T) {
	w, _, owner, o := observerRoom(t)
	mustQueue(t, w.QueueObserveRoom(owner, ObserveRoomRequest{ObserverID: o.ID, RoomName: "W3N3"}), "observe")
	mustQueue(t, w.QueueObserveRoom(owner, ObserveRoomRequest{ObserverID: o.ID, RoomName: "W4N4"}), "observe again")
	w.Step()
	if got := w.ObservedRoomsLocked(owner); len(got) != 1 || got[0] != "W4N4" {
		t.Fatalf("observed %v, want [W4N4]", got)
	}
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if got := w2.ObservedRoomsLocked(owner); len(got) != 1 || got[0] != "W4N4" {
		t.Errorf("after a load observed %v, want [W4N4]", got)
	}
	w.Step()
	if got := w.ObservedRoomsLocked(owner); len(got) != 0 {
		t.Errorf("a tick later with no call, observed %v", got)
	}
}
