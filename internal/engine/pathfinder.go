package engine

import (
	"slices"
)

// CostMatrix stores per-tile pathfinding cost overrides for a 50x50 room.
// A value of 0 uses the default terrain/structure cost; 255 marks a tile impassable.
type CostMatrix struct {
	Bits [RoomSize * RoomSize]uint8
}

// NewCostMatrix returns a zero-initialized CostMatrix.
func NewCostMatrix() *CostMatrix {
	return &CostMatrix{}
}

// Set assigns a movement cost (0..255) to tile (x, y).
func (cm *CostMatrix) Set(x, y int, cost uint8) {
	if !InBounds(x, y) {
		return
	}
	cm.Bits[y*RoomSize+x] = cost
}

// Get returns the movement cost override at (x, y), or 255 if out of bounds.
func (cm *CostMatrix) Get(x, y int) uint8 {
	if !InBounds(x, y) {
		return 255
	}
	return cm.Bits[y*RoomSize+x]
}

// CostMatrixWords is the length of a serialized CostMatrix: 2,500 bytes as uint32s.
const CostMatrixWords = RoomSize * RoomSize / 4

// Serialize is path-finder.js serialize: the costs in the reference's x*50+y byte order,
// read four at a time as little-endian uint32s.
func (cm *CostMatrix) Serialize() [CostMatrixWords]uint32 {
	var words [CostMatrixWords]uint32
	for x := range RoomSize {
		for y := range RoomSize {
			i := x*RoomSize + y
			words[i/4] |= uint32(cm.Bits[y*RoomSize+x]) << (8 * (i % 4))
		}
	}
	return words
}

// DeserializeCostMatrix is CostMatrix.deserialize, the inverse of Serialize.
func DeserializeCostMatrix(words [CostMatrixWords]uint32) *CostMatrix {
	cm := NewCostMatrix()
	for x := range RoomSize {
		for y := range RoomSize {
			i := x*RoomSize + y
			cm.Bits[y*RoomSize+x] = uint8(words[i/4] >> (8 * (i % 4)))
		}
	}
	return cm
}

// Clone returns a deep copy of the CostMatrix.
func (cm *CostMatrix) Clone() *CostMatrix {
	cp := *cm
	return &cp
}

// Goal specifies a target tile and acceptable Chebyshev range for pathfinding.
type Goal struct {
	X     int
	Y     int
	Range int
}

// PathOpts configures SearchPath behavior.
type PathOpts struct {
	PlainCost    uint8
	SwampCost    uint8
	MaxOps       int
	IgnoreCreeps bool
	IgnoreRoads  bool
	CostMatrix   *CostMatrix
	Flee         bool
	MoverUser    string
	// GameTime is the current tick, set by callers that apply the mover's safe mode (rooms.js
	// makePathfindingGrid2: in a room under the mover's own safe mode only the mover's own
	// creeps block). Zero leaves every creep blocking.
	GameTime int64
}

// blocks reports whether object e is an obstacle for this search.
func (o PathOpts) blocks(room *Room, e *Entity) bool {
	if e.Type == TypeCreep {
		return o.creepBlocks(room, e)
	}
	return e.IsObstacle(o.MoverUser)
}

// creepBlocks reports whether creep e is an obstacle for this search.
func (o PathOpts) creepBlocks(room *Room, e *Entity) bool {
	if o.IgnoreCreeps || e.Spawning {
		return false
	}
	if o.GameTime > 0 && o.MoverUser != "" && e.User != o.MoverUser {
		if ctrl := room.FindController(); ctrl != nil && ctrl.User == o.MoverUser && ctrl.SafeMode > o.GameTime {
			return false
		}
	}
	return true
}

// PathStep represents one step along a computed path.
type PathStep struct {
	X         int
	Y         int
	DX        int
	DY        int
	Direction int
}

// PathResult is returned by SearchPath.
type PathResult struct {
	Path       []PathStep
	Ops        int
	Cost       int
	Incomplete bool
}

type astarNode struct {
	idx int
	g   int
	f   int
	tie int
}

type astarHeap []astarNode

func (a astarNode) before(b astarNode) bool {
	if a.f != b.f {
		return a.f < b.f
	}
	if a.tie != b.tie {
		return a.tie < b.tie
	}
	if a.g != b.g {
		return a.g > b.g
	}
	return a.idx < b.idx
}

