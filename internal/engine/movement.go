package engine

import (
	"fmt"
	"slices"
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
func resolveMovement(w *World, moveIntents []MoveRequest, roomNames []string) {
	// Keep the last move intent per creep.
	byCreep := make(map[string]MoveRequest, len(moveIntents))
	for _, in := range moveIntents {
		byCreep[in.ActorID] = in
	}

	// Process each room independently in deterministic order: roomNames, the rooms not at rest.
	for _, rName := range roomNames {
		room := w.Rooms[rName]

		// Collect all live non-spawning creeps in the room.
		creepIDs := make([]string, 0)
		for id, e := range room.Entities {
			if e.IsCreepLike() && !e.Spawning {
				creepIDs = append(creepIDs, id)
			}
		}
		sort.Strings(creepIDs)

		// Desired destination for each moving creep: creepID -> tile index (y*50 + x).
		desired, towed := desiredDestinations(creepIDs, byCreep, room, &w.pulls)

		// Fixed-point collision resolution:
		// 1) If multiple creeps target the same tile, the first in claimOrder wins.
		// 2) If a creep targets a tile occupied by a stationary creep, cancel it.
		safeOwner := safeModeOwner(w, room)
		resolveDestinationConflicts(claimOrder(creepIDs, desired, towed, room), desired, room, safeOwner)

		// Commit surviving moves and add terrain fatigue.
		commitRoomMoves(w, creepIDs, desired, towed, room, safeOwner)

		// Decay fatigue for all live creeps in the room by 2 * active PartMove parts.
		decayMovementFatigue(creepIDs, room)
	}

	// Room transitions (creeps/tick.js, global.js): every creep on an exit tile at the end of
	// movement crosses to the mirrored tile of the next room, moved this tick or not and
	// whoever stands there. A creep left on an exit tile so bounces back and forth.
	commitTransfers(w, collectExitTransfers(w, roomNames))
}

// desiredDestinations is each moving creep's target tile. A creep moving onto its puller's
// tile (movement.js: _pulled, and the puller's _pull pointing back) may move however tired and
// without MOVE parts; towed maps each such creep to its puller.
func desiredDestinations(creepIDs []string, byCreep map[string]MoveRequest, room *Room, pulls *pullLinks) (desired map[string]int, towed map[string]string) {
	desired = make(map[string]int)
	towed = make(map[string]string)
	for _, id := range creepIDs {
		in, ok := byCreep[id]
		if !ok {
			continue
		}
		c := room.Entities[id]
		nx, ny, ok := moveTarget(c, in, room)
		if !ok || !room.IsWalkableFor(nx, ny, c.User, true) {
			continue
		}
		puller := pulls.pulledBy[id]
		if p := room.Entities[puller]; p != nil && pulls.pull[puller] == id && p.X == nx && p.Y == ny {
			towed[id] = puller
		} else if c.Type == TypeCreep && (c.Fatigue > 0 || c.CountActiveParts(PartMove) == 0) {
			continue
		}
		desired[id] = ny*RoomSize + nx
	}
	return desired, towed
}

// moveTarget is the tile a move intent heads for: a direction's neighbour, or an adjacent
// creep's tile (creeps/move.js intent.id).
func moveTarget(c *Entity, in MoveRequest, room *Room) (nx, ny int, ok bool) {
	if in.TargetID != "" {
		t := room.Entities[in.TargetID]
		if t == nil || t.Type != TypeCreep || ChebyshevDist(c.X, c.Y, t.X, t.Y) != 1 {
			return 0, 0, false
		}
		return t.X, t.Y, true
	}
	if in.Direction < Top || in.Direction > TopLeft {
		return 0, 0, false
	}
	return c.X + DirDX[in.Direction], c.Y + DirDY[in.Direction], true
}

// claimOrder is the order creeps claim contested tiles in, following movement.js check:
//   - rate1: 100 when the creep on the contested tile is moving onto this creep's tile (a
//     swap), otherwise the number of creeps moving onto this creep's tile (its queue);
//   - rate2: being towed; rate3: pulling;
//   - rate4: MOVE power over weight (non-MOVE, non-CARRY parts plus loaded CARRY, at least 1).
//
// Each rate is a property of the creep, not of the tile it contests, so one global order
// gives every tile the creep the reference would pick. Ties fall back to creep ID where the
// reference keeps intent order.
func claimOrder(creepIDs []string, desired map[string]int, towed map[string]string, room *Room) []string {
	claims := make(map[int]int, len(desired))
	for _, dest := range desired {
		claims[dest]++
	}
	movingFrom := make(map[int][]int) // tile -> destinations of the creeps moving off it
	for id, dest := range desired {
		c := room.Entities[id]
		movingFrom[c.Y*RoomSize+c.X] = append(movingFrom[c.Y*RoomSize+c.X], dest)
	}
	pulling := make(map[string]bool, len(towed))
	for _, p := range towed {
		pulling[p] = true
	}
	type rates struct {
		queue          int
		towed, pulling bool
		moves, weight  int
	}
	r := make(map[string]rates, len(desired))
	for _, id := range creepIDs {
		dest, ok := desired[id]
		if !ok {
			continue
		}
		c := room.Entities[id]
		here := c.Y*RoomSize + c.X
		queue := claims[here]
		if slices.Contains(movingFrom[dest], here) {
			queue = 100
		}
		r[id] = rates{
			queue:   queue,
			towed:   towed[id] != "",
			pulling: pulling[id],
			moves:   bodyPower(c.Body, PartMove, "fatigue", 1),
			weight:  max(creepHeavyParts(c), 1),
		}
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	out := slices.Clone(creepIDs)
	slices.SortStableFunc(out, func(a, b string) int {
		ra, rb := r[a], r[b]
		if c := rb.queue - ra.queue; c != 0 {
			return c
		}
		if c := b2i(rb.towed) - b2i(ra.towed); c != 0 {
			return c
		}
		if c := b2i(rb.pulling) - b2i(ra.pulling); c != 0 {
			return c
		}
		// rb.moves/rb.weight - ra.moves/ra.weight, without division.
		return rb.moves*ra.weight - ra.moves*rb.weight
	})
	return out
}

// safeModeOwner is the user whose safe mode covers the room this tick, or "".
func safeModeOwner(w *World, room *Room) string {
	if ctrl := room.FindController(); ctrl != nil && ctrl.User != "" && ctrl.SafeMode > w.GameTime {
		return ctrl.User
	}
	return ""
}

// resolveDestinationConflicts cancels moves until none clash: a contested tile goes to the
// first claimant in creepIDs, and no creep moves onto a creep that stays put. In a room under
// safe mode (movement.js checkObstacleAtXY) the owner's creeps are blocked only by the
// owner's own creeps, and share tiles with anyone else's.
func resolveDestinationConflicts(creepIDs []string, desired map[string]int, room *Room, safeOwner string) {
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

		// Tiles occupied by stationary creeps, and those holding one of the safe-mode owner's.
		stationary := make(map[int]bool)
		stationaryOwner := make(map[int]bool)
		for _, id := range creepIDs {
			if _, moving := desired[id]; !moving {
				c := room.Entities[id]
				stationary[c.Y*RoomSize+c.X] = true
				if safeOwner != "" && c.User == safeOwner {
					stationaryOwner[c.Y*RoomSize+c.X] = true
				}
			}
		}

		// Cancel any move into a stationary creep's tile.
		for _, id := range creepIDs {
			dest, ok := desired[id]
			if !ok {
				continue
			}
			blocked := stationary[dest]
			if safeOwner != "" && room.Entities[id].User == safeOwner {
				blocked = stationaryOwner[dest]
			}
			if blocked {
				delete(desired, id)
				changed = true
			}
		}

		if !changed {
			break
		}
	}
}

func commitRoomMoves(w *World, creepIDs []string, desired map[string]int, towed map[string]string, room *Room, safeOwner string) {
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
			wear := RoadWearout * len(c.Body)
			if c.Type == TypePowerCreep {
				wear = RoadWearoutPowerCreep
			}
			road.NextDecayTime = max(road.NextDecayTime-int64(wear), 1)
		}

		// movement.js execute: stepping onto another user's construction site destroys it
		// and drops half its progress as energy, unless someone else's safe mode covers the
		// room.
		if safeOwner == "" || safeOwner == c.User {
			trampleSite(w, room, c, nx, ny)
		}

		// movement.js: a step from inside the room onto an exit tile costs no fatigue.
		if isAtEdge(nx, ny) && !fromEdge {
			c.Fatigue = 0
			continue
		}
		heavy := creepHeavyParts(c)
		if heavy > 0 {
			mult := terrainFatigueMultiplier(room, nx, ny)
			fatigueBearer(c, towed, room).Fatigue += heavy * mult
		}
	}
}

