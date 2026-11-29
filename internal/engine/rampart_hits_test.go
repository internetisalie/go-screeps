package engine

import "testing"

func TestRampartHitsMaxFollowsOwnerRCL(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)
	ctrl := room.FindController()
	ctrl.Level = 3
	rampart := &Entity{
		ID: "rampart_t", Type: StructureRampart, Room: room.Name, X: spawn.X, Y: spawn.Y, User: user,
		Hits: 5000, HitsMax: StructureHitsMax[StructureRampart], NextDecayTime: w.GameTime + 1000,
	}
	room.Entities[rampart.ID] = rampart
	w.Step()
	if rampart.HitsMax != RampartHitsMax[3] {
		t.Fatalf("RCL3 rampart hitsMax %d, want %d", rampart.HitsMax, RampartHitsMax[3])
	}
	ctrl.Level = 1
	w.Step()
	if rampart.HitsMax != 0 {
		t.Fatalf("RCL1 rampart hitsMax %d, want 0", rampart.HitsMax)
	}
	// Owner loses the room: hitsMax 0, but the rampart can still be damaged and destroyed.
	ctrl.User, ctrl.Level = "", 0
	w.Step()
	if rampart.HitsMax != 0 || !rampart.HasHits() {
		t.Fatalf("lost-room rampart: hitsMax %d, HasHits %v", rampart.HitsMax, rampart.HasHits())
	}
	rampart.TakeDamage(rampart.Hits)
	w.Step()
	if room.Entities[rampart.ID] != nil {
		t.Fatal("rampart at 0 hits with hitsMax 0 was not removed")
	}
}
