package ui

import (
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/style"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// Deliveries from one store to nearby extensions share one arrow, ending at
// their weighted centre; far ones get their own; creep ends, spawning and
// trickles draw none; the largest come first.
func TestEnergyArrows(t *testing.T) {
	pal := style.Default.Energy
	store := engine.FlowEnd{X: 10, Y: 10, Type: engine.StructureStorage}
	src := engine.FlowEnd{X: 5, Y: 5, Type: engine.TypeSource}
	ext := func(x, y int) engine.FlowEnd { return engine.FlowEnd{X: x, Y: y, Type: engine.StructureExtension} }
	flows := []engine.EnergyFlow{
		{Kind: engine.FlowMove, From: store, To: ext(20, 20), Amount: 300},
		{Kind: engine.FlowMove, From: store, To: ext(22, 20), Amount: 100},
		{Kind: engine.FlowMove, From: store, To: ext(40, 40), Amount: 50},
		{Kind: engine.FlowHarvest, From: src, To: engine.FlowEnd{X: 6, Y: 5, Type: engine.StructureContainer}, Amount: 900},
		{Kind: engine.FlowHarvest, From: src, To: engine.FlowEnd{X: 6, Y: 6, Type: engine.TypeCreep}, Amount: 900},
		{Kind: engine.FlowSpawn, From: ext(20, 20), To: ext(20, 20), Amount: 900},
		{Kind: engine.FlowMove, From: store, To: ext(1, 40), Amount: 1}, // 0.01/t
	}
	arrows := energyArrows(flows, 100, pal)
	if len(arrows) != 3 {
		t.Fatalf("%d arrows: %+v", len(arrows), arrows)
	}
	if a := arrows[0]; a.Rate != 9 || a.Color != pal.Harvest || a.ToX != 6 {
		t.Errorf("harvest arrow %+v", a)
	}
	if a := arrows[1]; a.Rate != 4 || a.ToX != 20.5 || a.ToY != 20 || a.Color != pal.Deliver {
		t.Errorf("cluster arrow %+v", a)
	}
	if a := arrows[2]; a.Rate != 0.5 || a.ToX != 40 {
		t.Errorf("far arrow %+v", a)
	}
	if energyArrows(flows, 0, pal) != nil {
		t.Error("arrows with no ticks")
	}
}

// The Energy pill turns on the layer: the painter gets rings and arrows, and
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
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	tt.Tap("Energy")
	if !sc.layers.energy || sc.layers.energyData.Span == 0 {
		t.Fatalf("layer %v, span %d", sc.layers.energy, sc.layers.energyData.Span)
	}
	tt.Pump()
	if sc.painter.Energy == nil || len(sc.painter.Energy.Fills) == 0 {
		t.Fatalf("painter energy %+v", sc.painter.Energy)
	}
	dump := tt.Dump()
	for _, want := range []string{"Energy · W1N1", "harvest", "upgrade", "On the ground", "ticks recorded so far"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q in the ledger:\n%s", want, dump)
		}
	}
	tt.Tap("Energy")
	tt.Pump()
	if sc.painter.Energy != nil {
		t.Error("the layer stayed on")
	}
}
