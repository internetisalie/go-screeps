package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// A power creep's life from Lua: created, upgraded and spawned; in the world it has a position,
// is found and looked up, moves with its path kept in Memory.powerCreeps; it dies by suicide,
// leaves a tombstone, and is deleted.
func TestPowerCreepAPI(t *testing.T) {
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Carol")
	room.FindController().Level = 8
	w.UserPower[owner] = 4000 // GPL 2
	var err error
	for x := 10; x < 40; x++ {
		if _, err = w.AddFixtureStructure("Carol", "W2N2", engine.StructurePowerSpawn, x, 10); err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	src := `
local screeps <const> = require("screeps")
local FIND, LOOK, STRUCTURE, ERR, OK, PWR = screeps.FIND, screeps.LOOK, screeps.STRUCTURE, screeps.ERR, screeps.OK, screeps.PWR
local function check(cond, msg) if not cond then error(msg, 2) end end
local function count(t) local n = 0 for _ in pairs(t) do n = n + 1 end return n end
return function(Game)
    local ps = Game.rooms.W2N2:find(FIND.MY_STRUCTURES, { filter = function(s) return s.structureType == STRUCTURE.POWER_SPAWN end })[1]
    local pc = Game.powerCreeps.Op
    local M = screeps.Memory
    if Game.time == 1 then
        check(count(Game.powerCreeps) == 0, "no power creeps yet")
        check(PWR.GENERATE_OPS == 1 and PWR.OPERATE_FACTORY == 19 and screeps.POWER_CLASS.OPERATOR == "operator", "PWR, POWER_CLASS")
        check(FIND.POWER_CREEPS == 119 and FIND.MY_POWER_CREEPS == 120 and FIND.HOSTILE_POWER_CREEPS == 121 and LOOK.POWER_CREEPS == "powerCreep", "FIND, LOOK")
        check(screeps.POWER_CREEP.LIFE_TIME == 5000 and screeps.POWER_CREEP.MAX_LEVEL == 25, "POWER_CREEP")
        check(screeps.PowerCreep.create("", "operator") == ERR.INVALID_ARGS, "empty name")
        check(screeps.PowerCreep.create("Op", "nobody") == ERR.INVALID_ARGS, "bad class")
        check(screeps.PowerCreep.create("Op", screeps.POWER_CLASS.OPERATOR) == OK, "create")
    elseif Game.time == 2 then
        check(pc ~= nil and pc.my and pc.level == 0 and pc.className == "operator" and pc.hitsMax == 1000, "the new power creep")
        check(pc.room == nil and pc.pos == nil and pc.ticksToLive == nil, "not in the world")
        check(pc:move(1) == ERR.BUSY and pc:say("hi") == ERR.BUSY, "busy outside the world")
        check(pc:upgrade(PWR.REGEN_SOURCE) == ERR.FULL, "upgrade beyond the level")
        check(pc:upgrade(PWR.GENERATE_OPS) == OK, "upgrade")
        check(pc:spawn(ps) == OK, "spawn")
        check(M.powerCreeps.Op ~= nil, "spawn sets Memory.powerCreeps")
    elseif Game.time == 3 then
        check(pc.room ~= nil and pc.pos.x == ps.pos.x and pc.pos.y == ps.pos.y, "spawned on the power spawn")
        -- spawn runs before upgrade (global-intents/power.js): it spawned with 1,000 hits, and the
        -- upgrade raised only hitsMax.
        check(pc.ticksToLive == 4999 and pc.level == 1 and pc.hitsMax == 2000 and pc.hits == 1000, "spawned, then upgraded")
        check(pc.powers[PWR.GENERATE_OPS].level == 1 and pc.powers[PWR.GENERATE_OPS].cooldown == 0, "powers")
        check(pc.store:getCapacity() == 200, "capacity 200")
        check(#pc.room:find(FIND.MY_POWER_CREEPS) == 1 and #pc.room:find(FIND.HOSTILE_POWER_CREEPS) == 0, "find")
        for _, c in ipairs(pc.room:find(FIND.CREEPS)) do check(c.id ~= pc.id, "a power creep in FIND.CREEPS") end
        check(#pc.room:lookForAt(LOOK.POWER_CREEPS, pc.pos.x, pc.pos.y) == 1, "look")
        check(Game.getObjectById(pc.id) == pc, "getObjectById")
        check(pc:spawn(ps) == ERR.BUSY and pc:delete() == ERR.BUSY, "busy in the world")
        local ctrl = pc.room.controller
        check(pc:moveTo(ctrl) == OK, "moveTo")
    elseif Game.time == 4 then
        check(pc.pos.x ~= ps.pos.x or pc.pos.y ~= ps.pos.y, "moved off the power spawn")
        check(M.powerCreeps.Op._move ~= nil, "path kept in Memory.powerCreeps")
        check(M.creeps.Op == nil, "nothing in Memory.creeps")
        check(pc:renew(ps) == OK or pc:renew(ps) == ERR.NOT_IN_RANGE, "renew")
        check(pc:suicide() == OK, "suicide")
    elseif Game.time == 5 then
        check(pc.room == nil and pc.spawnCooldownTime ~= nil, "dead, cooling down")
        check(pc:spawn(ps) == ERR.TIRED, "spawn while cooling down")
        local tombs = ps.room:find(FIND.TOMBSTONES)
        check(#tombs == 1 and tombs[1].creep.name == "Op" and tombs[1].creep.spawning == nil, "tombstone")
        check(pc:rename("Op2") == OK, "rename")
        check(pc:delete() == OK, "delete")
    else
        check(Game.powerCreeps.Op2 ~= nil and Game.powerCreeps.Op2.deleteTime ~= nil, "renamed, deletion pending")
    end
end
`
	vm := NewBotVM("Carol", owner)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for tick := 1; tick <= 6; tick++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", tick, err)
		}
		w.Step()
	}
}
