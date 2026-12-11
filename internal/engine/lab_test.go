package engine

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Labs come 3, 6 and 10 a room at RCL 6, 7 and 8, cost 50,000 and have LAB_HITS, as the
// reference's constants have them.
func TestLabSitesByRCL(t *testing.T) {
	for level, want := range map[int]int{5: 0, 6: 3, 7: 6, 8: 10} {
		w, _, owner := terminalRoom(t, level)
		placed := 0
		for x := 10; x < 22; x++ {
			if _, code := w.CreateConstructionSite(owner, "W1N1", x, 10, StructureLab); code == OK {
				placed++
			}
		}
		if placed != want {
			t.Errorf("RCL %d: %d lab sites, want %d", level, placed, want)
		}
	}
	if ConstructionCost[StructureLab] != 50000 || StructureHitsMax[StructureLab] != 500 {
		t.Errorf("lab cost %d, hits %d; want 50000, 500", ConstructionCost[StructureLab], StructureHitsMax[StructureLab])
	}
	site := &Entity{Type: TypeConstructionSite, User: "u", StructureType: StructureLab}
	if !site.IsObstacle("u") {
		t.Error("a lab site does not block its owner's creeps")
	}
}

// A built lab has LAB_HITS and room for 2,000 energy and 3,000 of any one mineral, as
// creeps/build.js leaves it.
func TestLabBuilt(t *testing.T) {
	w, room, owner := terminalRoom(t, 6)
	lab := newBuiltStructure(w, room, owner, StructureLab, 20, 20)
	if lab.Hits != 500 || lab.StoreCapacity != 5000 || !maps.Equal(lab.StoreCapacityResource, map[string]int{ResourceEnergy: LabEnergyCapacity}) {
		t.Fatalf("built lab: hits %d, capacity %d, per resource %v", lab.Hits, lab.StoreCapacity, lab.StoreCapacityResource)
	}
	if lab.FreeCapacity(ResourceEnergy) != 2000 || lab.FreeCapacity(ResourceHydrogen) != 3000 {
		t.Errorf("empty lab: room for %d energy, %d H; want 2000, 3000", lab.FreeCapacity(ResourceEnergy), lab.FreeCapacity(ResourceHydrogen))
	}
}

