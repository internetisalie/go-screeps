package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// runLuaChecks loads src as user's bot and runs one turn of it in w.
func runLuaChecks(t *testing.T, w *engine.World, user, src string) {
	t.Helper()
	vm := NewBotVM(w.Users[user], user)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn: %v", err)
	}
}

const luaCheckPrelude = `
local screeps <const> = require("screeps")
local RoomPosition = screeps.RoomPosition
local function check(cond, msg) if not cond then error(msg, 2) end end
`

// driver/path-finder.js: PathFinder.search sees terrain at plain 1 and swamp 5, and the
// roomCallback matrix; creeps and structures block only when the callback says so.
func TestPathFinderSearchSeesTerrainOnly(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	room.Entities["wall1"] = &engine.Entity{ID: "wall1", Type: engine.StructureWall, Room: "W1N1", X: 11, Y: 10, Hits: 100, HitsMax: 100}
	room.Entities["road1"] = &engine.Entity{ID: "road1", Type: engine.StructureRoad, Room: "W1N1", X: 13, Y: 10, Hits: 100, HitsMax: 100}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local A = Game.creeps.A
    local goal = { pos = RoomPosition(14, 10, "W1N1"), range = 0 }
    local r = screeps.PathFinder.search(A.pos, goal)
    check(not r.incomplete and #r.path == 4, "straight path through the wall and creep B, got " .. #r.path)
    check(r.path[1].x == 11 and r.path[1].y == 10 and r.path[2].x == 12 and r.path[2].y == 10, "path passes (11,10) and (12,10)")
    check(r.cost == 4, "plain costs 1 and a road no less, cost " .. r.cost)

    local r2 = screeps.PathFinder.search(A.pos, goal, { roomCallback = function(name)
        local cm = screeps.PathFinder.CostMatrix.new()
        cm:set(11, 10, 255)
        return cm
    end })
    check(not r2.incomplete and r2.path[1].x == 11 and r2.path[1].y ~= 10, "callback matrix blocks (11,10)")

    local r3 = screeps.PathFinder.search(A.pos, goal, { plainCost = 2 })
    check(r3.cost == 8, "plainCost 2 doubles the cost, got " .. r3.cost)
    local r4 = screeps.PathFinder.search(A.pos, goal, { plainCost = 300 })
    check(not r4.incomplete and r4.cost == 4 * 254, "plainCost is capped at 254, got " .. r4.cost)

    -- A goal in another room makes the search span rooms; it too sees terrain only.
    local r5 = screeps.PathFinder.search(A.pos, { goal, { pos = RoomPosition(25, 25, "W2N1"), range = 1 } })
    check(#r5.path == 4 and r5.path[1].y == 10 and r5.path[2].y == 10, "multi-room search goes straight through, got " .. #r5.path)
end
`)
}

// rooms.js _findPath2: moveTo's costCallback gets each room's grid (creeps and structures
// already in it) and its result steers the creep.
func TestMoveToCostCallback(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local A = Game.creeps.A
    local seen
    local rc = A:moveTo(RoomPosition(10, 14, "W1N1"), { costCallback = function(name, cm)
        seen = name
        check(cm:get(12, 10) == 255, "the grid holds creep B")
        cm:set(10, 11, 255)
        return cm
    end })
    check(rc == screeps.OK, "moveTo " .. tostring(rc))
    check(seen == "W1N1", "callback saw " .. tostring(seen))
end
`)
	w.Step()
	if a.Y != 11 || a.X == 10 {
		t.Fatalf("creep should step around the tile the callback blocked; at (%d,%d)", a.X, a.Y)
	}
}

// driver/data.js: a construction site alone gives no vision, though Game.constructionSites
// still lists it, with no room; a player's tombstone gives vision, and its creep, not the
// tombstone, is the player's.
func TestVisionFromSitesAndTombstones(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	w.Rooms["W2N1"].Entities["site1"] = &engine.Entity{ID: "site1", Type: engine.TypeConstructionSite, StructureType: engine.StructureRoad, Room: "W2N1", X: 20, Y: 20, User: a.User, ProgressTotal: 300}
	w.Rooms["W3N1"].Entities["tomb1"] = &engine.Entity{ID: "tomb1", Type: engine.TypeTombstone, Room: "W3N1", X: 5, Y: 5, User: a.User, CreepID: "dead1", CreepName: "Dead", DecayTime: w.GameTime + 50, Store: map[string]int{}}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    check(Game.rooms.W2N1 == nil, "a site alone gives no vision")
    local site = Game.constructionSites.site1
    check(site ~= nil and site.room == nil and site.pos.roomName == "W2N1", "the site is listed with no room")
    check(Game.getObjectById("site1") ~= nil, "getObjectById finds the site")

    check(Game.rooms.W3N1 ~= nil, "a tombstone gives vision")
    local tomb = Game.getObjectById("tomb1")
    check(tomb.my == nil and tomb.owner == nil, "the tombstone has no owner of its own")
    check(tomb.creep.id == "dead1" and tomb.creep.name == "Dead" and tomb.creep.my == true, "tombstone.creep")
    check(tomb.creep.owner.username == "Porter", "tombstone.creep.owner")
end
`)
}