func (h *astarHeap) push(node astarNode) {
	i := len(*h)
	nodes := append(*h, node)
	for i > 0 {
		parent := (i - 1) / 2
		if !node.before(nodes[parent]) {
			break
		}
		nodes[i] = nodes[parent]
		i = parent
	}
	nodes[i] = node
	*h = nodes
}

func (h *astarHeap) pop() astarNode {
	nodes := *h
	n := len(nodes) - 1
	top, last := nodes[0], nodes[n]
	i := 0
	for child := 1; child < n; child = 2*i + 1 {
		if child+1 < n && nodes[child+1].before(nodes[child]) {
			child++
		}
		if !nodes[child].before(last) {
			break
		}
		nodes[i] = nodes[child]
		i = child
	}
	nodes[i] = last
	*h = nodes[:n]
	return top
}

// SearchPath runs A* over a 50x50 room grid from (startX, startY) to the nearest Goal.
func SearchPath(room *Room, startX, startY int, goals []Goal, opts PathOpts) PathResult {
	if !validPathRequest(room, startX, startY, goals) {
		return PathResult{Incomplete: true}
	}

	plainCost, swampCost, maxOps := defaultPathCosts(opts)

	// Precompute tile costs for fast lookup during A*.
	tileCost := buildMovementCosts(room, swampCost, plainCost, opts)

	// Minimum possible step cost for admissible heuristic.
	minStepCost := minimumStepCost(plainCost, swampCost, opts)

	heuristic := goalHeuristic(opts, goals, minStepCost)

	isGoal := goalPredicate(opts, goals)

	if isGoal(startX, startY) {
		return PathResult{}
	}

	var gScore [RoomSize * RoomSize]int
	var parent [RoomSize * RoomSize]int
	var closed [RoomSize * RoomSize]bool
	resetSearchScores(&gScore, &parent)

	startIdx := startY*RoomSize + startX
	gScore[startIdx] = 0
	startH := heuristic(startX, startY)

	tieBreak := pathTieBreaker(goals, opts)

	open := make(astarHeap, 1, 64)
	open[0] = astarNode{idx: startIdx, f: startH, tie: tieBreak(startX, startY)}

	bestIdx := startIdx
	bestH := startH
	ops := 0

	for len(open) > 0 && ops < maxOps {
		cur := open.pop()
		if closed[cur.idx] {
			continue
		}
		closed[cur.idx] = true
		ops++

		cx, cy := cur.idx%RoomSize, cur.idx/RoomSize
		if cur.idx != startIdx && isGoal(cx, cy) {
			return PathResult{
				Path:       reconstructPath(startIdx, cur.idx, parent[:]),
				Ops:        ops,
				Cost:       cur.g,
				Incomplete: false,
			}
		}

		if h := heuristic(cx, cy); h < bestH {
			bestH = h
			bestIdx = cur.idx
		}

		for d := Top; d <= TopLeft; d++ {
			nx, ny := cx+DirDX[d], cy+DirDY[d]
			if !InBounds(nx, ny) || !borderStepAllowed(cx, cy, nx, ny) {
				continue
			}
			nIdx := ny*RoomSize + nx
			if closed[nIdx] {
				continue
			}
			cost := tileCost[nIdx]
			if cost == 255 {
				continue
			}
			ng := cur.g + int(cost)
			if ng < gScore[nIdx] {
				gScore[nIdx] = ng
				parent[nIdx] = cur.idx
				nf := ng + heuristic(nx, ny)
				open.push(astarNode{idx: nIdx, g: ng, f: nf, tie: tieBreak(nx, ny)})
			}
		}
	}

	// Goal not reached within maxOps or unreachable: return best partial path.
	return PathResult{
		Path:       reconstructPath(startIdx, bestIdx, parent[:]),
		Ops:        ops,
		Cost:       gScore[bestIdx],
		Incomplete: true,
	}
}

// resetSearchScores marks every tile of a room search unreached: infinite g score and no
// parent.
func resetSearchScores(gScore, parent *[RoomSize * RoomSize]int) {
	const inf = 1 << 29
	for i := range gScore {
		gScore[i] = inf
		parent[i] = -1
	}
}

// StepCosts is what a search with opts pays to enter a plain and a swamp tile.
func StepCosts(opts PathOpts) (plain, swamp uint8) {
	plain, swamp, _ = defaultPathCosts(opts)
	return plain, swamp
}

