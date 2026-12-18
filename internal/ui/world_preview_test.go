package ui

import (
	"testing"

	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/engine"
	"go-screeps/internal/presets"
)

// The New World map holds every room of the world: highways marked only when the world has them,
// keeper rooms marked, and each room's openness the share of its tiles that are not wall.
func TestPreviewOfDrawsEveryRoom(t *testing.T) {
	for _, shape := range []presets.WorldShape{{}, {NoHighways: true}} {
		w := engine.NewWorld()
		if err := shape.Generate(w, 4, "W9N7"); err != nil {
			t.Fatal(err)
		}
		p := previewOf(w)
		if p.cols != 11 || p.rows != 11 || len(p.rooms) != 121 {
			t.Fatalf("preview %dx%d with %d rooms, want 11x11 and 121", p.cols, p.rows, len(p.rooms))
		}
		highways, keepers := 0, 0
		for _, r := range p.rooms {
			if r.highway {
				highways++
			}
			if r.keeper {
				keepers++
			}
			if r.open <= 0 || r.open > 1 {
				t.Errorf("room %d,%d open %v", r.col, r.row, r.open)
			}
		}
		if want := map[bool]int{false: 40, true: 0}[shape.NoHighways]; highways != want {
			t.Errorf("highways off %v: %d highway rooms, want %d", shape.NoHighways, highways, want)
		}
		if keepers == 0 {
			t.Error("no keeper rooms marked")
		}
	}
	if p := previewOf(engine.NewWorld()); len(p.rooms) != 0 {
		t.Error("a world with no rooms has rooms on the map")
	}
}

// A world saved before worlds had bounds is drawn in the rectangle its rooms span.
func TestPreviewOfWorldWithoutBounds(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W9N7", 1)
	w.GenerateRoom("W7N8", 2)
	p := previewOf(w)
	if p.cols != 3 || p.rows != 2 || len(p.rooms) != 2 {
		t.Fatalf("preview %dx%d with %d rooms, want 3x2 and 2", p.cols, p.rows, len(p.rooms))
	}
	if _, ok := p.pinPoint("W9N7", 100); !ok {
		t.Error("no pin point in W9N7")
	}
}

// A pin stands at the centre of its room's tile; a room outside the world has none.
func TestPreviewPinPoint(t *testing.T) {
	w := engine.NewWorld()
	if err := (presets.WorldShape{}).Generate(w, 4, "W9N7"); err != nil {
		t.Fatal(err)
	}
	p := previewOf(w)
	cell, _, _ := p.layout(110)
	if cell != 10 {
		t.Fatalf("cell %v, want 10", cell)
	}
	if at, ok := p.pinPoint("W10N10", 110); !ok || at != (geom.Offset{X: 5, Y: 5}) {
		t.Errorf("W10N10 at %v %v, want (5,5)", at, ok)
	}
	if at, ok := p.pinPoint("W0N0", 110); !ok || at != (geom.Offset{X: 105, Y: 105}) {
		t.Errorf("W0N0 at %v %v, want (105,105)", at, ok)
	}
	for _, out := range []string{"W11N5", "E0N5", "W5N11", "W5S0", "nowhere"} {
		if _, ok := p.pinPoint(out, 110); ok {
			t.Errorf("%s has a pin, outside the world", out)
		}
	}
}

// Labels on one side of their pins never overlap: each sits below the one above it.
func TestSpreadPinLabels(t *testing.T) {
	labels := []pinLabel{
		{name: "a", at: geom.Offset{X: 10, Y: 50}, right: true},
		{name: "b", at: geom.Offset{X: 10, Y: 52}, right: true},
		{name: "c", at: geom.Offset{X: 10, Y: 54}, right: true},
		{name: "d", at: geom.Offset{X: 200, Y: 52}, right: false},
	}
	out := spreadPinLabels(labels, 5)
	tops := map[string]float32{}
	for _, l := range out {
		tops[l.name] = l.top
	}
	if tops["b"]-tops["a"] < pinLabelHeight || tops["c"]-tops["b"] < pinLabelHeight {
		t.Errorf("labels on the right overlap: %v", tops)
	}
	if tops["d"] != 52-2.2*5-pinLabelHeight/2 {
		t.Errorf("a label alone on the left moved: %v", tops["d"])
	}
}
