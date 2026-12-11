package engine

import (
	"slices"
	"testing"
)

// flowLine is a flow without its room and ends' tiles: kind, resource, end types and amount.
type flowLine struct {
	kind, res, from, to string
	amount              int
}

// flowLines are the world's flows of the last tick, as flowLines, in order.
func flowLines(w *World) []flowLine {
	var out []flowLine
	for _, f := range w.EnergyFlows() {
		out = append(out, flowLine{f.Kind, f.ResourceType(), f.From.Type, f.To.Type, f.Amount})
	}
	return out
}

// A mineral is followed from the mineral to the storage, as energy is: the creep that mined it
// carries where it came from, apart from where it got its energy.
func TestMineralFlows(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	tiles := openTiles(t, room, 2)
	mineral := &Entity{ID: "m1", Type: TypeMineral, Room: room.Name, X: tiles[0][0], Y: tiles[0][1], MineralType: ResourceKeanium, MineralAmount: 1000}
	room.Entities[mineral.ID] = mineral
	ext := newBuiltStructure(w, room, user, StructureExtractor, mineral.X, mineral.Y)
	room.Entities[ext.ID] = ext
	claimTestController(room, user, 6)
	miner := addTestCreep(w, room, user, "miner", mineral.X, mineral.Y, []string{PartWork, PartCarry, PartMove})
	miner.energyFrom = FlowEnd{X: 1, Y: 1, Type: StructureStorage}
	harvest(w, room, miner, mineral)
	store := newBuiltStructure(w, room, user, StructureStorage, tiles[1][0], tiles[1][1])
	room.Entities[store.ID] = store
	miner.X, miner.Y = store.X+1, store.Y
	TransferRequest{ActorID: miner.ID, TargetID: store.ID, ResourceType: ResourceKeanium}.apply(creepContext{w: w, room: room, actor: miner})
	got := flowLines(w)
	want := []flowLine{{FlowHarvest, ResourceKeanium, TypeMineral, TypeCreep, 1}, {FlowMove, ResourceKeanium, TypeMineral, StructureStorage, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("flows %+v, want %+v", got, want)
	}
	if carried(miner, ResourceEnergy).Type != StructureStorage {
		t.Errorf("the mineral replaced where its energy came from: %+v", miner.energyFrom)
	}
}

// A reaction uses each reagent from its lab into the reacting lab and produces the compound
// there; a boost takes the compound and energy from the lab into the creep.
func TestLabFlows(t *testing.T) {
	w, _, owner, labs := labRoom(t, map[string]int{"energy": 100}, map[string]int{"K": 10}, map[string]int{"H": 10})
	w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2))
	w.Step()
	want := []flowLine{{FlowReact, "K", StructureLab, StructureLab, 5}, {FlowReact, "H", StructureLab, StructureLab, 5}, {FlowProduce, "KH", StructureLab, StructureLab, 5}}
	if got := flowLines(w); !slices.Equal(got, want) {
		t.Errorf("reaction flows %+v, want %+v", got, want)
	}
	labs[0].AddStore("KH", 55)
	c := labCreep(t, w, 21, PartCarry, PartMove)
	w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: c.ID})
	w.Step()
	want = []flowLine{{FlowBoost, "KH", StructureLab, TypeCreep, LabBoostMineral}, {FlowBoost, ResourceEnergy, StructureLab, TypeCreep, LabBoostEnergy}}
	if got := flowLines(w); !slices.Equal(got, want) {
		t.Errorf("boost flows %+v, want %+v", got, want)
	}
}

// A send is a send out of the one terminal and a receive into the other, and the sender's fee.
func TestTerminalFlows(t *testing.T) {
	w, a, _ := sendWorld(t)
	w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1000, TargetRoom: "W3N1"})
	w.Step()
	want := []flowLine{
		{FlowSend, ResourceHydrogen, StructureTerminal, StructureTerminal, 1000},
		{FlowReceive, ResourceHydrogen, StructureTerminal, StructureTerminal, 1000},
		{FlowTerminal, ResourceEnergy, StructureTerminal, StructureTerminal, TerminalEnergyCost(1000, 2)},
	}
	if got := flowLines(w); !slices.Equal(got, want) {
		t.Errorf("flows %+v, want %+v", got, want)
	}
	rooms := map[string]string{}
	for _, f := range w.EnergyFlows() {
		rooms[f.Kind] = f.Room
	}
	if rooms[FlowSend] != "W1N1" || rooms[FlowReceive] != "W3N1" {
		t.Errorf("rooms %v, want the send in W1N1 and the receive in W3N1", rooms)
	}
}
