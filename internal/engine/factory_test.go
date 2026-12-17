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

// factoryRoom is terminalRoom at RCL 7 with a built factory at 20,20 holding store.
func factoryRoom(t *testing.T, store map[string]int) (*World, *Room, string, *Entity) {
	t.Helper()
	w, room, owner := terminalRoom(t, 7)
	f := newBuiltStructure(w, room, owner, StructureFactory, 20, 20)
	room.Entities[f.ID] = f
	for res, n := range store {
		f.Store[res] = n
	}
	return w, room, owner, f
}

// produce makes a recipe's amount from its components, and the factory cools down for the
// recipe's cooldown from the tick the bot saw (factories/produce.js). A second call the same
// A levelled commodity made counts in LevelledProduced as well as CommoditiesProduced.
func TestFactoryLevelledProduced(t *testing.T) {
	w, _, owner, f := factoryRoom(t, nil)
	w.TrackOutput()
	w.Lock()
	w.noteProduced(w.Rooms[f.Room], f, ResourceComposite, 20)
	w.noteProduced(w.Rooms[f.Room], f, ResourceWire, 5)
	w.Unlock()
	if out := w.ColonyOutput(owner); out.CommoditiesProduced != 25 || out.LevelledProduced != 20 {
		t.Errorf("CommoditiesProduced %d, LevelledProduced %d, want 25 and 20", out.CommoditiesProduced, out.LevelledProduced)
	}
}

// tick replaces the first.
func TestFactoryProduce(t *testing.T) {
	w, _, owner, f := factoryRoom(t, map[string]int{ResourceUtrium: 600, ResourceEnergy: 250})
	w.TrackOutput()
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceBattery}); code != ErrNotEnoughResources {
		t.Fatalf("battery from 250 energy: %d, want ERR_NOT_ENOUGH_RESOURCES", code)
	}
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtrium}); code != ErrNotEnoughResources {
		t.Fatalf("U with no bars: %d", code)
	}
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtriumBar}); code != OK {
		t.Fatalf("utrium_bar: %d", code)
	}
	seen := w.GameTime
	w.Step()
	if f.Store[ResourceUtriumBar] != 100 || f.Store[ResourceUtrium] != 100 || f.Store[ResourceEnergy] != 50 {
		t.Errorf("store after a utrium_bar: %v", f.Store)
	}
	if f.CooldownTime != seen+20 {
		t.Errorf("cooldownTime %d, want %d", f.CooldownTime, seen+20)
	}
	if out := w.ColonyOutput(owner); out.CommoditiesProduced != 100 || out.LevelledProduced != 0 {
		t.Errorf("CommoditiesProduced %d, LevelledProduced %d, want 100 and 0", out.CommoditiesProduced, out.LevelledProduced)
	}
	if f.ActionLog["produce"] == (ActionTarget{}) {
		t.Error("no produce action logged")
	}
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtriumBar}); code != ErrTired {
		t.Errorf("produce while cooling: %d, want ERR_TIRED", code)
	}

	// The last of two calls in a tick is the one that runs.
	w2, _, owner2, f2 := factoryRoom(t, map[string]int{ResourceEnergy: 1000, ResourceOxygen: 500})
	w2.QueueProduce(owner2, ProduceRequest{FactoryID: f2.ID, ResourceType: ResourceBattery})
	w2.QueueProduce(owner2, ProduceRequest{FactoryID: f2.ID, ResourceType: ResourceOxidant})
	w2.Step()
	if f2.Store[ResourceOxidant] != 100 || f2.Store[ResourceBattery] != 0 || f2.Store[ResourceEnergy] != 800 {
		t.Errorf("store after battery then oxidant: %v", f2.Store)
	}
}

// produce's codes in game/structures.js's order.
func TestFactoryProduceCodes(t *testing.T) {
	w, room, owner, f := factoryRoom(t, map[string]int{ResourceUtrium: 500, ResourceEnergy: 200})
	queue := func(res string) int { return w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: res}) }
	if code := w.QueueProduce(w.EnsureUser("Other"), ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtriumBar}); code != ErrNotOwner {
		t.Errorf("another player's factory: %d, want ERR_NOT_OWNER", code)
	}
	if code := queue("gold"); code != ErrInvalidArgs {
		t.Errorf("no such commodity: %d, want ERR_INVALID_ARGS", code)
	}
	if code := queue(ResourceSwitch); code != ErrInvalidTarget {
		t.Errorf("a level-1 commodity at level 0: %d, want ERR_INVALID_TARGET", code)
	}
	f.Level = 1
	f.Store[ResourceWire] = 40
	f.Store[ResourceOxidant] = 95
	f.Store[ResourceUtriumBar] = 35
	f.Store[ResourceEnergy] = 220
	if code := queue(ResourceSwitch); code != ErrBusy {
		t.Errorf("a level-1 commodity at level 1, not operated: %d, want ERR_BUSY", code)
	}
	f.Level = 0
	if code := queue(ResourceUtriumBar); code != OK {
		t.Errorf("utrium_bar: %d, want OK", code)
	}
	// U from a bar takes 300 and makes 500: it fits with 200 free, not with 199.
	f.Store[ResourceUtriumBar] = 100
	f.AddStore(ResourceHydrogen, f.FreeCapacity(ResourceHydrogen)-200)
	if code := queue(ResourceUtrium); code != OK {
		t.Errorf("U that just fits: %d, want OK", code)
	}
	f.Store[ResourceHydrogen]++
	if code := queue(ResourceUtrium); code != ErrFull {
		t.Errorf("U one over: %d, want ERR_FULL", code)
	}
	// No storeCapacity is ERR_FULL, even for a recipe that shrinks the store.
	f.Store[ResourceHydrogen] = 0
	f.StoreCapacity = 0
	if code := queue(ResourceUtriumBar); code != ErrFull {
		t.Errorf("utrium_bar with no capacity: %d, want ERR_FULL", code)
	}
	f.StoreCapacity = FactoryCapacity
	room.FindController().Level = 6
	if code := queue(ResourceUtriumBar); code != ErrRCLNotEnough {
		t.Errorf("at RCL 6: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	f.CooldownTime = w.GameTime + 1
	if code := queue(ResourceUtriumBar); code != ErrTired {
		t.Errorf("cooling: %d, want ERR_TIRED", code)
	}
	lab := newBuiltStructure(w, room, owner, StructureLab, 30, 30)
	room.Entities[lab.ID] = lab
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: lab.ID, ResourceType: ResourceUtriumBar}); code != ErrInvalidTarget {
		t.Errorf("produce on a lab: %d, want ERR_INVALID_TARGET", code)
	}
}

// The processor checks again: components taken out after the call leave nothing made.
func TestFactoryProduceRechecks(t *testing.T) {
	w, _, owner, f := factoryRoom(t, map[string]int{ResourceUtrium: 500, ResourceEnergy: 200})
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtriumBar}); code != OK {
		t.Fatal(code)
	}
	f.Store[ResourceEnergy] = 199
	w.Step()
	if f.Store[ResourceUtriumBar] != 0 || f.Store[ResourceUtrium] != 500 || f.CooldownTime != 0 {
		t.Errorf("made with 199 energy: %v, cooldownTime %d", f.Store, f.CooldownTime)
	}
}
