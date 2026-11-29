package lua

import "go-screeps/internal/engine"

type routeKey struct {
	room, target string // the creep's room and the goal's
	goal         engine.Goal
	opts         engine.PathOpts
}

func (vm *BotVM) expireRoutes(now int64) {
	for id, route := range vm.routes {
		if route.expires < now || route.created > now {
			delete(vm.routes, id)
		}
	}
}

type moveRoute struct {
	key              routeKey
	created, expires int64
	// steps[0] is the tile the previous move should have reached.
	steps []engine.PathStep
}

// Called with the world read lock held. A move that did not land, or a new structure on the
// next tile, forces a fresh search. A creep on the next tile does not: as in Screeps, the
// creep keeps to its route, so two creeps meeting head-on swap tiles. Re-planning around
// each other instead sends both sideways in mirror image, and they oscillate forever.
func (vm *BotVM) nextRouteStep(actor *engine.Entity, room *engine.Room, key routeKey, reuse int) int {
	r, ok := vm.routes[actor.ID]
	if !ok {
		return 0
	}
	delete(vm.routes, actor.ID)
	now := vm.world.GameTime
	if r.key != key || now > min(r.expires, r.created+int64(reuse)) || len(r.steps) < 2 {
		return 0
	}
	prev, next := r.steps[0], r.steps[1]
	if prev.X != actor.X || prev.Y != actor.Y || !room.IsWalkableFor(next.X, next.Y, vm.UserID, true) {
		return 0
	}
	if len(r.steps) > 2 {
		r.steps = r.steps[1:]
		vm.routes[actor.ID] = r
	}
	return next.Direction
}

func (vm *BotVM) rememberRoute(id string, key routeKey, reuse int, path []engine.PathStep) {
	if vm.routes == nil {
		vm.routes = make(map[string]moveRoute)
	}
	now := vm.world.GameTime
	vm.routes[id] = moveRoute{key: key, created: now, expires: now + int64(reuse), steps: path[:min(len(path), reuse+1)]}
}
