package engine

import (
	"slices"
	"testing"
)

// A generated room with no one in it is at rest after its first tick, as is an empty one; anything its tick would
// change wakes it.
func TestRoomAtRest(t *testing.T) {
	w := NewWorld()
	if !roomAtRest(&Room{Name: "W1N1", Entities: map[string]*Entity{}}) {
		t.Error("an empty room is not at rest")
	}
	find := func(room *Room, typ string) *Entity {
		for _, e := range room.Entities {
			if e.Type == typ {
				return e
			}
		}
		t.Fatalf("no %s in %s", typ, room.Name)
		return nil
	}
	cases := []struct {
		name  string
		room  string
		wake  func(room *Room)
		awake bool
	}{
		{name: "untouched", room: "W5N3"},
		{name: "sector centre", room: "W5N5"},
		{name: "keeper room", room: "W4N4", awake: true},
		{name: "source drained", room: "W5N3", wake: func(r *Room) { find(r, TypeSource).Energy-- }, awake: true},
		{name: "source regenerating", room: "W5N3", wake: func(r *Room) { find(r, TypeSource).NextRegenerationTime = 9 }, awake: true},
		{name: "source at an owned room's capacity", room: "W5N3", wake: func(r *Room) {
			s := find(r, TypeSource)
			s.EnergyCapacity, s.Energy = SourceEnergyCapacity, SourceEnergyCapacity
		}, awake: true},
		{name: "mineral mined out", room: "W5N3", wake: func(r *Room) { find(r, TypeMineral).MineralAmount = 0 }, awake: true},
		{name: "controller owned", room: "W5N3", wake: func(r *Room) { find(r, StructureController).User = "u" }, awake: true},
		{name: "controller reserved", room: "W5N3", wake: func(r *Room) { find(r, StructureController).ReservationUser = "u" }, awake: true},
		{name: "controller upgraded", room: "W5N3", wake: func(r *Room) { find(r, StructureController).upgraded = 1 }, awake: true},
		{name: "controller blocked next", room: "W5N3", wake: func(r *Room) { find(r, StructureController).upgradeBlockedNext = 9 }, awake: true},
		{name: "under an effect", room: "W5N3", wake: func(r *Room) {
			find(r, TypeSource).Effects = []Effect{{Effect: EffectCollapseTimer, EndTime: 99}}
		}, awake: true},
		{name: "a wall", room: "W5N3", wake: func(r *Room) {
			r.Entities["wall"] = &Entity{ID: "wall", Type: StructureWall, Room: r.Name, Hits: 1}
		}},
		{name: "a broken wall", room: "W5N3", wake: func(r *Room) {
			r.Entities["wall"] = &Entity{ID: "wall", Type: StructureWall, Room: r.Name}
		}, awake: true},
		{name: "a road", room: "W5N3", wake: func(r *Room) {
			r.Entities["road"] = &Entity{ID: "road", Type: StructureRoad, Room: r.Name, Hits: 1}
		}, awake: true},
	}
	for _, c := range cases {
		room := w.GenerateRoom(c.room, 3)
		// A new room's sources take the neutral capacity on its first tick.
		processRoomPassives(w, []string{c.room})
		if c.wake != nil {
			c.wake(room)
		}
		if got := !roomAtRest(room); got != c.awake {
			t.Errorf("%s: awake %v, want %v", c.name, got, c.awake)
		}
		delete(w.Rooms, c.room)
	}
}

// A creep that walks into a room at rest is ticked there the same tick: one whose time is up
// dies on arriving, as it would in a room that was awake.
func TestCreepWakesARoomAtRest(t *testing.T) {
	w := NewWorld()
	south := &Room{Name: "W9N7", Entities: make(map[string]*Entity)}
	north := &Room{Name: "W9N8", Entities: make(map[string]*Entity)}
	w.Rooms["W9N7"] = south
	w.Rooms["W9N8"] = north
	user := w.EnsureUser("ScoutUser")
	c := addTestCreep(w, south, user, "S1", 25, 1, []string{PartMove})
	c.AgeTime = w.GameTime + 1
	mustQueue(t, w.QueueMove(user, MoveRequest{ActorID: c.ID, Direction: Top}), "move")
	w.Step()
	if _, alive := north.Entities[c.ID]; alive {
		t.Fatal("a creep whose time was up lived on in the room it walked into")
	}
	tombstone := false
	for _, e := range north.Entities {
		tombstone = tombstone || e.Type == TypeTombstone
	}
	if !tombstone {
		t.Fatal("no tombstone where the creep died")
	}
}

// The room order and the NPC market's rooms follow the world's rooms as they grow.
func TestRoomOrderFollowsTheRooms(t *testing.T) {
	w := NewWorld()
	w.GenerateRoom("W1N1", 1)
	if got := npcMarketRooms(w); !slices.Equal(got, []string{"W0N0"}) {
		t.Fatalf("market rooms %v", got)
	}
	w.GenerateRoom("W12N1", 1)
	if got := w.sortedRoomNamesLocked(); !slices.Equal(got, []string{"W12N1", "W1N1"}) {
		t.Errorf("room order %v", got)
	}
	if got := npcMarketRooms(w); !slices.Equal(got, []string{"W0N0", "W10N0"}) {
		t.Errorf("market rooms %v after a room was added", got)
	}
}

// Loading a save brings its own rooms' order, even with as many rooms as before.
func TestRoomOrderAfterALoad(t *testing.T) {
	other := NewWorld()
	other.GenerateRoom("W21N1", 1)
	w := NewWorld()
	w.GenerateRoom("W1N1", 1)
	if got := npcMarketRooms(w); !slices.Equal(got, []string{"W0N0"}) {
		t.Fatalf("market rooms %v", got)
	}
	if err := w.ImportState(other.ExportState()); err != nil {
		t.Fatal(err)
	}
	if got := w.sortedRoomNamesLocked(); !slices.Equal(got, []string{"W21N1"}) {
		t.Errorf("room order %v after a load", got)
	}
	if got := npcMarketRooms(w); !slices.Equal(got, []string{"W20N0"}) {
		t.Errorf("market rooms %v after a load", got)
	}
}
