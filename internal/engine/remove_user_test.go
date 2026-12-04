package engine

import "testing"

// A removed player's creeps leave tombstones, their structures ruins, their sites and
// reservations go, their controller is neutral again, and another player is untouched.
func TestRemoveUser(t *testing.T) {
	w := NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	if _, err := w.SpawnBot("Alpha", "W1N1"); err != nil {
		t.Fatal(err)
	}
	beta, err := w.SpawnBot("Beta", "W2N1")
	if err != nil {
		t.Fatal(err)
	}
	alpha := w.UserByName["Alpha"]
	room := w.Rooms["W1N1"]
	room.Entities["c1"] = &Entity{ID: "c1", Type: TypeCreep, Room: "W1N1", X: 10, Y: 10, User: alpha, Name: "a1", Hits: 100, HitsMax: 100, Body: []BodyPart{{Type: "move", Hits: 100}}}
	room.Entities["s1"] = &Entity{ID: "s1", Type: TypeConstructionSite, Room: "W1N1", X: 11, Y: 10, User: alpha, StructureType: StructureRoad}
	other := w.Rooms["W2N1"].FindController()
	other.ReservationUser, other.ReservationEndTime = alpha, 500

	rooms, err := w.RemoveUser("Alpha")
	if err != nil || rooms != 1 {
		t.Fatalf("RemoveUser = %d, %v; want 1 room", rooms, err)
	}
	tombs, ruins := remains(t, room, alpha)
	if tombs != 1 || ruins != 1 {
		t.Errorf("%d tombstones, %d ruins; want 1 and 1 (creep, spawn)", tombs, ruins)
	}
	if ctrl := room.FindController(); ctrl.User != "" || ctrl.Level != 0 {
		t.Errorf("controller still owned: user %q level %d", ctrl.User, ctrl.Level)
	}
	if other.ReservationUser != "" {
		t.Errorf("reservation kept by %q", other.ReservationUser)
	}
	if w.Rooms["W2N1"].Entities[beta.ID] == nil || w.Rooms["W2N1"].FindController().User != w.UserByName["Beta"] {
		t.Error("Beta's room was changed")
	}
	if w.Users[alpha] != "Alpha" {
		t.Error("the user entry went; ruins could not name their owner")
	}
	if _, err := w.RemoveUser("Nobody"); err == nil {
		t.Error("removing an unknown player succeeded")
	}
}

// remains counts room's tombstones and ruins, and fails for anything else still userID's.
func remains(t *testing.T, room *Room, userID string) (tombs, ruins int) {
	t.Helper()
	for _, e := range room.Entities {
		switch {
		case e.Type == TypeTombstone:
			tombs++
		case e.Type == TypeRuin:
			ruins++
		case e.User == userID && e.Type != StructureController:
			t.Errorf("%s %s still %s's", e.Type, e.ID, userID)
		}
	}
	return tombs, ruins
}
