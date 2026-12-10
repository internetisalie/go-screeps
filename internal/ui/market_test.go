package ui

import (
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// marketRunner is newColoniesRunner with a terminal in Alpha's W1N1 at RCL 6, stocked with
// oxygen and energy, after a sale of 500 O to the NPC market maker.
func marketRunner(t *testing.T) (*lua.LocalRunner, *engine.World) {
	t.Helper()
	runner := newColoniesRunner(t)
	w := runner.World()
	alpha := runner.Bots()[0].UserID
	if err := w.SandboxRCL("W1N1", 6); err != nil {
		t.Fatal(err)
	}
	placed := false
	for y := 10; y < 40 && !placed; y++ {
		for x := 10; x < 40 && !placed; x++ {
			if w.SandboxStructureFits("W1N1", x, y) {
				if err := w.SandboxStructure(alpha, "W1N1", x, y, engine.StructureTerminal); err != nil {
					t.Fatal(err)
				}
				placed = true
			}
		}
	}
	var term *engine.Entity
	for _, e := range w.GetRoom("W1N1").Entities {
		if e.Type == engine.StructureTerminal {
			term = e
		}
	}
	term.Store = map[string]int{engine.ResourceOxygen: 5000, engine.ResourceEnergy: 10000}
	w.Step()
	var buy engine.Order
	for _, o := range w.MarketOrders(engine.ResourceOxygen) {
		if o.Type == engine.OrderBuy {
			buy = o
		}
	}
	if code := w.QueueDeal(alpha, buy.ID, 500, "W1N1"); code != engine.OK {
		t.Fatalf("deal: %d", code)
	}
	w.Step()
	return runner, w
}

// The Market page lists the resources, shows the selected one's order book and candles, and
// every deal; picking a resource keeps it in the model.
func TestMarketPane(t *testing.T) {
	runner, _ := marketRunner(t)
	defer runner.Close()
	var m marketModel
	tt := gowakutest.New(t, marketPane{model: &m, runner: runner}, gowakutest.Options{Width: 1400, Height: 800, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"Order Book · O", "Price History · O", "Alpha → NPC", "BUY", "SELL", "NPC"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	if strings.Contains(dump, "No player has sold O") {
		t.Errorf("no candle for the sale:\n%s", dump)
	}
	tt.Tap("Market H")
	if m.resource != engine.ResourceHydrogen {
		t.Errorf("picked %q, want H", m.resource)
	}
	if dump = tt.Dump(); !strings.Contains(dump, "Order Book · H") || !strings.Contains(dump, "No player has sold H") {
		t.Errorf("after picking H:\n%s", dump)
	}
}
