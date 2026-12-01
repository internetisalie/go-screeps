package iso

import (
	"strings"
	"testing"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
)

func TestHashWorldRoomsDetectsTerrainChange(t *testing.T) {
	terrA := strings.Repeat("0", GridSize*GridSize)
	terrB := "1" + strings.Repeat("0", GridSize*GridSize-1)

	snapA := &screeps.RoomSnapshot{Room: "W9N7", Terrain: terrA}
	snapB := &screeps.RoomSnapshot{Room: "W9N7", Terrain: terrB}

	hA := hashWorldRooms(buildWorldRooms(snapA, nil, 0))
	hA2 := hashWorldRooms(buildWorldRooms(snapA, nil, 0))
	hB := hashWorldRooms(buildWorldRooms(snapB, nil, 0))

	if hA != hA2 {
		t.Fatalf("expected deterministic hash for identical terrain, got %x vs %x", hA, hA2)
	}
	if hA == hB {
		t.Fatalf("expected different hash when terrain bytes change (both %x)", hA)
	}
}

func TestPainterClearUnitTracking(t *testing.T) {
	p := &Painter{
		creepFacing:  map[string]float64{"c1": 1.5},
		creepLastPos: map[string][2]float32{"c1": {10, 20}},
	}
	p.ClearUnitTracking()
	if len(p.creepFacing) != 0 || len(p.creepLastPos) != 0 {
		t.Fatalf("expected empty tracking maps after ClearUnitTracking, got facing=%d lastPos=%d",
			len(p.creepFacing), len(p.creepLastPos))
	}
}

// TestResizeKeepsCamera pins what a fitted camera does when the viewport
// widens and narrows again, as it does entering and leaving zen mode: the
// zoom and the tile at the viewport's centre stay as they were.
func TestResizeKeepsCamera(t *testing.T) {
	snap := &screeps.RoomSnapshot{Room: "W9N8", Terrain: strings.Repeat("0", GridSize*GridSize)}
	cam := NewCamera()
	cam.Fitted, cam.Zoom, cam.PanX, cam.PanY = true, 4.0, 120, -380
	p := &Painter{Snap: snap, Cam: &cam}
	paintAt := func(sz geom.Size) {
		f := renderFrame{p: p, sz: sz}
		f.fitCamera()
		p.LastSize = sz
	}
	centreTile := func(sz geom.Size) [2]int {
		_, gx, gy, ok := cam.ScreenToWorldTile(geom.Offset{X: sz.W / 2, Y: sz.H / 2}, sz, snap, nil)
		if !ok {
			t.Fatalf("no tile at the centre of %v", sz)
		}
		return [2]int{gx, gy}
	}

	normal, zen := geom.Size{W: 990, H: 655}, geom.Size{W: 1280, H: 760}
	paintAt(normal)
	want := centreTile(normal)
	paintAt(zen)
	if cam.Zoom != 4.0 {
		t.Errorf("zoom after widening = %v, want 4", cam.Zoom)
	}
	if got := centreTile(zen); got != want {
		t.Errorf("centre tile after widening = %v, want %v", got, want)
	}
	paintAt(normal)
	if cam.Zoom != 4.0 || cam.PanX != 120 || cam.PanY != -380 {
		t.Errorf("camera after a round trip = zoom %v pan (%v,%v), want zoom 4 pan (120,-380)", cam.Zoom, cam.PanX, cam.PanY)
	}
}

func TestSDFObjectKindRuinedTower(t *testing.T) {
	cases := []struct {
		name string
		raw  map[string]any
		want float32
	}{
		{"server tower ruin", map[string]any{"structure": map[string]any{"type": "tower"}}, 16},
		{"api tower ruin", map[string]any{"structure": map[string]any{"structureType": "tower"}}, 16},
		{"spawn ruin", map[string]any{"structure": map[string]any{"type": "spawn"}}, 12},
		{"ruin without structure", nil, 12},
	}
	for _, c := range cases {
		kind, _, _, _, ok := sdfObjectKind(screeps.RoomObject{Type: "ruin", Raw: c.raw})
		if !ok || kind != c.want {
			t.Errorf("%s: kind %v ok %v, want %v", c.name, kind, ok, c.want)
		}
	}
	if kind, _, _, _, _ := sdfObjectKind(screeps.RoomObject{Type: "tower"}); kind != 6 {
		t.Errorf("live tower: kind %v, want 6", kind)
	}
	if kind, _, _, _, ok := sdfObjectKind(screeps.RoomObject{Type: "invaderCore"}); !ok || kind != 17 {
		t.Errorf("invaderCore: kind %v ok %v, want 17 true", kind, ok)
	}
}
