package ui

import (
	"slices"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/style"
)

// resFlow is a window flow of res.
func resFlow(kind, res string, from, to engine.FlowEnd, amount int) lua.WindowFlow {
	return lua.WindowFlow{EnergyFlow: engine.EnergyFlow{Kind: kind, Resource: res, From: from, To: to, Amount: amount}, Last: 100}
}

// The picker offers energy first, the base minerals in the game's order, then the rest, from
// what the room holds, lies on its ground and moved in the window.
func TestRoomResources(t *testing.T) {
	objs := []screeps.RoomObject{
		{Type: "storage", Store: map[string]any{"energy": 900.0, "KH": 40.0, "O": 0.0}},
		{Type: "lab", Store: map[string]any{"K": 3000.0}},
		{Type: "resource", Raw: map[string]any{"resourceType": "XGH2O", "amount": 5.0}},
	}
	flows := []lua.WindowFlow{resFlow(engine.FlowSell, "H", engine.FlowEnd{}, engine.FlowEnd{}, 10)}
	if got, want := roomResources(objs, flows), []string{"energy", "H", "K", "KH", "XGH2O"}; !slices.Equal(got, want) {
		t.Errorf("resources %v, want %v", got, want)
	}
}

// A mineral's rings are the stores holding it, a lab's by its mineral capacity; its ledger and
// summary count its flows only.
func TestResourceLedger(t *testing.T) {
	objs := []screeps.RoomObject{
		{Type: "storage", X: 1, Y: 1, Store: map[string]any{"K": 500.0}, Raw: map[string]any{"storeCapacity": 1e6}},
		{Type: "lab", X: 2, Y: 2, Store: map[string]any{"K": 1500.0, "energy": 2000.0}},
		{Type: "lab", X: 3, Y: 3, Store: map[string]any{"energy": 2000.0}},
		{Type: "extension", X: 4, Y: 4, Store: map[string]any{"energy": 50.0}},
		{Type: "terminal", X: 5, Y: 5, Store: map[string]any{"energy": 50.0}},
	}
	fills := resourceFills(objs, "K")
	if len(fills) != 2 || fills[0].Cap != 1e6 || fills[1].Cap != engine.LabMineralCapacity || fills[1].Used != 1500 {
		t.Errorf("fills %+v, want the storage and the K lab", fills)
	}
	if terminal, holding, labs := resourceHeld(objs, "K"); terminal != 0 || holding != 1 || labs != 2 {
		t.Errorf("held: terminal %d, %d of %d labs", terminal, holding, labs)
	}
	lab := engine.FlowEnd{X: 2, Y: 2, Type: engine.StructureLab}
	data := lua.RoomEnergy{Span: 10, Flows: []lua.WindowFlow{
		resFlow(engine.FlowHarvest, "K", engine.FlowEnd{Type: engine.TypeMineral}, lab, 40),
		resFlow(engine.FlowReact, "K", lab, lab, 20),
		resFlow(engine.FlowHarvest, "", engine.FlowEnd{Type: engine.TypeSource}, lab, 500),
	}}
	if got := energySummary(data, "K"); got != "K in 4.0/t · out 2.0/t" {
		t.Errorf("K summary %q", got)
	}
	if got := energySummary(data, engine.ResourceEnergy); got != "in 50.0/t · out 0.0/t" {
		t.Errorf("energy summary %q", got)
	}
	kinds := map[string]bool{}
	for _, r := range ledgerRows("K", style.Default.Energy) {
		kinds[r.kind] = true
	}
	for _, k := range []string{engine.FlowHarvest, engine.FlowBuy, engine.FlowReceive, engine.FlowProduce, engine.FlowReact, engine.FlowSell, engine.FlowSend, engine.FlowBoost} {
		if !kinds[k] {
			t.Errorf("K's ledger has no %s row", k)
		}
	}
}

// A reagent's way into a reaction draws an arrow from its lab to the reacting lab.
func TestReactionArrows(t *testing.T) {
	a, b := engine.FlowEnd{X: 10, Y: 10, Type: engine.StructureLab}, engine.FlowEnd{X: 12, Y: 10, Type: engine.StructureLab}
	flows := []lua.WindowFlow{resFlow(engine.FlowReact, "K", a, b, 50), resFlow(engine.FlowProduce, "KH", b, b, 50)}
	arrows := energyArrows(flowsOfResource(flows, "K"), 10, 100, style.Default.Energy, nil)
	if len(arrows) != 1 || arrows[0].FromX != 10 || arrows[0].ToX != 12 {
		t.Errorf("arrows %+v, want one from the K lab to the reacting lab", arrows)
	}
	if got := flowsOfResource(flows, "KH"); len(got) != 1 || got[0].Kind != engine.FlowProduce {
		t.Errorf("KH flows %+v", got)
	}
}
