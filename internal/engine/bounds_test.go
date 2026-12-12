package engine

import (
	"encoding/json"
	"testing"
)

// The default one-sector world, W10N10 to W0N0.
func sectorBounds(t *testing.T) Bounds {
	t.Helper()
	b, err := BoundsOf("W10N10", "W0N0")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBoundsOf(t *testing.T) {
	if b := sectorBounds(t); b != (Bounds{West: -11, East: -1, North: -11, South: -1}) || b.String() != "W10N10–W0N0" {
		t.Errorf("W10N10 to W0N0 gave %+v (%s)", b, b)
	}
	for _, c := range [][2]string{{"W0N0", "W10N10"}, {"W0N10", "W10N0"}, {"W10N0", "W0N10"}, {"nowhere", "W0N0"}, {"W10N10", "nowhere"}} {
		if _, err := BoundsOf(c[0], c[1]); err == nil {
			t.Errorf("BoundsOf(%s, %s) took them", c[0], c[1])
		}
	}
}

// InBounds at each edge and corner, from both sides, and across the 0 lines
// (W0 and E0 are neighbours, as are N0 and S0).
func TestWorldInBounds(t *testing.T) {
	w := NewWorld()
	if !w.InBounds("E50S50") {
		t.Error("a world without bounds refused a room")
	}
	b := sectorBounds(t)
	w.Bounds = &b
	in := []string{"W10N10", "W0N10", "W10N0", "W0N0", "W5N10", "W5N0", "W10N5", "W0N5", "W9N7"}
	out := []string{"W11N10", "W10N11", "W11N11", "E0N0", "W0S0", "E0S0", "E0N5", "W5S0", "W11N5", "W5N11", "nowhere"}
	for _, r := range in {
		if !w.InBounds(r) {
			t.Errorf("%s is outside %s", r, b)
		}
	}
	for _, r := range out {
		if w.InBounds(r) {
			t.Errorf("%s is inside %s", r, b)
		}
	}
	// Bounds across both 0 lines: W1N1 to E1S1.
	x, err := BoundsOf("W1N1", "E1S1")
	if err != nil {
		t.Fatal(err)
	}
	w.Bounds = &x
	for _, r := range []string{"W0N0", "E0N0", "W0S0", "E0S0", "W1N1", "E1S1", "W1S1", "E1N1"} {
		if !w.InBounds(r) {
			t.Errorf("%s is outside %s", r, x)
		}
	}
	for _, r := range []string{"W2N0", "E2S0", "E0N2", "W0S2"} {
		if w.InBounds(r) {
			t.Errorf("%s is inside %s", r, x)
		}
	}
}

// Bounds round-trip through a save, as JSON; a save without them loads without them.
func TestBoundsPersist(t *testing.T) {
	w := NewWorld()
	b := sectorBounds(t)
	w.Bounds = &b
	raw, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	var st WorldState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	w2 := NewWorld()
	if err := w2.ImportState(st); err != nil {
		t.Fatal(err)
	}
	if w2.Bounds == nil || *w2.Bounds != b {
		t.Fatalf("bounds %v after a load, want %s", w2.Bounds, b)
	}
	// A save is a copy: changing the world after it leaves the save as it was.
	direct := w.ExportState()
	w.Bounds.West = 0
	if direct.Bounds.West != -11 {
		t.Error("the save shares its bounds with the world")
	}
	w2.ImportState(direct) //nolint:errcheck // checked above for the same state
	direct.Bounds.East = 5
	if w2.Bounds.East != -1 {
		t.Error("the loaded world shares its bounds with the save")
	}
	if err := w2.ImportState(NewWorld().ExportState()); err != nil {
		t.Fatal(err)
	}
	if w2.Bounds != nil {
		t.Errorf("a save without bounds loaded with %s", w2.Bounds)
	}
}
