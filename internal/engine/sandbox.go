package engine

import (
	"errors"
	"fmt"
)

// The sandbox edits are the viewer's tools for testing a bot in a local
// simulation: they change a creep at once, between ticks, outside the game's
// rules. Each takes the world's lock.

// ErrNoSuchCreep is returned for an ID that is not a live, spawned creep.
var ErrNoSuchCreep = errors.New("no such creep")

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
