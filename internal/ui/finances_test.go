package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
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

// The Finances page lists the players in its rail and shows the picked one's credits, deals and
// stock.
func TestFinancesPage(t *testing.T) {
	runner := marketRunner(t)
	defer runner.Close()
	for range 20 {
		runner.StepTick()
	}
	var m coloniesModel
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner, finances: true}, gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 900, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"Players", "Beta", "Finances · Alpha", "vs day before", "Empire Inventory · Alpha", "sold", "500", "Energy spent on deals"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	tt.Tap("Beta")
	if dump = tt.Dump(); !strings.Contains(dump, "Finances · Beta") || strings.Contains(dump, "sold") {
		t.Errorf("after picking Beta:\n%s", dump)
	}
}

// A colony with a terminal shows its stockpiles and terminal on its card in place of the
// threat and target; one without keeps them.
func TestColonyCardStockpiles(t *testing.T) {
	runner := marketRunner(t)
	defer runner.Close()
	var m coloniesModel
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner}, gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 900, Theme: viewerTheme(), Dark: true})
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

// A deal's change against the day before rounds to an unsigned 0.0% when it is under 0.05%, and
// is green when it did better: a sale above the going price, a purchase below it.
func TestDealComparison(t *testing.T) {
	for p, want := range map[float64]string{0.04: "0.0%", -0.04: "0.0%", 2: "+2.0%", -37.25: "-37.2%"} {
		if got := signedPercent(p); got != want {
			t.Errorf("signedPercent(%v) = %q, want %q", p, got, want)
		}
	}
	sty := defaultViewerStyle
	cases := []struct {
		sold       bool
		price, avg float64
		want       geom.Color
	}{
		{true, 1.1, 1, sty.Status.Success},
		{true, 0.9, 1, sty.Status.Danger},
		{false, 0.9, 1, sty.Status.Success},
		{false, 1.1, 1, sty.Status.Danger},
		{true, 1.0001, 1, sty.Text.Secondary},
	}
	for _, c := range cases {
		if got := dealInk(sty, c.sold, c.price, c.avg); got != c.want {
			t.Errorf("dealInk(sold %v, %v vs %v) = %v, want %v", c.sold, c.price, c.avg, got, c.want)
		}
	}
}

// A shipment's ends sit on its rooms' tile centres, allowing for the gap between tiles, and its
// arc bows to the left of its direction.
func TestShipmentPoints(t *testing.T) {
	s := shipment{from: [2]int{-2, 0}, to: [2]int{2, 0}}
	from, ctrl, to := shipmentPoints(s, geom.Size{W: 112, H: 112}, 3)
	// Tiles 20 wide, 3 apart: the first centred at 10, the last at 4×23+10.
	if from != (geom.Offset{X: 10, Y: 56}) || to != (geom.Offset{X: 102, Y: 56}) {
		t.Errorf("ends %v → %v, want (10,56) → (102,56)", from, to)
	}
	if ctrl.X != 56 || ctrl.Y >= 56 {
		t.Errorf("control point %v, want above the middle", ctrl)
	}
	if f, _, _ := shipmentPoints(s, geom.Size{W: 100, H: 100}, 0); f != (geom.Offset{X: 10, Y: 50}) {
		t.Errorf("no gap: from %v, want (10,50)", f)
	}
}
