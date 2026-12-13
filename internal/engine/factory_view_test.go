package engine

import "testing"

// A factory counts what it has made of its product since it began it, starting again on a new
// one, and the snapshot carries it with the product, its cooldown and the cooldown left.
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
	if f.LabProduct != ResourceUtriumBar || f.Produced != 200 {
		t.Errorf("after two runs: %s, %d made; want utrium_bar, 200", f.LabProduct, f.Produced)
	}
	raw := w.Snapshot(room.Name)
	var obj map[string]any
	for _, o := range raw.Objects {
		if o.ID == f.ID {
			obj = o.Raw
		}
	}
	left := float64(f.CooldownTime - w.GameTime)
	if obj["product"] != ResourceUtriumBar || obj["produced"] != 200.0 || obj["productCooldown"] != 20.0 || obj["cooldown"] != left {
		t.Errorf("snapshot product %v, produced %v, productCooldown %v, cooldown %v (want %v)", obj["product"], obj["produced"], obj["productCooldown"], obj["cooldown"], left)
	}
	produce(ResourceOxidant)
	if f.LabProduct != ResourceOxidant || f.Produced != 100 {
		t.Errorf("a new product: %s, %d made; want oxidant, 100", f.LabProduct, f.Produced)
	}

	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if g := w2.GetRoom(room.Name).Entities[f.ID]; g.Produced != 100 {
		t.Errorf("saved and loaded: %d made, want 100", g.Produced)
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
