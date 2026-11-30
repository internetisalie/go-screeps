package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ParseRoomCoords parses a Screeps room name like "W9N7" into signed world grid coordinates
// where East is +x, West is -x-1, South is +y, North is -y-1.
func ParseRoomCoords(name string) (wx, wy int, ok bool) {
	s := strings.ToUpper(strings.TrimSpace(name))
	if len(s) < 4 {
		return 0, 0, false
	}
	ew := s[0]
	if ew != 'E' && ew != 'W' {
		return 0, 0, false
	}
	nsIdx := strings.IndexAny(s[1:], "NS")
	if nsIdx <= 0 {
		return 0, 0, false
	}
	nsIdx++ // offset from s[1:]
	ns := s[nsIdx]
	xNum, err1 := strconv.Atoi(s[1:nsIdx])
	yNum, err2 := strconv.Atoi(s[nsIdx+1:])
	if err1 != nil || err2 != nil || xNum < 0 || yNum < 0 {
		return 0, 0, false
	}
	if ew == 'W' {
		wx = -xNum - 1
	} else {
		wx = xNum
	}
	if ns == 'N' {
		wy = -yNum - 1
	} else {
		wy = yNum
	}
	return wx, wy, true
}

// FormatRoomCoords converts signed world grid coordinates back to a Screeps room name.
func FormatRoomCoords(wx, wy int) string {
	var ew byte = 'E'
	xNum := wx
	if wx < 0 {
		ew = 'W'
		xNum = -wx - 1
	}
	var ns byte = 'S'
	yNum := wy
	if wy < 0 {
		ns = 'N'
		yNum = -wy - 1
	}
	return fmt.Sprintf("%c%d%c%d", ew, xNum, ns, yNum)
}

// AdjacentRoomName returns the room name at (dx, dy) from roomName (e.g., dy=-1 for North).
func AdjacentRoomName(roomName string, dx, dy int) (string, bool) {
	wx, wy, ok := ParseRoomCoords(roomName)
	if !ok {
		return "", false
	}
	return FormatRoomCoords(wx+dx, wy+dy), true
}

// RoomHasExitEdge reports whether room has at least one walkable exit tile on the given edge
// (FindExitTop, FindExitRight, FindExitBottom, FindExitLeft).
func (r *Room) RoomHasExitEdge(exitConst int) bool {
	switch exitConst {
	case FindExitTop:
		for x := range RoomSize {
			if r.TerrainAt(x, 0) != TerrainMaskWall {
				return true
			}
		}
	case FindExitBottom:
		for x := range RoomSize {
			if r.TerrainAt(x, RoomSize-1) != TerrainMaskWall {
				return true
			}
		}
	case FindExitLeft:
		for y := range RoomSize {
			if r.TerrainAt(0, y) != TerrainMaskWall {
				return true
			}
		}
	case FindExitRight:
		for y := range RoomSize {
			if r.TerrainAt(RoomSize-1, y) != TerrainMaskWall {
				return true
			}
		}
	}
	return false
}

// resolveMovement deterministically resolves all creep move intents and applies terrain fatigue + fatigue decay.
// Caller must hold w.mu.Lock().
func resolveMovement(w *World, moveIntents []MoveRequest) {
	// Keep the last move intent per creep.
	byCreep := make(map[string]MoveRequest, len(moveIntents))
	for _, in := range moveIntents {
		byCreep[in.ActorID] = in
	}

	// Process each room independently in deterministic order.
	roomNames := make([]string, 0, len(w.Rooms))
	for name := range w.Rooms {
		roomNames = append(roomNames, name)
	}
	sort.Strings(roomNames)

	for _, rName := range roomNames {
		room := w.Rooms[rName]

		// Collect all live non-spawning creeps in the room.
		creepIDs := make([]string, 0)
		for id, e := range room.Entities {
			if e.Type == TypeCreep && !e.Spawning {
				creepIDs = append(creepIDs, id)
			}
		}
		sort.Strings(creepIDs)

		// Desired destination for each moving creep: creepID -> tile index (y*50 + x).
		desired := desiredDestinations(creepIDs, byCreep, room)

		// Fixed-point collision resolution:
		// 1) If multiple creeps target the same tile, lowest creep ID wins.
		// 2) If a creep targets a tile occupied by a stationary creep, cancel it.
		resolveDestinationConflicts(creepIDs, desired, room)

		// Commit surviving moves and add terrain fatigue.
		commitRoomMoves(creepIDs, desired, room)

		// Decay fatigue for all live creeps in the room by 2 * active PartMove parts.
		decayMovementFatigue(creepIDs, room)
	}

	// Room transitions (creeps/tick.js, global.js): every creep on an exit tile at the end of
	// movement crosses to the mirrored tile of the next room, moved this tick or not and
	// whoever stands there. A creep left on an exit tile so bounces back and forth.
	commitTransfers(w, collectExitTransfers(w, roomNames))
}

