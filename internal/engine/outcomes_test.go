package engine

import "testing"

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
	w, room, user, mineral, creeps := mineralRoom(t, 6)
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

func checkOutput(t *testing.T, w *World, user string, want ColonyOutput) {
	t.Helper()
	got := w.ColonyOutput(user)
	got.EnergyDelivered, got.BuildProgress, got.StructuresCompleted, got.UpgradeProgress, got.CreepsSpawned = 0, 0, 0, 0, 0
	if got != want {
		t.Errorf("%s: %+v, want %+v", user, got, want)
	}
}
