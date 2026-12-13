package presets

import (
	"fmt"
	"strconv"
	"strings"

	"go-screeps/internal/engine"
)

// MaxWorldSectors is the most sectors a world may have across or down.
const MaxWorldSectors = 9

// WorldSize is a new world's size in whole sectors, across and down. The zero value is one
// sector.
type WorldSize struct{ Across, Down int }

// String is the size as -world-size takes it: "2x2".
func (s WorldSize) String() string { return fmt.Sprintf("%dx%d", max(s.Across, 1), max(s.Down, 1)) }

// Set reads a size written "WxH", or a single number for a square world, for -world-size.
func (s *WorldSize) Set(v string) error {
	a, d, square := strings.Cut(strings.ToLower(strings.TrimSpace(v)), "x")
	if !square {
		d = a
	}
	across, err1 := strconv.Atoi(strings.TrimSpace(a))
	down, err2 := strconv.Atoi(strings.TrimSpace(d))
	if err1 != nil || err2 != nil || across < 1 || down < 1 || across > MaxWorldSectors || down > MaxWorldSectors {
		return fmt.Errorf("world size %q is not WxH sectors, each 1 to %d", v, MaxWorldSectors)
	}
	s.Across, s.Down = across, down
	return nil
}

// Rooms is how many rooms a world of this size holds: neighbouring sectors share the highway
// between them.
func (s WorldSize) Rooms() int { return (10*max(s.Across, 1) + 1) * (10*max(s.Down, 1) + 1) }

// Bounds is the world of this size holding room: the sector holding room, grown by whole sectors
// away from the 0 lines, so a world stays in one quadrant of the map and keeps one highway line
// between its sectors.
func (s WorldSize) Bounds(room string) (engine.Bounds, error) {
	b, err := SectorBounds(room)
	if err != nil {
		return b, err
	}
	grow := func(lo, hi *int, n int) {
		if extra := 10 * (max(n, 1) - 1); *lo < 0 {
			*lo -= extra
		} else {
			*hi += extra
		}
	}
	grow(&b.West, &b.East, s.Across)
	grow(&b.North, &b.South, s.Down)
	return b, nil
}

// WorldShape is what a new world is made with besides its seed. The zero value is the default:
// one sector, with highway rooms.
type WorldShape struct {
	Size WorldSize
	// NoHighways makes every room on the 0 and 10 lines an ordinary room (World.HighwayRooms off).
	NoHighways bool
}

// Generate makes w, a world with no rooms, the world of this shape holding room, from seed.
func (s WorldShape) Generate(w *engine.World, seed int64, room string) error {
	b, err := s.Size.Bounds(room)
	if err != nil {
		return err
	}
	w.HighwayRooms = !s.NoHighways
	GenerateWorld(w, seed, b)
	return nil
}
