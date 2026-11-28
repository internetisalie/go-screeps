package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// A continued turn must actually perform work. Introducing a hostile must
// return control to Lua before the lease expires, even when the target lives.
func TestTurnContinuationWorksAndWakes(t *testing.T) {
	w := engine.NewWorld()
	r := w.GenerateRoom("W1N1", 2)
	if _, err := w.SpawnBot("Alice", r.Name); err != nil {
		t.Fatal(err)
	}
	uid := w.EnsureUser("Alice")
	ctrl := r.FindController()
	ctrl.Level = 2
	e := &engine.Entity{ID: "worker", Name: "worker", Type: engine.TypeCreep, Room: r.Name, X: ctrl.X, Y: ctrl.Y, User: uid, Hits: 200, HitsMax: 200, Body: []engine.BodyPart{{Type: engine.PartWork, Hits: 100}, {Type: engine.PartCarry, Hits: 100}}, Store: map[string]int{engine.ResourceEnergy: 20}, StoreCapacity: 50}
	r.Entities[e.ID] = e
	vm := NewBotVM("Alice", uid)
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"main.lua": {Data: []byte(`local s=require('screeps'); return {loop=function(g,m) m.calls=(m.calls or 0)+1; s.continueOrders(3); assert(g.creeps.worker:upgradeController(g.rooms.W1N1.controller)==s.OK) end}`)}}, ""); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if i == 2 {
			r.Entities["enemy"] = &engine.Entity{ID: "enemy", Type: engine.TypeCreep, User: "opponent", Room: r.Name, Hits: 100}
		}
		if err := vm.RunTick(w); err != nil {
			t.Fatal(err)
		}
		w.Step()
		if ctrl.Progress != i+1 {
			t.Fatalf("turn %d: progress %d", i, ctrl.Progress)
		}
	}
	if err := vm.DoString(`assert(require('screeps').Memory.calls==2)`); err != nil {
		t.Fatal(err)
	}
}