// trampleSite removes a construction site of another user under a creep that just stepped
// onto (x, y), dropping floor(progress/2) energy when progress is over 1.
func trampleSite(w *World, room *Room, c *Entity, x, y int) {
	for id, e := range room.Entities {
		if e.Type != TypeConstructionSite || e.X != x || e.Y != y || e.User == c.User {
			continue
		}
		delete(room.Entities, id)
		if e.Progress > 1 {
			dropResource(w, room, x, y, ResourceEnergy, e.Progress/2)
		}
		return
	}
}

func decayMovementFatigue(creepIDs []string, room *Room) {
	for _, id := range creepIDs {
		c := room.Entities[id]
		if c.Fatigue > 0 {
			moves := bodyPower(c.Body, PartMove, "fatigue", 1)
			c.Fatigue -= moves * 2
			if c.Fatigue < 0 {
				c.Fatigue = 0
			}
		}
	}
}

// creepHeavyParts is a creep's weight as movement.js counts it: every part but MOVE and CARRY,
// dead or alive, plus calcResourcesWeight's loaded CARRY parts, filled from the back of the body,
// each living one holding CarryCapacity times its boost's capacity; dead ones hold nothing.
func creepHeavyParts(c *Entity) int {
	weight := 0
	for _, bp := range c.Body {
		if bp.Type != PartMove && bp.Type != PartCarry {
			weight++
		}
	}
	load := c.UsedCapacity("")
	for i := len(c.Body) - 1; i >= 0 && load > 0; i-- {
		bp := c.Body[i]
		if bp.Type != PartCarry || bp.Hits <= 0 {
			continue
		}
		boost := 1.0
		if m := Boosts[PartCarry][bp.Boost]["capacity"]; m > 0 {
			boost = m
		}
		load -= min(load, int(CarryCapacity*boost))
		weight++
	}
	return weight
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
	case StructureRoad, StructureContainer, TypeResource, TypeTombstone, TypeRuin:
		return false
	case TypeConstructionSite:
		// movement.js checkObstacleAtXY: a mover's own site of an obstacle type blocks it.
		return moverUser != "" && e.User == moverUser && obstacleTypes[e.StructureType]
	case StructureRampart:
		return !e.IsPublic && moverUser != "" && e.User != "" && e.User != moverUser
	case TypeCreep:
		return !e.Spawning
	case TypePowerCreep:
		return true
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
			// creeps/tick.js: NPC creeps never leave their room.
			if e.IsCreepLike() && !e.Spawning && isAtEdge(e.X, e.Y) && !IsNPC(e.User) {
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
		tr.fromRoom.logEvent(EventExit, tr.creep.ID, map[string]any{"room": tr.toRoom.Name, "x": tr.nx, "y": tr.ny})
	}
	for _, tr := range transfers {
		tr.creep.Room = tr.toRoom.Name
		tr.creep.X = tr.nx
		tr.creep.Y = tr.ny
		tr.toRoom.Entities[tr.creep.ID] = tr.creep
		// Where it got what it carries is a tile of the room it left.
		if tr.creep.energyFrom.Type != "" {
			tr.creep.energyFrom = FlowEnd{X: tr.nx, Y: tr.ny, Type: EndExit}
		}
		if tr.creep.mineralFrom.Type != "" {
			tr.creep.mineralFrom = FlowEnd{X: tr.nx, Y: tr.ny, Type: EndExit}
		}

		// Record cross-room incursion when a creep enters a room owned by another player.
		for _, ent := range tr.toRoom.Entities {
			if ent.Type == StructureController && ent.User != "" && ent.User != tr.creep.User {
				w.recordEventLocked(tr.toRoom.Name, "raid", fmt.Sprintf("%s %s entered %s", w.userNameLocked(tr.creep.User), tr.creep.Name, tr.toRoom.Name), tr.creep)
				break
			}
		}
	}
}

