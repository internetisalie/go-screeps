package engine

import "testing"

// The sandbox stocks the owner's terminal (no storage here) up to its free space, and
// refuses a room nobody owns.
func TestSandboxStock(t *testing.T) {
	w, a, _ := sendWorld(t)
	if n, err := w.SandboxStock("W1N1", ResourceOxygen, 2000); err != nil || n != 2000 || a.Store[ResourceOxygen] != 2000 {
		t.Fatalf("stocked %d (%v), terminal %v", n, err, a.Store)
	}
	free := a.FreeCapacity(ResourceKeanium)
	if n, _ := w.SandboxStock("W1N1", ResourceKeanium, free+500); n != free {
		t.Errorf("stocked %d past %d free", n, free)
	}
	if _, err := w.SandboxStock("W2N1", ResourceOxygen, 1); err == nil {
		t.Error("stocked a room that is not there")
	}
}

// A sandbox NPC order deals like the NPCs' own and is not refilled.
func TestSandboxNPCOrder(t *testing.T) {
	w, a, _ := marketWorld(t)
	w.Step()
	if err := w.SandboxNPCOrder(OrderBuy, ResourceHydrogen, 300); err != nil {
		t.Fatal(err)
	}
	var mine Order
	for _, o := range w.MarketOrders(ResourceHydrogen) {
		if o.Type == OrderBuy && o.ID != npcOrderID(OrderBuy, ResourceHydrogen) {
			mine = o
		}
	}
	if mine.RemainingAmount != 300 || mine.User != "" || mine.Price <= 0 {
		t.Fatalf("sandbox order %+v", mine)
	}
	if code := w.QueueDeal(a.User, mine.ID, 1000, "W1N1"); code != OK {
		t.Fatalf("deal: %d", code)
	}
	for range NPCRefillTicks + 1 {
		w.Step()
	}
	for _, o := range w.MarketOrders(ResourceHydrogen) {
		if o.ID == mine.ID && o.RemainingAmount != 0 {
			t.Errorf("the sandbox order came back with %d", o.RemainingAmount)
		}
	}
	if w.SandboxNPCOrder("swap", ResourceHydrogen, 1) == nil || w.SandboxNPCOrder(OrderBuy, "nonsense", 1) == nil {
		t.Error("a bad order was taken")
	}
}

// A price shock scales the NPCs' prices from the next tick until cleared.
func TestSandboxPriceShock(t *testing.T) {
	w, _, _ := marketWorld(t)
	price := func() int64 {
		for _, o := range w.MarketOrders(ResourceHydrogen) {
			if o.ID == npcOrderID(OrderSell, ResourceHydrogen) {
				return o.Price
			}
		}
		return 0
	}
	if err := w.SandboxPriceShock(ResourceHydrogen, 2); err != nil {
		t.Fatal(err)
	}
	w.Step()
	shocked := price()
	if want := 2 * npcPrice(ResourceHydrogen, OrderSell, w.GameTime-1); shocked != want {
		t.Errorf("shocked price %d, want %d", shocked, want)
	}
	if err := w.SandboxPriceShock(ResourceHydrogen, 1); err != nil {
		t.Fatal(err)
	}
	w.Step()
	if got, want := price(), npcPrice(ResourceHydrogen, OrderSell, w.GameTime-1); got != want {
		t.Errorf("cleared price %d, want %d", got, want)
	}
	if w.SandboxPriceShock("nonsense", 2) == nil || w.SandboxPriceShock(ResourceHydrogen, 0) == nil {
		t.Error("a bad shock was taken")
	}
}
