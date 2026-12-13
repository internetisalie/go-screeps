// Package presets builds worlds to start from: the generated rooms around a starting room, and
// colonies developed to a mid-game level by the starter bot's own planner.
package presets

import (
	"fmt"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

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
func SectorBounds(room string) (engine.Bounds, error) {
	wx, wy, ok := engine.ParseRoomCoords(room)
	if !ok {
		return engine.Bounds{}, fmt.Errorf("%q is not a room name", room)
	}
	west, east := sectorSpan(wx)
	north, south := sectorSpan(wy)
	return engine.Bounds{West: west, East: east, North: north, South: south}, nil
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

// GenerateWorld makes w a world of bounds b: it sets the bounds, lays out minerals by seed if w
// has no rooms yet, and generates every room in b that w lacks, row by row from the north-west.
// A new world is so a function of its seed and bounds alone, whatever room the launch starts in.
func GenerateWorld(w *engine.World, seed int64, b engine.Bounds) {
	if len(w.RoomNames()) == 0 {
		w.MapSeed = seed
	}
	w.Bounds = &b
	for wy := b.North; wy <= b.South; wy++ {
		for wx := b.West; wx <= b.East; wx++ {
			if rn := engine.FormatRoomCoords(wx, wy); w.GetRoom(rn) == nil {
				w.GenerateRoom(rn, RoomSeed(seed, rn))
			}
		}
	}
}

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
	if w.GetRoom(centerRoom) == nil {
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

// Colony is a starter bot's colony to develop: its player's name and room.
type Colony struct {
	Name, Room string
}

// Development is how far Develop takes colonies.
type Development struct {
	RCL int // controller level
	GCL int // the players' GCL, for their CPU limit
	// StorageEnergy and StorageMineral are what Develop puts in each colony's storage: energy,
	// and the room's own mineral.
	StorageEnergy, StorageMineral int
	// MaxTicks caps the ticks the planner runs; Settle is how many ticks with nothing new to
	// build but walls and ramparts end development early (the planner's perimeter grows a
	// few pieces at a time for thousands of ticks).
	MaxTicks, Settle int
}

// Industry is the development of the industry preset: RCL 7 colonies, so with a factory, and a
// stocked storage.
var Industry = Development{RCL: 7, GCL: 5, StorageEnergy: 200000, StorageMineral: 20000, MaxTicks: 1000, Settle: 60}

// Develop raises each colony's controller to d.RCL and its player's GCL to d.GCL, then runs
// the starter bot with every construction site it places built at once, until it places
// nothing but walls and ramparts for d.Settle ticks, so the colonies have the structures starter's planner builds at that
// level. Their spawns, extensions, towers and storages are then stocked. The bots' memories are not kept: a bot attached
// afterwards plans again from what stands.
func Develop(w *engine.World, colonies []Colony, d Development) error {
	if len(colonies) == 0 {
		return nil
	}
	for _, c := range colonies {
		if err := w.SandboxRCL(c.Room, d.RCL); err != nil {
			return err
		}
		w.SandboxGCL(w.EnsureUser(c.Name), d.GCL)
	}
	runner := lua.NewLocalRunner(w, colonies[0].Room)
	defer runner.Close()
	for _, c := range colonies {
		if err := runner.AttachEmbeddedBot(c.Name, c.Room, bots.StarterFS, "starter"); err != nil {
			return fmt.Errorf("develop %s: %w", c.Room, err)
		}
	}
	quiet := 0
	for t := 0; t < d.MaxTicks && quiet < d.Settle; t++ {
		runner.StepTick()
		quiet++
		for _, c := range colonies {
			for _, st := range w.SandboxCompleteSites(c.Room) {
				if st != engine.StructureWall && st != engine.StructureRampart {
					quiet = 0
				}
			}
		}
	}
	for _, c := range colonies {
		if err := w.SandboxStockColony(c.Room, d.StorageEnergy, d.StorageMineral); err != nil {
			return fmt.Errorf("develop %s: %w", c.Room, err)
		}
	}
	return nil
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
