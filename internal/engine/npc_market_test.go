package engine

import (
	"math"
	"testing"
)

// npcOrders is the NPC orders, active or not, by ID.
func npcOrders(w *World) []Order { return w.UserOrders("") }

func npcOrder(t *testing.T, w *World, typ, res string) Order {
	t.Helper()
	o, ok := w.OrderByID("", npcOrderID(typ, res))
	if !ok {
		t.Fatalf("no NPC %s order for %s", typ, res)
	}
	return o
}

// NPCs buy every resource but energy and sell the base minerals, from the crossroads nearest
// the world's rooms, at prices between their margins and drift.
func TestNPCOrders(t *testing.T) {
	w, _, _ := marketWorld(t)
	w.Step()
	want := npcCoverage(t)
	orders := npcOrders(w)
	if len(orders) != want {
		t.Fatalf("%d NPC orders, want %d", len(orders), want)
	}
	for _, o := range orders {
		checkNPCOrder(t, o)
		if want := max(1, ToMillicredits(npcBasePrice[o.ResourceType]*map[string]float64{OrderBuy: NPCBuyMargin, OrderSell: NPCSellMargin}[o.Type]*NPCPriceFactor(o.ResourceType, w.GameTime-1))); o.Price != want {
			t.Errorf("%s: price %d, want %d", o.ID, o.Price, want)
		}
	}
	before := npcOrder(t, w, OrderBuy, ResourceHydrogen).Price
	w.GameTime += MarketDayTicks / 2
	w.Step()
	if got := npcOrder(t, w, OrderBuy, ResourceHydrogen).Price; got == before || got != npcPrice(ResourceHydrogen, OrderBuy, w.GameTime-1) {
		t.Errorf("half a day on: price %d (was %d), want %d", got, before, npcPrice(ResourceHydrogen, OrderBuy, w.GameTime-1))
	}
	if b, s := npcOrder(t, w, OrderBuy, ResourceCatalyst), npcOrder(t, w, OrderSell, ResourceCatalyst); b.Price >= s.Price {
		t.Errorf("NPCs buy X at %d and sell at %d", b.Price, s.Price)
	}
	if npcAmount(ResourceHydrogen) != 20000 || npcAmount(ResourceCatalyst) != 6667 || npcAmount(ResourceEssence) != npcMinAmount {
		t.Errorf("amounts: H %d, X %d, essence %d", npcAmount(ResourceHydrogen), npcAmount(ResourceCatalyst), npcAmount(ResourceEssence))
	}
}

// The same world at the same tick gives the same NPC orders; prices drift over market days
// without jumping.
func TestNPCOrdersDeterministic(t *testing.T) {
	w1, _, _ := marketWorld(t)
	w2, _, _ := marketWorld(t)
	for range 3 {
		w1.Step()
		w2.Step()
	}
	o1, o2 := npcOrders(w1), npcOrders(w2)
	if len(o1) != len(o2) {
		t.Fatalf("%d and %d orders", len(o1), len(o2))
	}
	for i := range o1 {
		if o1[i] != o2[i] {
			t.Errorf("%+v != %+v", o1[i], o2[i])
		}
	}
	day := int64(MarketDayTicks)
	if d := math.Abs(NPCPriceFactor(ResourceHydrogen, 2*day) - NPCPriceFactor(ResourceHydrogen, 2*day-1)); d > 1e-3 {
		t.Errorf("price factor jumps %v at a day boundary", d)
	}
	moved := false
	for d := range int64(10) {
		f := NPCPriceFactor(ResourceHydrogen, d*day)
		if f < 1-NPCPriceDrift || f > 1+NPCPriceDrift {
			t.Errorf("day %d: factor %v outside the drift", d, f)
		}
		moved = moved || f != NPCPriceFactor(ResourceHydrogen, 0)
	}
	if !moved || NPCPriceFactor(ResourceHydrogen, 0) == NPCPriceFactor(ResourceOxygen, 0) {
		t.Error("prices do not drift by day and resource")
	}
}

