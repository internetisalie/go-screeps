package engine

import (
	"fmt"
	"testing"
)

// blankSiteRoom is an all-plain room with a controller at (2,2), unowned.
func blankSiteRoom(w *World, name string) (*Room, *Entity) {
	room := &Room{Name: name, Entities: make(map[string]*Entity)}
	w.Rooms[name] = room
	ctrl := &Entity{ID: "ctrl_" + name, Type: StructureController, Room: name, X: 2, Y: 2}
	room.Entities[ctrl.ID] = ctrl
	return room, ctrl
}

// rooms.js createConstructionSite: ERR_NOT_OWNER in a room another player owns or holds an
// active reservation on; the processor refuses the same.
func TestConstructionSiteNotOwner(t *testing.T) {
	w := NewWorld()
	w.GameTime = 100
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	room, ctrl := blankSiteRoom(w, "W0N0")

	ctrl.User, ctrl.Level = bob, 3
	if _, code := w.CreateConstructionSite(alice, room.Name, 20, 20, StructureRoad); code != ErrNotOwner {
		t.Fatalf("room owned by another: want ERR_NOT_OWNER, got %d", code)
	}

	ctrl.User, ctrl.Level = "", 0
	ctrl.ReservationUser, ctrl.ReservationEndTime = bob, w.GameTime+100
	if code := w.QueueCreateConstructionSite(alice, CreateConstructionSiteRequest{Room: room.Name, X: 20, Y: 20, StructureType: StructureContainer}); code != ErrNotOwner {
		t.Fatalf("room reserved by another: want ERR_NOT_OWNER, got %d", code)
	}
	if _, code := w.CreateConstructionSite(bob, room.Name, 20, 20, StructureRoad); code != OK {
		t.Fatalf("the reserving player may build: got %d", code)
	}

	ctrl.ReservationEndTime = w.GameTime
	if _, code := w.CreateConstructionSite(alice, room.Name, 21, 20, StructureRoad); code != OK {
		t.Fatalf("expired reservation: want OK, got %d", code)
	}
}

// rooms.js createConstructionSite: MAX_CONSTRUCTION_SITES counts the user's sites in every
// room plus those created this tick, and no one else's.
func TestConstructionSiteCapIsPerUserAcrossRooms(t *testing.T) {
	w := NewWorld()
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	r1, _ := blankSiteRoom(w, "W0N0")
	r2, _ := blankSiteRoom(w, "W1N0")

	// Bob's sites in Alice's room do not count against her.
	for i := range 30 {
		r1.Entities[fmt.Sprintf("bob%d", i)] = &Entity{ID: fmt.Sprintf("bob%d", i), Type: TypeConstructionSite, StructureType: StructureRoad, User: bob, X: 5 + i, Y: 40}
	}
	for i := range 60 {
		if _, code := w.CreateConstructionSite(alice, r1.Name, 5+i%40, 10+i/40, StructureRoad); code != OK {
			t.Fatalf("site %d in room 1: %d", i, code)
		}
	}
	for i := range 38 {
		if _, code := w.CreateConstructionSite(alice, r2.Name, 5+i, 10, StructureRoad); code != OK {
			t.Fatalf("site %d in room 2: %d", i, code)
		}
	}
	// 98 placed: two more fit, counting one queued this tick.
	if code := w.QueueCreateConstructionSite(alice, CreateConstructionSiteRequest{Room: r2.Name, X: 5, Y: 20, StructureType: StructureRoad}); code != OK {
		t.Fatalf("99th site: %d", code)
	}
	if code := w.QueueCreateConstructionSite(alice, CreateConstructionSiteRequest{Room: r2.Name, X: 6, Y: 20, StructureType: StructureRoad}); code != OK {
		t.Fatalf("100th site: %d", code)
	}
	if code := w.QueueCreateConstructionSite(alice, CreateConstructionSiteRequest{Room: r1.Name, X: 7, Y: 20, StructureType: StructureRoad}); code != ErrFull {
		t.Fatalf("101st site in another room: want ERR_FULL, got %d", code)
	}
}

