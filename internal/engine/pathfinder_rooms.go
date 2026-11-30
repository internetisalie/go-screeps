package engine

import (
	"math"
	"slices"
)

// Room-spanning search, after the native PathFinder (@screeps/driver/native/src/pf.cc): tiles
// carry world coordinates, so x=49 of one room and x=0 of the room east of it are neighbours.
// The search is plain A* rather than the native jump-point search, so ops counts and ties
// can differ; costs, border rules, the room limit and the heuristic follow the native code.

const (
	DefaultMaxRooms        = 16
	MaxRoomsLimit          = 64
	DefaultHeuristicWeight = 1.2
)

// RoomGoal is a goal tile in a named room.
type RoomGoal struct {
	Room  string
	X, Y  int
	Range int
}

// RoomPathStep is one tile of a room-spanning path.
type RoomPathStep struct {
	Room string
	X, Y int
}

// RoomsPathOpts configures SearchPathRooms.
type RoomsPathOpts struct {
	MaxOps          int
	MaxRooms        int
	Flee            bool
	HeuristicWeight float64
}

// RoomsPathResult is returned by SearchPathRooms.
type RoomsPathResult struct {
	Path       []RoomPathStep
	Ops        int
	Cost       int
	Incomplete bool
}

// RoomCostsFunc returns the step cost of every tile of a room (255 blocks a tile), or nil when
// the search may not enter the room. It is called at most once per room per search.
type RoomCostsFunc func(room string) (*[RoomSize * RoomSize]uint8, error)

// RoomCosts returns the per-tile step costs SearchPath uses for a room: terrain, roads,
// obstacles and creeps per opts, then opts.CostMatrix.
func RoomCosts(room *Room, opts PathOpts) [RoomSize * RoomSize]uint8 {
	plain, swamp, _ := defaultPathCosts(opts)
	return buildMovementCosts(room, swamp, plain, opts)
}

// ObjectCostMatrix is a room's objects as a CostMatrix (rooms.js getPathfindingGrid2): roads 1
// unless opts.IgnoreRoads, obstacles 255, and creeps 255 unless opts.IgnoreCreeps. Terrain is
// left at 0, for the search to fill in.
func ObjectCostMatrix(room *Room, opts PathOpts) *CostMatrix {
	cm := NewCostMatrix()
	for _, e := range room.Entities {
		if !InBounds(e.X, e.Y) {
			continue
		}
		switch {
		case e.Type == StructureRoad:
			if !opts.IgnoreRoads && cm.Get(e.X, e.Y) == 0 {
				cm.Set(e.X, e.Y, 1)
			}
		case e.Type == TypeCreep && opts.IgnoreCreeps:
		case e.IsObstacle(opts.MoverUser):
			cm.Set(e.X, e.Y, 255)
		}
	}
	return cm
}

// TerrainCosts is RoomCosts for a room the searcher cannot see: terrain and opts.CostMatrix
// only.
func TerrainCosts(room *Room, opts PathOpts) [RoomSize * RoomSize]uint8 {
	plain, swamp, _ := defaultPathCosts(opts)
	return buildMovementCosts(&Room{Terrain: room.Terrain}, swamp, plain, opts)
}

type searchRoom struct {
	name   string
	wx, wy int
	cost   *[RoomSize * RoomSize]uint8
	g      [RoomSize * RoomSize]int
	parent [RoomSize * RoomSize]int
	closed [RoomSize * RoomSize]bool
}

type roomSearch struct {
	rooms    []*searchRoom
	index    map[[2]int]int // room world coords -> index+1; -1 blocked
	maxRooms int
	costs    RoomCostsFunc
	err      error
	open     astarHeap // nodes awaiting expansion
}

func floorDiv50(v int) int {
	if v < 0 {
		return (v - (RoomSize - 1)) / RoomSize
	}
	return v / RoomSize
}

func mod50(v int) int {
	return v - floorDiv50(v)*RoomSize
}

// room returns the search's index for the room holding world tile (X, Y), loading it on
// first use, or -1 when it is blocked, unknown or past maxRooms.
func (s *roomSearch) room(X, Y int) int {
	key := [2]int{floorDiv50(X), floorDiv50(Y)}
	if i, ok := s.index[key]; ok {
		if i < 0 {
			return -1
		}
		return i - 1
	}
	if len(s.rooms) >= s.maxRooms || s.err != nil {
		return -1
	}
	name := FormatRoomCoords(key[0], key[1])
	cost, err := s.costs(name)
	if err != nil {
		s.err = err
		return -1
	}
	if cost == nil {
		s.index[key] = -1
		return -1
	}
	r := &searchRoom{name: name, wx: key[0], wy: key[1], cost: cost}
	for i := range r.g {
		r.g[i] = math.MaxInt
		r.parent[i] = -1
	}
	s.rooms = append(s.rooms, r)
	s.index[key] = len(s.rooms)
	return len(s.rooms) - 1
}

