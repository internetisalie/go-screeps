package engine

import (
	"math"
	"math/rand"
	"sort"
	"strings"
)

// GenerateRoom creates a seeded biome with connected exits and reachable resources.
func (w *World) GenerateRoom(name string, seed int64) *Room {
	w.mu.Lock()
	defer w.mu.Unlock()

	name = strings.ToUpper(strings.TrimSpace(name))
	rng := rand.New(rand.NewSource(seed))
	noiseSeed := uint64(seed)*0x517cc1b727220a95 ^ 0x2545f4914f6cdd1d
	room := &Room{
		Name:     name,
		Entities: make(map[string]*Entity),
	}
	g := roomGenerator{Room: room, rng: rng, highway: w.generatesHighway(name)}
	g.seedTerrain(seed, noiseSeed)
	exits := g.carveExits(w)
	g.clearArea(25, 25, 4)
	g.connectExits(exits)
	switch kind := w.keeperRoomKind(name); {
	case g.highway:
		// A highway has no controller, sources or mineral.
	case kind != 0:
		g.placeKeeperResources(w, kind == 1)
	default:
		g.placeResources(w)
	}
	w.Rooms[name] = room
	return room
}

type roomGenerator struct {
	*Room
	rng       *rand.Rand
	reachable [RoomSize * RoomSize]bool
	// highway lays the room out as a highway: sparse rock, almost no swamp, no objects.
	highway bool
}

// generatesHighway says whether GenerateRoom lays out name as a highway room: a coordinate on
// a multiple of 10, in a world made with HighwayRooms on.
func (w *World) generatesHighway(name string) bool {
	_, _, ok := ParseRoomCoords(name)
	return w.HighwayRooms && ok && isHighwayRoom(name)
}

func (g *roomGenerator) seedTerrain(seed int64, noiseSeed uint64) {
	rng := g.rng
	// Pick one of 5 distinct room archetypes for rich terrain variety:
	// 0: Canyon / Ridge Valley   1: Marshland / Bayou   2: Fortress / Caldera
	// 3: Archipelago / Mesas     4: Twin Basins / Divide
	archetype := rng.Intn(5)
	wallFreq := 0.11 + rng.Float64()*0.07
	swampFreq := 0.10 + rng.Float64()*0.07
	angle := rng.Float64() * math.Pi // random ridge/river orientation

	var wallGrid [RoomSize * RoomSize]bool
	var swampGrid [RoomSize * RoomSize]bool

	// 1. Seed organic heightfields according to archetype.
	cosA, sinA := math.Cos(angle), math.Sin(angle)
	for y := range RoomSize {
		for x := range RoomSize {
			idx := y*RoomSize + x
			// Edge distance (0 on border, 24.5 at center).
			edgeDist := float64(min(min(x, RoomSize-1-x), min(y, RoomSize-1-y)))
			dx := float64(x) - 24.5
			dy := float64(y) - 24.5
			rCenter := math.Hypot(dx, dy) / 24.5
			// Rotated coordinate along ridge/river axis.
			perp := math.Abs(dx*sinA - dy*cosA)

			nWall := fbm2D(float64(x)*wallFreq, float64(y)*wallFreq, noiseSeed)
			nSwamp := fbm2D(float64(x)*swampFreq+31.7, float64(y)*swampFreq+19.3, noiseSeed^0xa5a5a5a5)

			isWall, isSwamp := archetypeTerrain(archetype, x, y, seed, noiseSeed, edgeDist, rCenter, perp, nWall, nSwamp)
			if g.highway {
				isWall, isSwamp = highwayTerrain(nWall, nSwamp)
			}
			// Natural organic outer border thickness (1-3 tiles deep).
			if edgeDist == 0 || (edgeDist <= 2 && nWall > 0.46) {
				isWall = true
			}
			// Keep central spawn basin gently open.
			if rCenter < 0.22 {
				isWall = false
			}

			wallGrid[idx] = isWall
			swampGrid[idx] = isSwamp && !isWall
		}
	}
	smoothGrid(&wallGrid, 3, 5, 4, true)
	smoothGrid(&swampGrid, 2, 5, 4, false)

	for i := range RoomSize * RoomSize {
		switch {
		case wallGrid[i]:
			g.Terrain[i] = TerrainMaskWall
		case swampGrid[i]:
			g.Terrain[i] = TerrainMaskSwamp
		default:
			g.Terrain[i] = TerrainMaskPlain
		}
	}
}

