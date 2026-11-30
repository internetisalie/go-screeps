package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// A keeper lair is a structure with ticksToSpawn while a keeper is due, and keepers are
// hostile creeps owned by "Source Keeper".
func TestKeeperLairAPI(t *testing.T) {
	w := engine.NewWorld()
	room, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	me, err := w.PlaceCreep("Scout", "W5N4", "S", 20, 20, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	room.Entities["lair1"] = &engine.Entity{ID: "lair1", Type: engine.StructureKeeperLair, Room: "W5N4", X: 10, Y: 10, NextSpawnTime: w.GameTime + 50}
	room.Entities["lair2"] = &engine.Entity{ID: "lair2", Type: engine.StructureKeeperLair, Room: "W5N4", X: 40, Y: 10}
	k, err := w.PlaceCreep("x", "W5N4", "Keeperlair2", 22, 20, []string{engine.PartAttack})
	if err != nil {
		t.Fatal(err)
	}
	k.User = engine.KeeperUserID

	vm := NewBotVM("Scout", me.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local room = Game.rooms.W5N4
    local lairs = room:find(screeps.FIND.STRUCTURES, { filter = { structureType = screeps.STRUCTURE.KEEPER_LAIR } })
    check(#lairs == 2, "lairs " .. #lairs)
    local due, idle = lairs[1], lairs[2]
    if due.id ~= "lair1" then due, idle = idle, due end
    check(due.ticksToSpawn == 50, "ticksToSpawn " .. tostring(due.ticksToSpawn))
    check(idle.ticksToSpawn == nil, "idle lair has no ticksToSpawn")
    local hostile = room:find(screeps.FIND.HOSTILE_CREEPS)
    check(#hostile == 1 and hostile[1].owner.username == "Source Keeper", "keeper is a hostile Source Keeper")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn: %v", err)
	}
}