// node packs a room index and a local tile.
func node(room, x, y int) int { return room*RoomSize*RoomSize + y*RoomSize + x }

func (s *roomSearch) world(n int) (X, Y int) {
	r := s.rooms[n/(RoomSize*RoomSize)]
	local := n % (RoomSize * RoomSize)
	return r.wx*RoomSize + local%RoomSize, r.wy*RoomSize + local/RoomSize
}

// borderStepAllowed is pf.cc's portal-node rule: from an exit tile a creep can only cross
// straight into the next room or step back inward, never along the edge.
func borderStepAllowed(X, Y, nX, nY int) bool {
	switch lx, ly := mod50(X), mod50(Y); {
	case lx == 0:
		return (mod50(nX) != RoomSize-1 || Y == nY) && X != nX
	case lx == RoomSize-1:
		return (mod50(nX) != 0 || Y == nY) && X != nX
	case ly == 0:
		return (mod50(nY) != RoomSize-1 || X == nX) && Y != nY
	case ly == RoomSize-1:
		return (mod50(nY) != 0 || X == nX) && Y != nY
	}
	return true
}

// worldGoal is a RoomGoal in world tile coordinates, with a non-negative range.
type worldGoal struct{ X, Y, Range int }

// appendWorldGoals appends goals to wgoals in world tile coordinates, dropping any whose room
// name does not parse and clamping negative ranges to 0. The caller allocates wgoals so a
// small goal list can stay on its stack.
func appendWorldGoals(wgoals []worldGoal, goals []RoomGoal) []worldGoal {
	for _, g := range goals {
		gwx, gwy, ok := ParseRoomCoords(g.Room)
		if !ok {
			continue
		}
		wgoals = append(wgoals, worldGoal{gwx*RoomSize + g.X, gwy*RoomSize + g.Y, max(g.Range, 0)})
	}
	return wgoals
}

// roomGoals is the goal set of a room-spanning search, seeking or fleeing, with the weight
// its heuristic carries in open-list f scores.
type roomGoals struct {
	goals  []worldGoal
	flee   bool
	weight float64
}

// heuristic returns the unweighted distance estimate from world tile (X, Y): the tiles still
// to cover to reach the nearest goal's range, or when fleeing to leave every goal's range.
// Zero means (X, Y) satisfies the goals.
func (gs roomGoals) heuristic(X, Y int) int {
	if gs.flee {
		ret := 0
		for _, g := range gs.goals {
			if d := ChebyshevDist(X, Y, g.X, g.Y); d < g.Range {
				ret = max(ret, g.Range-d)
			}
		}
		return ret
	}
	ret := math.MaxInt
	for _, g := range gs.goals {
		ret = min(ret, max(ChebyshevDist(X, Y, g.X, g.Y)-g.Range, 0))
	}
	return ret
}

// tie returns the open-list tie-break for world tile (X, Y): the Manhattan distance to the
// nearest goal, negated when fleeing.
func (gs roomGoals) tie(X, Y int) int {
	best := math.MaxInt
	for _, g := range gs.goals {
		best = min(best, abs(X-g.X)+abs(Y-g.Y))
	}
	if gs.flee {
		return -best
	}
	return best
}

// weightedHeuristic returns heuristic(X, Y) scaled by the search's heuristic weight, as it
// enters an f score.
func (gs roomGoals) weightedHeuristic(X, Y int) int {
	return int(float64(gs.heuristic(X, Y)) * gs.weight)
}

// roomsSearchLimits returns opts' heuristic weight, op budget and room limit, with defaults
// for unset values and the room limit capped at MaxRoomsLimit.
func roomsSearchLimits(opts RoomsPathOpts) (weight float64, maxOps, maxRooms int) {
	weight = opts.HeuristicWeight
	if weight <= 0 {
		weight = DefaultHeuristicWeight
	}
	maxOps = opts.MaxOps
	if maxOps <= 0 {
		maxOps = 2000
	}
	maxRooms = opts.MaxRooms
	if maxRooms <= 0 {
		maxRooms = DefaultMaxRooms
	}
	maxRooms = min(maxRooms, MaxRoomsLimit)
	return weight, maxOps, maxRooms
}

