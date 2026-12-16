package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// observeRoom from Lua: its codes, and the room in Game.rooms on the next turn only.
func TestObserverAPI(t *testing.T) {
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	w.GenerateRoom("W5N5", 8)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Carol")
	room.FindController().Level = 8
	var err error
	for x := 10; x < 40; x++ {
		if _, err = w.AddFixtureStructure("Carol", "W2N2", engine.StructureObserver, x, 10); err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	src := `
local screeps <const> = require("screeps")
local FIND, STRUCTURE, ERR, OK = screeps.FIND, screeps.STRUCTURE, screeps.ERR, screeps.OK
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local o = Game.rooms.W2N2:find(FIND.MY_STRUCTURES, { filter = function(s) return s.structureType == STRUCTURE.OBSERVER end })[1]
    check(o ~= nil and o.hitsMax == 500, "the observer")
    check(STRUCTURE.OBSERVER == "observer" and screeps.OBSERVER.HITS == 500 and screeps.OBSERVER.RANGE == 10, "constants")
    if Game.time == 1 then
        check(Game.rooms.W5N5 == nil, "W5N5 seen before observing")
        check(o:observeRoom("W20N2") == ERR.NOT_IN_RANGE, "out of range")
        check(o:observeRoom("nowhere") == ERR.INVALID_ARGS, "bad name")
        check(o:observeRoom(7) == ERR.INVALID_ARGS, "not a string")
        check(o:observeRoom("W5N5") == OK, "observeRoom")
    elseif Game.time == 2 then
        local r = Game.rooms.W5N5
        check(r ~= nil and #r:find(FIND.SOURCES) > 0, "W5N5 not seen the turn after")
    else
        check(Game.rooms.W5N5 == nil, "W5N5 still seen two turns after")
    end
end
`
	vm := NewBotVM("Carol", owner)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for tick := 1; tick <= 3; tick++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", tick, err)
		}
		w.Step()
	}
}
