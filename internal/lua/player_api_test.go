package lua

import (
	"strings"
	"testing"

	"go-screeps/internal/engine"
)

// ownEverydayRoom gives creep A's owner W1N1's controller at level 8.
func ownEverydayRoom(room *engine.Room, user string) {
	ctrl := room.FindController()
	ctrl.User, ctrl.Level = user, 8
}

func entityAt(room *engine.Room, typ string, x, y int) *engine.Entity {
	for _, e := range room.Entities {
		if e.Type == typ && e.X == x && e.Y == y {
			return e
		}
	}
	return nil
}

// structures.js destroy and room/destroy-structure.js: only in a room whose controller the
// player owns, never while a hostile creep is there; the structure leaves a ruin, and a type
// that cannot be built is refused by the processor though the call returns OK.
func TestStructureDestroy(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local rc = Game.getObjectById("stor1"):destroy()
    check(rc == screeps.ERR.NOT_OWNER, "not the player's room: " .. rc)
end
`)
	ownEverydayRoom(room, a.User)
	raider, err := w.PlaceCreep("Raider", "W1N1", "R", 5, 5, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local rc = Game.getObjectById("stor1"):destroy()
    check(rc == screeps.ERR.BUSY, "hostile creep in the room: " .. rc)
end
`)
	delete(room.Entities, raider.ID)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    check(Game.getObjectById("stor1"):destroy() == screeps.OK, "destroy storage")
    check(Game.rooms.W1N1.controller:destroy() == screeps.OK, "the call accepts the controller")
end
`)
	room.Entities["stor1"].Store = map[string]int{engine.ResourceEnergy: 70}
	w.Step()
	if room.Entities["stor1"] != nil {
		t.Fatal("storage should be destroyed")
	}
	ruin := entityAt(room, engine.TypeRuin, 25, 25)
	if ruin == nil || ruin.Store[engine.ResourceEnergy] != 70 {
		t.Fatalf("storage should leave a ruin with its energy; got %+v", ruin)
	}
	if room.FindController() == nil {
		t.Fatal("the processor must not destroy a controller")
	}
}

// The processor checks again: a hostile creep that arrives before the intent runs stops it.
func TestDestroyRecheckedByProcessor(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	ownEverydayRoom(room, a.User)
	if code := w.QueueDestroyStructure(a.User, "stor1"); code != engine.OK {
		t.Fatalf("queue destroy: %d", code)
	}
	if _, err := w.PlaceCreep("Raider", "W1N1", "R", 5, 5, []string{engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	w.Step()
	if room.Entities["stor1"] == nil {
		t.Fatal("a hostile creep in the room must stop the destroy")
	}
}

// construction-sites.js remove and room/remove-construction-site.js: a player removes their
// own sites anywhere and any site in a room they own; a site with progress over 1 leaves half
// of it as energy.
func TestConstructionSiteRemove(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	other := w.EnsureUser("Raider")
	room.Entities["mine"] = &engine.Entity{ID: "mine", Type: engine.TypeConstructionSite, StructureType: engine.StructureRoad, Room: "W1N1", X: 15, Y: 15, User: a.User, Progress: 11, ProgressTotal: 300}
	room.Entities["theirs"] = &engine.Entity{ID: "theirs", Type: engine.TypeConstructionSite, StructureType: engine.StructureRoad, Room: "W1N1", X: 16, Y: 16, User: other, Progress: 1, ProgressTotal: 300}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local theirs
    for _, s in ipairs(Game.rooms.W1N1:find(screeps.FIND.CONSTRUCTION_SITES)) do
        if s.id == "theirs" then theirs = s end
    end
    check(theirs:remove() == screeps.ERR.NOT_OWNER, "another player's site in a room the player does not own")
    check(Game.constructionSites.mine:remove() == screeps.OK, "own site")
end
`)
	w.Step()
	if room.Entities["mine"] != nil || room.Entities["theirs"] == nil {
		t.Fatal("only the player's own site should go")
	}
	// 5 energy, less the one a pile loses in the tick it appears (as in _create-energy.js,
	// which adds the pile to the objects the resource tick then decays).
	if pile := entityAt(room, engine.TypeResource, 15, 15); pile == nil || pile.Amount != 4 {
		t.Fatalf("a site with 11 progress should leave 5 energy, 4 after decay; got %+v", pile)
	}
	ownEverydayRoom(room, a.User)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    check(Game.getObjectById("theirs"):remove() == screeps.OK, "any site in the player's room")
