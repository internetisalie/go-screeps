package iso

import (
	"testing"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
)

// The press and the deposit's arc show the cooldown left: of the product's for a factory, of
// its last for a deposit.
func TestCooldownLeft(t *testing.T) {
	obj := func(typ string, raw map[string]any) screeps.RoomObject {
		return screeps.RoomObject{Type: typ, Raw: raw}
	}
	cases := []struct {
		obj  screeps.RoomObject
		want float32
	}{
		{obj("factory", map[string]any{"cooldown": 5.0, "productCooldown": 20.0}), 0.25},
		{obj("factory", map[string]any{"cooldown": 0.0, "productCooldown": 20.0}), 0},
		{obj("factory", map[string]any{"cooldown": 5.0}), 0},
		{obj("deposit", map[string]any{"cooldown": 30.0, "lastCooldown": 40.0, "productCooldown": 10.0}), 0.75},
		{obj("deposit", map[string]any{"cooldown": 90.0, "lastCooldown": 40.0}), 1},
	}
	for i, c := range cases {
		if got := cooldownLeft(c.obj); got != c.want {
			t.Errorf("case %d: %v, want %v", i, got, c.want)
		}
	}
}

// A factory's run is kept, and drawn, until its cooldown ends; the puff starts when the run is
// first seen, not again on later frames of the same tick.
func TestFactoryRuns(t *testing.T) {
	fac := func(log bool) screeps.RoomObject {
		raw := map[string]any{"product": "wire", "cooldown": 8.0}
		if log {
			raw["actionLog"] = map[string]any{"produce": map[string]any{"x": 20.0, "y": 20.0}}
		}
		return screeps.RoomObject{ID: "f1", Type: "factory", X: 20, Y: 20, Raw: raw}
	}
	p := &Painter{}
	step := func(tick int64, now float32, objs ...screeps.RoomObject) []factoryRun {
		return p.liveRuns(&screeps.RoomSnapshot{Room: "W1N1", GameTime: tick, Objects: objs}, now)
	}
	if runs := step(100, 1, fac(false)); len(runs) != 0 {
		t.Fatalf("runs from a factory that made nothing: %v", runs)
	}
	runs := step(100, 2, fac(true))
	want := factoryRun{room: "W1N1", x: 20, y: 20, product: "wire", tick: 100, until: 108, began: 2}
	if len(runs) != 1 || runs[0] != want {
		t.Fatalf("runs %+v, want %+v", runs, want)
	}
	if runs := step(100, 3, fac(true)); runs[0].began != 2 {
		t.Errorf("the puff began again on a later frame of the same tick: %v", runs[0].began)
	}
	if runs := step(108, 4, fac(false)); len(runs) != 1 {
		t.Error("the run went before the cooldown ended")
	}
	if runs := step(109, 5, fac(false)); len(runs) != 0 {
		t.Error("the run stayed after the cooldown ended")
	}
	step(110, 6, fac(true))
	if runs := step(111, 7); len(runs) != 0 {
		t.Error("the run stayed after the factory went")
	}
}

// A run the viewer sees only on the tick after, from the factory's recent actions, starts its
// puff once; recent actions from older ticks, which the engine keeps until the factory next
// produces, start none.
func TestFactoryRunsFromRecentActions(t *testing.T) {
	fac := func(logTick int64, cooldown float64) screeps.RoomObject {
		return screeps.RoomObject{ID: "f1", Type: "factory", X: 20, Y: 20, Raw: map[string]any{
			"product": "wire", "cooldown": cooldown,
			"recentActions": map[string]any{"tick": float64(logTick), "log": map[string]any{"produce": map[string]any{}}},
		}}
	}
	p := &Painter{}
	step := func(tick int64, now float32, obj screeps.RoomObject) []factoryRun {
		return p.liveRuns(&screeps.RoomSnapshot{Room: "W1N1", GameTime: tick, Objects: []screeps.RoomObject{obj}}, now)
	}
	runs := step(101, 1, fac(100, 7))
	if len(runs) != 1 || runs[0].tick != 100 || runs[0].until != 108 {
		t.Fatalf("a run logged the tick before: %+v, want one of tick 100 until 108", runs)
	}
	if runs := step(102, 2, fac(100, 6)); len(runs) != 1 || runs[0].began != 1 {
		t.Errorf("the puff began again from the same recent actions: %+v", runs)
	}
	p = &Painter{}
	if runs := step(150, 3, fac(100, 0)); len(runs) != 0 {
		t.Errorf("a run from actions 50 ticks old: %+v", runs)
	}
}

// Without the page's colours a resource takes MineralColor's; with them, the page's.
func TestPainterResourceColor(t *testing.T) {
	p := &Painter{}
	if p.resourceColor("U") != MineralColor("U") {
		t.Error("no page colours: not MineralColor's")
	}
	red := geom.Hex(0xff0000)
	p.ResourceColor = func(string) geom.Color { return red }
	if p.resourceColor("wire") != red {
		t.Error("the page's colour was not used")
	}
}
