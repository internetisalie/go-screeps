package engine

import (
	"maps"
	"testing"
)

// A factory counts what it has made of each product since it was built, and the snapshot carries
// its last product, what it has made of it, its cooldown and the cooldown left.
func TestFactoryProducedSnapshot(t *testing.T) {
	w, room, owner, f := factoryRoom(t, map[string]int{ResourceUtrium: 1500, ResourceEnergy: 1000, ResourceOxygen: 500})
	produce := func(res string) {
		t.Helper()
		f.CooldownTime = 0
		if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: res}); code != OK {
			t.Fatalf("%s: %d", res, code)
		}
		w.Step()
	}
	produce(ResourceUtriumBar)
	produce(ResourceUtriumBar)
	if f.LabProduct != ResourceUtriumBar || f.Made[ResourceUtriumBar] != 200 || f.Used[ResourceUtrium] != 1000 || f.Used[ResourceEnergy] != 400 {
		t.Errorf("after two runs: %s, made %v, used %v; want 200 utrium_bar from 1000 U and 400 energy", f.LabProduct, f.Made, f.Used)
	}
	raw := w.Snapshot(room.Name)
	var obj map[string]any
	for _, o := range raw.Objects {
		if o.ID == f.ID {
			obj = o.Raw
		}
	}
	left := float64(f.CooldownTime - w.GameTime)
	if obj["product"] != ResourceUtriumBar || obj["made"] != 200.0 || obj["productCooldown"] != 20.0 || obj["cooldown"] != left {
		t.Errorf("snapshot product %v, made %v, productCooldown %v, cooldown %v (want %v)", obj["product"], obj["made"], obj["productCooldown"], obj["cooldown"], left)
	}
	produce(ResourceOxidant)
	if f.LabProduct != ResourceOxidant || f.Made[ResourceOxidant] != 100 || f.Made[ResourceUtriumBar] != 200 {
		t.Errorf("a new product: %s, made %v; want 100 oxidant beside the 200 utrium_bar", f.LabProduct, f.Made)
	}

	checkCountersSaved(t, w, room, f)
}

// checkCountersSaved checks a saved and loaded world keeps the factory's counters.
func checkCountersSaved(t *testing.T, w *World, room *Room, f *Entity) {
	t.Helper()
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if g := w2.GetRoom(room.Name).Entities[f.ID]; !maps.Equal(g.Made, f.Made) || !maps.Equal(g.Used, f.Used) {
		t.Errorf("saved and loaded: made %v, used %v; want %v, %v", g.Made, g.Used, f.Made, f.Used)
	}
}

// A deposit's snapshot carries its cooldown left with its last, and the sandbox places a fresh
// one of the highway's type.
func TestDepositSnapshotAndSandbox(t *testing.T) {
	w := NewWorld()
	room := &Room{Name: "W10N5", Entities: map[string]*Entity{}}
	w.Rooms[room.Name] = room
	id, err := w.SandboxDeposit(room.Name, 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	d := room.Entities[id]
	if d.DepositType != RoomDepositType(room.Name) || d.Harvested != 0 || d.DecayTime != w.GameTime+DepositDecayTime {
		t.Errorf("sandbox deposit %+v", d)
	}
	d.Harvested, d.CooldownTime = 900, w.GameTime+7
	var raw map[string]any
	for _, o := range w.Snapshot(room.Name).Objects {
		if o.ID == id {
			raw = o.Raw
		}
	}
	if raw["cooldown"] != 7.0 || raw["lastCooldown"] != float64(DepositCooldown(900)) {
		t.Errorf("snapshot cooldown %v, lastCooldown %v", raw["cooldown"], raw["lastCooldown"])
	}
	if _, err := w.SandboxDeposit("W9N7", 20, 20); err == nil {
		t.Error("a deposit placed in a room that is not a highway")
	}
}
