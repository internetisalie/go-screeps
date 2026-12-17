package engine

import (
	"strconv"
	"testing"
)

// ColonyOutput counts both sides of a deal: units of resources other than energy sold and
// bought, and the credits every deal moved.
func TestColonyOutputMarket(t *testing.T) {
	w, a, b := marketWorld(t)
	w.TrackOutput()
	o := listedSell(t, w, a)
	if code := w.QueueDeal(b.User, o.ID, 300, "W3N1"); code != OK {
		t.Fatalf("deal: %d", code)
	}
	w.Step()
	checkOutput(t, w, a.User, ColonyOutput{MineralsSold: 300, MarketVolume: 450_000})
	checkOutput(t, w, b.User, ColonyOutput{MineralsBought: 300, MarketVolume: 450_000})

	if code := w.QueueCreateOrder(a.User, OrderSell, ResourceEnergy, 1000, 100, "W1N1"); code != OK {
		t.Fatalf("createOrder: %d", code)
	}
	w.Step()
	w.Step()
	b.CooldownTime = 0
	for _, e := range w.UserOrders(a.User) {
		if e.ResourceType == ResourceEnergy {
			if code := w.QueueDeal(b.User, e.ID, 100, "W3N1"); code != OK {
				t.Fatalf("energy deal: %d", code)
			}
		}
	}
	w.Step()
	checkOutput(t, w, a.User, ColonyOutput{MineralsSold: 300, MarketVolume: 550_000})
	checkOutput(t, w, b.User, ColonyOutput{MineralsBought: 300, MarketVolume: 550_000})
}

// ColonyOutput counts the mineral every harvest takes.
func TestColonyOutputMineralsExtracted(t *testing.T) {
	w, room, user, mineral, creeps := mineralRoom(t)
	w.TrackOutput()
	room.Entities["ext1"] = &Entity{ID: "ext1", Type: StructureExtractor, Room: room.Name, X: mineral.X, Y: mineral.Y, User: user, Hits: 500, HitsMax: 500}
	for _, c := range creeps {
		if code := harvestCode(w, user, c, mineral); code != OK {
			t.Fatalf("harvest: %d", code)
		}
	}
	w.Step()
	checkOutput(t, w, user, ColonyOutput{MineralsExtracted: 2 * 2 * HarvestMineralPower})
}

// ColonyOutput counts the units each reaction makes and the parts each boost boosts, for the
// labs' owner.
func TestColonyOutputLabs(t *testing.T) {
	w, _, owner, labs := labRoom(t, nil, map[string]int{"H": 10}, map[string]int{"O": 12})
	w.TrackOutput()
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Fatalf("runReaction: %d", code)
	}
	w.Step()
	checkOutput(t, w, owner, ColonyOutput{CompoundsReacted: LabReactionAmount})

	w, _, owner, labs = labRoom(t, map[string]int{"KH": 70, "energy": 1000})
	w.TrackOutput()
	c := labCreep(t, w, 21, PartCarry, PartCarry, PartCarry, PartMove)
	if code := w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: c.ID}); code != OK {
		t.Fatalf("boostCreep: %d", code)
	}
	w.Step()
	checkOutput(t, w, owner, ColonyOutput{PartsBoosted: 2})
}

func checkOutput(t *testing.T, w *World, user string, want ColonyOutput) {
	t.Helper()
	got := w.ColonyOutput(user)
	got.EnergyDelivered, got.BuildProgress, got.StructuresCompleted, got.UpgradeProgress, got.CreepsSpawned = 0, 0, 0, 0, 0
	if got != want {
		t.Errorf("%s: %+v, want %+v", user, got, want)
	}
}

// UserStock adds up what a user holds in every structure and creep it owns, and nobody
// else's: an unowned container does not count.
func TestUserStock(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	tiles := openTiles(t, room, 2)
	before := w.UserStock(user)[ResourceEnergy]
	if err := w.SandboxStructure(user, room.Name, tiles[0][0], tiles[0][1], StructureStorage); err != nil {
		t.Fatal(err)
	}
	if err := w.SandboxStructure(user, room.Name, tiles[1][0], tiles[1][1], StructureContainer); err != nil {
		t.Fatal(err)
	}
	for _, e := range room.Entities {
		if e.Type == StructureStorage || e.Type == StructureContainer {
			e.Store[ResourceOxygen] += 7
		}
	}
	got := w.UserStock(user)
	if got[ResourceOxygen] != 7 || got[ResourceEnergy] != before+StorageCapacity || len(w.UserStock("nobody")) != 0 {
		t.Errorf("stock %v", got)
	}
}

// TransactionsSince keeps the transactions at or after the tick, oldest first.
func TestTransactionsSince(t *testing.T) {
	w := NewWorld()
	for i := range 5 {
		w.Transactions = append(w.Transactions, Transaction{ID: strconv.Itoa(i), Time: int64(10 * i)})
	}
	got := w.TransactionsSince(20)
	if len(got) != 3 || got[0].ID != "2" || got[2].ID != "4" || len(w.TransactionsSince(100)) != 0 {
		t.Errorf("since 20: %+v", got)
	}
}

// ColonyOutput counts what each deposit harvest takes, and nothing from a deposit cooling down.
func TestColonyOutputDepositsHarvested(t *testing.T) {
	w, d, c, user := depositRoom(t, 1000, 5)
	w.TrackOutput()
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest")
	w.Step()
	checkOutput(t, w, user, ColonyOutput{DepositsHarvested: 5})
	w.Lock()
	w.GameTime++
	harvest(w, w.Rooms["W10N5"], c, d)
	w.Unlock()
	checkOutput(t, w, user, ColonyOutput{DepositsHarvested: 5})
}

// The deposit commodities are the products made, at some step, from a deposit resource; a sale
// of one counts in CommoditiesSold as well as MineralsSold, and of a levelled one in LevelledSold.
func TestDepositCommodities(t *testing.T) {
	for res, want := range map[string]bool{
		ResourceWire: true, ResourceCell: true, ResourceAlloy: true, ResourceCondensate: true,
		ResourceSwitch: true, ResourceDevice: true,
		ResourceSilicon: false, ResourceUtriumBar: false, ResourceUtrium: false, ResourceComposite: false,
		ResourceBattery: false, ResourceEnergy: false,
	} {
		if IsDepositCommodity(res) != want {
			t.Errorf("IsDepositCommodity(%s) = %v, want %v", res, !want, want)
		}
	}
	w := NewWorld()
	user := w.EnsureUser("seller")
	w.TrackOutput()
	w.noteTrade(user, ResourceWire, 20, 1000, true)
	w.noteTrade(user, ResourceUtriumBar, 100, 1000, true)
	w.noteTrade(user, ResourceWire, 5, 100, false)
	w.noteTrade(user, ResourceSwitch, 3, 100, true)
	w.noteTrade(user, ResourceComposite, 7, 100, true)
	checkOutput(t, w, user, ColonyOutput{MineralsSold: 130, MineralsBought: 5, CommoditiesSold: 23, LevelledSold: 3, MarketVolume: 2300})
}