func desiredDestinations(creepIDs []string, byCreep map[string]MoveRequest, room *Room) map[string]int {
	desired := make(map[string]int)
	for _, id := range creepIDs {
		in, ok := byCreep[id]
		if !ok {
			continue
		}
		c := room.Entities[id]
		if c.Fatigue > 0 || c.CountActiveParts(PartMove) == 0 {
			continue
		}
		if in.Direction < Top || in.Direction > TopLeft {
			continue
		}
		nx, ny := c.X+DirDX[in.Direction], c.Y+DirDY[in.Direction]
		if !room.IsWalkableFor(nx, ny, c.User, true) {
			continue
		}
		desired[id] = ny*RoomSize + nx
	}
	return desired
}

func resolveDestinationConflicts(creepIDs []string, desired map[string]int, room *Room) {
	for {
		changed := false

		// Resolve duplicate destinations deterministically.
		claimedBy := make(map[int]string)
		for _, id := range creepIDs {
			dest, ok := desired[id]
			if !ok {
				continue
			}
			if _, taken := claimedBy[dest]; taken {
				delete(desired, id)
				changed = true
			} else {
				claimedBy[dest] = id
			}
		}

		// Build set of tiles occupied by stationary creeps.
		stationary := make(map[int]bool)
		for _, id := range creepIDs {
			if _, moving := desired[id]; !moving {
				c := room.Entities[id]
				stationary[c.Y*RoomSize+c.X] = true
			}
		}

		// Cancel any move into a stationary creep's tile.
		for _, id := range creepIDs {
			dest, ok := desired[id]
			if !ok {
				continue
			}
			if stationary[dest] {
				delete(desired, id)
				changed = true
			}
		}

		if !changed {
			break
		}
	}
}

func commitRoomMoves(creepIDs []string, desired map[string]int, room *Room) {
	for _, id := range creepIDs {
		dest, ok := desired[id]
		if !ok {
			continue
		}
		c := room.Entities[id]
		nx, ny := dest%RoomSize, dest/RoomSize
		fromEdge := isAtEdge(c.X, c.Y)
		c.X = nx
		c.Y = ny

		// movement.js: each step wears the road it lands on, exit tiles included, by
		// ROAD_WEAROUT per body part. A worn timer stays positive: 0 would read as unset,
		// and any value up to the current tick decays on the next road tick either way.
		if road := room.RoadAt(nx, ny); road != nil && road.NextDecayTime > 0 {
			road.NextDecayTime = max(road.NextDecayTime-int64(RoadWearout*len(c.Body)), 1)
		}

		// movement.js: a step from inside the room onto an exit tile costs no fatigue.
		if isAtEdge(nx, ny) && !fromEdge {
			c.Fatigue = 0
			continue
		}
		heavy := creepHeavyParts(c)
		if heavy > 0 {
			mult := terrainFatigueMultiplier(room, nx, ny)
			c.Fatigue += heavy * mult
		}
	}
}

func decayMovementFatigue(creepIDs []string, room *Room) {
	for _, id := range creepIDs {
		c := room.Entities[id]
		if c.Fatigue > 0 {
			moveParts := c.CountActiveParts(PartMove)
			c.Fatigue -= moveParts * 2
			if c.Fatigue < 0 {
				c.Fatigue = 0
			}
		}
	}
}

// creepHeavyParts returns the number of fatigue-generating body parts on a creep.
// PartMove parts generate 0 fatigue; empty PartCarry parts generate 0 fatigue.
func creepHeavyParts(c *Entity) int {
	nonCarryHeavy := 0
	carryParts := 0
	for _, bp := range c.Body {
		switch bp.Type {
		case PartMove:
			// Generates no fatigue.
		case PartCarry:
			carryParts++
		default:
			nonCarryHeavy++
		}
	}
	loadedCarry := 0
	if carryParts > 0 {
		used := c.UsedCapacity("")
		if used > 0 {
			loadedCarry = min((used+CarryCapacity-1)/CarryCapacity, carryParts)
		}
	}
	return nonCarryHeavy + loadedCarry
}

// terrainFatigueMultiplier returns the Screeps fatigue multiplier per heavy part on (x, y):
// road = 1 (0.5x plain), plain = 2 (1x), swamp = 10 (5x plain).
func terrainFatigueMultiplier(room *Room, x, y int) int {
	if room.HasRoad(x, y) {
		return 1
	}
	if room.TerrainAt(x, y) == TerrainMaskSwamp {
		return 10
	}
	return 2
}

