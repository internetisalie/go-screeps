// Package presets builds worlds to start from: the generated rooms around a starting room, and
// colonies developed to a mid-game level by the starter bot's own planner.
package presets

import (
	"fmt"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// RoomSeed is engine.RoomSeed.
func RoomSeed(baseSeed int64, roomName string) int64 { return engine.RoomSeed(baseSeed, roomName) }

// SectorBounds is engine.SectorBounds.
func SectorBounds(room string) (engine.Bounds, error) { return engine.SectorBounds(room) }

// GenerateWorld is World.GenerateBounds.
func GenerateWorld(w *engine.World, seed int64, b engine.Bounds) { w.GenerateBounds(seed, b) }

// OutOfBounds is the error for a room a launch asks for (what: "bot room", "rival room") that
// lies outside w's bounds; nil when it is inside.
func OutOfBounds(w *engine.World, what, room string) error {
	if w.InBounds(room) {
		return nil
	}
	return fmt.Errorf("%s %s is outside the world (%s)", what, room, w.Bounds)
}

// BoundWorld gives a world loaded without bounds (a save made before them, a db.json) the
// smallest whole-sector bounds holding every room it has, and generates the rooms missing inside
// them by seed. A highway room lies between two sectors and widens the bounds only when neither
// is already in them. A world with bounds, or with no rooms, is left as it is.
func BoundWorld(w *engine.World, seed int64) {
	if w.Bounds != nil {
		return
	}
	var b *engine.Bounds
	widen := func(rn string) {
		s, err := SectorBounds(rn)
		if err != nil {
			return
		}
		if b == nil {
			b = &s
			return
		}
		b.West, b.East = min(b.West, s.West), max(b.East, s.East)
		b.North, b.South = min(b.North, s.North), max(b.South, s.South)
	}
	rooms := w.RoomNames()
	for _, rn := range rooms {
		if !engine.IsHighwayRoom(rn) {
			widen(rn)
		}
	}
	for _, rn := range rooms {
		if wx, wy, ok := engine.ParseRoomCoords(rn); ok && (b == nil || !b.Contains(wx, wy)) {
			widen(rn)
		}
	}
	if b != nil {
		GenerateWorld(w, seed, *b)
	}
}

// EnsureNeighborhood generates the rooms within radius of centerRoom that w lacks and its bounds
// hold, the centre first, then row by row. A world with no rooms yet takes baseSeed as its map
// seed.
func EnsureNeighborhood(w *engine.World, centerRoom string, baseSeed int64, radius int) {
	if len(w.RoomNames()) == 0 {
		w.MapSeed = baseSeed // a new world lays out its minerals by its seed
	}
	if w.InBounds(centerRoom) && w.GetRoom(centerRoom) == nil {
		w.GenerateRoom(centerRoom, RoomSeed(baseSeed, centerRoom))
	}
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			rn, ok := engine.AdjacentRoomName(centerRoom, dx, dy)
			if ok && w.InBounds(rn) && w.GetRoom(rn) == nil {
				w.GenerateRoom(rn, RoomSeed(baseSeed, rn))
			}
		}
	}
}

// Colony is lua.Colony: a starter bot's colony to develop.
type Colony = lua.Colony

// Development is lua.Development: how far Develop takes colonies.
type Development = lua.Development

// Industry is the development of the industry preset: RCL 7 colonies, so with a factory, and a
// stocked storage.
var Industry = Development{RCL: 7, GCL: 5, StorageEnergy: 200000, StorageMineral: 20000, MaxTicks: 1000, Settle: 60}

// Develop runs the starter bot for each colony on a runner of its own and develops them
// (lua.Develop). The bots' memories are not kept: a bot attached afterwards plans again from
// what stands.
func Develop(w *engine.World, colonies []Colony, d Development) error {
	if len(colonies) == 0 {
		return nil
	}
	runner := lua.NewLocalRunner(w, colonies[0].Room)
	defer runner.Close()
	for _, c := range colonies {
		if err := runner.AttachEmbeddedBot(c.Name, c.Room, bots.StarterFS, "starter"); err != nil {
			return fmt.Errorf("develop %s: %w", c.Room, err)
		}
	}
	return lua.Develop(runner, colonies, d)
}

// IndustryColonies are the industry preset's colonies: Hivemind at home, and Hivemind 2 in the
// room diagonal to home toward the south-east, or the nearest beyond it with a controller.
func IndustryColonies(w *engine.World, home string) []Colony {
	out := []Colony{{Name: "Hivemind", Room: home}}
	for _, step := range [][2]int{{1, 1}, {2, 2}, {2, 1}, {1, 2}} {
		room, ok := engine.AdjacentRoomName(home, step[0], step[1])
		if r := w.GetRoom(room); ok && r != nil && r.FindController() != nil {
			return append(out, Colony{Name: "Hivemind 2", Room: room})
		}
	}
	return out
}
