package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// StructureSpawn.spawnCreep as game/structures.js has it: return codes in the reference order,
// Memory.creeps and a placeholder in Game.creeps at call time, and a second call on the same
// spawn replacing the first.
func TestSpawnCreepAPI(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatalf("SpawnBot: %v", err)
	}
	vm := NewBotVM("Carol", w.EnsureUser("Carol"))
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local OK, ERR = screeps.OK, screeps.ERR
local function check(cond, msg) if not cond then error(msg, 2) end end
local turn = 0
return function(Game, Memory)
    turn = turn + 1
    local s = Game.spawns.Spawn1
    if turn == 1 then
        check(s:spawnCreep({ "move" }, nil) == ERR.INVALID_ARGS, "no name")
        check(s:spawnCreep({ "move" }, "X", 5) == ERR.INVALID_ARGS, "options not a table")
        check(s:spawnCreep({ "move", 5 }, "X") == ERR.INVALID_ARGS, "non-string part")
        check(s:spawnCreep({ "move" }, string.rep("a", 101)) == ERR.INVALID_ARGS, "name too long")
        check(s:spawnCreep({ "move" }, "X", { directions = {} }) == ERR.INVALID_ARGS, "empty directions")
        check(s:spawnCreep({ "move" }, "X", { directions = { 1.5 } }) == ERR.INVALID_ARGS, "fractional direction")
        check(s:spawnCreep({ "move" }, "X", { dryRun = true }) == OK and Game.creeps.X == nil, "dryRun")

        check(s:spawnCreep({ "move" }, "First", { memory = { role = "a" } }) == OK, "first")
        local first = Game.creeps.First
        check(first and first.spawning and first.my and first.memory.role == "a", "placeholder")
        check(Memory.creeps.First == first.memory, "Memory.creeps set at call time")

        check(s:spawnCreep({ "carry", "move" }, 42, { directions = { 3, 3 } }) == OK, "same spawn again is OK")
        local c = Game.creeps["42"]
        check(c and c.carryCapacity == 50 and c.ticksToLive == 1500 and c.hits == 200, "placeholder fields")
        check(c.pos.x == s.pos.x and c.room == s.room and c.body[1].type == "carry", "placeholder pos and body")
        check(type(Memory.creeps["42"]) == "table", "empty memory")
        check(s:spawnCreep({ "move" }, "First") == ERR.NAME_EXISTS, "a replaced name stays taken this turn")
    else
        check(Game.creeps.First == nil, "the later call replaced the first")
        check(Game.creeps["42"] and Game.creeps["42"].id, "the second creep is spawning")
        check(s:spawnCreep({ "move" }, "42") == ERR.NAME_EXISTS, "NAME_EXISTS before BUSY")
        check(s:spawnCreep({ "move" }, "Y", { directions = { 9 } }) == ERR.INVALID_ARGS, "directions before BUSY")
        check(s:spawnCreep({ "move" }, "Y") == ERR.BUSY, "busy")
        check(s:spawnCreep({ "move" }, "  ", { dryRun = true }) == ERR.BUSY, "a blank name is a name")
    end
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for turn := 1; turn <= 2; turn++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", turn, err)
		}
		w.Step()
	}
}
