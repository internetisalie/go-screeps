package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// depositVM is Carol in highway room W10N5 with a creep of 5 WORK beside a silicon deposit at
// 20,20 that has given harvested so far, and a VM running src.
func depositVM(t *testing.T, harvested int, src string) (*engine.World, *engine.Entity, *BotVM) {
	t.Helper()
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
	room.Terrain[20*engine.RoomSize+20] = engine.TerrainMaskWall
	d := &engine.Entity{ID: "dep1", Type: engine.TypeDeposit, Room: "W10N5", X: 20, Y: 20, DepositType: "silicon", Harvested: harvested}
	room.Entities[d.ID] = d
	if _, err := w.PlaceCreep("Carol", "W10N5", "Digger", 21, 20, []string{engine.PartWork, engine.PartWork, engine.PartWork, engine.PartWork, engine.PartWork, engine.PartCarry, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Carol", w.EnsureUser("Carol"))
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	return w, d, vm
}

// Deposit's fields as game/deposits.js gives them, FIND.DEPOSITS, LOOK.DEPOSITS and the
// constants, and harvest's codes from game/creeps.js: OK, then ERR_TIRED while it cools down,
// and ERR_NOT_IN_RANGE from 2 away.
func TestDepositAPI(t *testing.T) {
	src := `
local screeps <const> = require("screeps")
local FIND, LOOK, ERR, OK = screeps.FIND, screeps.LOOK, screeps.ERR, screeps.OK
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local c = Game.creeps.Digger
    local d = c.room:find(FIND.DEPOSITS)[1]
    check(FIND.DEPOSITS == 122 and LOOK.DEPOSITS == "deposit", "constants")
    check(screeps.POWER.HARVEST_DEPOSIT == 1 and screeps.DEPOSIT.DECAY_TIME == 50000, "deposit constants")
    check(screeps.DEPOSIT.EXHAUST_MULTIPLY == 0.001 and screeps.DEPOSIT.EXHAUST_POW == 1.2, "exhaust constants")
    check(d ~= nil and d.id == "dep1" and d.depositType == "silicon", "the deposit")
    local looked = c.room:lookForAt(LOOK.DEPOSITS, 20, 20)
    check(#looked == 1 and looked[1].id == "dep1", "lookForAt")
    local seen = false
    for _, l in ipairs(c.room:lookAt(20, 20)) do
        if l.type == "deposit" and l.deposit.id == "dep1" then seen = true end
    end
    check(seen, "lookAt lists the deposit")
    if Game.time == 1 then
        check(d.cooldown == 0 and d.lastCooldown == 4 and d.ticksToDecay == nil, "fresh: " .. d.cooldown .. " " .. d.lastCooldown .. " " .. tostring(d.ticksToDecay))
        check(c:harvest(d) == OK, "harvest")
    elseif Game.time == 2 then
        -- 1000 harvested makes 4 (3.98); 1005 makes 5 (4.005), set at tick 1, so 4 left at 2.
        check(d.cooldown == 4 and d.lastCooldown == 5, "cooling: " .. d.cooldown .. " " .. d.lastCooldown)
        check(d.ticksToDecay == 49999, "ticksToDecay " .. tostring(d.ticksToDecay))
        check(c:harvest(d) == ERR.TIRED, "harvest while cooling")
    end
end
`
	w, d, vm := depositVM(t, 1000, src)
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	w.Step()
	if d.Harvested != 1005 {
		t.Fatalf("harvested %d, want 1005", d.Harvested)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}

// Harvesting a deposit 2 away is ERR_NOT_IN_RANGE, as game/creeps.js checks before the cooldown.
func TestDepositHarvestOutOfRange(t *testing.T) {
	src := `
local screeps <const> = require("screeps")
return function(Game)
    local c = Game.creeps.Digger
    local d = Game.getObjectById("dep1")
    if c:harvest(d) ~= screeps.ERR.NOT_IN_RANGE then error("harvest from 2 away: " .. c:harvest(d)) end
end
`
	w, d, vm := depositVM(t, 0, src)
	d.X = 19
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}
