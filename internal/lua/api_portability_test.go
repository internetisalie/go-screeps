package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// everydayWorld is W1N1 with a source, a storage and creeps A (work, carry, move), B (work
// part destroyed) and C (still spawning), next to empty rooms W2N1 and W3N1.
func everydayWorld(t *testing.T) (*engine.World, *engine.Room, *engine.Entity, *engine.Entity) {
	t.Helper()
	w := engine.NewWorld()
	ctrl := [2]int{40, 40}
	room, err := w.AddFixtureRoom("W1N1", engine.FixtureRoom{Controller: &ctrl, Sources: [][2]int{{20, 10}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"W2N1", "W3N1"} {
		if _, err := w.AddFixtureRoom(name, engine.FixtureRoom{}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := w.PlaceCreep("Porter", "W1N1", "A", 10, 10, []string{engine.PartWork, engine.PartCarry, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.PlaceCreep("Porter", "W1N1", "B", 12, 10, []string{engine.PartWork, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	b.Body[0].Hits = 0
	unborn, err := w.PlaceCreep("Porter", "W1N1", "C", 30, 30, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	unborn.Spawning = true
	room.Entities["stor1"] = &engine.Entity{ID: "stor1", Type: engine.StructureStorage, Room: "W1N1", X: 25, Y: 25, User: a.User, Hits: 10000, HitsMax: 10000}

	return w, room, a, b
}

// The everyday API ported bots expect, exercised from Lua in one turn, then checked in the
// world after the tick.
func TestEverydayAPI(t *testing.T) {
	w, room, a, b := everydayWorld(t)
	vm := NewBotVM("Porter", a.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local FIND, OK, ERR = screeps.FIND, screeps.OK, screeps.ERR
local RoomPosition = screeps.RoomPosition
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local room = Game.rooms.W1N1
    local A, B = Game.creeps.A, Game.creeps.B

    check(A:getActiveBodyparts("work") == 1, "A work parts")
    check(B:getActiveBodyparts("work") == 0, "B's damaged work part is inactive")
    check(B:getActiveBodyparts("move") == 1, "B move parts")

    local mine = room:find(FIND.MY_CREEPS)
    check(#mine == 2, "spawning creep left out of FIND_MY_CREEPS, got " .. #mine)
    check(Game.creeps.C ~= nil, "Game.creeps keeps the spawning creep")

    check(#A.pos:findInRange(FIND.MY_CREEPS, 2) == 2, "findInRange 2")
    check(#A.pos:findInRange(FIND.MY_CREEPS, 1) == 1, "findInRange 1")
    check(#A.pos:findInRange({ A, B }, 1) == 1, "findInRange over a list")

    local src = A.pos:findClosestByPath(FIND.SOURCES)
    check(src ~= nil and src.pos.x == 20, "findClosestByPath source")
    check(A.pos:findClosestByPath({}) == nil, "findClosestByPath empty")

    check(A.pos:getDirectionTo(11, 9) == screeps.DIR.TOP_RIGHT, "getDirectionTo")
    check(A.pos:getDirectionTo(15, 8) == screeps.DIR.RIGHT, "getDirectionTo uses the 2:1 slope test")
    check(A.pos:getDirectionTo(10, 10) == nil, "no direction to itself")

    local path = room:findPath(A.pos, RoomPosition(15, 13, "W1N1"), { ignoreCreeps = true })
    check(#path == 5, "findPath length " .. #path)
    local last = path[#path]
    check(last.x == 15 and last.y == 13, "findPath ends on the target")
    check(path[1].x - path[1].dx == 10 and path[1].y - path[1].dy == 10, "first step starts on A")
    local ser = room:findPath(A.pos, RoomPosition(15, 13, "W1N1"), { ignoreCreeps = true, serialize = true })
    check(type(ser) == "string" and #ser == 9, "serialized path " .. tostring(ser))
    check(ser == screeps.Room.serializePath(path), "serialize matches")
    local back = screeps.Room.deserializePath(ser)
    check(#back == 5 and back[5].x == 15 and back[5].y == 13, "deserialize")
    local ranged = A.pos:findPathTo(15, 13, { range = 2, ignoreCreeps = true })
    check(#ranged == 3, "findPathTo range 2 length " .. #ranged)

    local look = room:lookAt(A.pos)
    local sawCreep, sawTerrain = false, false
    for _, item in ipairs(look) do
        if item.type == "creep" and item.creep.id == A.id then sawCreep = true end
        if item.type == "terrain" and item.terrain == "plain" then sawTerrain = true end
    end
    check(sawCreep and sawTerrain, "lookAt")
    local area = room:lookForAtArea("creep", 9, 9, 11, 13, true)
    check(#area == 2 and area[1].creep ~= nil and area[1].x == 10, "lookForAtArea asArray")
    local grid = room:lookForAtArea("creep", 9, 9, 11, 13)
    check(grid[10][12][1].id == B.id and grid[9][9] == nil, "lookForAtArea grid")
    local tiles = room:lookAtArea(10, 10, 10, 10)
    check(#tiles[10][10] == 2, "lookAtArea creep and terrain, got " .. #tiles[10][10])

    check(room.storage ~= nil and room.storage.id == "stor1", "room.storage")

    local route = Game.map.findRoute("W1N1", "W3N1")
    check(type(route) == "table" and #route == 2, "findRoute")
    check(route[1].exit == FIND.EXIT_LEFT and route[1].room == "W2N1" and route[2].room == "W3N1", "findRoute steps")
    local blocked = Game.map.findRoute("W1N1", Game.rooms.W3N1 or "W3N1", {
        routeCallback = function(name) if name == "W2N1" then return math.huge end end,
    })
    check(blocked == ERR.NO_PATH, "routeCallback blocks a room")

    check(A:say("hi") == OK and A:cancelOrder("say") == OK, "cancelOrder")
    check(A:cancelOrder("say") == ERR.NOT_FOUND, "nothing left to cancel")
    check(A:pull(B) == ERR.NOT_IN_RANGE and A:move(B) == ERR.NOT_IN_RANGE, "pull and move(creep) need an adjacent creep")
    check(A:moveByPath(path) == OK, "moveByPath")
    check(B:suicide() == OK, "suicide")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn: %v", err)
	}
	w.Step()

	if a.X != 11 || a.Y != 11 || a.SayText != "" {
		t.Errorf("A at %d,%d saying %q, want 11,11 and silent", a.X, a.Y, a.SayText)
	}
	if room.Entities[b.ID] != nil {
		t.Error("B still alive after suicide")
	}
	tombs := 0
	for _, e := range room.Entities {
		if e.Type == engine.TypeTombstone && e.X == 12 && e.Y == 10 {
			tombs++
		}
	}
	if tombs != 1 {
		t.Errorf("tombstones under B: %d, want 1", tombs)
	}
}