// highwayTerrain is a highway room's tile: the reference default map's highways are mostly
// plain, with about a third of an ordinary room's rock and almost no swamp (docs/world.md).
func highwayTerrain(nWall, nSwamp float64) (bool, bool) {
	return nWall > highwayWallCut, nSwamp > highwaySwampCut
}

// Noise cuts for highway terrain, tuned so the share of wall and swamp away from the room's
// edge matches the reference map's highways (TestHighwayRoomTerrain).
const (
	highwayWallCut  = 0.68
	highwaySwampCut = 0.80
)

func archetypeTerrain(archetype, x, y int, seed int64, noiseSeed uint64, edgeDist, rCenter, perp, nWall, nSwamp float64) (bool, bool) {
	isWall := false
	isSwamp := false

	switch archetype {
	case 0: // Canyon / Ridge Valley: sweeping mountain ridges framing a winding valley
		ridgeBias := 0.22 * math.Sin(perp*0.32)
		isWall = (nWall + ridgeBias) > 0.62
		isSwamp = nSwamp > 0.64
	case 1: // Marshland / Bayou: sparse rocks, expansive lush swamp basins
		isWall = nWall > 0.72
		isSwamp = nSwamp > 0.44
	case 2: // Fortress / Caldera: thick stepped outer mountain ring + open central plateau
		ringBias := 0.0
		if edgeDist < 6 {
			ringBias = (6.0 - edgeDist) * 0.09
		} else if rCenter < 0.42 {
			ringBias = -0.22
		}
		isWall = (nWall + ringBias) > 0.61
		isSwamp = nSwamp > 0.66
	case 3: // Archipelago / Mesas: crisp scattered rocky mesas & pillars
		nMesa := fbm2D(float64(x)*0.16, float64(y)*0.16, noiseSeed+7)
		isWall = nMesa > 0.63
		isSwamp = nSwamp > 0.58
	case 4: // Twin Basins: central ridge or swamp river splitting the room with passes
		band := math.Exp(-(perp * perp) / 26.0)
		if seed%2 == 0 {
			isWall = (nWall + band*0.30) > 0.64
			isSwamp = nSwamp > 0.62
		} else {
			isWall = nWall > 0.67
			isSwamp = (nSwamp + band*0.35) > 0.54
		}
	}
	return isWall, isSwamp
}

func smoothGrid(grid *[RoomSize * RoomSize]bool, passes, birth, survive int, keepBorder bool) {
	var next [RoomSize * RoomSize]bool
	for range passes {
		for y := range RoomSize {
			for x := range RoomSize {
				idx := y*RoomSize + x
				if x == 0 || x == RoomSize-1 || y == 0 || y == RoomSize-1 {
					next[idx] = keepBorder
					continue
				}
				cnt := 0
				for oy := -1; oy <= 1; oy++ {
					for ox := -1; ox <= 1; ox++ {
						if ox == 0 && oy == 0 {
							continue
						}
						if grid[(y+oy)*RoomSize+(x+ox)] {
							cnt++
						}
					}
				}
				if grid[idx] {
					next[idx] = cnt >= survive
				} else {
					next[idx] = cnt >= birth
				}
			}
		}
		*grid = next
	}
}

func (g *roomGenerator) carveExits(w *World) [][2]int {
	name := g.Name
	type edgeSpec struct {
		dir      int // 1=N, 3=E, 5=S, 7=W
		neighbor string
	}
	nbN, _ := AdjacentRoomName(name, 0, -1)
	nbE, _ := AdjacentRoomName(name, 1, 0)
	nbS, _ := AdjacentRoomName(name, 0, 1)
	nbW, _ := AdjacentRoomName(name, -1, 0)
	edges := []edgeSpec{
		{1, nbN},
		{3, nbE},
		{5, nbS},
		{7, nbW},
	}
	var exitAnchors [][2]int

	for _, e := range edges {
		if !w.InBounds(e.neighbor) {
			continue // the edge of the world: no exit faces out of the bounds
		}
		var openPositions []int
		if nb, exists := w.Rooms[e.neighbor]; exists && nb != nil {
			openPositions = g.copyExit(nb, e.dir)
		} else {
			openPositions = g.randomExit(e.dir)
		}
		exitAnchors = append(exitAnchors, edgeAnchors(openPositions, e.dir)...)
	}
	return exitAnchors
}

