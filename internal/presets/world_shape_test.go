package presets

import (
	"testing"

	"go-screeps/internal/engine"
)

func TestWorldSizeSet(t *testing.T) {
	for in, want := range map[string]string{"1x1": "1x1", "2X3": "2x3", "9x1": "9x1", "3": "3x3", "1 x 2": "1x2"} {
		var s WorldSize
		if err := s.Set(in); err != nil || s.String() != want {
			t.Errorf("Set(%q) = %s, %v; want %s", in, s, err, want)
		}
	}
	for _, bad := range []string{"", "0x1", "1x0", "10x1", "2x", "x2", "two", "-1x2"} {
		var s WorldSize
		if err := s.Set(bad); err == nil {
			t.Errorf("Set(%q) took it as %s", bad, s)
		}
	}
	if (WorldSize{}).String() != "1x1" {
		t.Error("the zero size is not one sector")
	}
}

// Each size builds the rooms it names, grown north-west from W0N0 whatever the launch room, and a
// launch room outside it is refused.
func TestWorldSizeBounds(t *testing.T) {
	for _, c := range []struct {
		size       WorldSize
		room, want string
		rooms      int
	}{
		{WorldSize{}, "W9N7", "W10N10–W0N0", 121},
		{WorldSize{2, 2}, "W9N7", "W20N20–W0N0", 441},
		{WorldSize{3, 3}, "W9N7", "W30N30–W0N0", 961},
		{WorldSize{2, 1}, "W15N5", "W20N10–W0N0", 231},
		{WorldSize{1, 3}, "W5N25", "W10N30–W0N0", 341},
		{WorldSize{3, 3}, "W0N0", "W30N30–W0N0", 961},
	} {
		b, err := c.size.Bounds(c.room)
		if err != nil || b.String() != c.want {
			t.Errorf("%s from %s: %s, %v; want %s", c.size, c.room, b, err, c.want)
			continue
		}
		if n := c.size.Rooms(); n != c.rooms {
			t.Errorf("%s: Rooms() = %d, want %d", c.size, n, c.rooms)
		}
		if wx, wy, _ := engine.ParseRoomCoords(c.room); !b.Contains(wx, wy) {
			t.Errorf("%s from %s leaves the launch room out", c.size, c.room)
		}
	}
	for _, c := range []struct {
		size WorldSize
		room string
	}{{WorldSize{}, "W11N5"}, {WorldSize{}, "E0N5"}, {WorldSize{}, "W5S0"}, {WorldSize{2, 2}, "W21N1"}, {WorldSize{2, 2}, "E5S5"}, {WorldSize{}, "nowhere"}} {
		if b, err := c.size.Bounds(c.room); err == nil {
			t.Errorf("%s took launch room %s, in %s", c.size, c.room, b)
		}
	}
	w := engine.NewWorld()
	if err := (WorldShape{Size: WorldSize{2, 2}}).Generate(w, 1, "W9N7"); err != nil {
		t.Fatal(err)
	}
	if n := len(w.RoomNames()); n != 441 {
		t.Errorf("a 2x2 world has %d rooms, want 441", n)
	}
}

// With highways off every room in the bounds but the keeper rooms around a sector's centre has a
// controller.
func TestWorldShapeNoHighways(t *testing.T) {
	for _, shape := range []WorldShape{{}, {NoHighways: true}} {
		w := engine.NewWorld()
		if err := shape.Generate(w, 9, "W9N7"); err != nil {
			t.Fatal(err)
		}
		for _, rn := range w.RoomNames() {
			wx, wy, _ := engine.ParseRoomCoords(rn)
			keeper := sectorOffset(wx) >= 4 && sectorOffset(wx) <= 6 && sectorOffset(wy) >= 4 && sectorOffset(wy) <= 6
			hasController := w.GetRoom(rn).FindController() != nil
			if want := !keeper && (shape.NoHighways || !engine.IsHighwayRoom(rn)); hasController != want {
				t.Errorf("highways off %v: %s has a controller %v, want %v", shape.NoHighways, rn, hasController, want)
			}
		}
	}
}

// sectorOffset is v's place in its sector counted from the highway nearer the 0 line, 0 to 9.
func sectorOffset(v int) int {
	if v < 0 {
		v = -v - 1
	}
	return v % 10
}

// BenchmarkWorldStep is a tick of a world of each size the New World dialog offers, with no bots:
// the cost the dialog's size note gives.
func BenchmarkWorldStep(b *testing.B) {
	for _, size := range []WorldSize{{1, 1}, {2, 2}, {3, 3}} {
		b.Run(size.String(), func(b *testing.B) {
			w := engine.NewWorld()
			if err := (WorldShape{Size: size}).Generate(w, 42, "W9N7"); err != nil {
				b.Fatal(err)
			}
			w.SetInvaders(true)
			w.SetStrongholds(true)
			for b.Loop() {
				w.Step()
			}
		})
	}
}