end
`)
	w.Step()
	if room.Entities["theirs"] != nil {
		t.Fatal("the site in the player's room should go")
	}
	if pile := entityAt(room, engine.TypeResource, 16, 16); pile != nil {
		t.Fatalf("a site with 1 progress leaves nothing; got %+v", pile)
	}
}

// rooms.js createConstructionSite: a spawn site takes the name given, or the first of Spawn1,
// Spawn2… the player has not used; a used or overlong name is ERR_INVALID_ARGS, checked before
// ownership. build.js gives the built spawn the site's name.
func TestSpawnSiteNames(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	ownEverydayRoom(room, a.User)
	room.Entities["sp1"] = &engine.Entity{ID: "sp1", Type: engine.StructureSpawn, Name: "Spawn1", Room: "W1N1", X: 30, Y: 20, User: a.User, Hits: 5000, HitsMax: 5000}
	long := strings.Repeat("x", 101)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
local SPAWN = screeps.STRUCTURE.SPAWN
return function(Game)
    local r = Game.rooms.W1N1
    check(r:createConstructionSite(15, 15, SPAWN) == screeps.OK, "unnamed spawn site")
    check(r:createConstructionSite(RoomPosition(17, 15, "W1N1"), SPAWN, "Home") == screeps.OK, "named spawn site")
    check(r:createConstructionSite(19, 15, SPAWN, "Home") == screeps.ERR.INVALID_ARGS, "name queued this tick")
    check(r:createConstructionSite(19, 15, SPAWN, "Spawn1") == screeps.ERR.INVALID_ARGS, "name of a spawn")
    check(r:createConstructionSite(19, 15, SPAWN, "`+long+`") == screeps.ERR.INVALID_ARGS, "name over 100 characters")
    check(r:createConstructionSite(19, 15, screeps.STRUCTURE.ROAD, "Spawn1") == screeps.OK, "the name is ignored for other types")
end
`)
	w.Step()
	names := map[string]string{}
	for _, e := range room.Entities {
		if e.Type == engine.TypeConstructionSite && e.StructureType == engine.StructureSpawn {
			names[e.Name] = e.ID
		}
	}
	if names["Spawn2"] == "" || names["Home"] == "" || len(names) != 2 {
		t.Fatalf("spawn site names %v, want Spawn2 and Home", names)
	}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    check(Game.getObjectById("`+names["Home"]+`").name == "Home", "site.name")
    check(Game.rooms.W1N1:createConstructionSite(21, 15, screeps.STRUCTURE.SPAWN, "Home") == screeps.ERR.INVALID_ARGS, "name of a spawn site")
end
`)
	site := room.Entities[names["Home"]]
	site.Progress = site.ProgressTotal - 1
	builder, err := w.PlaceCreep("Porter", "W1N1", "Builder", 17, 16, []string{engine.PartWork, engine.PartCarry, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	builder.Store = map[string]int{engine.ResourceEnergy: 50}
	if code := w.QueueCreepAction(a.User, engine.BuildRequest{ActorID: builder.ID, TargetID: site.ID}); code != engine.OK {
		t.Fatalf("build: %d", code)
	}
	w.Step()
	if sp := entityAt(room, engine.StructureSpawn, 17, 15); sp == nil || sp.Name != "Home" {
		t.Fatalf("the built spawn should be named Home; got %+v", sp)
	}
}

// structures.js setPublic and ramparts/set-public.js: the owner sets the flag, the last call
// in a tick winning.
func TestRampartSetPublic(t *testing.T) {
	w, room, a, _ := everydayWorld(t)
	other := w.EnsureUser("Raider")
	room.Entities["ramp1"] = &engine.Entity{ID: "ramp1", Type: engine.StructureRampart, Room: "W1N1", X: 15, Y: 15, User: a.User, Hits: 1000, HitsMax: 10000}
	room.Entities["ramp2"] = &engine.Entity{ID: "ramp2", Type: engine.StructureRampart, Room: "W1N1", X: 16, Y: 15, User: a.User, Hits: 1000, HitsMax: 10000}
	room.Entities["ramp3"] = &engine.Entity{ID: "ramp3", Type: engine.StructureRampart, Room: "W1N1", X: 17, Y: 15, User: other, Hits: 1000, HitsMax: 10000}
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    check(Game.getObjectById("ramp1"):setPublic(1) == screeps.OK, "truthy value")
    local r2 = Game.getObjectById("ramp2")
    check(r2:setPublic(true) == screeps.OK and r2:setPublic(false) == screeps.OK, "two calls")
    check(Game.getObjectById("ramp3"):setPublic(true) == screeps.ERR.NOT_OWNER, "another player's rampart")
end
`)
	w.Step()
	if !room.Entities["ramp1"].IsPublic || room.Entities["ramp2"].IsPublic || room.Entities["ramp3"].IsPublic {
		t.Fatalf("isPublic: ramp1 %v ramp2 %v ramp3 %v", room.Entities["ramp1"].IsPublic, room.Entities["ramp2"].IsPublic, room.Entities["ramp3"].IsPublic)
	}
}

