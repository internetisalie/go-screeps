package engine

import (
	"fmt"
	"testing"
)

// innerShares is the share of wall and swamp tiles away from the room's edge (the 40 × 40
// square five tiles in), where exits and border rock don't count.
func innerShares(r *Room) (wall, swamp float64) {
	var nw, ns, n int
	for y := 5; y < RoomSize-5; y++ {
		for x := 5; x < RoomSize-5; x++ {
			switch r.Terrain[y*RoomSize+x] {
			case TerrainMaskWall:
				nw++
			case TerrainMaskSwamp:
				ns++
			}
			n++
		}
	}
	return float64(nw) / float64(n), float64(ns) / float64(n)
}

// A highway room has terrain and exits but no controller, sources or mineral.
func TestHighwayRoomObjects(t *testing.T) {
	w := NewWorld()
	for _, name := range []string{"W10N7", "W5N10", "W10N10", "W0N3", "E0S4", "E3S0", "W20N15"} {
		r := w.GenerateRoom(name, 7)
		if len(r.Entities) != 0 {
			t.Errorf("highway %s has %d objects", name, len(r.Entities))
		}
		if walls, _ := innerShares(r); walls == 1 {
			t.Errorf("highway %s is solid rock", name)
		}
	}
	// "SIM" is no room coordinate, so no highway either.
	for _, name := range []string{"W9N7", "W1N1", "E1S1", "W11N9", "SIM"} {
		if got := countType(w.GenerateRoom(name, 7), StructureController); got != 1 {
			t.Errorf("ordinary room %s has %d controllers", name, got)
		}
	}
}

// A world from before highway rooms (a save without the flag) still generates them as
// ordinary rooms, so its snapshot line keeps its terrain.
func TestHighwayRoomsNeedTheFlag(t *testing.T) {
	w := NewWorld()
	w.HighwayRooms = false
	if got := countType(w.GenerateRoom("W10N7", 7), StructureController); got != 1 {
		t.Errorf("W10N7 without HighwayRooms has %d controllers", got)
	}
	// The flag is the save's, either way: off in an old save, on in a new one.
	old := w.ExportState()
	w2 := NewWorld()
	if err := w2.ImportState(old); err != nil || w2.HighwayRooms {
		t.Errorf("a save without HighwayRooms loaded with it on (err %v)", err)
	}
	if err := w2.ImportState(NewWorld().ExportState()); err != nil || !w2.HighwayRooms {
		t.Errorf("HighwayRooms did not survive a save (err %v)", err)
	}
}

// Highway terrain matches the reference default map's highways: about 12% rock away from the
// edge and almost no swamp, against an ordinary room's far more of both.
func TestHighwayRoomTerrain(t *testing.T) {
	w := NewWorld()
	var hw, hs, ow, os float64
	const n = 60
	for i := range n {
		h, o := w.GenerateRoom(fmt.Sprintf("W10N%d", i%9+1), int64(i)), w.GenerateRoom("W9N7", int64(i))
		a, b := innerShares(h)
		c, d := innerShares(o)
		hw, hs, ow, os = hw+a/n, hs+b/n, ow+c/n, os+d/n
	}
	t.Logf("highway wall %.1f%% swamp %.1f%%; ordinary wall %.1f%% swamp %.1f%%", 100*hw, 100*hs, 100*ow, 100*os)
	if hw < 0.08 || hw > 0.16 {
		t.Errorf("highway wall %.1f%%, want 8–16%% (reference 11.7%%)", 100*hw)
	}
	if hs > 0.03 {
		t.Errorf("highway swamp %.1f%%, want under 3%% (reference 0.9%%)", 100*hs)
	}
	if hs > os/2 {
		t.Errorf("highways have as much swamp as ordinary rooms")
	}
}

// The NPC market's orders sit in highway crossroads, so every room it names is a highway.
func TestNPCMarketRoomsAreHighways(t *testing.T) {
	w := NewWorld()
	for _, r := range []string{"W9N7", "W9N8", "W14N3", "E3S12", "W1N1"} {
		w.GenerateRoom(r, 3)
	}
	rooms := npcMarketRooms(w)
	if len(rooms) == 0 {
		t.Fatal("no NPC market rooms")
	}
	for _, r := range rooms {
		if !w.generatesHighway(r) {
			t.Errorf("NPC market room %s is not a highway", r)
		}
		if n := len(w.GenerateRoom(r, 3).Entities); n != 0 {
			t.Errorf("NPC market room %s has %d objects", r, n)
		}
	}
}
