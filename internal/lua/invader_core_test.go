package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Ruins (game/ruins.js), RoomObject.effects (rooms.js) and StructureInvaderCore
// (structures.js) as a bot sees them.
func TestRuinEffectsCoreAPI(t *testing.T) {
	w := engine.NewWorld()
	room, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	me, err := w.PlaceCreep("Scout", "W5N4", "S", 20, 20, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	me.Body[0].Boost = "XZHO2"
	now := w.GameTime
	core := &engine.Entity{
		ID: "core", Type: engine.StructureInvaderCore, Room: "W5N4", X: 10, Y: 10, User: engine.InvaderUserID,
		Hits: engine.InvaderCoreHits, HitsMax: engine.InvaderCoreHits, Level: 2, Core: &engine.CoreInfo{DeployTime: now + 40},
	}
	core.SetEffect(engine.EffectInvulnerability, now+40, 5000)
	core.SetEffect(engine.EffectCollapseTimer, now, 75000) // run out: not listed
	core.SpawningInfo = &engine.SpawningInfo{Name: "defender0", NeedTime: 180, SpawnTime: now + 30}
	room.Entities[core.ID] = core
	room.Entities["pub"] = &engine.Entity{ID: "pub", Type: engine.StructureRampart, Room: "W5N4", X: 12, Y: 10, User: engine.InvaderUserID, Hits: 1, HitsMax: 1, IsPublic: true}
	room.Entities["shut"] = &engine.Entity{ID: "shut", Type: engine.StructureRampart, Room: "W5N4", X: 13, Y: 10, User: engine.InvaderUserID, Hits: 1, HitsMax: 1}
	room.Entities["ruin1"] = &engine.Entity{
		ID: "ruin1", Type: engine.TypeRuin, Room: "W5N4", X: 21, Y: 20, User: me.User,
		Ruin:        &engine.RuinInfo{ID: "sp1", Type: engine.StructureSpawn, HitsMax: 5000, User: me.User},
		DestroyTime: now - 10, DecayTime: now + 490, Store: map[string]int{engine.ResourceEnergy: 120},
	}
	room.Entities["ruin2"] = &engine.Entity{ID: "ruin2", Type: engine.TypeRuin, Room: "W5N4", X: 30, Y: 30, DecayTime: now + 5}
	w.SetNPCController(engine.InvaderUserID, nil) // names user 2 "Invader"

	vm := NewBotVM("Scout", me.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local room = Game.rooms.W5N4
    local ruins = room:find(screeps.FIND.RUINS)
    check(#ruins == 2, "ruins " .. #ruins)
    local r, empty = ruins[1], ruins[2]
    if r.id ~= "ruin1" then r, empty = empty, r end
    check(empty.store ~= nil and empty.store:getUsedCapacity() == 0, "an empty ruin has a store")
    check(r.id == "ruin1" and r.destroyTime == Game.time - 10 and r.ticksToDecay == 490, "ruin fields")
    check(r.my == nil and r.owner == nil, "a ruin has no owner")
    check(r.store:getUsedCapacity(screeps.RESOURCE.ENERGY) == 120, "ruin store")
    check(r.structure.id == "sp1" and r.structure.structureType == screeps.STRUCTURE.SPAWN, "ruin structure")
    check(r.structure.hits == 0 and r.structure.hitsMax == 5000, "ruin structure hits")
    check(r.structure.my == true and r.structure.owner.username == "Scout", "ruin structure owner")
    local looked = room:lookForAt(screeps.LOOK.RUINS, 21, 20)
    check(#looked == 1 and looked[1].id == "ruin1", "LOOK.RUINS")

    local cores = room:find(screeps.FIND.HOSTILE_STRUCTURES, { filter = function(s) return s.structureType == screeps.STRUCTURE.INVADER_CORE end })
    check(#cores == 1, "cores " .. #cores)
    local c = cores[1]
    check(c.level == 2 and c.ticksToDeploy == 40 and c.hits == screeps.CONST.INVADER_CORE_HITS, "core fields")
    check(#c.effects == 1, "effects " .. #c.effects)
    check(c.effects[1].effect == screeps.EFFECT.INVULNERABILITY and c.effects[1].ticksRemaining == 40, "effect")
    check(Game.creeps.S.effects == nil, "a creep with no effects has none")
    check(c.spawning ~= nil and c.spawning.name == "defender0" and c.spawning.needTime == 180 and c.spawning.remainingTime == 30, "core spawning")
    check(Game.getObjectById("pub").isPublic == true and Game.getObjectById("shut").isPublic == false, "isPublic")
    check(screeps.RESOURCE.UTRIUM_BAR == "utrium_bar" and screeps.RESOURCE.GHODIUM_MELT == "ghodium_melt", "bars")
    check(screeps.RESOURCE.ESSENCE == "essence" and screeps.RESOURCE.SILICON == "silicon", "commodities")
    check(Game.creeps.S.body[1].boost == "XZHO2", "creep body boost")
    check(screeps.BOOSTS.attack.XUH2O.attack == 4 and screeps.BOOSTS.tough.XGHO2.damage == 0.3, "BOOSTS table")
    check(screeps.BOOSTS.work.XLH2O.repair == 2 and screeps.BOOSTS.move.XZHO2.fatigue == 4, "BOOSTS work/move")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn: %v", err)
	}
}
