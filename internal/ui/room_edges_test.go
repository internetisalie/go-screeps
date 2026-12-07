package ui

import (
	"math"
	"strings"
	"testing"

	"go-screeps/internal/iso"

	"github.com/bankai-tensei/gowaku/geom"
)

func TestRoomEdgesFollowTheCamera(t *testing.T) {
	sz := geom.Size{W: 1000, H: 700}
	cam := iso.NewCamera()
	cam.FitToSize(sz)
	cam.CenterOnTile(25, 25)

	edges := roomEdges("W9N7", cam, sz)
	want := []string{"W9N8", "W8N7", "W9N6", "W10N7"}
	if len(edges) != len(want) {
		t.Fatalf("got %d edges, want %d", len(edges), len(want))
	}
	for i, e := range edges {
		if e.room != want[i] || !strings.Contains(e.label, want[i]) {
			t.Errorf("edge %d: room %q label %q, want %s", i, e.room, e.label, want[i])
		}
	}
	// Opposite borders sit on opposite sides of the room's centre.
	for i := range 2 {
		a, b := edges[i].at, edges[i+2].at
		if (a.X-.5)*(b.X-.5) >= 0 && (a.Y-.5)*(b.Y-.5) >= 0 {
			t.Errorf("%s at %v and %s at %v are on the same side", edges[i].room, a, edges[i+2].room, b)
		}
	}

	before := edges[0].label
	cam.SetYaw(math.Pi / 2)
	if after := roomEdges("W9N7", cam, sz)[0].label; after == before {
		t.Errorf("north label stayed %q after a quarter turn", after)
	}
}