func (g *roomGenerator) copyExit(nb *Room, dir int) []int {
	var openPositions []int
	// Copy matching border exit openings from already-loaded neighbor room.
	for i := 2; i < RoomSize-2; i++ {
		var nbTile uint8
		switch dir {
		case 1:
			nbTile = nb.Terrain[(RoomSize-1)*RoomSize+i]
		case 5:
			nbTile = nb.Terrain[0*RoomSize+i]
		case 7:
			nbTile = nb.Terrain[i*RoomSize+(RoomSize-1)]
		case 3:
			nbTile = nb.Terrain[i*RoomSize+0]
		}
		if nbTile != TerrainMaskWall {
			g.carveExitTile(dir, i)
			openPositions = append(openPositions, i)
		}
	}
	return openPositions
}

func (g *roomGenerator) randomExit(dir int) []int {
	var openPositions []int
	rng := g.rng
	// Carve 1 or 2 varied exit passes (width 4..11) along this edge.
	numPasses := 1
	if rng.Intn(100) < 35 {
		numPasses = 2
	}
	for p := 0; p < numPasses; p++ {
		width := 4 + rng.Intn(8)
		var start int
		if numPasses == 2 {
			if p == 0 {
				start = 6 + rng.Intn(12)
			} else {
				start = 28 + rng.Intn(12)
			}
		} else {
			start = 8 + rng.Intn(34-width)
		}
		for i := start; i < start+width && i < RoomSize-2; i++ {
			g.carveExitTile(dir, i)
			openPositions = append(openPositions, i)
		}
	}
	return openPositions
}

func edgeAnchors(openPositions []int, dir int) [][2]int {
	var exitAnchors [][2]int
	if len(openPositions) > 0 {
		sort.Ints(openPositions)
		addAnchor := func(mid int) {
			switch dir {
			case 1:
				exitAnchors = append(exitAnchors, [2]int{mid, 2})
			case 5:
				exitAnchors = append(exitAnchors, [2]int{mid, RoomSize - 3})
			case 7:
				exitAnchors = append(exitAnchors, [2]int{2, mid})
			case 3:
				exitAnchors = append(exitAnchors, [2]int{RoomSize - 3, mid})
			}
		}
		runStart, runEnd := openPositions[0], openPositions[0]
		for i := 1; i < len(openPositions); i++ {
			if openPositions[i] <= runEnd+1 {
				if openPositions[i] > runEnd {
					runEnd = openPositions[i]
				}
			} else {
				addAnchor((runStart + runEnd) / 2)
				runStart, runEnd = openPositions[i], openPositions[i]
			}
		}
		addAnchor((runStart + runEnd) / 2)
	}
	return exitAnchors
}

func (g *roomGenerator) carveExitTile(dir, pos int) {
	if pos < 2 || pos > RoomSize-3 {
		return
	}
	switch dir {
	case 1: // North (y=0)
		for d := range 3 {
			g.Terrain[d*RoomSize+pos] = TerrainMaskPlain
		}
	case 5: // South (y=49)
		for d := range 3 {
			g.Terrain[(RoomSize-1-d)*RoomSize+pos] = TerrainMaskPlain
		}
	case 7: // West (x=0)
		for d := range 3 {
			g.Terrain[pos*RoomSize+d] = TerrainMaskPlain
		}
	case 3: // East (x=49)
		for d := range 3 {
			g.Terrain[pos*RoomSize+(RoomSize-1-d)] = TerrainMaskPlain
		}
	}
}

func (g *roomGenerator) clearArea(x, y, radius int) {
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			nx, ny := x+dx, y+dy
			if nx >= 2 && nx <= RoomSize-3 && ny >= 2 && ny <= RoomSize-3 {
				if dx*dx+dy*dy <= radius*radius+1 {
					g.Terrain[ny*RoomSize+nx] = TerrainMaskPlain
				}
			}
		}
	}
}

func (g *roomGenerator) bfsWalkable() [RoomSize * RoomSize]bool {
	var vis [RoomSize * RoomSize]bool
	queue := make([][2]int, 0, 1024)
	vis[25*RoomSize+25] = true
	queue = append(queue, [2]int{25, 25})
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				nx, ny := cur[0]+dx, cur[1]+dy
				if nx <= 0 || nx >= RoomSize-1 || ny <= 0 || ny >= RoomSize-1 {
					continue
				}
				idx := ny*RoomSize + nx
				if !vis[idx] && g.Terrain[idx] != TerrainMaskWall {
					vis[idx] = true
					queue = append(queue, [2]int{nx, ny})
				}
			}
		}
	}
	return vis
}

