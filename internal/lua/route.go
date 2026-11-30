package lua

import (
	"container/heap"
	"math"
	"sort"

	"go-screeps/internal/engine"
)

// roomExit is one exit of a room: the FIND_EXIT_* constant (equal to the direction
// describeExits keys it by) and the room it leads to.
type roomExit struct {
	exit int
	room string
}

// exitDirs lists a room's edges in the order describeExits' keys iterate: top, right,
// bottom, left.
var exitDirs = []struct{ exit, dx, dy int }{
	{engine.FindExitTop, 0, -1},
	{engine.FindExitRight, 1, 0},
	{engine.FindExitBottom, 0, 1},
	{engine.FindExitLeft, -1, 0},
}

// roomExitsLocked is Game.map.describeExits as a list: each edge with a walkable exit tile
// whose neighbouring room exists. Caller holds the world read lock.
func roomExitsLocked(w *engine.World, name string) []roomExit {
	r := w.Rooms[name]
	if r == nil {
		return nil
	}
	var out []roomExit
	for _, d := range exitDirs {
		if !r.RoomHasExitEdge(d.exit) {
			continue
		}
		adj, ok := engine.AdjacentRoomName(name, d.dx, d.dy)
		if ok && w.Rooms[adj] != nil {
			out = append(out, roomExit{d.exit, adj})
		}
	}
	return out
}

// routeGrid bounds findRoute to rooms within this many of the origin on each axis
// (map.js kRouteGrid).
const routeGrid = 30

type routeNode struct {
	x, y   int
	f, g   float64
	seq    int // insertion order, so equal-cost nodes pop in a reproducible order
	parent *routeNode
	closed bool
	index  int
}

type routeHeap []*routeNode

func (h routeHeap) Len() int { return len(h) }
func (h routeHeap) Less(i, j int) bool {
	if h[i].f != h[j].f {
		return h[i].f < h[j].f
	}
	return h[i].seq < h[j].seq
}

func (h routeHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}

func (h *routeHeap) Push(x any) {
	n := x.(*routeNode)
	n.index = len(*h)
	*h = append(*h, n)
}

func (h *routeHeap) Pop() any {
	old := *h
	n := old[len(old)-1]
	*h = old[:len(old)-1]
	return n
}

// findRoute is the A* of map.js findRoute over world room coordinates. cost gives the cost of
// entering a room from another (+Inf blocks it). It returns nil when there is no route.
func findRoute(w *engine.World, fx, fy, tx, ty int, cost func(room, fromRoom string) (float64, error)) ([]roomExit, error) {
	h := func(x, y int) float64 { return math.Abs(float64(x-tx)) + math.Abs(float64(y-ty)) }
	nodes := map[[2]int]*routeNode{}
	seq := 0
	start := &routeNode{x: fx, y: fy, f: h(fx, fy)}
	nodes[[2]int{fx, fy}] = start
	open := &routeHeap{start}
	for open.Len() > 0 {
		n := heap.Pop(open).(*routeNode)
		n.closed = true
		if n.x == tx && n.y == ty {
			return routeFrom(n), nil
		}
		name := engine.FormatRoomCoords(n.x, n.y)
		w.RLock()
		exits := roomExitsLocked(w, name)
		w.RUnlock()
		for _, e := range exits {
			x, y, _ := engine.ParseRoomCoords(e.room)
			if abs(x-fx) >= routeGrid || abs(y-fy) >= routeGrid {
				continue
			}
			next := nodes[[2]int{x, y}]
			if next != nil && next.closed {
				continue
			}
			c, err := cost(e.room, name)
			if err != nil {
				return nil, err
			}
			if math.IsInf(c, 1) {
				continue
			}
			g := n.g + c
			if next == nil {
				seq++
				next = &routeNode{x: x, y: y, g: g, f: g + h(x, y), seq: seq, parent: n}
				nodes[[2]int{x, y}] = next
				heap.Push(open, next)
			} else if g+h(x, y) < next.f {
				next.g, next.f, next.parent = g, g+h(x, y), n
				heap.Fix(open, next.index)
			}
		}
	}
	return nil, nil
}

func routeFrom(n *routeNode) []roomExit {
	var route []roomExit
	for ; n.parent != nil; n = n.parent {
		p := n.parent
		var exit int
		switch {
		case p.x < n.x:
			exit = engine.FindExitRight
		case p.x > n.x:
			exit = engine.FindExitLeft
		case p.y < n.y:
			exit = engine.FindExitBottom
		default:
			exit = engine.FindExitTop
		}
		route = append(route, roomExit{exit, engine.FormatRoomCoords(n.x, n.y)})
	}
	for i, j := 0, len(route)-1; i < j; i, j = i+1, j-1 {
		route[i], route[j] = route[j], route[i]
	}
	return route
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sortStrings(s []string) { sort.Strings(s) }
