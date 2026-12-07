package ui

import (
	"container/heap"
	"fmt"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// creepRanges are the ranges outlined around a selected creep: 1 for harvest,
// melee, transfer and pickup; 3 for build, repair, upgrade and ranged attacks.
var creepRanges = []int{1, 3}

// selectedCreep is the creep the selection card shows, when it shows one.
func (s *worldPaneState) selectedCreep() (screeps.RoomObject, bool) {
	objs := selectionStack(s)
	if len(objs) == 0 {
		return screeps.RoomObject{}, false
	}
	o := objs[0]
	if s.selectedStackIdx > 0 && s.selectedStackIdx < len(objs) {
		o = objs[s.selectedStackIdx]
	}
	return o, o.Type == "creep" || o.Type == "powerCreep"
}

// mapTag is a label pinned to a point on the map. It lets the pointer through,
// so the map under it still hovers and pans.
type mapTag struct {
	at   geom.Offset // where the label's left edge sits, at its middle
	text string
}

// markSelection sets the painter's marks for the selection: the selected
// creep's path ahead and its ranges, and the ruler a Shift+click pinned. It
// returns the labels for them, a layer above the map, or nil.
func (s *worldPaneState) markSelection(th *theme.Theme) core.Widget {
	s.painter.Marks = iso.Marks{}
	sz := s.painter.LastSize
	if s.cam.SelectedX < 0 || s.cam.SelectedY < 0 || sz.W <= 0 {
		return nil
	}
	sel := [2]int{s.cam.SelectedX, s.cam.SelectedY}
	var tags []mapTag
	at := func(t [2]int) geom.Offset { return s.cam.TileToScreen(float32(t[0]), float32(t[1]), sz) }

	if creep, ok := s.selectedCreep(); ok {
		s.painter.Marks.Rings = creepRanges
		for _, r := range creepRanges {
			tags = append(tags, mapTag{at: s.ringLeft(sel, r, sz).Add(geom.Offset{X: -20, Y: -12}), text: fmt.Sprint(r)})
		}
		if path, label := s.creepPath(creep); len(path) > 0 {
			s.painter.Marks.Path = path
			tags = append(tags, mapTag{at: at(path[len(path)-1]).Add(geom.Offset{X: 8, Y: -24}), text: label})
		}
	}
	// The ruler stays while the selection it measures from does.
	if r := s.ruler; r != nil && r[0] == sel && r[1] != sel {
		end := r[1]
		s.painter.Marks.Ruler = &end
		tags = append(tags, mapTag{at: at(end).Add(geom.Offset{X: 12, Y: -14}), text: s.rulerLabel(sel, end)})
	}
	if len(tags) == 0 {
		return nil
	}
	sty := styleOf(th)
	children := make([]core.Widget, 0, len(tags))
	for _, t := range tags {
		children = append(children, basic.Positioned{Left: t.at.X, Top: t.at.Y - 10, Child: basic.Container{
			Color: theme.Over(sty.Surface.Panel, sty.Surface.Background, .1), Radius: 4,
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
			Padding: geom.Symmetric(5, 2),
			Child:   basic.Text{Content: t.text, Style: th.Text.Caption.WithColor(sty.Text.Primary)},
		}})
	}
	return basic.PositionedFill{Child: basic.IgnorePointer{Child: basic.Stack{Children: children}}}
}

// ringLeft is the leftmost point on screen of the outline r tiles around t,
// whichever way the camera faces: its label goes just left of it.
func (s *worldPaneState) ringLeft(t [2]int, r int, sz geom.Size) geom.Offset {
	e := float32(r) + 0.5
	x, y := float32(t[0]), float32(t[1])
	left := s.cam.TileToScreen(x-e, y-e, sz)
	for _, c := range [][2]float32{{x + e, y - e}, {x + e, y + e}, {x - e, y + e}} {
		if p := s.cam.TileToScreen(c[0], c[1], sz); p.X < left.X {
			left = p
		}
	}
	return left
}

// creepPath is the selected creep's moveTo path ahead, from the last read of
// its bot, and the label for its end: the creep's task, when its Memory names
// one, and the steps left.
func (s *worldPaneState) creepPath(creep screeps.RoomObject) ([][2]int, string) {
	r := &s.creepMem
	if r.who != s.snap.Users[creep.User]+"\x00"+creep.Name || !r.routeOK || r.route.Room != s.snap.Room {
		return nil, ""
	}
	steps := r.route.Steps
	// The read may be a tick old: drop the steps the creep has taken since.
	for i, st := range steps {
		if st.X == creep.X && st.Y == creep.Y {
			steps = steps[i+1:]
			break
		}
	}
	if len(steps) == 0 {
		return nil, ""
	}
	path := make([][2]int, len(steps))
	for i, st := range steps {
		path[i] = [2]int{st.X, st.Y}
	}
	label := fmt.Sprintf("%d steps", len(steps))
	if len(steps) == 1 {
		label = "1 step"
	}
	if a := s.creepAssignment(creep); a != nil && a.task != "" {
		label = a.task + " · " + label
	}
	return path, label
}

// rulerLabel is how far to is from from: the range, and the cost of the
// cheapest path there as a default search counts it, creeps ignored.
func (s *worldPaneState) rulerLabel(from, to [2]int) string {
	rng := max(abs(to[0]-from[0]), abs(to[1]-from[1]))
	if cost, ok := pathCost(s.moveCosts(), from, to); ok {
		return fmt.Sprintf("range %d · path %d", rng, cost)
	}
	return fmt.Sprintf("range %d · no path", rng)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

const roomTiles = iso.GridSize * iso.GridSize

// moveCostCache is the step cost of every tile of a room at a tick, the
// ruler's grid: it is worked out once a tick, not on every pointer move.
type moveCostCache struct {
	room  string
	tick  int64
	costs [roomTiles]uint8
}

// moveCosts is the room in view's step costs (tileCostOf), worked out again
// when the tick or room changes.
func (s *worldPaneState) moveCosts() *[roomTiles]uint8 {
	c := &s.costCache
	if c.room == s.snap.Room && c.tick == s.snap.GameTime {
		return &c.costs
	}
	byTile := make(map[int][]screeps.RoomObject)
	for _, o := range s.snap.Objects {
		if o.X >= 0 && o.X < iso.GridSize && o.Y >= 0 && o.Y < iso.GridSize {
			byTile[o.Y*iso.GridSize+o.X] = append(byTile[o.Y*iso.GridSize+o.X], o)
		}
	}
	for i := range c.costs {
		c.costs[i] = uint8(tileCostOf(terrainAt(&s.snap, i%iso.GridSize, i/iso.GridSize), byTile[i], s.snap.Users).path)
	}
	c.room, c.tick = s.snap.Room, s.snap.GameTime
	return &c.costs
}

// terrainAt names a tile's terrain in a snapshot.
func terrainAt(snap *screeps.RoomSnapshot, x, y int) string {
	if len(snap.Terrain) >= roomTiles {
		switch snap.Terrain[y*iso.GridSize+x] {
		case '1':
			return "wall"
		case '2':
			return "swamp"
		case '3':
			return "wall+swamp"
		}
	}
	return "plain"
}

// pathCost is the cost of the cheapest path from from to to over costs, eight
// ways, paying each tile's cost on entering it; 255 blocks. ok is false when
// no path reaches to.
func pathCost(costs *[roomTiles]uint8, from, to [2]int) (int, bool) {
	start, goal := from[1]*iso.GridSize+from[0], to[1]*iso.GridSize+to[0]
	if costs[goal] == 255 {
		return 0, false
	}
	var dist [roomTiles]int32
	for i := range dist {
		dist[i] = -1
	}
	dist[start] = 0
	open := &costHeap{{tile: start}}
	for open.Len() > 0 {
		cur := heap.Pop(open).(costNode)
		if cur.cost > dist[cur.tile] {
			continue
		}
		if cur.tile == goal {
			return int(cur.cost), true
		}
		for _, n := range neighbours(cur.tile) {
			if costs[n] == 255 {
				continue
			}
			if c := cur.cost + int32(costs[n]); dist[n] < 0 || c < dist[n] {
				dist[n] = c
				heap.Push(open, costNode{tile: n, cost: c})
			}
		}
	}
	return 0, false
}

// neighbours are the tiles around tile inside the room.
func neighbours(tile int) []int {
	cx, cy := tile%iso.GridSize, tile/iso.GridSize
	out := make([]int, 0, 8)
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := cx+dx, cy+dy
			if (dx != 0 || dy != 0) && nx >= 0 && ny >= 0 && nx < iso.GridSize && ny < iso.GridSize {
				out = append(out, ny*iso.GridSize+nx)
			}
		}
	}
	return out
}

type costNode struct {
	tile int
	cost int32
}

type costHeap []costNode

func (h costHeap) Len() int           { return len(h) }
func (h costHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }
func (h costHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *costHeap) Push(x any)        { *h = append(*h, x.(costNode)) }
func (h *costHeap) Pop() any {
	old := *h
	n := old[len(old)-1]
	*h = old[:len(old)-1]
	return n
}
