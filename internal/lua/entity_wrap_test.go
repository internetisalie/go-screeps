package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Game objects keep their identity across ticks and are refreshed in place.
// Rooms are rebuilt every tick so per-tick caches stored on them expire.
func TestEntityWrappersPersistAndRefresh(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W2N2", 7)
	if _, err := w.SpawnBot("Carol", "W2N2"); err != nil {
		t.Fatalf("SpawnBot: %v", err)
	}
	uid := w.EnsureUser("Carol")
	var spawn *engine.Entity
	for _, e := range w.Rooms["W2N2"].Entities {
		if e.Type == engine.StructureSpawn {
			spawn = e
		}
	}
	if spawn == nil {
		t.Fatal("no spawn")
	}

	fsys := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(`
local held, heldRoom
return function(Game, Memory)
    local s = Game.spawns["Spawn1"]
    assert(s, "spawn missing")
    local step = Memory.step or 0
    Memory.step = step + 1
    if step == 0 then
        held, heldRoom = s, s.room
        heldRoom.mark = true
        return
    end
    assert(s == held, "spawn wrapper identity changed")
    assert(Game.getObjectById(s.id) == held, "getObjectById returned a different wrapper")
    assert(s.room ~= heldRoom and s.room.mark == nil, "room table survived a tick")
    assert(s.room.name == "W2N2" and s.room.controller, "room fields missing")
    if step == 1 then
        assert(s.store.energy == 123, "energy not refreshed: " .. tostring(s.store.energy))
        assert(s.store.madeup == 5, "added resource missing")
        assert(s.hits == 4000, "hits not refreshed: " .. tostring(s.hits))
    elseif step == 2 then
        assert(s.store.madeup == nil, "removed resource lingered")
        assert(s.store:getUsedCapacity("energy") == 77, "store method lost its entity")
    end
end
`)}}

	vm := NewBotVM("Carol", uid)
	defer vm.Close()
	if err := vm.LoadFS(fsys, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	set := func(store map[string]int, hits int) {
		w.Lock()
		spawn.Store = store
		spawn.Hits = hits
		w.Unlock()
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	set(map[string]int{engine.ResourceEnergy: 123, "madeup": 5}, 4000)
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	set(map[string]int{engine.ResourceEnergy: 77}, 4000)
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("tick 3: %v", err)
	}
}