// fatigueBearer is the creep a move's fatigue lands on (creeps/_add-fatigue.js): a towed
// creep's goes to its puller, along the chain.
func fatigueBearer(c *Entity, towed map[string]string, room *Room) *Entity {
	for seen := 0; seen < MaxCreepSize && towed[c.ID] != ""; seen++ {
		p := room.Entities[towed[c.ID]]
		if p == nil {
			break
		}
		c = p
	}
	return c
}

// pullLinks are a tick's Creep.pull links: pull[puller] = towed creep, pulledBy[towed] = puller.
type pullLinks struct {
	pull, pulledBy map[string]string
}

// add is movement.js addPulling: the link is skipped when the towed creep already pulls,
// directly or along a chain, the puller.
func (p *pullLinks) add(puller, towed string) {
	for t := towed; t != ""; t = p.pull[t] {
		if t == puller {
			return
		}
	}
	if p.pull == nil {
		p.pull, p.pulledBy = map[string]string{}, map[string]string{}
	}
	if old, ok := p.pull[puller]; ok {
		delete(p.pulledBy, old) // a later pull replaces an earlier one, as intents.set does
	}
	p.pull[puller] = towed
	p.pulledBy[towed] = puller
}

func (p *pullLinks) reset() {
	clear(p.pull)
	clear(p.pulledBy)
}
