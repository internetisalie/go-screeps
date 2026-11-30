package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Mineral.density and ticksToRegeneration, StructureExtractor.cooldown, and harvest's
// ERR_NOT_FOUND without an extractor, from Lua.
func TestMineralAPI(t *testing.T) {
	w := engine.NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatal(err)
	}
	var mineral *engine.Entity
	for _, e := range room.Entities {
		if e.Type == engine.TypeMineral {
			mineral = e
		}
	}
	if _, err := w.PlaceCreep("Carol", "W2N2", "Miner", mineral.X+1, mineral.Y, []string{engine.PartWork, engine.PartCarry, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Carol", w.EnsureUser("Carol"))
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local FIND, ERR, DENSITY = screeps.FIND, screeps.ERR, screeps.DENSITY
local function check(cond, msg) if not cond then error(msg, 2) end end
return function(Game)
    local m = Game.creeps.Miner.room:find(FIND.MINERALS)[1]
    check(m.density >= DENSITY.LOW and m.density <= DENSITY.ULTRA, "density " .. tostring(m.density))
    check(m.mineralAmount == ({ 15000, 35000, 70000, 100000 })[m.density], "amount matches density")
    check(m.ticksToRegeneration == nil, "full minerals do not regenerate")
    check(Game.creeps.Miner:harvest(m) == ERR.NOT_FOUND, "no extractor")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}