// expand relaxes the neighbours of node n at world tile (X, Y), reached at cost g, pushing
// each improved one onto the open list. gs is passed rather than stored in s so that a small
// goal list need not escape to the heap.
func (s *roomSearch) expand(gs roomGoals, n, X, Y, g int) {
	for d := Top; d <= TopLeft; d++ {
		nX, nY := X+DirDX[d], Y+DirDY[d]
		if !borderStepAllowed(X, Y, nX, nY) {
			continue
		}
		ri := s.room(nX, nY)
		if ri < 0 {
			continue
		}
		r := s.rooms[ri]
		local := mod50(nY)*RoomSize + mod50(nX)
		c := r.cost[local]
		if c == 255 || r.closed[local] {
			continue
		}
		ng := g + int(c)
		if ng < r.g[local] {
			r.g[local] = ng
			r.parent[local] = n
			s.open.push(astarNode{idx: ri*RoomSize*RoomSize + local, g: ng, f: ng + gs.weightedHeuristic(nX, nY), tie: gs.tie(nX, nY)})
		}
	}
}

// path follows parent links back from node end to node start and returns the steps in
// travel order, excluding start.
func (s *roomSearch) path(start, end int) []RoomPathStep {
	var path []RoomPathStep
	for n := end; n != start && n >= 0; {
		r := s.rooms[n/(RoomSize*RoomSize)]
		local := n % (RoomSize * RoomSize)
		path = append(path, RoomPathStep{Room: r.name, X: local % RoomSize, Y: local / RoomSize})
		n = r.parent[local]
	}
	slices.Reverse(path)
	return path
}

// SearchPathRooms searches from (sx, sy) in startRoom to the nearest goal, crossing rooms.
// The path excludes the start tile. A start room the search cannot enter gives an empty,
// incomplete result; a start already at a goal gives an empty, complete one.
func SearchPathRooms(startRoom string, sx, sy int, goals []RoomGoal, opts RoomsPathOpts, costs RoomCostsFunc) (RoomsPathResult, error) {
	swx, swy, ok := ParseRoomCoords(startRoom)
	if !ok || !InBounds(sx, sy) || len(goals) == 0 {
		return RoomsPathResult{Incomplete: true}, nil
	}
	weight, maxOps, maxRooms := roomsSearchLimits(opts)
	gs := roomGoals{goals: appendWorldGoals(make([]worldGoal, 0, len(goals)), goals), flee: opts.Flee, weight: weight}

	oX, oY := swx*RoomSize+sx, swy*RoomSize+sy
	if gs.heuristic(oX, oY) == 0 {
		return RoomsPathResult{}, nil
	}
	s := &roomSearch{index: make(map[[2]int]int), maxRooms: maxRooms, costs: costs}
	startRoomIdx := s.room(oX, oY)
	if s.err != nil {
		return RoomsPathResult{}, s.err
	}
	if startRoomIdx < 0 {
		return RoomsPathResult{Incomplete: true}, nil
	}
	start := node(startRoomIdx, sx, sy)
	s.rooms[startRoomIdx].g[start%(RoomSize*RoomSize)] = 0
	s.rooms[startRoomIdx].closed[start%(RoomSize*RoomSize)] = true
	s.expand(gs, start, oX, oY, 0)

	best, bestH, bestG := start, gs.heuristic(oX, oY), 0
	ops := maxOps
	for len(s.open) > 0 && ops > 0 && s.err == nil {
		cur := s.open.pop()
		r := s.rooms[cur.idx/(RoomSize*RoomSize)]
		local := cur.idx % (RoomSize * RoomSize)
		if r.closed[local] {
			continue
		}
		r.closed[local] = true
		X, Y := s.world(cur.idx)
		h := gs.heuristic(X, Y)
		if h == 0 {
			best, bestH, bestG = cur.idx, 0, cur.g
			break
		}
		if h < bestH {
			best, bestH, bestG = cur.idx, h, cur.g
		}
		s.expand(gs, cur.idx, X, Y, cur.g)
		ops--
	}
	if s.err != nil {
		return RoomsPathResult{}, s.err
	}

	return RoomsPathResult{Path: s.path(start, best), Ops: maxOps - ops, Cost: bestG, Incomplete: bestH != 0}, nil
}

// LeadingRoomSteps returns the steps of path that stay in room before it first leaves it, as
// PathSteps from (fromX, fromY) — the part of a cross-room path moveTo follows (rooms.js
// _findPath2 cuts the path at the room's edge).
func LeadingRoomSteps(path []RoomPathStep, room string, fromX, fromY int) []PathStep {
	var steps []PathStep
	px, py := fromX, fromY
	for _, p := range path {
		if p.Room != room {
			break
		}
		steps = append(steps, PathStep{X: p.X, Y: p.Y, DX: p.X - px, DY: p.Y - py, Direction: DirectionTo(px, py, p.X, p.Y)})
		px, py = p.X, p.Y
	}
	return steps
}
