package engine

import "fmt"

// Bounds is the rectangle of rooms a world holds, in the grid coordinates of
// ParseRoomCoords (east is +x, south is +y), inclusive on every side. W10N10 to
// W0N0 is West -11, East -1, North -11, South -1.
type Bounds struct {
	West  int `json:"west"`
	East  int `json:"east"`
	North int `json:"north"`
	South int `json:"south"`
}

// BoundsOf returns the bounds with corner rooms nw (north-west) and se (south-east).
func BoundsOf(nw, se string) (Bounds, error) {
	wx, ny, ok := ParseRoomCoords(nw)
	if !ok {
		return Bounds{}, fmt.Errorf("bounds: %q is not a room name", nw)
	}
	ex, sy, ok := ParseRoomCoords(se)
	if !ok {
		return Bounds{}, fmt.Errorf("bounds: %q is not a room name", se)
	}
	if ex < wx || sy < ny {
		return Bounds{}, fmt.Errorf("bounds: %s is not north-west of %s", nw, se)
	}
	return Bounds{West: wx, East: ex, North: ny, South: sy}, nil
}

// Contains reports whether the room at grid coordinates (wx, wy) is inside b.
func (b Bounds) Contains(wx, wy int) bool {
	return wx >= b.West && wx <= b.East && wy >= b.North && wy <= b.South
}

// String names b by its corner rooms, "W10N10–W0N0".
func (b Bounds) String() string {
	return FormatRoomCoords(b.West, b.North) + "–" + FormatRoomCoords(b.East, b.South)
}

// InBounds reports whether room lies inside the world's bounds. A world without
// bounds (a save from before them, an imported db.json) holds every room.
func (w *World) InBounds(room string) bool {
	if w.Bounds == nil {
		return true
	}
	wx, wy, ok := ParseRoomCoords(room)
	return ok && w.Bounds.Contains(wx, wy)
}
