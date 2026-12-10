package lua

import (
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// searchVM loads src as A's bot in the everyday world, with a road at (11, 12), and runs a
// turn of it; it returns the VM and creep A.
func searchVM(t *testing.T, src string) (*BotVM, *engine.Entity) {
	t.Helper()
	w, room, a, _ := everydayWorld(t)
	room.Entities["road1"] = &engine.Entity{ID: "road1", Type: engine.StructureRoad, Room: "W1N1", X: 11, Y: 12, Hits: 100, HitsMax: 100}
	vm := NewBotVM(w.Users[a.User], a.User)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn: %v", err)
	}
	return vm, a
}

func at(x, y int) int { return y*engine.RoomSize + x }

// A moveTo with a costCallback keeps the search: where the callback is, the grid it was
// given, and what it changed.
func TestPathSearchWithCallback(t *testing.T) {
	vm, a := searchVM(t, luaCheckPrelude+`
return function(Game)
    local A = Game.creeps.A
    local rc = A:moveTo(RoomPosition(10, 14, "W1N1"), { costCallback = function(name, cm)
        cm:set(10, 11, 255)
        return cm
    end })
    check(rc == screeps.OK, "moveTo " .. tostring(rc))
end
`)
	s := vm.searches[a.ID]
	if s == nil {
		t.Fatal("no search kept for A")
	}
	if s.Room != "W1N1" || s.X != 10 || s.Y != 10 || s.DestRoom != "W1N1" || s.DestX != 10 || s.DestY != 14 {
		t.Errorf("search from (%d,%d) %s to (%d,%d) %s", s.X, s.Y, s.Room, s.DestX, s.DestY, s.DestRoom)
	}
	if !strings.HasSuffix(s.Callback, "main.lua:8") {
		t.Errorf("callback at %q, want main.lua:8 (the moveTo line)", s.Callback)
	}
	if s.Steps == 0 || s.Ops == 0 || s.Cost == 0 {
		t.Errorf("steps %d, ops %d, cost %d", s.Steps, s.Ops, s.Cost)
	}
	checkCallbackGrid(t, s)
}

// checkCallbackGrid checks the grids kept for TestPathSearchWithCallback: (10, 11) open before
// the callback and blocked after, creep B blocked and the road at 1 over plain terrain.
func checkCallbackGrid(t *testing.T, s *PathSearch) {
	t.Helper()
	if s.Base == nil {
		t.Fatal("no grid before the callback")
	}
	if s.Base[at(10, 11)] != 2 || s.Costs[at(10, 11)] != 255 {
		t.Errorf("(10,11): %d before the callback, %d after; want 2, 255", s.Base[at(10, 11)], s.Costs[at(10, 11)])
	}
	if s.Base[at(12, 10)] != 255 || s.Costs[at(11, 12)] != 1 || s.Terrain[at(12, 10)] != 2 || s.Terrain[at(11, 12)] != 2 {
		t.Errorf("creep B %d, road %d, terrain under them %d, %d; want 255, 1, 2, 2",
			s.Base[at(12, 10)], s.Costs[at(11, 12)], s.Terrain[at(12, 10)], s.Terrain[at(11, 12)])
	}
}

// A plain moveTo keeps its search too, with the grid it used and no callback.
func TestPathSearchWithoutCallback(t *testing.T) {
	vm, a := searchVM(t, luaCheckPrelude+`
return function(Game)
    check(Game.creeps.A:moveTo(14, 10, { range = 0 }) == screeps.OK, "moveTo")
end
`)
	s := vm.searches[a.ID]
	if s == nil {
		t.Fatal("no search kept for A")
	}
	if s.Callback != "" || s.Base != nil || s.DestX != 14 || s.Range != 0 || s.Steps == 0 || s.Ops == 0 {
		t.Errorf("search %+v", *s)
	}
	if s.Costs[at(12, 10)] != 255 || s.Costs[at(11, 12)] != 1 || s.Costs[at(13, 10)] != 2 {
		t.Errorf("creep B %d, road %d, plain %d; want 255, 1, 2", s.Costs[at(12, 10)], s.Costs[at(11, 12)], s.Costs[at(13, 10)])
	}
}

// A moveTo into another room keeps the creep's room's grid.
func TestPathSearchAcrossRooms(t *testing.T) {
	vm, a := searchVM(t, luaCheckPrelude+`
return function(Game)
    check(Game.creeps.A:moveTo(RoomPosition(25, 25, "W2N1")) == screeps.OK, "moveTo")
end
`)
	s := vm.searches[a.ID]
	if s == nil {
		t.Fatal("no search kept for A")
	}
	if s.Room != "W1N1" || s.DestRoom != "W2N1" || s.Steps == 0 || s.Range != 1 {
		t.Errorf("search %+v", *s)
	}
	if s.Costs[at(12, 10)] != 255 || s.Costs[at(11, 12)] != 1 || s.Terrain[at(11, 12)] != 2 {
		t.Errorf("creep B %d, road %d over terrain %d; want 255, 1, 2", s.Costs[at(12, 10)], s.Costs[at(11, 12)], s.Terrain[at(11, 12)])
	}
}