func defaultPathCosts(opts PathOpts) (uint8, uint8, int) {
	plainCost := opts.PlainCost
	if plainCost == 0 {
		plainCost = 2
	}
	swampCost := opts.SwampCost
	if swampCost == 0 {
		swampCost = 10
	}
	maxOps := opts.MaxOps
	if maxOps <= 0 {
		maxOps = 2000
	}
	return plainCost, swampCost, maxOps
}

func buildMovementCosts(room *Room, swampCost uint8, plainCost uint8, opts PathOpts) [RoomSize * RoomSize]uint8 {
	var tileCost [RoomSize * RoomSize]uint8
	for i := range RoomSize * RoomSize {
		switch room.Terrain[i] {
		case TerrainMaskWall:
			tileCost[i] = 255
		case TerrainMaskSwamp:
			tileCost[i] = swampCost
		default:
			tileCost[i] = plainCost
		}
	}

	// Overlay roads, then obstacles. A road costs 1 even on a wall tile (a tunnel), unless
	// roads are ignored.
	if !opts.IgnoreRoads {
		for _, e := range room.Entities {
			if e.Type == StructureRoad && InBounds(e.X, e.Y) {
				tileCost[e.Y*RoomSize+e.X] = 1
			}
		}
	}
	for _, e := range room.Entities {
		if InBounds(e.X, e.Y) && e.Type != StructureRoad && opts.blocks(room, e) {
			tileCost[e.Y*RoomSize+e.X] = 255
		}
	}

	// Apply explicit CostMatrix overrides last.
	if opts.CostMatrix != nil {
		for i := range RoomSize * RoomSize {
			if c := opts.CostMatrix.Bits[i]; c != 0 {
				tileCost[i] = c
			}
		}
	}
	return tileCost
}

func minimumStepCost(plainCost uint8, swampCost uint8, opts PathOpts) int {
	minStepCost := min(int(swampCost), int(plainCost))
	if !opts.IgnoreRoads && minStepCost > 1 {
		minStepCost = 1
	}
	if opts.CostMatrix != nil && minStepCost > 1 {
		for i := range RoomSize * RoomSize {
			if c := opts.CostMatrix.Bits[i]; c > 0 && c < 255 && int(c) < minStepCost {
				minStepCost = int(c)
				if minStepCost == 1 {
					break
				}
			}
		}
	}
	if minStepCost < 1 {
		minStepCost = 1
	}
	return minStepCost
}

func goalHeuristic(opts PathOpts, goals []Goal, minStepCost int) func(x, y int) int {
	heuristic := func(x, y int) int {
		if opts.Flee {
			// Want to reach at least g.Range away from every goal.
			rem := 0
			for _, g := range goals {
				d := ChebyshevDist(x, y, g.X, g.Y)
				if d < g.Range && g.Range-d > rem {
					rem = g.Range - d
				}
			}
			return rem * minStepCost
		}
		best := 1 << 30
		for _, g := range goals {
			d := max(ChebyshevDist(x, y, g.X, g.Y)-g.Range, 0)
			if d < best {
				best = d
			}
		}
		return best * minStepCost
	}
	return heuristic
}

func goalPredicate(opts PathOpts, goals []Goal) func(x, y int) bool {
	isGoal := func(x, y int) bool {
		if opts.Flee {
			for _, g := range goals {
				if ChebyshevDist(x, y, g.X, g.Y) < g.Range {
					return false
				}
			}
			return true
		}
		for _, g := range goals {
			if ChebyshevDist(x, y, g.X, g.Y) <= g.Range {
				return true
			}
		}
		return false
	}
	return isGoal
}

func pathTieBreaker(goals []Goal, opts PathOpts) func(x, y int) int {
	tieBreak := func(x, y int) int {
		best := 1 << 30
		for _, g := range goals {
			d := abs(x-g.X) + abs(y-g.Y)
			if d < best {
				best = d
			}
		}
		if opts.Flee {
			return -best
		}
		return best
	}
	return tieBreak
}

