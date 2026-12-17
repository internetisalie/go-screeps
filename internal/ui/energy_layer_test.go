package ui

import (
	"math"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/style"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/paint"
)

// Deliveries from one store to nearby extensions share one arrow, ending at
// their weighted centre; far ones get their own; creep ends, spawning and
// trickles draw none; the largest come first. An arrow fades by how long ago
// its energy last moved, and one from a pile carries the pile's icon.
func TestEnergyArrows(t *testing.T) {
	pal := style.Default.Energy
	store := engine.FlowEnd{X: 10, Y: 10, Type: engine.StructureStorage}
	src := engine.FlowEnd{X: 5, Y: 5, Type: engine.TypeSource}
	pile := engine.FlowEnd{X: 30, Y: 30, Type: engine.TypeResource}
	ext := func(x, y int) engine.FlowEnd { return engine.FlowEnd{X: x, Y: y, Type: engine.StructureExtension} }
	flow := func(kind string, from, to engine.FlowEnd, amount int, last int64) lua.WindowFlow {
		return lua.WindowFlow{EnergyFlow: engine.EnergyFlow{Kind: kind, From: from, To: to, Amount: amount}, Last: last}
	}
	flows := []lua.WindowFlow{
		flow(engine.FlowMove, store, ext(20, 20), 300, 1000),
		flow(engine.FlowMove, store, ext(22, 20), 100, 950),
		flow(engine.FlowMove, store, ext(40, 40), 50, 901), // the window's first tick
		flow(engine.FlowHarvest, src, engine.FlowEnd{X: 6, Y: 5, Type: engine.StructureContainer}, 900, 1000),
		flow(engine.FlowHarvest, src, engine.FlowEnd{X: 6, Y: 6, Type: engine.TypeCreep}, 900, 1000),
		flow(engine.FlowSpawn, ext(20, 20), ext(20, 20), 900, 1000),
		flow(engine.FlowMove, store, ext(1, 40), 1, 1000), // 0.01/t
		flow(engine.FlowMove, pile, store, 30, 1000),
	}
	icon := &paint.Path{}
	marker := func(string) (iconSpec, bool) { return iconSpec{path: icon}, true } // every type has an icon; only piles and the like are marked
	arrows := energyArrows(flows, 100, 1000, pal, marker)
	if len(arrows) != 4 {
		t.Fatalf("%d arrows: %+v", len(arrows), arrows)
	}
	wants := []wantArrow{
		{name: "harvest", fromX: 5, toX: 6, toY: 5, rate: 9, color: pal.Harvest, fade: 1},
		{name: "cluster", fromX: 10, toX: 20.5, toY: 20, rate: 4, color: pal.Deliver, fade: 1},
		{name: "far", fromX: 10, toX: 40, toY: 40, rate: 0.5, color: pal.Deliver, fade: iso.ArrowFadeFloor},
		{name: "pile", fromX: 30, toX: 10, toY: 10, rate: 0.3, color: pal.Haul, fade: 1, marker: icon},
	}
	for i, w := range wants {
		if !w.matches(arrows[i]) {
			t.Errorf("%s arrow %+v", w.name, arrows[i])
		}
	}
	if energyArrows(flows, 0, 1000, pal, marker) != nil {
		t.Error("arrows with no ticks")
	}
}

// wantArrow is an arrow TestEnergyArrows expects.
type wantArrow struct {
	name                  string
	fromX, toX, toY, rate float32
	color                 geom.Color
	fade                  float32
	marker                *paint.Path
}

func (w wantArrow) matches(a iso.EnergyArrow) bool {
	near := func(x, y float32) bool { return math.Abs(float64(x-y)) < 1e-6 }
	return near(a.FromX, w.fromX) && near(a.ToX, w.toX) && near(a.ToY, w.toY) && near(a.Rate, w.rate) &&
		a.Color == w.color && near(a.Fade, w.fade) && a.Marker == w.marker
}

// The Resources pill turns on the layer: the painter gets rings and arrows, and
// the ledger shows the room's income and spending.
func TestEnergyLayer(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	for range 3 {
		runner.StepTick()
	}
	sc.applySnapshot(runner.Snapshot())
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	tt.Tap("Resources")
	if !sc.layers.energy || sc.layers.energyData.Span == 0 {
		t.Fatalf("layer %v, span %d", sc.layers.energy, sc.layers.energyData.Span)
	}
	tt.Pump()
	if sc.painter.Energy == nil || len(sc.painter.Energy.Fills) == 0 {
		t.Fatalf("painter energy %+v", sc.painter.Energy)
	}
	dump := tt.Dump()
	for _, want := range []string{"Resources · W1N1", "Resource: Energy", "harvest", "upgrade", "On the ground", "ticks recorded so far"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q in the ledger:\n%s", want, dump)
		}
	}
	sc.update(func() { sc.layers.energyRes = engine.ResourceHydrogen })
	tt.Pump()
	dump = tt.Dump()
	for _, want := range []string{"Resource: H · Hydrogen", "mined", "reacted", "boosts", "On the ground"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q in H's ledger:\n%s", want, dump)
		}
	}
	if strings.Contains(dump, "upgrade") || sc.painter.Energy.Full != iso.MineralColor(engine.ResourceHydrogen) {
		t.Errorf("H's ledger still energy's, or its rings not H's colour (%v)", sc.painter.Energy.Full)
	}
	tt.Tap("Resources")
	tt.Pump()
	if sc.painter.Energy != nil {
		t.Error("the layer stayed on")
	}
}
