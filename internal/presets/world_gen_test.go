package presets

import (
	"strings"
	"testing"

	"go-screeps/internal/engine"
)

func TestSectorBounds(t *testing.T) {
	for room, want := range map[string]string{
		"W9N7": "W10N10–W0N0", "W1N1": "W10N10–W0N0", "W0N0": "W10N10–W0N0",
		"W10N7": "W20N10–W10N0", "W15N25": "W20N30–W10N20",
		"E0S0": "E0S0–E10S10", "E5S5": "E0S0–E10S10", "E10S3": "E10S0–E20S10",
		"W5S5": "W10S0–W0S10", "E5N5": "E0N10–E10N0",
	} {
		b, err := SectorBounds(room)
		if err != nil || b.String() != want {
			t.Errorf("SectorBounds(%s) = %s, %v; want %s", room, b, err, want)
		}
		if wx, wy, _ := engine.ParseRoomCoords(room); !b.Contains(wx, wy) {
			t.Errorf("%s is outside its own sector %s", room, b)
		}
	}
	if _, err := SectorBounds("nowhere"); err == nil {
		t.Error("SectorBounds took a non-room")
	}
}

// generated is a world of the sector holding home, launched as the viewer does: home's own
// room asked for first.
func generated(t *testing.T, seed int64, home string) *engine.World {
	t.Helper()
	b, err := SectorBounds(home)
	if err != nil {
		t.Fatal(err)
	}
	w := engine.NewWorld()
	GenerateWorld(w, seed, b)
	EnsureNeighborhood(w, home, seed, 2)
	return w
}

// The same seed gives the same world whatever room the launch starts in, and every room in
// the bounds exists, none outside.
func TestGenerateWorldIsItsSeedAndBounds(t *testing.T) {
	a, b := generated(t, 42, "W9N7"), generated(t, 42, "W2N2")
	if n := len(a.RoomNames()); n != 121 {
		t.Fatalf("%d rooms in one sector, want 121", n)
	}
	for _, rn := range a.RoomNames() {
		if !a.InBounds(rn) {
			t.Errorf("%s is outside the bounds %s", rn, a.Bounds)
		}
		ra, rb := a.GetRoom(rn), b.GetRoom(rn)
		if rb == nil || ra.Terrain != rb.Terrain {
			t.Errorf("%s differs between launches in W9N7 and W2N2", rn)
		}
	}
	if c := generated(t, 43, "W9N7"); c.GetRoom("W9N7").Terrain == a.GetRoom("W9N7").Terrain {
		t.Error("seeds 42 and 43 give the same W9N7")
	}
}

// No exit faces out of the world: every tile on an outer edge is wall. Inner edges keep
// exits on both sides of the border.
func TestGenerateWorldClosesItsEdge(t *testing.T) {
	w := generated(t, 7, "W9N7")
	open := func(r *engine.Room, x, y int) bool {
		return r.Terrain[y*engine.RoomSize+x] != engine.TerrainMaskWall
	}
	last := engine.RoomSize - 1
	b := *w.Bounds
	for wy := b.North; wy <= b.South; wy++ {
		for wx := b.West; wx <= b.East; wx++ {
			r := w.GetRoom(engine.FormatRoomCoords(wx, wy))
			for i := range engine.RoomSize {
				for _, c := range []struct {
					edge   bool
					x, y   int
					facing string
				}{
					{wy == b.North, i, 0, "north"},
					{wy == b.South, i, last, "south"},
					{wx == b.West, 0, i, "west"},
					{wx == b.East, last, i, "east"},
				} {
					if c.edge && open(r, c.x, c.y) {
						t.Fatalf("%s has an open tile (%d,%d) facing %s out of %s", r.Name, c.x, c.y, c.facing, b)
					}
				}
			}
		}
	}
	exits := 0
	for _, rn := range w.RoomNames() {
		r := w.GetRoom(rn)
		for _, e := range []int{engine.FindExitTop, engine.FindExitRight, engine.FindExitBottom, engine.FindExitLeft} {
			if r.RoomHasExitEdge(e) {
				exits++
			}
		}
	}
	// 11 × 11 rooms have 2 × 11 × 10 inner borders, each an exit on both sides.
	if exits != 2*2*11*10 {
		t.Errorf("%d exit edges, want %d (every inner border open on both sides)", exits, 2*2*11*10)
	}
}