// runtime.js RawMemory.get and set: get is Memory as JSON; set replaces Memory's contents
// with a JSON object ("" for an empty one), keeping the table the loop was given; anything
// but a string, or over 2 MB, raises.
func TestRawMemoryGetSet(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
local RawMemory = screeps.RawMemory
return function(Game, Memory)
    Memory.a = 1
    local raw = RawMemory.get()
    check(raw:find('"a":1', 1, true), "get encodes Memory: " .. raw)
    RawMemory.set('{"b":{"c":2}}')
    check(Memory.a == nil and Memory.b.c == 2, "set replaces Memory's contents")
    check(screeps.Memory == Memory, "the same table")
    check(not pcall(RawMemory.set, 5), "a number raises")
    check(not pcall(RawMemory.set, "[1]"), "a JSON array raises")
    local ok, err = pcall(RawMemory.set, '{"a":"' .. string.rep("x", 2 * 1024 * 1024) .. '"}')
    check(not ok and tostring(err):find("2 MB", 1, true), "a JSON object over 2 MB raises: " .. tostring(err))
    RawMemory.set("")
    check(Memory.b == nil, "an empty string empties Memory")
end
`)
}

// runtime.js and make.js public and foreign segments: a player reads another's segment from
// the turn after asking, only while its owner lists it as public; with no id, the owner's
// default public segment is used.
func TestForeignSegments(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	bob := w.EnsureUser("Bob")
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
local RawMemory = screeps.RawMemory
return function()
    RawMemory.segments[7] = "hello"
    RawMemory.setPublicSegments({ 7, "9" })
    RawMemory.setDefaultPublicSegment(7)
    check(not pcall(RawMemory.setPublicSegments, { 100 }), "id 100 raises")
    check(not pcall(RawMemory.setDefaultPublicSegment, -1), "id -1 raises")
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    check(screeps.RawMemory.foreignSegment == nil, "nothing asked for yet")
    screeps.RawMemory.setActiveForeignSegment("Porter")
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    local f = screeps.RawMemory.foreignSegment
    check(f and f.username == "Porter" and f.id == 7 and f.data == "hello", "the default public segment")
    screeps.RawMemory.setActiveForeignSegment("Porter", 9)
end
`)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function()
    screeps.RawMemory.setPublicSegments({}) -- make.js stores no empty list, so 7 and 9 stay public
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    local f = screeps.RawMemory.foreignSegment
    check(f and f.id == 9 and f.data == nil, "a public segment never written has no data")
    screeps.RawMemory.setActiveForeignSegment("Porter", 8)
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    check(screeps.RawMemory.foreignSegment == nil, "segment 8 is not public")
    screeps.RawMemory.setActiveForeignSegment("Porter", 7)
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    check(screeps.RawMemory.foreignSegment.id == 7, "segment 7 again")
    screeps.RawMemory.setActiveForeignSegment(nil)
end
`)
	runLuaChecks(t, w, bob, luaCheckPrelude+`
return function()
    check(screeps.RawMemory.foreignSegment == nil, "nil stops it")
end
`)
}
