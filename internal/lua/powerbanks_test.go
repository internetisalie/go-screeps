package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// StructurePowerBank as structures.js gives it: power, ticksToDecay from its decay time, never
// my, owned by "Power Bank"; found with the structures; the constants; withdraw refused with
// ERR_INVALID_TARGET and attack taken.
func TestPowerBankAPI(t *testing.T) {
	src := `
local screeps <const> = require("screeps")
local FIND, ERR, OK = screeps.FIND, screeps.ERR, screeps.OK
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local c = Game.creeps.Raider
    local b = Game.getObjectById(BANK)
    check(b ~= nil and b.structureType == screeps.STRUCTURE.POWER_BANK and b.structureType == "powerBank", "the bank")
    check(b.power == 1234 and b.store.power == 1234 and b.store[screeps.RESOURCE.POWER] == 1234, "power " .. tostring(b.power))
    check(b.hits == 5000 and b.hitsMax == 2000000, "hits " .. b.hits .. "/" .. b.hitsMax)
    check(b.ticksToDecay == 4000 - Game.time, "ticksToDecay " .. tostring(b.ticksToDecay))
    check(b.my == false and b.owner ~= nil and b.owner.username == "Power Bank", "owner")
    local found = false
    for _, s in ipairs(c.room:find(FIND.STRUCTURES)) do
        if s.id == b.id then found = true end
    end
    check(found, "FIND.STRUCTURES lists the bank")
    local P = screeps.POWER_BANK
    check(P.HITS == 2000000 and P.CAPACITY_MAX == 5000 and P.CAPACITY_MIN == 500 and P.CAPACITY_CRIT == 0.3, "capacity constants")
    check(P.DECAY == 5000 and P.HIT_BACK == 0.5 and P.RESPAWN_TIME == 50000, "time constants")
    check(screeps.RESOURCE.POWER == "power", "RESOURCE.POWER")
    check(c:withdraw(b, "power") == ERR.INVALID_TARGET, "withdraw: " .. c:withdraw(b, "power"))
    check(c:attack(b) == OK, "attack")
end
`
	w := engine.NewWorld()
	w.HighwayRooms = true
	room := w.GenerateRoom("W10N5", 7)
	for id, e := range room.Entities {
		if e.X >= 18 && e.X <= 22 && e.Y >= 18 && e.Y <= 22 {
			delete(room.Entities, id)
		}
	}
	for x := 18; x <= 22; x++ {
		for y := 18; y <= 22; y++ {
			room.Terrain[y*engine.RoomSize+x] = engine.TerrainMaskPlain
		}
	}
	id, err := w.AddFixturePowerBank("W10N5", 20, 20, 1234, 5000)
	if err != nil {
		t.Fatal(err)
	}
	room.Entities[id].DecayTime = 4000
	if _, err := w.PlaceCreep("Carol", "W10N5", "Raider", 21, 20, []string{engine.PartAttack, engine.PartCarry, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Carol", w.EnsureUser("Carol"))
	t.Cleanup(vm.Close)
	src = "local BANK <const> = \"" + id + "\"\n" + src
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	w.Step()
	if b := room.Entities[id]; b == nil || b.Hits != 5000-30 {
		t.Fatalf("bank after the attack: %+v", b)
	}
}
