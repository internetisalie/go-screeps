package engine

import "testing"

// creeps/_die.js: the tombstone carries the dead creep's user.
func TestTombstoneCarriesCreepOwner(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	u := w.EnsureUser("Bob")
	c := addTestCreep(w, room, u, "c", 10, 10, []string{PartMove})
	spawnTombstone(w, room, c, 0)
	for _, e := range room.Entities {
		if e.Type == TypeTombstone {
			if e.User != u {
				t.Fatalf("tombstone user %q, want %q", e.User, u)
			}
			return
		}
	}
	t.Fatal("no tombstone")
}