// Movement directions (1..8, clockwise starting from Top).
const (
	Top         = 1
	TopRight    = 2
	Right       = 3
	BottomRight = 4
	Bottom      = 5
	BottomLeft  = 6
	Left        = 7
	TopLeft     = 8
)

// DirDX and DirDY map direction (1..8) to (dx, dy) tile offsets.
var (
	DirDX = [9]int{0, 0, 1, 1, 1, 0, -1, -1, -1}
	DirDY = [9]int{0, -1, -1, 0, 1, 1, 1, 0, -1}
)

// ChebyshevDist returns the Screeps tile range max(|ax-bx|, |ay-by|).
func ChebyshevDist(ax, ay, bx, by int) int {
	dx := ax - bx
	if dx < 0 {
		dx = -dx
	}
	dy := ay - by
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// DirectionTo returns the Screeps direction (1..8) from (fx, fy) toward (tx, ty), or 0 if same tile.
func DirectionTo(fx, fy, tx, ty int) int {
	dx := tx - fx
	dy := ty - fy
	if dx == 0 && dy == 0 {
		return 0
	}
	if dx > 0 {
		dx = 1
	} else if dx < 0 {
		dx = -1
	}
	if dy > 0 {
		dy = 1
	} else if dy < 0 {
		dy = -1
	}
	for d := Top; d <= TopLeft; d++ {
		if DirDX[d] == dx && DirDY[d] == dy {
			return d
		}
	}
	return 0
}

// IsObstacle reports whether this entity blocks creep movement.
func (e *Entity) IsObstacle(moverUser string) bool {
	switch e.Type {
	case StructureRoad, StructureContainer, TypeConstructionSite, TypeResource, TypeTombstone:
		return false
	case StructureRampart:
		return moverUser != "" && e.User != "" && e.User != moverUser
	case TypeCreep:
		return !e.Spawning
	default:
		// spawn, extension, wall, tower, storage, link, controller, source, mineral, extractor
		return true
	}
}

type transfer struct {
	creep    *Entity
	fromRoom *Room
	toRoom   *Room
	nx, ny   int
}

func isAtEdge(x, y int) bool {
	return x == 0 || y == 0 || x == RoomSize-1 || y == RoomSize-1
}

// exitDestination is creeps/tick.js's edge test, in its order: x=0, y=0, x=49, y=49.
func exitDestination(c *Entity) (dx, dy, nx, ny int) {
	switch {
	case c.X == 0:
		return -1, 0, RoomSize - 1, c.Y
	case c.Y == 0:
		return 0, -1, c.X, RoomSize - 1
	case c.X == RoomSize-1:
		return 1, 0, 0, c.Y
	default:
		return 0, 1, c.X, 0
	}
}

// collectExitTransfers lists the creeps on exit tiles whose next room exists. The arrival tile
// is not checked for creeps, as in global.js; a wall there (rooms whose exits do not line up)
// keeps the creep where it is.
func collectExitTransfers(w *World, roomNames []string) []transfer {
	var out []transfer
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		creepIDs := make([]string, 0)
		for id, e := range room.Entities {
			if e.Type == TypeCreep && !e.Spawning && isAtEdge(e.X, e.Y) {
				creepIDs = append(creepIDs, id)
			}
		}
		sort.Strings(creepIDs)
		for _, id := range creepIDs {
			c := room.Entities[id]
			dx, dy, nx, ny := exitDestination(c)
			adjName, ok := AdjacentRoomName(rName, dx, dy)
			if !ok {
				continue
			}
			destRoom := w.Rooms[adjName]
			if destRoom == nil || destRoom.TerrainAt(nx, ny) == TerrainMaskWall {
				continue
			}
			out = append(out, transfer{creep: c, fromRoom: room, toRoom: destRoom, nx: nx, ny: ny})
		}
	}
	return out
}

func commitTransfers(w *World, transfers []transfer) {
	// Remove from the source rooms first, then insert into the destination rooms.
	for _, tr := range transfers {
		delete(tr.fromRoom.Entities, tr.creep.ID)
	}
	for _, tr := range transfers {
		tr.creep.Room = tr.toRoom.Name
		tr.creep.X = tr.nx
		tr.creep.Y = tr.ny
		tr.toRoom.Entities[tr.creep.ID] = tr.creep

		// Record cross-room incursion when a creep enters a room owned by another player.
		for _, ent := range tr.toRoom.Entities {
			if ent.Type == StructureController && ent.User != "" && ent.User != tr.creep.User {
				w.recordEventLocked(tr.toRoom.Name, "raid", fmt.Sprintf("%s %s entered %s", w.userNameLocked(tr.creep.User), tr.creep.Name, tr.toRoom.Name), tr.creep)
				break
			}
		}
	}
}
