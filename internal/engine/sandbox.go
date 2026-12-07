package engine

import (
	"errors"
	"fmt"
	"slices"
)

// The sandbox edits are the viewer's tools for testing a bot in a local
// simulation: they change a creep at once, between ticks, outside the game's
// rules. Each takes the world's lock.

// ErrNoSuchCreep is returned for an ID that is not a live, spawned creep.
var ErrNoSuchCreep = errors.New("no such creep")

// Invader kinds, for SandboxRaid: small ones raid rooms below RCL 4, big ones
// the rest.
const (
	InvaderSmallMelee  = "smallMelee"
	InvaderSmallRanged = "smallRanged"
	InvaderSmallHealer = "smallHealer"
	InvaderBigMelee    = "bigMelee"
	InvaderBigRanged   = "bigRanged"
	InvaderBigHealer   = "bigHealer"
)

// EdgeNames name the room edges SandboxRaid enters on, by compass point.
var EdgeNames = map[int]string{Top: "north", Right: "east", Bottom: "south", Left: "west"}

// SandboxEnergy fills a creep's free capacity with energy, or empties its
// energy when full is false.
func (w *World) SandboxEnergy(id string, full bool) error {
	return w.sandboxCreep(id, func(_ *Room, c *Entity) {
		if !full {
			delete(c.Store, ResourceEnergy)
			return
		}
		if free := c.FreeCapacity(ResourceEnergy); free > 0 {
			if c.Store == nil {
				c.Store = map[string]int{}
			}
			c.Store[ResourceEnergy] += free
		}
	})
}

// SandboxHits sets a creep's hits to percent of its most, at least 1, and
// rebuilds its body from them as damage would: the front parts lose theirs
// first, and cargo past the CARRY capacity left drops on its tile.
func (w *World) SandboxHits(id string, percent int) error {
	return w.sandboxCreep(id, func(room *Room, c *Entity) {
		c.Hits = max(min(c.HitsMax*percent/100, c.HitsMax), 1)
		c.recalcBody()
		dropCargoWithoutSpace(w, room, c)
	})
}

// SandboxKill kills a creep as a lethal hit would: it leaves a tombstone, and
// the event feed records it.
func (w *World) SandboxKill(id string) error {
	return w.sandboxCreep(id, func(room *Room, c *Entity) {
		w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed in the sandbox", w.userNameLocked(c.User), c.Name), c)
		spawnTombstone(w, room, c, CreepCorpseRate)
		delete(room.Entities, c.ID)
		room.logDestroyed(c, "creep")
	})
}

// sandboxCreep runs edit on the creep id under the world's lock.
func (w *World) sandboxCreep(id string, edit func(*Room, *Entity)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, room := range w.Rooms {
		if c := room.Entities[id]; c != nil && c.Type == TypeCreep && !c.Spawning {
			edit(room, c)
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrNoSuchCreep, id)
}

// RaidEdge is the open edge of room nearest (x, y), as Top, Right, Bottom or
// Left, or 0 when the room has no open edge.
func (w *World) RaidEdge(room string, x, y int) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	r := w.Rooms[room]
	if r == nil {
		return 0
	}
	open, _ := edgeSquares(r)
	return nearestEdge(open, x, y)
}

func nearestEdge(open []int, x, y int) int {
	best, bestDist := 0, RoomSize
	for _, edge := range open {
		d := map[int]int{Top: y, Bottom: RoomSize - 1 - y, Left: x, Right: RoomSize - 1 - x}[edge]
		if d < bestDist {
			best, bestDist = edge, d
		}
	}
	return best
}

// SandboxRaid sends invaders of kinds into room on its open edge nearest
// (x, y), whether or not a neighbour there is claimed: the first on the edge
// tile nearest (x, y), each next one beside the last, as a raid enters. The
// invaders' own AI runs them from the next tick. It returns how many entered,
// fewer than kinds when the edge runs out of open tiles, and records the raid
// in the event feed.
func (w *World) SandboxRaid(room string, x, y int, kinds []string, boosted bool) (int, error) {
	for _, k := range kinds {
		if invaderBodies[k] == nil {
			return 0, fmt.Errorf("no invader kind %q", k)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.Rooms[room]
	if r == nil {
		return 0, fmt.Errorf("no room %s", room)
	}
	open, squares := edgeSquares(r)
	edge := nearestEdge(open, x, y)
	if edge == 0 {
		return 0, fmt.Errorf("%s has no open edge", room)
	}
	wx, wy, _ := ParseRoomCoords(room)
	center := isSectorCenter(wx, wy)
	rnd := &invaderRandom{room: room, tick: w.GameTime}
	free, last := slices.Clone(squares[edge]), [2]int{x, y}
	var first *Entity
	n := 0
	for _, kind := range kinds {
		if len(free) == 0 {
			break
		}
		at := closestSquare(last, free)
		e := w.createInvader(r, kind, free[at], boosted, center, rnd)
		if first == nil {
			first = e
		}
		last, free = free[at], slices.Delete(free, at, at+1)
		n++
	}
	noun := "invaders"
	if n == 1 {
		noun = "invader"
	}
	w.recordEventLocked(room, "raid", fmt.Sprintf("Test raid: %d %s entered %s from the %s", n, noun, room, EdgeNames[edge]), first)
	return n, nil
}
