package ui

import (
	"cmp"
	"slices"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"
)

// roomReach is how the room in view divides for a creep on foot: its walkable
// basins, the areas a creep can walk between, and its exits, the runs of
// exit tiles along each edge with the room each leads to.
type roomReach struct {
	// basin is each tile's basin, an index into basins plus one; 0 is a tile
	// no creep can stand on.
	basin  [roomTiles]uint16
	basins []reachBasin // largest first
	exits  []reachExit  // top, right, bottom, left; along each edge in order
}

// reachBasin is one walkable basin.
type reachBasin struct {
	tiles int
	exits int // the exit runs it reaches
	// centre is the basin's tile nearest the middle of its tiles, where a
	// label names it.
	centre int
}

// reachExit is one run of exit tiles on an edge.
type reachExit struct {
	side       exitSide
	from, to   int    // the run's first and last tile along its edge
	room       string // the room it leads to; empty when the name is unknown
	basin      int    // the basin it reaches, as in roomReach.basin; 0 when none
	tiles, mid int    // its length, and its middle tile
}

// exitSide is the edge an exit is on.
type exitSide int

const (
	exitTop exitSide = iota
	exitRight
	exitBottom
	exitLeft
)

func (e exitSide) String() string {
	return [...]string{"top", "right", "bottom", "left"}[e]
}

// step is the room-grid step from a room across this edge: north is up.
func (e exitSide) step() (dx, dy int) {
	d := [...][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}[e]
	return d[0], d[1]
}

// edgeTile is the tile index of position i along the edge.
func (e exitSide) edgeTile(i int) int {
	const last = iso.GridSize - 1
	switch e {
	case exitTop:
		return i
	case exitRight:
		return i*iso.GridSize + last
	case exitBottom:
		return last*iso.GridSize + i
	}
	return i * iso.GridSize
}

// walkable reports which tiles some creep can stand on: not walls, not
// obstacles, and not a private rampart's tile unless its owner's creeps can
// use it. Creeps do not count; they move on.
func walkable(snap *screeps.RoomSnapshot) *[roomTiles]bool {
	byTile := make(map[int][]screeps.RoomObject)
	for _, o := range snap.Objects {
		if o.X >= 0 && o.X < iso.GridSize && o.Y >= 0 && o.Y < iso.GridSize {
			byTile[o.Y*iso.GridSize+o.X] = append(byTile[o.Y*iso.GridSize+o.X], o)
		}
	}
	var out [roomTiles]bool
	for i := range out {
		c := tileCostOf(terrainAt(snap, i%iso.GridSize, i/iso.GridSize), byTile[i], snap.Users)
		out[i] = c.path < 255 || (c.owner != "" && c.ownerPath < 255)
	}
	return &out
}

// reachOf works out the room's basins and exits. An exit is a run of tiles
// on an edge whose terrain is not wall, as the game makes them; structures
// on it can leave it reaching no basin.
func reachOf(snap *screeps.RoomSnapshot) *roomReach {
	open := walkable(snap)
	r := &roomReach{}
	var members [][]int
	for start := range open {
		if !open[start] || r.basin[start] != 0 {
			continue
		}
		id := uint16(len(members) + 1)
		r.basin[start] = id
		tiles := []int{start}
		for q := 0; q < len(tiles); q++ {
			for _, n := range neighbours(tiles[q]) {
				if open[n] && r.basin[n] == 0 {
					r.basin[n] = id
					tiles = append(tiles, n)
				}
			}
		}
		members = append(members, tiles)
	}
	// Number the basins largest first, ties by their first tile.
	order := make([]int, len(members))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(len(members[b]), len(members[a])) })
	renum := make([]uint16, len(members)+1)
	for rank, old := range order {
		renum[old+1] = uint16(rank + 1)
		r.basins = append(r.basins, reachBasin{tiles: len(members[old]), centre: centreOf(members[old])})
	}
	for i, b := range r.basin {
		r.basin[i] = renum[b]
	}
	r.exits = exitsOf(snap, r)
	return r
}

// centreOf is the tile of tiles nearest their mean.
func centreOf(tiles []int) int {
	var sx, sy int
	for _, t := range tiles {
		sx, sy = sx+t%iso.GridSize, sy+t/iso.GridSize
	}
	mx, my := float64(sx)/float64(len(tiles)), float64(sy)/float64(len(tiles))
	best, bestD := tiles[0], -1.0
	for _, t := range tiles {
		dx, dy := float64(t%iso.GridSize)-mx, float64(t/iso.GridSize)-my
		if d := dx*dx + dy*dy; bestD < 0 || d < bestD {
			best, bestD = t, d
		}
	}
	return best
}

// exitsOf finds the exit runs on each edge and the basin each reaches, and
// counts each basin's runs.
func exitsOf(snap *screeps.RoomSnapshot, r *roomReach) []reachExit {
	var out []reachExit
	wx, wy, named := iso.ParseRoomCoords(snap.Room)
	for side := exitTop; side <= exitLeft; side++ {
		room := ""
		if named {
			dx, dy := side.step()
			room = iso.FormatRoomCoords(wx+dx, wy+dy)
		}
		for i := 0; i < iso.GridSize; {
			if isWall(snap, side.edgeTile(i)) {
				i++
				continue
			}
			j := i
			for j+1 < iso.GridSize && !isWall(snap, side.edgeTile(j+1)) {
				j++
			}
			e := reachExit{side: side, from: i, to: j, room: room, tiles: j - i + 1, mid: side.edgeTile((i + j) / 2)}
			for k := i; k <= j && e.basin == 0; k++ {
				e.basin = int(r.basin[side.edgeTile(k)])
			}
			if e.basin > 0 {
				r.basins[e.basin-1].exits++
			}
			out = append(out, e)
			i = j + 1
		}
	}
	return out
}

// isWall reports whether a tile's terrain is a wall.
func isWall(snap *screeps.RoomSnapshot, tile int) bool {
	t := terrainAt(snap, tile%iso.GridSize, tile/iso.GridSize)
	return t == "wall" || t == "wall+swamp"
}
