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

// powersWorld is W2N2 at RCL 8 for Carol at GPL 3, with a power spawn beside the controller and
// a factory within 3 of it.
func powersWorld(t *testing.T) (*engine.World, string) {
	t.Helper()
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Carol")
	ctrl := room.FindController()
	ctrl.Level = 8
	w.UserPower[owner] = 9000 // GPL 3
	// A power spawn beside the controller, and a factory within 3 of it.
	place := func(typ string, x0, y0, r int) {
		t.Helper()
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if (dx != 0 || dy != 0) && (dx == r || dx == -r || dy == r || dy == -r) {
					if _, err := w.AddFixtureStructure("Carol", "W2N2", typ, x0+dx, y0+dy); err == nil {
						return
					}
				}
			}
		}
		t.Fatalf("no room for a %s", typ)
	}
	place(engine.StructurePowerSpawn, ctrl.X, ctrl.Y, 1)
	var ps *engine.Entity
	for _, e := range room.Entities {
		if e.Type == engine.StructurePowerSpawn {
			ps = e
		}
	}
	place(engine.StructureFactory, ps.X, ps.Y, 2)
	return w, owner
}

// Powers from Lua: POWER_INFO, enableRoom, GENERATE_OPS with its event, and OPERATE_FACTORY
// giving a factory its level and the effect.
func TestPowersAPI(t *testing.T) {
	w, owner := powersWorld(t)
	src := `
local screeps <const> = require("screeps")
local FIND, STRUCTURE, ERR, OK, PWR, INFO = screeps.FIND, screeps.STRUCTURE, screeps.ERR, screeps.OK, screeps.PWR, screeps.POWER_INFO
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local room = Game.rooms.W2N2
    local function mine(typ) return room:find(FIND.MY_STRUCTURES, { filter = function(s) return s.structureType == typ end })[1] end
    local ps, f, ctrl = mine(STRUCTURE.POWER_SPAWN), mine(STRUCTURE.FACTORY), room.controller
    local pc = Game.powerCreeps.Op
    if Game.time == 1 then
        local g, s, o = INFO[PWR.GENERATE_OPS], INFO[PWR.OPERATE_SPAWN], INFO[PWR.OPERATE_OBSERVER]
        check(g.className == "operator" and g.cooldown == 50 and g.level[3] == 7 and g.effect[2] == 2 and g.ops == nil and g.range == nil, "GENERATE_OPS info")
        check(s.ops == 100 and s.range == 3 and s.duration == 1000 and s.effect[4] == 0.35, "OPERATE_SPAWN info")
        check(o.duration[1] == 200 and INFO[PWR.DISRUPT_TERMINAL].ops[5] == 10 and INFO[PWR.REGEN_SOURCE].period == 15, "per-level info")
        check(screeps.RESOURCE.OPS == "ops" and screeps.EVENT.POWER == 11, "OPS, EVENT.POWER")
        check(screeps.PowerCreep.create("Op", screeps.POWER_CLASS.OPERATOR) == OK, "create")
    elseif Game.time == 2 then
        check(pc:upgrade(PWR.GENERATE_OPS) == OK and pc:spawn(ps) == OK, "upgrade, spawn")
    elseif Game.time == 3 then
        check(pc:upgrade(PWR.OPERATE_FACTORY) == OK, "upgrade OPERATE_FACTORY")
        check(ctrl.isPowerEnabled == false and pc:usePower(PWR.GENERATE_OPS) == ERR.INVALID_ARGS, "not enabled")
        check(pc:enableRoom(ps) == ERR.INVALID_TARGET and pc:enableRoom(ctrl) == OK, "enableRoom")
    elseif Game.time == 4 then
        check(ctrl.isPowerEnabled == true, "enabled")
        check(pc:usePower(PWR.OPERATE_SPAWN) == ERR.NO_BODYPART, "not learnt")
        check(pc:usePower(PWR.GENERATE_OPS) == OK, "GENERATE_OPS")
    elseif Game.time == 5 then
        check(pc.store[screeps.RESOURCE.OPS] == 1 and pc.powers[PWR.GENERATE_OPS].cooldown == 49, "an op made")
        local ev = room:getEventLog()
        check(#ev == 1 and ev[1].event == screeps.EVENT.POWER and ev[1].objectId == pc.id and ev[1].data.power == PWR.GENERATE_OPS, "EVENT_POWER")
        check(pc:usePower(PWR.GENERATE_OPS) == ERR.TIRED, "cooling down")
        check(pc:usePower(PWR.OPERATE_FACTORY, f) == ERR.NOT_ENOUGH_RESOURCES, "short of ops")
    elseif Game.time == 6 then
        check(f.level == nil and f.effects == nil, "a factory with no level")
        check(pc:usePower(PWR.OPERATE_FACTORY) == ERR.INVALID_TARGET, "no target")
        check(pc:usePower(PWR.OPERATE_FACTORY, f) == OK, "OPERATE_FACTORY")
    else
        local e = f.effects and f.effects[1]
        check(f.level == 1 and e and e.effect == PWR.OPERATE_FACTORY and e.power == PWR.OPERATE_FACTORY and e.level == 1 and e.ticksRemaining == 999, "operated")
        check(pc.store[screeps.RESOURCE.OPS] == 0, "ops spent")
    end
end
`
	vm := NewBotVM("Carol", owner)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for tick := 1; tick <= 7; tick++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", tick, err)
		}
		w.Step()
		if tick == 5 {
			pcs := w.PowerCreepsOfLocked(owner)
			w.GetEntity(pcs[0].ID).Store[engine.ResourceOps] = 100
		}
	}
}