func TestOutOfBounds(t *testing.T) {
	w := generated(t, 1, "W9N7")
	if err := OutOfBounds(w, "rival room", "W9N8"); err != nil {
		t.Errorf("W9N8: %v", err)
	}
	err := OutOfBounds(w, "rival room", "W11N8")
	if err == nil || !strings.Contains(err.Error(), "W10N10–W0N0") || !strings.Contains(err.Error(), "rival room W11N8") {
		t.Errorf("W11N8: %v, want it named with the bounds", err)
	}
	if err := OutOfBounds(engine.NewWorld(), "rival room", "E50S50"); err != nil {
		t.Errorf("a world without bounds refused E50S50: %v", err)
	}
}

func BenchmarkGenerateWorld(b *testing.B) {
	bounds, _ := SectorBounds("W9N7")
	for b.Loop() {
		GenerateWorld(engine.NewWorld(), 42, bounds)
	}
}

// oldSave is a world as a save made before bounds holds it: the 5 × 5 rooms around each centre,
// no bounds.
func oldSave(t *testing.T, seed int64, centres ...string) *engine.World {
	t.Helper()
	w := engine.NewWorld()
	for _, c := range centres {
		EnsureNeighborhood(w, c, seed, 2)
	}
	if w.Bounds != nil {
		t.Fatal("an old save has bounds")
	}
	return w
}

// A save without bounds gets the smallest whole sectors holding its rooms, with the missing
// rooms generated and its own rooms unchanged.
func TestBoundWorldGivesASaveItsSectors(t *testing.T) {
	w := oldSave(t, 5, "W5N5")
	before := map[string][engine.RoomSize * engine.RoomSize]uint8{}
	for _, rn := range w.RoomNames() {
		before[rn] = w.GetRoom(rn).Terrain
	}
	BoundWorld(w, 5)
	if w.Bounds == nil || w.Bounds.String() != "W10N10–W0N0" {
		t.Fatalf("bounds %v, want W10N10–W0N0", w.Bounds)
	}
	if n := len(w.RoomNames()); n != 121 {
		t.Errorf("%d rooms, want 121", n)
	}
	for rn, terrain := range before {
		if w.GetRoom(rn).Terrain != terrain {
			t.Errorf("%s changed when the save was bounded", rn)
		}
	}

	two := oldSave(t, 5, "W5N5", "W15N5")
	BoundWorld(two, 5)
	if two.Bounds == nil || two.Bounds.String() != "W20N10–W0N0" {
		t.Fatalf("bounds %v, want W20N10–W0N0", two.Bounds)
	}
	if n := len(two.RoomNames()); n != 21*11 {
		t.Errorf("%d rooms, want %d", n, 21*11)
	}

	kept := *w.Bounds
	w.Bounds = &engine.Bounds{West: kept.West, East: kept.West, North: kept.North, South: kept.North}
	BoundWorld(w, 5)
	if w.Bounds.String() != "W10N10–W10N10" {
		t.Errorf("a world with bounds got %s", w.Bounds)
	}
	empty := engine.NewWorld()
	if BoundWorld(empty, 5); empty.Bounds != nil {
		t.Error("an empty world got bounds")
	}
}

// A save holding a whole sector, its highway rooms included, keeps that sector as its bounds:
// a highway room widens them only when no sector it borders is in them.
func TestBoundWorldHighwaysDoNotWiden(t *testing.T) {
	w := generated(t, 3, "W5N5")
	w.Bounds = nil
	BoundWorld(w, 3)
	if w.Bounds.String() != "W10N10–W0N0" || len(w.RoomNames()) != 121 {
		t.Errorf("a whole sector's save got %s and %d rooms", w.Bounds, len(w.RoomNames()))
	}
	lone := engine.NewWorld()
	lone.GenerateRoom("W10N5", 1)
	BoundWorld(lone, 1)
	if lone.Bounds.String() != "W20N10–W10N0" {
		t.Errorf("a lone highway room got %s, want its own sector", lone.Bounds)
	}
}