// A player sells to an NPC buy order and buys from an NPC sell order; the NPC side neither
// runs short nor fills up, and the orders refill every NPCRefillTicks.
func TestNPCDeals(t *testing.T) {
	w, a, _ := marketWorld(t)
	w.GameTime = 3*NPCRefillTicks - 5
	w.Step()
	buy, sell := npcOrder(t, w, OrderBuy, ResourceHydrogen), npcOrder(t, w, OrderSell, ResourceOxygen)
	credits := w.Credits(a.User)
	if code := w.QueueDeal(a.User, buy.ID, 1000, "W1N1"); code != OK {
		t.Fatalf("sell to the NPC: %d", code)
	}
	w.Step()
	gain := 1000 * buy.Price
	if a.Store[ResourceHydrogen] != 4000 || w.Credits(a.User) != credits+gain {
		t.Errorf("after selling 1,000 H: %d H, credits %d; want 4000, %d", a.Store[ResourceHydrogen], w.Credits(a.User), credits+gain)
	}
	if got, want := a.Store[ResourceEnergy], 10000-TerminalEnergyCost(1000, 1); got != want {
		t.Errorf("energy %d, want %d (W1N1 to W0N0)", got, want)
	}
	if o := npcOrder(t, w, OrderBuy, ResourceHydrogen); o.RemainingAmount != buy.RemainingAmount-1000 || o.Amount != o.RemainingAmount {
		t.Errorf("NPC buy order remaining %d, amount %d; want %d for both", o.RemainingAmount, o.Amount, buy.RemainingAmount-1000)
	}
	if h := w.MarketHistory(ResourceHydrogen); len(h) != 1 || h[0].Volume != 1000 {
		t.Errorf("a sale to an NPC is history: %+v", h)
	}
	a.CooldownTime = 0
	credits = w.Credits(a.User)
	sell = npcOrder(t, w, OrderSell, ResourceOxygen) // a deal pays the price the bot saw
	w.QueueDeal(a.User, sell.ID, 200, "W1N1")
	w.Step()
	if a.Store[ResourceOxygen] != 200 || w.Credits(a.User) != credits-200*sell.Price {
		t.Errorf("after buying 200 O: %d O, credits %d; want 200, %d", a.Store[ResourceOxygen], w.Credits(a.User), credits-200*sell.Price)
	}
	for w.GameTime-1 < 3*NPCRefillTicks {
		w.Step()
	}
	if o := npcOrder(t, w, OrderBuy, ResourceHydrogen); o.RemainingAmount != npcAmount(ResourceHydrogen) {
		t.Errorf("after a refill: remaining %d, want %d", o.RemainingAmount, npcAmount(ResourceHydrogen))
	}
}

// npcCoverage checks NPCs price every resource but energy, and returns how many orders they
// place.
func npcCoverage(t *testing.T) int {
	t.Helper()
	n := 0
	for _, res := range ResourceConstants {
		_, priced := npcBasePrice[res]
		if priced != (res != ResourceEnergy) {
			t.Errorf("%s: NPC price %v", res, priced)
		}
		if res == ResourceEnergy {
			continue
		}
		n++
		if npcSells[res] {
			n++
		}
	}
	return n
}

// checkNPCOrder checks o is active in W0N0 at its full amount, priced within its margin and
// drift.
func checkNPCOrder(t *testing.T, o Order) {
	t.Helper()
	margin := NPCBuyMargin
	if o.Type == OrderSell {
		margin = NPCSellMargin
	}
	base := npcBasePrice[o.ResourceType] * 1000 * margin
	lo, hi := math.Floor(base*(1-NPCPriceDrift)), math.Ceil(base*(1+NPCPriceDrift))
	if !o.Active || o.RoomName != "W0N0" || float64(o.Price) < lo || float64(o.Price) > hi || o.Amount != npcAmount(o.ResourceType) {
		t.Errorf("NPC order %+v: want active in W0N0, price in [%v, %v], amount %d", o, lo, hi, npcAmount(o.ResourceType))
	}
}
