package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// StructureFactory from Lua as structures.js gives it: its store, cooldown, and level undefined
// until set; STRUCTURE.FACTORY and screeps.FACTORY.
func TestFactoryAPI(t *testing.T) {
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Carol")
	room.FindController().Level = 7
	var x, y int
	for x, y = 10, 10; !w.SandboxStructureFits("W2N2", x, y); x++ {
	}
	if err := w.SandboxStructure(owner, "W2N2", x, y, engine.StructureFactory); err != nil {
		t.Fatal(err)
	}
	var f *engine.Entity
	for _, e := range room.Entities {
		if e.Type == engine.StructureFactory {
			f = e
		}
	}
	f.Store["silicon"] = 300
	vm := NewBotVM("Carol", owner)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local FIND, STRUCTURE = screeps.FIND, screeps.STRUCTURE
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local f = Game.rooms.W2N2:find(FIND.MY_STRUCTURES, { filter = function(s) return s.structureType == STRUCTURE.FACTORY end })[1]
    check(STRUCTURE.FACTORY == "factory", "STRUCTURE.FACTORY")
    check(screeps.FACTORY.CAPACITY == 50000 and screeps.FACTORY.HITS == 1000, "FACTORY constants")
    check(f ~= nil and f.hitsMax == 1000, "the factory")
    check(f.store:getUsedCapacity("silicon") == 300 and f.store:getCapacity() == 50000, "store")
    if Game.time == 1 then
        check(f.level == nil and f.cooldown == 0, "fresh: level " .. tostring(f.level) .. ", cooldown " .. f.cooldown)
    else
        check(f.level == 3 and f.cooldown == 7, "level " .. tostring(f.level) .. ", cooldown " .. f.cooldown)
    end
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	w.GameTime = 1
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	w.GameTime = 2
	f.Level, f.CooldownTime = 3, 9
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}
