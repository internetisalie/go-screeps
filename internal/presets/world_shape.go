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

// Bounds is the world of this size, grown north-west from W0N0 (engine.OriginBounds). room, the
// launch room, must lie inside it: a room elsewhere is refused, not given a world of its own.
func (s WorldSize) Bounds(room string) (engine.Bounds, error) {
	b := engine.OriginBounds(s.Across, s.Down)
	wx, wy, ok := engine.ParseRoomCoords(room)
	if !ok {
		return b, fmt.Errorf("%q is not a room name", room)
	}
	if !b.Contains(wx, wy) {
		return b, fmt.Errorf("room %s is outside the %s world (%s): worlds grow north-west from W0N0", room, s, b)
	}
	return b, nil
}

// WorldShape is what a new world is made with besides its seed. The zero value is the default:
// one sector, with highway rooms.
type WorldShape struct {
	Size WorldSize
	// NoHighways makes every room on the 0 and 10 lines an ordinary room (World.HighwayRooms off).
	NoHighways bool
}

// Generate makes w, a world with no rooms, the world of this shape from seed. The world does not
// depend on room, the launch room; the error says room is not in it, and the world is made anyway.
func (s WorldShape) Generate(w *engine.World, seed int64, room string) error {
	b, err := s.Size.Bounds(room)
	w.HighwayRooms = !s.NoHighways
	GenerateWorld(w, seed, b)
	return err
}
