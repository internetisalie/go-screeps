package lua

import (
	"slices"

	"go-screeps/internal/engine"
)

// routeDest is what a cached moveTo path leads to: the target's room and tile, as
// creeps.js keys memory._move on dest alone, so changing the other options keeps the path.
type routeDest struct {
	room string
	x, y int
}

// maxReusePath bounds reusePath, so a cached path older than this is never read again.
const maxReusePath = 50

func (vm *BotVM) expireRoutes(now int64) {
	for id, route := range vm.routes {
		if route.created+maxReusePath < now || route.created > now {
			delete(vm.routes, id)
		}
	}
}

// moveRoute is creeps.js memory._move: the path found at tick created from a tile in room.
type moveRoute struct {
	dest    routeDest
	room    string
	created int64
	// steps are the path's remaining tiles; each step's origin is (X-DX, Y-DY).
	steps []engine.PathStep
}

// routeStep follows creeps.js moveTo's reuse of memory._move. A path older than reuse ticks,
// or found in another room, is dropped. With a path to dest, the tiles up to the creep's
// position are cut off, and the creep takes the step that starts where it stands, so a
// blocked creep keeps pushing the same way until the path expires. ok is false when the
// creep must search again: no path, another dest, or the creep is off the path. A path used
// up returns done, with code OK next to the target and ERR_NO_PATH otherwise. Called with the
// world read lock held.
func (vm *BotVM) routeStep(actor *engine.Entity, room *engine.Room, dest routeDest, reuse int) (dir, code int, done, ok bool) {
	r, found := vm.routes[actor.ID]
	if !found {
		return 0, 0, false, false
	}
	if vm.world.GameTime > r.created+int64(reuse) || r.room != room.Name {
		delete(vm.routes, actor.ID)
		return 0, 0, false, false
	}
	if r.dest != dest {
		return 0, 0, false, false
	}
	for i, s := range r.steps {
		if s.X == actor.X && s.Y == actor.Y {
			r.steps = r.steps[i+1:]
			vm.routes[actor.ID] = r
			break
		}
	}
	if len(r.steps) == 0 {
		if dest.room == room.Name && engine.ChebyshevDist(actor.X, actor.Y, dest.x, dest.y) <= 1 {
			return 0, engine.OK, true, true
		}
		return 0, engine.ErrNoPath, true, true
	}
	for _, s := range r.steps {
		if s.X-s.DX == actor.X && s.Y-s.DY == actor.Y {
			return s.Direction, engine.OK, false, true
		}
	}
	return 0, 0, false, false
}

// rememberRoute stores a path just found from the creep's tile in room, as moveTo writes
// memory._move.
func (vm *BotVM) rememberRoute(id, room string, dest routeDest, path []engine.PathStep) {
	if vm.routes == nil {
		vm.routes = make(map[string]moveRoute)
	}
	vm.routes[id] = moveRoute{dest: dest, room: room, created: vm.world.GameTime, steps: path}
}

// CreepRoute is the part of a creep's cached moveTo path still ahead of it: the room the
// path lies in, where it leads, and its steps from the creep's next tile on.
type CreepRoute struct {
	Room         string
	DestRoom     string
	DestX, DestY int
	Steps        []engine.PathStep
}

// CreepRoute returns what is left of the moveTo path a bot keeps for its creep id standing
// at (x, y) in room. ok is false when the bot has no live path for it, or the creep is off
// the path or at its end: then moveTo would search again, and there is nothing to show.
func (r *LocalRunner) CreepRoute(username, id, room string, x, y int) (CreepRoute, bool) {
	if r.lockStep() != nil {
		return CreepRoute{}, false
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return CreepRoute{}, false
	}
	route, found := vm.routes[id]
	if !found || route.room != room || route.created+maxReusePath < vm.world.GameTime {
		return CreepRoute{}, false
	}
	return routeAhead(route, x, y)
}

// routeAhead cuts route to the steps after (x, y): from the step that leaves the tile, or
// after the step that reached it.
func routeAhead(route moveRoute, x, y int) (CreepRoute, bool) {
	out := CreepRoute{Room: route.room, DestRoom: route.dest.room, DestX: route.dest.x, DestY: route.dest.y}
	for i, s := range route.steps {
		switch {
		case s.X-s.DX == x && s.Y-s.DY == y:
			out.Steps = slices.Clone(route.steps[i:])
		case s.X == x && s.Y == y:
			out.Steps = slices.Clone(route.steps[i+1:])
		default:
			continue
		}
		return out, len(out.Steps) > 0
	}
	return CreepRoute{}, false
}
