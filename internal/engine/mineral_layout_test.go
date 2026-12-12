package engine

import "testing"

// Every seed in a sample of 200 gives all seven minerals in the 5×5 rooms around a centre
// that moves with the seed, keeper and highway rooms included, the 0 lines too.
func TestMineralDiversity(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		w := NewWorld()
		w.MapSeed = seed * 7919
		cx, cy := int(seed%23)-11, int(seed%17)-8
		found := map[string]bool{}
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				name := FormatRoomCoords(cx+dx, cy+dy)
				for _, e := range w.GenerateRoom(name, seed*31+int64(dx*5+dy)).Entities {
					if e.Type != TypeMineral {
						continue
					}
					found[e.MineralType] = true
					if want := w.RoomMineralAt(cx+dx, cy+dy); e.MineralType != want {
						t.Errorf("seed %d: %s (keeper kind %d) has %s, want %s", seed, name, w.keeperRoomKind(name), e.MineralType, want)
					}
				}
			}
		}
		if len(found) != len(BaseMinerals) {
			t.Errorf("seed %d around %s: %d minerals %v", seed, FormatRoomCoords(cx, cy), len(found), found)
		}
	}
}

// Every 3×3 block of rooms has all seven minerals for every multiplier the seed can pick,
// across the 0 lines; seeds vary the layout.
func TestRoomMineralBlocks(t *testing.T) {
	layouts := map[string]bool{}
	steps := map[int]bool{}
	for seed := range int64(40) {
		checkMineralBlock(t, -800, -800, seed)
		checkMineralBlock(t, 800, 800, seed)
		for a := 1; a < len(BaseMinerals); a++ {
			if RoomMineral(a, 0, seed) == RoomMineral(0, 1, seed) {
				steps[a] = true
			}
		}
		layout := ""
		for wy := -12; wy <= 12; wy++ {
			for wx := -12; wx <= 12; wx++ {
				found := map[string]bool{}
				for dy := range 3 {
					for dx := range 3 {
						found[RoomMineral(wx+dx, wy+dy, seed)] = true
					}
				}
				if len(found) != len(BaseMinerals) {
					t.Fatalf("seed %d: block at (%d,%d) has %d minerals", seed, wx, wy, len(found))
				}
			}
			layout += RoomMineral(0, wy, seed) + RoomMineral(1, wy, seed)
		}
		layouts[layout] = true
	}
	if len(steps) != 4 || !steps[2] || !steps[5] {
		t.Errorf("multipliers picked: %v, want 2 to 5", steps)
	}
	if len(layouts) < 20 {
		t.Errorf("40 seeds give %d layouts", len(layouts))
	}
}

// The map seed survives a save, so rooms generated after a load keep the layout.
func TestMapSeedPersists(t *testing.T) {
	w := NewWorld()
	w.MapSeed = 12345
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if w2.MapSeed != 12345 {
		t.Errorf("MapSeed %d after a load", w2.MapSeed)
	}
}

func checkMineralBlock(t *testing.T, wx, wy int, seed int64) {
	t.Helper()
	found := map[string]bool{}
	for dy := range 3 {
		for dx := range 3 {
			found[RoomMineral(wx+dx, wy+dy, seed)] = true
		}
	}
	if len(found) != len(BaseMinerals) {
		t.Errorf("seed %d: block at (%d,%d) has %d minerals", seed, wx, wy, len(found))
	}
}

// offHighway numbers the coordinates off the highways consecutively, across the 0 line.
func TestOffHighway(t *testing.T) {
	prev, first := 0, true
	for v := -45; v <= 45; v++ {
		wx, _, _ := ParseRoomCoords(FormatRoomCoords(v, 1))
		if isHighwayRoom(FormatRoomCoords(wx, 1)) {
			continue
		}
		got := offHighway(v)
		if !first && got != prev+1 {
			t.Errorf("offHighway(%d) = %d after %d", v, got, prev)
		}
		prev, first = got, false
	}
	if offHighway(1) != 0 || offHighway(-2) != -1 {
		t.Errorf("E1 is %d and W1 %d, want 0 and -1", offHighway(1), offHighway(-2))
	}
}

// A world from before highway rooms keeps its mineral layout.
func TestRoomMineralWithoutHighways(t *testing.T) {
	w := NewWorld()
	w.MapSeed, w.HighwayRooms = 99, false
	for wx := -12; wx < 12; wx++ {
		if got, want := w.RoomMineralAt(wx, 3), RoomMineral(wx, 3, 99); got != want {
			t.Errorf("(%d, 3) has %s, want %s as before", wx, got, want)
		}
	}
}
