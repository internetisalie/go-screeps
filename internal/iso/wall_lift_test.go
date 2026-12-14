package iso

import (
	"strings"
	"testing"
)

// A room of plain with a 5x5 block of wall at 10..14: its centre tile is 3 deep, its rim 1.
func blockTerrain() string {
	b := []byte(strings.Repeat("0", GridSize*GridSize))
	for y := 10; y <= 14; y++ {
		for x := 10; x <= 14; x++ {
			b[y*GridSize+x] = '1'
		}
	}
	b[12*GridSize+14] = '3' // swamp wall is wall too
	return string(b)
}

// A wall tile's top stands as high as the terrain shader draws it, (4 + 4·depth ± 0.45)·zoom;
// a plain tile, or one off the room, at the ground.
func TestWallTopPx(t *testing.T) {
	ter := blockTerrain()
	if h := wallTopPx(ter, 5, 5, 2); h != 0 {
		t.Errorf("plain lifted %v", h)
	}
	if h := wallTopPx(ter, -1, 12, 2); h != 0 {
		t.Errorf("off the room lifted %v", h)
	}
	for _, c := range []struct{ x, y, depth int }{{10, 10, 1}, {14, 12, 1}, {12, 12, 3}} {
		want := float32(4+4*c.depth) * 2
		if h := wallTopPx(ter, c.x, c.y, 2); h < want-0.9 || h > want+0.9 {
			t.Errorf("(%d,%d) top %v, want %v ± 0.9", c.x, c.y, h, want)
		}
	}
	if a, b := wallTopPx(ter, 10, 10, 1), wallTopPx(ter, 10, 10, 4); b != 4*a {
		t.Errorf("top does not scale with zoom: %v at 1, %v at 4", a, b)
	}
}

// A creep half way onto a wall from the plain beside it stands half way up; on its tiles, as
// the tiles do.
func TestWallLiftAt(t *testing.T) {
	ter := blockTerrain()
	top := wallTopPx(ter, 10, 12, 1)
	if h := wallLiftAt(ter, 10, 12, 1); h != top {
		t.Errorf("on the wall %v, want %v", h, top)
	}
	if h := wallLiftAt(ter, 9, 12, 1); h != 0 {
		t.Errorf("beside the wall %v", h)
	}
	if h := wallLiftAt(ter, 9.5, 12, 1); h < top/2-1e-4 || h > top/2+1e-4 {
		t.Errorf("half way %v, want %v", h, top/2)
	}
}

// hash21 is the shader's: in [0, 1), varying from tile to tile.
func TestHash21(t *testing.T) {
	seen := map[float32]bool{}
	for x := range 50 {
		for y := range 50 {
			h := hash21(float32(x), float32(y))
			if h < 0 || h >= 1 {
				t.Fatalf("hash21(%d,%d) = %v", x, y, h)
			}
			seen[h] = true
		}
	}
	if len(seen) < 2000 {
		t.Errorf("only %d distinct values over 2500 tiles", len(seen))
	}
}
