package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"

	"go-screeps/internal/engine"
)

// A deal is the dealer's to pay for in energy; the order's owner pays nothing. Sums split
// what was sold from what was bought.
func TestPlayerDeals(t *testing.T) {
	deals := []engine.Transaction{
		{ID: "1", Sender: "a", Recipient: "", ResourceType: "O", Amount: 100, From: "W1N1", To: "W5N1", Order: &engine.TransactionOrder{Type: engine.OrderBuy, Price: 1000}},
		{ID: "2", Sender: "", Recipient: "a", ResourceType: "O", Amount: 50, From: "W5N1", To: "W1N1", Order: &engine.TransactionOrder{Type: engine.OrderSell, Price: 2000}},
		{ID: "3", Sender: "b", Recipient: "a", ResourceType: "H", Amount: 10, From: "W2N1", To: "W1N1", Order: &engine.TransactionOrder{Type: engine.OrderBuy, Price: 500}},
		{ID: "4", Sender: "b", Recipient: "", ResourceType: "H", Amount: 10, From: "W2N1", To: "W5N1", Order: &engine.TransactionOrder{Type: engine.OrderBuy, Price: 500}},
	}
	got := playerDeals(deals, "a")
	if len(got) != 3 || !got[0].sold || got[1].sold || got[2].sold {
		t.Fatalf("deals %+v", got)
	}
	if got[0].energy != engine.TerminalEnergyCost(100, 4) || got[1].energy != engine.TerminalEnergyCost(50, 4) || got[2].energy != 0 {
		t.Errorf("energy %d %d %d", got[0].energy, got[1].energy, got[2].energy)
	}
	sums, energy := sumTrades(got)
	o := sums["O"]
	if o.sold != 100 || o.bought != 50 || o.avgPrice() != 200.0/150 || sums["H"].bought != 10 || energy != got[0].energy+got[1].energy {
		t.Errorf("sums %+v, energy %d", sums, energy)
	}
}

// The Colonies page's Finances tab shows the picked player's credits, deals and stock.
func TestFinancesTab(t *testing.T) {
	runner := marketRunner(t)
	defer runner.Close()
	for range 20 {
		runner.StepTick()
	}
	var m coloniesModel
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner}, gowakutest.Options{Width: 1400, Height: 900, Theme: viewerTheme(), Dark: true})
	tt.Tap("Finances")
	dump := tt.Dump()
	for _, want := range []string{"Finances · Alpha", "Empire Inventory · Alpha", "sold", "500", "Energy spent on deals"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	tt.Tap("Player Alpha")
	tt.Tap("Beta")
	if dump = tt.Dump(); !strings.Contains(dump, "Finances · Beta") || strings.Contains(dump, "sold") {
		t.Errorf("after picking Beta:\n%s", dump)
	}
	tt.Tap("Colonies")
	if m.tab != coloniesTab {
		t.Error("the Colonies tab did not come back")
	}
}

// A colony with a terminal shows its stockpiles and terminal on its card in place of the
// threat and target; one without keeps them.
func TestColonyCardStockpiles(t *testing.T) {
	runner := marketRunner(t)
	defer runner.Close()
	var m coloniesModel
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner}, gowakutest.Options{Width: 1400, Height: 900, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"Stockpiles", "4,500", "Terminal · cooldown"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	if strings.Count(dump, "Threat") != 0 || !strings.Contains(dump, "△  Low") {
		t.Errorf("threat shown on the industrial card, or missing on the other:\n%s", dump)
	}
}

// Shipments sum by route and resource, keep routes with an end in the 5×5 sector, and drop
// the rest.
func TestSectorShipments(t *testing.T) {
	txs := []engine.Transaction{
		{From: "W9N7", To: "W10N10", ResourceType: "O", Amount: 100},
		{From: "W9N7", To: "W10N10", ResourceType: "O", Amount: 50},
		{From: "W9N7", To: "W10N10", ResourceType: "H", Amount: 10},
		{From: "W8N6", To: "W9N7", ResourceType: "energy", Amount: 5},
		{From: "W20N20", To: "W21N20", ResourceType: "O", Amount: 7},
	}
	got := sectorShipments(txs, "W9N7")
	want := []shipment{
		{from: [2]int{0, 0}, to: [2]int{-1, -3}, resource: "O", amount: 150},
		{from: [2]int{0, 0}, to: [2]int{-1, -3}, resource: "H", amount: 10},
		{from: [2]int{1, 1}, to: [2]int{0, 0}, resource: "energy", amount: 5},
	}
	if !slices.Equal(got, want) {
		t.Errorf("shipments %+v", got)
	}
}
