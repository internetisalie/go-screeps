package ui

import (
	"testing"

	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/engine"
)

func TestRoomAlerts(t *testing.T) {
	events := []engine.WorldEvent{
		{Room: "W1N1", Kind: "raid", Tick: 950},
		{Room: "W1N1", Kind: "combat", Tick: 960}, // fighting outranks the raid
		{Room: "W2N1", Kind: "raid", Tick: 990},
		{Room: "W3N1", Kind: "danger", Tick: 899}, // past the window
		{Room: "W4N1", Kind: "build", Tick: 999},
	}
	got := roomAlerts(events, 1000, []string{"W5N1"})
	want := map[string]roomAlert{"W1N1": combatAlert, "W2N1": raidAlert, "W5N1": raidAlert}
	if len(got) != len(want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	for room, a := range want {
		if got[room] != a {
			t.Errorf("%s: %v, want %v", room, got[room], a)
		}
	}
}

// The minimap offers no room outside the world: a cell there is neither hovered nor clicked.
func TestMinimapRoomAtStaysInTheWorld(t *testing.T) {
	w := engine.NewWorld()
	b, err := engine.BoundsOf("W2N2", "W1N1")
	if err != nil {
		t.Fatal(err)
	}
	w.Bounds = &b
	m := sectorMinimap{width: 250, height: 250}
	m.sector.center, m.sector.world = "W1N1", w
	cell := func(dx, dy int) geom.Offset { return geom.Offset{X: float32(dx+2)*50 + 25, Y: float32(dy+2)*50 + 25} }
	if got := m.roomAt(cell(-1, -1)); got != "W2N2" {
		t.Errorf("north-west of W1N1: %q, want W2N2", got)
	}
	for _, d := range [][2]int{{1, 0}, {0, 1}, {-2, 0}, {1, -1}} {
		if got := m.roomAt(cell(d[0], d[1])); got != "" {
			t.Errorf("cell %v offers %s, outside the world", d, got)
		}
	}
	m.sector.world = nil
	if got := m.roomAt(cell(1, 0)); got != "W0N1" {
		t.Errorf("with no world, east of W1N1: %q, want W0N1", got)
	}
}