func reconstructPath(startIdx, endIdx int, parent []int) []PathStep {
	if endIdx == startIdx || endIdx < 0 {
		return nil
	}
	var rev []int
	for cur := endIdx; cur != startIdx && cur >= 0; cur = parent[cur] {
		rev = append(rev, cur)
	}
	if len(rev) == 0 {
		return nil
	}
	steps := make([]PathStep, 0, len(rev))
	px, py := startIdx%RoomSize, startIdx/RoomSize
	for _, r := range slices.Backward(rev) {
		nx, ny := r%RoomSize, r/RoomSize
		dx, dy := nx-px, ny-py
		steps = append(steps, PathStep{
			X:         nx,
			Y:         ny,
			DX:        dx,
			DY:        dy,
			Direction: DirectionTo(px, py, nx, ny),
		})
		px, py = nx, ny
	}
	return steps
}

// FindDirection returns the next movement direction (1..8) from (fromX, fromY) toward (toX, toY),
// or 0 if already at the destination (or adjacent to an impassable destination) or if no path exists.
func FindDirection(room *Room, fromX, fromY, toX, toY int, ignoreCreeps bool) int {
	return FindDirectionFor(room, fromX, fromY, toX, toY, ignoreCreeps, "")
}

// FindDirectionFor returns the next movement direction (1..8) from (fromX, fromY) toward (toX, toY)
// for moverUser (respecting hostile Ramparts), or 0 if already at the destination (or adjacent to
// an impassable destination) or if no path exists.
func FindDirectionFor(room *Room, fromX, fromY, toX, toY int, ignoreCreeps bool, moverUser string) int {
	if room == nil || !InBounds(fromX, fromY) || !InBounds(toX, toY) {
		return 0
	}
	if fromX == toX && fromY == toY {
		return 0
	}
	rng := 0
	if !room.IsWalkableFor(toX, toY, moverUser, ignoreCreeps) {
		rng = 1
	}
	res := SearchPath(room, fromX, fromY, []Goal{{X: toX, Y: toY, Range: rng}}, PathOpts{
		IgnoreCreeps: ignoreCreeps,
		MoverUser:    moverUser,
	})
	if len(res.Path) == 0 {
		return 0
	}
	return res.Path[0].Direction
}

func validPathRequest(room *Room, x, y int, goals []Goal) bool {
	return room != nil && InBounds(x, y) && len(goals) > 0
}

// goalBlockedMaxRange bounds GoalTilesBlocked to small goal squares.
const goalBlockedMaxRange = 3

// GoalTilesBlocked reports whether no tile within g.Range of g is passable
// under the cost rules SearchPath uses for opts. A search that starts exactly
// one step outside that range then returns an empty path without needing to
// flood the room. It is conservative: an explicit CostMatrix, flee goals or a
// large range report false.
func GoalTilesBlocked(room *Room, g Goal, opts PathOpts) bool {
	if room == nil || opts.CostMatrix != nil || opts.Flee || g.Range < 0 || g.Range > goalBlockedMaxRange {
		return false
	}
	var open goalTiles
	n := passableGoalTiles(room, g, opts, &open)
	if n == 0 {
		return true
	}
	for _, e := range room.Entities {
		if !InBounds(e.X, e.Y) || ChebyshevDist(e.X, e.Y, g.X, g.Y) > g.Range {
			continue
		}
		if !opts.blocks(room, e) {
			continue
		}
		n = removeGoalTile(&open, n, e.Y*RoomSize+e.X)
		if n == 0 {
			return true
		}
	}
	return false
}

// goalTiles holds the tile indexes of a goal square of range at most goalBlockedMaxRange.
type goalTiles [(2*goalBlockedMaxRange + 1) * (2*goalBlockedMaxRange + 1)]int

// passableGoalTiles fills open with the in-bounds tiles within g.Range of g that are not
// wall, or are wall under a road the search uses, and returns how many there are.
func passableGoalTiles(room *Room, g Goal, opts PathOpts, open *goalTiles) int {
	n := 0
	for y := g.Y - g.Range; y <= g.Y+g.Range; y++ {
		for x := g.X - g.Range; x <= g.X+g.Range; x++ {
			if InBounds(x, y) && (room.Terrain[y*RoomSize+x] != TerrainMaskWall || !opts.IgnoreRoads && room.HasRoad(x, y)) {
				open[n] = y*RoomSize + x
				n++
			}
		}
	}
	return n
}

// removeGoalTile removes tile idx from the first n entries of open, if present, by swapping
// in the last entry, and returns the new count.
func removeGoalTile(open *goalTiles, n, idx int) int {
	for i := 0; i < n; i++ {
		if open[i] == idx {
			open[i] = open[n-1]
			n--
			break
		}
	}
	return n
}
