package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// StructurePowerSpawn as structures.js gives it (energy, power and their capacities, store),
// processPower's codes, the constants, and Game.gpl from the player's power total as game.js
// works it out.
func TestPowerSpawnAPI(t *testing.T) {
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Carol")
	room.FindController().Level = 8
	id, err := w.AddFixtureStructure("Carol", "W2N2", engine.StructurePowerSpawn, 10, 10)
	for x := 11; err != nil && x < 40; x++ {
		id, err = w.AddFixtureStructure("Carol", "W2N2", engine.StructurePowerSpawn, x, 10)
	}
	if err != nil {
		t.Fatal(err)
	}
	s := room.Entities[id]
	s.Store[engine.ResourceEnergy], s.Store[engine.ResourcePower] = 60, 1
	w.UserPower = map[string]int{owner: 3999}
	src := `
local screeps <const> = require("screeps")
local FIND, STRUCTURE, ERR, OK = screeps.FIND, screeps.STRUCTURE, screeps.ERR, screeps.OK
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local s = Game.rooms.W2N2:find(FIND.MY_STRUCTURES, { filter = function(s) return s.structureType == STRUCTURE.POWER_SPAWN end })[1]
    check(STRUCTURE.POWER_SPAWN == "powerSpawn", "STRUCTURE.POWER_SPAWN")
    local P = screeps.POWER_SPAWN
    check(P.HITS == 5000 and P.ENERGY_CAPACITY == 5000 and P.POWER_CAPACITY == 100 and P.ENERGY_RATIO == 50, "POWER_SPAWN")
    check(screeps.POWER_LEVEL.MULTIPLY == 1000 and screeps.POWER_LEVEL.POW == 2, "POWER_LEVEL")
    check(s ~= nil, "no power spawn found")
    check(s.hitsMax == 5000 and s.energyCapacity == 5000 and s.powerCapacity == 100, "the power spawn " .. tostring(s.hitsMax) .. " " .. tostring(s.energyCapacity) .. " " .. tostring(s.powerCapacity))
    check(s.store:getCapacity("power") == 100, "store")
    if Game.time == 1 then
        check(s.energy == 60 and s.power == 1, "held " .. s.energy .. " " .. s.power)
        check(Game.gpl.level == 1 and Game.gpl.progress == 2999 and Game.gpl.progressTotal == 3000,
            "gpl " .. Game.gpl.level .. " " .. Game.gpl.progress .. " " .. Game.gpl.progressTotal)
        check(s:processPower() == OK, "processPower")
    else
        check(s.energy == 10 and s.power == 0, "after: " .. s.energy .. " " .. s.power)
        check(Game.gpl.level == 2 and Game.gpl.progress == 0 and Game.gpl.progressTotal == 5000, "gpl after")
        check(s:processPower() == ERR.NOT_ENOUGH_RESOURCES, "processPower with nothing")
    end
end
`
	vm := NewBotVM("Carol", owner)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	w.Step()
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}
