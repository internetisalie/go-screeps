package lua

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

// Raid.choose prefers the full squad, falls back to the two-member squad, reuses
// a compatible operation and keeps the last one when nothing is affordable.
func TestRaiderSquadChoice(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 42)
	if _, err := w.SpawnBot("Alice", "W1N1"); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Alice", w.EnsureUser("Alice"))
	defer vm.Close()
	raid, err := fs.ReadFile(bots.RaiderFS, "raider/raid.lua")
	if err != nil {
		t.Fatal(err)
	}
	const src = `local raid=require('raid');return function(Game,Memory)
  -- Affordability boundaries: each member within one refill, the squad within two.
  assert(raid.choose(Memory,'W1N2',420,0).medic==1 and raid.choose(Memory,'W1N2',419,0).medic==0)
  assert(raid.choose(Memory,'W1N2',260,0).size==2 and raid.choose(Memory,'W1N2',259,0)==nil)
  local preferred=raid.choose(Memory,'W1N2',550,0)
  assert(preferred.medic==1 and preferred.size==3 and preferred.budgets.medic==300)
  local small=raid.choose(Memory,'W1N2',550,250);assert(small.medic==0 and small.size==2)
  assert(small.budgets.brawler==260 and small.budgets.skirmisher==250 and small.budgets.medic==nil)
  assert(raid.choose(Memory,'W1N2',550,250)==small)
  assert(raid.choose(Memory,'W1N2',550,400)==nil and Memory.raidOperation==small)
 end`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": {Data: []byte(src)}, "bot/raid.lua": {Data: raid}}, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
}
