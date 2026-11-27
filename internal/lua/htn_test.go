package lua

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

func TestRaiderBudgetedOperation(t *testing.T) {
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
  local preferred=raid.choose(Memory,'W1N2',550,0);assert(preferred.medic==1)
  local small=raid.choose(Memory,'W1N2',550,250);assert(small.medic==0 and small.size==2)
  assert(small.steps[1].args.budget==260 and small.steps[2].args.budget==250)
  assert(raid.choose(Memory,'W1N2',550,250)==small)
  assert(raid.choose(Memory,'W1N2',550,400)==nil and Memory.raidOperation==small)
 end`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": {Data: []byte(src)}, "bot/raid.lua": {Data: raid}}, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	if vm.planning.Calls != 3 || vm.planning.Methods != 5 || vm.planning.Units == 0 || vm.planning.BudgetStops != 0 {
		t.Fatalf("stats %+v", vm.planning)
	}
}