// utils.js checkConstructionSite: roads and ramparts ignore other structures; other sites are
// blocked only by a structure other than a road or rampart; never two sites on one tile.
func TestConstructionSiteTileOccupancy(t *testing.T) {
	w := NewWorld()
	alice := w.EnsureUser("Alice")
	room, ctrl := blankSiteRoom(w, "W0N0")
	ctrl.User, ctrl.Level = alice, 8
	put := func(id, typ string, x, y int) {
		room.Entities[id] = &Entity{ID: id, Type: typ, Room: room.Name, X: x, Y: y, User: alice, Hits: 100, HitsMax: 100}
	}
	put("road", StructureRoad, 10, 10)
	put("box", StructureContainer, 11, 10)
	put("spawn", StructureSpawn, 12, 10)
	put("src", TypeSource, 13, 10)
	put("site", TypeConstructionSite, 14, 10)
	put("spawn2", StructureSpawn, 15, 10)

	cases := []struct {
		x       int
		typ     string
		want    int
		comment string
	}{
		{10, StructureContainer, OK, "container on a road"},
		{11, StructureRoad, OK, "road on a container"},
		{12, StructureRoad, OK, "road under a spawn"},
		{15, StructureRampart, OK, "rampart over a spawn"},
		{11, StructureTower, ErrInvalidTarget, "tower on a container"},
		{13, StructureExtension, OK, "extension on a source tile (no wall terrain)"},
		{14, StructureRoad, ErrInvalidTarget, "second site on a tile"},
		{10, StructureRoad, ErrInvalidTarget, "road on a road"},
	}
	for _, c := range cases {
		if _, code := w.CreateConstructionSite(alice, room.Name, c.x, 10, c.typ); code != c.want {
			t.Errorf("%s: want %d, got %d", c.comment, c.want, code)
		}
	}
}

// utils.js checkConstructionSite: on the row or column next to the edge only roads and
// containers may stand beside an open exit tile.
func TestConstructionSiteNextToExit(t *testing.T) {
	w := NewWorld()
	alice := w.EnsureUser("Alice")
	room, ctrl := blankSiteRoom(w, "W0N0")
	ctrl.User, ctrl.Level = alice, 8
	// Wall off the left edge around y=30 so (1,30) is not beside an exit.
	for y := 29; y <= 31; y++ {
		room.Terrain[y*RoomSize] = TerrainMaskWall
	}
	cases := []struct {
		x, y int
		typ  string
		want int
	}{
		{1, 20, StructureWall, ErrInvalidTarget},
		{48, 20, StructureRampart, ErrInvalidTarget},
		{20, 1, StructureTower, ErrInvalidTarget},
		{1, 20, StructureRoad, OK},
		{20, 48, StructureContainer, OK},
		{1, 30, StructureWall, OK},
		{0, 20, StructureRoad, ErrInvalidTarget},
		{-1, 20, StructureRoad, ErrInvalidArgs},
	}
	for _, c := range cases {
		if _, code := w.CreateConstructionSite(alice, room.Name, c.x, c.y, c.typ); code != c.want {
			t.Errorf("%s at (%d,%d): want %d, got %d", c.typ, c.x, c.y, c.want, code)
		}
	}
}

// create-construction-site.js and movement.js: a road may be built on a wall tile at 150 times
// the cost, and creeps then walk through it; paths cost it as a road.
func TestRoadTunnel(t *testing.T) {
	w := NewWorld()
	alice := w.EnsureUser("Alice")
	room, ctrl := blankSiteRoom(w, "W0N0")
	ctrl.User, ctrl.Level = alice, 3
	wall := 10*RoomSize + 11
	room.Terrain[wall] = TerrainMaskWall

	if _, code := w.CreateConstructionSite(alice, room.Name, 11, 10, StructureExtension); code != ErrInvalidTarget {
		t.Fatalf("extension on a wall: want ERR_INVALID_TARGET, got %d", code)
	}
	id, code := w.CreateConstructionSite(alice, room.Name, 11, 10, StructureRoad)
	if code != OK {
		t.Fatalf("road on a wall: got %d", code)
	}
	if got := room.Entities[id].ProgressTotal; got != ConstructionCost[StructureRoad]*ConstructionCostRoadWallRatio {
		t.Fatalf("tunnel cost %d", got)
	}

	c := addTestCreep(w, room, alice, "c", 10, 10, []string{PartMove})
	if costs := RoomCosts(room, PathOpts{MoverUser: alice}); costs[wall] != 255 {
		t.Fatalf("a road site does not open the wall; cost %d", costs[wall])
	}
	delete(room.Entities, id)
	room.Entities["tunnel"] = &Entity{ID: "tunnel", Type: StructureRoad, Room: room.Name, X: 11, Y: 10, Hits: 100, HitsMax: 100}
	if costs := RoomCosts(room, PathOpts{MoverUser: alice}); costs[wall] != 1 {
		t.Fatalf("tunnel path cost %d, want 1", costs[wall])
	}
	if costs := RoomCosts(room, PathOpts{MoverUser: alice, IgnoreRoads: true}); costs[wall] != 255 {
		t.Fatalf("with ignoreRoads the tunnel is a wall; cost %d", costs[wall])
	}
	queueMoves(t, w, alice, map[*Entity]int{c: Right})
	w.Step()
	if c.X != 11 {
		t.Fatalf("creep should walk into the tunnel; at x=%d", c.X)
	}
}
