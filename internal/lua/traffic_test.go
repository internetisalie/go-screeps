package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

// Traffic counts the ticks creeps stood on each tile, over the window asked for, and starts
// again when an earlier tick is loaded.
func TestTrafficCountsTicksOnTiles(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	r := NewLocalRunner(w, "W1N1")
	t.Cleanup(r.Close)
	room := w.GetRoom("W1N1")
	var open []int
	for i, v := range room.Terrain {
		if v != engine.TerrainMaskWall && len(open) < 2 && i%engine.RoomSize > 2 {
			open = append(open, i)
		}
	}
	a, b := open[0], open[1]
	creep, err := w.PlaceCreep("Hive", "W1N1", "c", a%engine.RoomSize, a/engine.RoomSize, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	record := func(n int) {
		for range n {
			w.GameTime++
			r.recordTrafficLocked()
		}
	}
	record(3)
	creep.X, creep.Y = b%engine.RoomSize, b/engine.RoomSize
	record(2)

	counts, span := r.Traffic("W1N1", TrafficWindow)
	if span != 5 || counts[a] != 3 || counts[b] != 2 {
		t.Errorf("whole window: span %d, a %d, b %d; want 5, 3, 2", span, counts[a], counts[b])
	}
	counts, span = r.Traffic("W1N1", 2)
	if span != 2 || counts[a] != 0 || counts[b] != 2 {
		t.Errorf("last 2 ticks: span %d, a %d, b %d; want 2, 0, 2", span, counts[a], counts[b])
	}
	if counts, _ := r.Traffic("W2N1", TrafficWindow); counts[b] != 0 {
		t.Error("another room counted this room's creep")
	}

	w.GameTime -= 10
	r.recordTrafficLocked()
	if _, span := r.Traffic("W1N1", TrafficWindow); span != 1 {
		t.Errorf("after loading an earlier tick: span %d, want 1", span)
	}
}
