package engine

import "fmt"

// RoomSeed is the generation seed of roomName in a world of baseSeed.
func RoomSeed(baseSeed int64, roomName string) int64 {
	h := baseSeed*1099511628211 ^ 1469598103934665603
	for i := 0; i < len(roomName); i++ {
		h ^= int64(roomName[i])
		h *= 1099511628211
	}
	return h
}

// SectorBounds is the sector holding room: the 9 × 9 rooms between highways and the highways
// around them, 11 × 11 rooms. W9N7 is in W10N10 to W0N0. A room on a highway belongs to the
// sector on its far side from the 0 line: W10N7 is in W20N10 to W10N0.
func SectorBounds(room string) (Bounds, error) {
	wx, wy, ok := ParseRoomCoords(room)
	if !ok {
		return Bounds{}, fmt.Errorf("%q is not a room name", room)
	}
	west, east := sectorSpan(wx)
	north, south := sectorSpan(wy)
	return Bounds{West: west, East: east, North: north, South: south}, nil
}

// OriginBounds is the world of across × down sectors grown north-west from W0N0: W0N0 is its
// south-east corner room, and neighbouring sectors share the highway between them. A world is so
// placed by its size alone, whatever room the launch starts in. Sizes under 1 count as 1.
func OriginBounds(across, down int) Bounds {
	return Bounds{West: -1 - 10*max(across, 1), East: -1, North: -1 - 10*max(down, 1), South: -1}
}

// sectorSpan is the grid span of the sector holding grid coordinate v, highways included.
func sectorSpan(v int) (lo, hi int) {
	if v >= 0 {
		lo = v / 10 * 10
		return lo, lo + 10
	}
	i := (-v - 1) / 10 * 10 // the sector's highway nearer the 0 line, as a room number
	return -(i + 10) - 1, -i - 1
}

// GenerateBounds makes w a world of bounds b: it sets the bounds, lays out minerals by seed if w
// has no rooms yet, and generates every room in b that w lacks, row by row from the north-west.
// A new world is so a function of its seed and bounds alone, whatever room the launch starts in.
func (w *World) GenerateBounds(seed int64, b Bounds) {
	if len(w.RoomNames()) == 0 {
		w.MapSeed = seed
	}
	w.Bounds = &b
	for wy := b.North; wy <= b.South; wy++ {
		for wx := b.West; wx <= b.East; wx++ {
			if rn := FormatRoomCoords(wx, wy); w.GetRoom(rn) == nil {
				w.GenerateRoom(rn, RoomSeed(seed, rn))
			}
		}
	}
}
