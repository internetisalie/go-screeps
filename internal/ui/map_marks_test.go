package ui

import (
	"testing"

	"go-screeps/internal/iso"
)

// The ruler's path cost: plain tiles cost 1 each way, diagonals too; a wall
// (x=12, y=5..15) is walked round; swamp costs 5; a walled-off tile has no path.
func TestPathCost(t *testing.T) {
	var costs [roomTiles]uint8
	for i := range costs {
		costs[i] = 1
	}
	set := func(x, y int, c uint8) { costs[y*iso.GridSize+x] = c }
	check := func(name string, from, to [2]int, want int, wantOK bool) {
		t.Helper()
		if got, ok := pathCost(&costs, from, to); got != want || ok != wantOK {
			t.Errorf("%s: got %d %v, want %d %v", name, got, ok, want, wantOK)
		}
	}
	check("diagonal", [2]int{10, 10}, [2]int{13, 13}, 3, true)
	for y := 5; y <= 15; y++ {
		set(12, y, 255)
	}
	check("round a wall", [2]int{10, 10}, [2]int{14, 10}, 12, true) // up to y=4 and down again
	set(20, 20, 5)
	check("onto swamp", [2]int{19, 20}, [2]int{20, 20}, 5, true)
	for _, d := range [][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}} {
		set(30+d[0], 30+d[1], 255)
	}
	check("walled off", [2]int{10, 10}, [2]int{30, 30}, 0, false)
	check("into a wall", [2]int{10, 10}, [2]int{12, 10}, 0, false)
}
