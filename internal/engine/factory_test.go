package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// A factory can be placed from RCL 7, one per room, for 100,000 energy, as
// CONTROLLER_STRUCTURES and CONSTRUCTION_COST have it, and its site blocks its owner's creeps.
func TestFactorySiteNeedsRCL7(t *testing.T) {
	w, _, owner := terminalRoom(t, 6)
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureFactory); code != ErrRCLNotEnough {
		t.Errorf("factory site at RCL 6: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	w.GetRoom("W1N1").FindController().Level = 7
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureFactory); code != OK {
		t.Errorf("factory site at RCL 7: %d, want OK", code)
	}
	if _, code := w.CreateConstructionSite(owner, "W1N1", 22, 20, StructureFactory); code != ErrRCLNotEnough {
		t.Errorf("second factory site at RCL 7: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	if ControllerStructures[StructureFactory][8] != 1 || ConstructionCost[StructureFactory] != 100000 {
		t.Errorf("factories at RCL 8 %d, cost %d; want 1, 100000", ControllerStructures[StructureFactory][8], ConstructionCost[StructureFactory])
	}
	site := &Entity{Type: TypeConstructionSite, User: owner, StructureType: StructureFactory}
	if !site.IsObstacle(owner) {
		t.Error("its owner's factory site does not block its creeps")
	}
}

// A built factory has FACTORY_HITS and holds FACTORY_CAPACITY of anything while its owner holds
// the room at RCL 7+ (factories/tick.js); below that it keeps what it has and takes nothing.
func TestFactoryStore(t *testing.T) {
	w, room, owner := terminalRoom(t, 7)
	f := newBuiltStructure(w, room, owner, StructureFactory, 20, 20)
	room.Entities[f.ID] = f
	if f.Hits != 1000 || f.HitsMax != 1000 || f.StoreCapacity != 50000 || f.Level != 0 || !f.IsStructure() {
		t.Fatalf("built factory: hits %d/%d, capacity %d, level %d", f.Hits, f.HitsMax, f.StoreCapacity, f.Level)
	}
	if cost := npcCostMatrix(room, "", NPCPathOpts{}).Get(20, 20); cost != 255 {
		t.Errorf("an NPC path costs the factory's tile %d, want 255", cost)
	}
	if !f.IsObstacle(owner) {
		t.Error("the factory does not block creeps")
	}
	f.AddStore(ResourceEnergy, 30000)
	f.AddStore("silicon", 15000)
	if got := f.FreeCapacity(ResourceUtrium); got != 5000 {
		t.Errorf("free for U with 45,000 in: %d, want 5000", got)
	}
	ctrl := room.FindController()
	ctrl.Level = 6
	w.Step()
	if f.StoreCapacity != 0 || f.Store["silicon"] != 15000 {
		t.Errorf("at RCL 6: capacity %d, silicon %d; want 0, 15000 kept", f.StoreCapacity, f.Store["silicon"])
	}
	ctrl.Level = 7
	w.Step()
	if f.StoreCapacity != FactoryCapacity {
		t.Errorf("back at RCL 7: capacity %d, want %d", f.StoreCapacity, FactoryCapacity)
	}
}

// A db.json factory imports with its store, level and cooldownTime, and all survive a save and load.
func TestFactoryImportRoundTrip(t *testing.T) {
	terrain := make([]byte, RoomSize*RoomSize)
	for i := range terrain {
		terrain[i] = '0'
	}
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + string(terrain) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 8, "user": "u1"},
			{"_id": "f1", "room": "W9N7", "type": "factory", "x": 20, "y": 20, "user": "u1", "level": 2,
			 "store": {"energy": 5000, "metal": 700}, "cooldownTime": 1234}
		]}
	]}`
	path := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(path, []byte(db), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorld()
	if err := w.ImportFullDBJSON(path); err != nil {
		t.Fatal(err)
	}
	check := func(stage string, w *World) {
		t.Helper()
		f := w.GetRoom("W9N7").Entities["f1"]
		if f == nil || f.Type != StructureFactory {
			t.Fatalf("%s: no factory f1", stage)
		}
		if f.HitsMax != FactoryHits || f.StoreCapacity != FactoryCapacity || f.Store["metal"] != 700 ||
			f.Store[ResourceEnergy] != 5000 || f.CooldownTime != 1234 || f.Level != 2 {
			t.Errorf("%s: hitsMax %d, capacity %d, store %v, cooldownTime %d, level %d", stage, f.HitsMax, f.StoreCapacity, f.Store, f.CooldownTime, f.Level)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}