func (g *roomGenerator) connectExits(exitAnchors [][2]int) {
	vis := g.bfsWalkable()
	for _, tgt := range exitAnchors {
		if vis[tgt[1]*RoomSize+tgt[0]] {
			continue
		}
		g.carveCorridor(tgt, &vis)
		vis = g.bfsWalkable()
	}

	// Fill any isolated interior walkable pockets/lakes with solid wall.
	for y := 1; y < RoomSize-1; y++ {
		for x := 1; x < RoomSize-1; x++ {
			idx := y*RoomSize + x
			if !vis[idx] && g.Terrain[idx] != TerrainMaskWall {
				g.Terrain[idx] = TerrainMaskWall
			}
		}
	}
	g.reachable = vis
}

func (g *roomGenerator) carveCorridor(tgt [2]int, vis *[RoomSize * RoomSize]bool) {
	bestX, bestY := 25, 25
	bestD2 := 999999
	for y := 2; y < RoomSize-2; y++ {
		for x := 2; x < RoomSize-2; x++ {
			if !vis[y*RoomSize+x] {
				continue
			}
			d2 := (x-tgt[0])*(x-tgt[0]) + (y-tgt[1])*(y-tgt[1])
			if d2 < bestD2 {
				bestD2 = d2
				bestX, bestY = x, y
			}
		}
	}
	cx, cy := bestX, bestY
	for steps := 0; steps < 100 && (cx != tgt[0] || cy != tgt[1]); steps++ {
		g.clearArea(cx, cy, 1)
		if cx < tgt[0] {
			cx++
		} else if cx > tgt[0] {
			cx--
		}
		if cy < tgt[1] {
			cy++
		} else if cy > tgt[1] {
			cy--
		}
	}
	g.clearArea(tgt[0], tgt[1], 1)
}

func (g *roomGenerator) pickPOIInQuadrant(xMin, xMax, yMin, yMax int, used [][2]int) [2]int {
	var openCands, fallbackCands [][2]int
	for y := yMin; y <= yMax; y++ {
		for x := xMin; x <= xMax; x++ {
			idx := y*RoomSize + x
			if !g.reachable[idx] || g.Terrain[idx] == TerrainMaskWall || tooClose(x, y, used) {
				continue
			}
			walkableN := g.walkableNeighbors(x, y)
			if walkableN >= 5 && g.Terrain[idx] == TerrainMaskPlain {
				openCands = append(openCands, [2]int{x, y})
			} else if walkableN >= 3 {
				fallbackCands = append(fallbackCands, [2]int{x, y})
			}
		}
	}
	if len(openCands) > 0 {
		return openCands[g.rng.Intn(len(openCands))]
	}
	if len(fallbackCands) > 0 {
		return fallbackCands[g.rng.Intn(len(fallbackCands))]
	}
	return g.fallbackPOI(xMin, xMax, yMin, yMax, used)
}

func (g *roomGenerator) fallbackPOI(xMin, xMax, yMin, yMax int, used [][2]int) [2]int {
	var fallbackCands [][2]int
	// Ultra-rare fallback: scan whole reachable basin.
	for y := 5; y < RoomSize-5; y++ {
		for x := 5; x < RoomSize-5; x++ {
			if g.reachable[y*RoomSize+x] && !tooClose(x, y, used) {
				fallbackCands = append(fallbackCands, [2]int{x, y})
			}
		}
	}
	if len(fallbackCands) > 0 {
		return fallbackCands[g.rng.Intn(len(fallbackCands))]
	}
	return [2]int{(xMin + xMax) / 2, (yMin + yMax) / 2}
}

func tooClose(x, y int, used [][2]int) bool {
	if (x-25)*(x-25)+(y-25)*(y-25) < 49 { // keep >= 7 tiles from spawn center
		return true
	}
	for _, u := range used {
		if (x-u[0])*(x-u[0])+(y-u[1])*(y-u[1]) < 64 {
			return true
		}
	}
	return false
}

func (g *roomGenerator) walkableNeighbors(x, y int) int {
	walkableN := 0
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			if ox == 0 && oy == 0 {
				continue
			}
			if g.Terrain[(y+oy)*RoomSize+(x+ox)] != TerrainMaskWall {
				walkableN++
			}
		}
	}
	return walkableN
}