// Once a lab holds a mineral it takes no other until that is gone, as creeps/transfer.js and
// withdraw.js leave its capacities.
func TestLabStore(t *testing.T) {
	w, room, owner := terminalRoom(t, 6)
	lab := newBuiltStructure(w, room, owner, StructureLab, 20, 20)
	room.Entities[lab.ID] = lab
	empty := map[string]int{ResourceEnergy: LabEnergyCapacity}
	carrier, err := w.PlaceCreep("Owner", "W1N1", "c", 21, 20, []string{PartCarry, PartCarry, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	carrier.Store[ResourceHydrogen] = 60
	transfer := func(res string) int {
		return w.QueueCreepAction(owner, TransferRequest{ActorID: carrier.ID, TargetID: lab.ID, ResourceType: res})
	}
	if code := transfer(ResourceHydrogen); code != OK {
		t.Fatalf("transfer H: %d", code)
	}
	w.Step()
	if lab.Store[ResourceHydrogen] != 60 || lab.LabMineral() != ResourceHydrogen || lab.StoreCapacity != 0 ||
		lab.StoreCapacityResource[ResourceHydrogen] != LabMineralCapacity {
		t.Fatalf("after H: store %v, capacity %d, per resource %v", lab.Store, lab.StoreCapacity, lab.StoreCapacityResource)
	}
	carrier.Store[ResourceOxygen] = 10
	if code := transfer(ResourceOxygen); code != ErrInvalidTarget {
		t.Errorf("transfer O into a lab holding H: %d, want ERR_INVALID_TARGET", code)
	}
	if code := w.QueueCreepAction(owner, WithdrawRequest{ActorID: carrier.ID, TargetID: lab.ID, ResourceType: ResourceHydrogen}); code != OK {
		t.Fatalf("withdraw H: %d", code)
	}
	w.Step()
	if lab.LabMineral() != "" || lab.StoreCapacity != 5000 || !maps.Equal(lab.StoreCapacityResource, empty) {
		t.Errorf("emptied: store %v, capacity %d, per resource %v", lab.Store, lab.StoreCapacity, lab.StoreCapacityResource)
	}
	if code := transfer(ResourceOxygen); code != OK {
		t.Errorf("transfer O into the emptied lab: %d", code)
	}
}

// A db.json lab imports with its mineral, cooldownTime and capacities, and keeps them through a
// save and load.
func TestLabImportRoundTrip(t *testing.T) {
	terrain := make([]byte, RoomSize*RoomSize)
	for i := range terrain {
		terrain[i] = '0'
	}
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + string(terrain) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 6, "user": "u1"},
			{"_id": "l1", "room": "W9N7", "type": "lab", "x": 20, "y": 20, "user": "u1",
			 "store": {"energy": 400, "UH": 900}, "cooldownTime": 77}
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
		lab := w.GetRoom("W9N7").Entities["l1"]
		if lab == nil || lab.Type != StructureLab || !lab.IsStructure() {
			t.Fatalf("%s: no lab l1", stage)
		}
		if lab.HitsMax != LabHits || lab.Store["UH"] != 900 || lab.CooldownTime != 77 || lab.FreeCapacity("UH") != 2100 ||
			lab.FreeCapacity(ResourceOxygen) != 0 || lab.FreeCapacity(ResourceEnergy) != 1600 {
			t.Errorf("%s: hitsMax %d, store %v, cooldownTime %d, per resource %v", stage, lab.HitsMax, lab.Store, lab.CooldownTime, lab.StoreCapacityResource)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}

// A lab from a db.json saved before stores keeps its energy and its mineral, from mineralType and
// mineralAmount.
func TestLabImportBeforeStores(t *testing.T) {
	terrain := strings.Repeat("0", RoomSize*RoomSize)
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + terrain + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 6, "user": "u1"},
			{"_id": "l1", "room": "W9N7", "type": "lab", "x": 20, "y": 20, "user": "u1",
			 "energy": 400, "energyCapacity": 2000, "mineralType": "UH", "mineralAmount": 900, "mineralCapacity": 3000}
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
	lab := w.GetRoom("W9N7").Entities["l1"]
	if lab == nil || lab.Store[ResourceEnergy] != 400 || lab.Store["UH"] != 900 || lab.LabMineral() != "UH" || lab.FreeCapacity("UH") != 2100 {
		t.Fatalf("lab %+v", lab)
	}
}

// The sandbox places a lab full of energy.
func TestSandboxPlacesLab(t *testing.T) {
	w, room, owner := terminalRoom(t, 6)
	if err := w.SandboxStructure(owner, "W1N1", 20, 20, StructureLab); err != nil {
		t.Fatal(err)
	}
	lab := room.Entities[firstLab(room)]
	if lab == nil || lab.Store[ResourceEnergy] != LabEnergyCapacity || lab.FreeCapacity(ResourceKeanium) != LabMineralCapacity {
		t.Errorf("sandbox lab: %+v", lab)
	}
}

func firstLab(room *Room) string {
	for id, e := range room.Entities {
		if e.Type == StructureLab {
			return id
		}
	}
	return ""
}

// The sandbox loads a lab with a compound in place of its mineral, keeping its energy, empties
// it, and fills or empties its energy; it refuses a resource a lab cannot hold.
func TestSandboxLoadsLab(t *testing.T) {
	w, _, _, labs := labRoom(t, map[string]int{"UH": 900, "energy": 400})
	lab := labs[0]
	if err := w.SandboxLab(lab.ID, "KH"); err != nil {
		t.Fatal(err)
	}
	if lab.Store["KH"] != LabMineralCapacity || lab.Store["UH"] != 0 || lab.Store[ResourceEnergy] != 400 || lab.LabMineral() != "KH" || lab.FreeCapacity("KH") != 0 {
		t.Errorf("loaded KH: %v", lab.Store)
	}
	if err := w.SandboxLab(lab.ID, "energy"); err == nil {
		t.Error("loaded energy as the mineral")
	}
	if err := w.SandboxLab(lab.ID, ""); err != nil || lab.LabMineral() != "" || lab.FreeCapacity("O") != LabMineralCapacity {
		t.Errorf("emptied: %v %v, O fits %d", err, lab.Store, lab.FreeCapacity("O"))
	}
	if err := w.SandboxLabEnergy(lab.ID, true); err != nil || lab.Store[ResourceEnergy] != LabEnergyCapacity {
		t.Errorf("filled energy: %v %v", err, lab.Store)
	}
	if err := w.SandboxLabEnergy(lab.ID, false); err != nil || lab.Store[ResourceEnergy] != 0 {
		t.Errorf("emptied energy: %v %v", err, lab.Store)
	}
}