func (g *roomGenerator) placeResources(w *World) {
	room, name, rng := g.Room, g.Name, g.rng
	quadBounds := [4][4]int{
		{5, 22, 5, 22},   // NW
		{27, 44, 5, 22},  // NE
		{27, 44, 27, 44}, // SE
		{5, 22, 27, 44},  // SW
	}
	perm := rng.Perm(4)
	var usedPOIs [][2]int
	pickQ := func(qi int) [2]int {
		b := quadBounds[qi]
		p := g.pickPOIInQuadrant(b[0], b[1], b[2], b[3], usedPOIs)
		usedPOIs = append(usedPOIs, p)
		return p
	}
	s1 := pickQ(perm[0])
	s2 := pickQ(perm[2])
	ctrlPos := pickQ(perm[1])
	minPos := pickQ(perm[3])

	for _, pos := range [][2]int{s1, s2} {
		g.clearArea(pos[0], pos[1], 1)
		id := w.nextEntityID("src")
		room.Entities[id] = &Entity{
			ID:             id,
			Type:           TypeSource,
			Room:           name,
			X:              pos[0],
			Y:              pos[1],
			Energy:         SourceEnergyCapacity,
			EnergyCapacity: SourceEnergyCapacity,
		}
	}

	g.clearArea(ctrlPos[0], ctrlPos[1], 1)
	ctrlID := w.nextEntityID("ctrl")
	room.Entities[ctrlID] = &Entity{
		ID:            ctrlID,
		Type:          StructureController,
		Room:          name,
		X:             ctrlPos[0],
		Y:             ctrlPos[1],
		Level:         0,
		Progress:      0,
		ProgressTotal: 0,
	}

	g.clearArea(minPos[0], minPos[1], 1)
	minID := w.nextEntityID("min")
	room.Entities[minID] = &Entity{
		ID:          minID,
		Type:        TypeMineral,
		Room:        name,
		X:           minPos[0],
		Y:           minPos[1],
		MineralType: g.roomMineral(w),
	}
	density := pickDensity(rng.Float64())
	room.Entities[minID].Density = density
	room.Entities[minID].MineralAmount = MineralDensity[density]
}

// BaseMinerals are the seven minerals a room can have.
var BaseMinerals = []string{ResourceHydrogen, ResourceOxygen, ResourceUtrium, ResourceLemergium, ResourceKeanium, ResourceZynthium, ResourceCatalyst}

// RoomMineral is the mineral of the room at world coordinates (wx, wy) for mapSeed:
// BaseMinerals permuted by the seed, indexed by (wx + a·wy) mod 7 with a from 2 to 5 by the
// seed. For those a, the nine values of any 3×3 block of rooms cover every residue mod 7, so
// every 3×3 block, and so every 5×5 area, has all seven minerals.
func RoomMineral(wx, wy int, mapSeed int64) string {
	rng := rand.New(rand.NewSource(mapSeed))
	perm := rng.Perm(len(BaseMinerals))
	a := 2 + rng.Intn(4)
	n := len(BaseMinerals)
	return BaseMinerals[perm[((wx+a*wy)%n+n)%n]]
}

// roomMineral is the mineral for the room being generated. It consumes one draw of the room's
// generator, so the density drawn after it stays what each room seed gives.
func (g *roomGenerator) roomMineral(w *World) string {
	_ = g.rng.Intn(len(BaseMinerals))
	wx, wy, _ := ParseRoomCoords(g.Name)
	return w.RoomMineralAt(wx, wy)
}

// RoomMineralAt is the mineral of the room at world coordinates (wx, wy) in w. In a world with
// highway rooms the layout counts only the rooms that have a mineral (offHighway), so the
// highways take none of them away: any 5 × 5 area has at most two highway rows and two highway
// columns, which leaves a 3 × 3 block of rooms consecutive in that count, and so all seven
// minerals. A world from before highway rooms keeps its layout.
func (w *World) RoomMineralAt(wx, wy int) string {
	if w.HighwayRooms {
		wx, wy = offHighway(wx), offHighway(wy)
	}
	return RoomMineral(wx, wy, w.MapSeed)
}

// offHighway numbers the grid coordinates that are not on a highway consecutively, across
// the 0 line: E1 is 0, W1 is -1, E11 is 9, W11 is -10. A highway coordinate gets its
// neighbour's number; no room there has a mineral.
func offHighway(v int) int {
	if v >= 0 {
		return v - v/10 - 1
	}
	i := -v - 1
	return -(i - i/10)
}
