package lua

import (
	"slices"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// routeDest is what a cached moveTo path leads to: the target's room and tile, as
// creeps.js keys memory._move on dest alone, so changing the other options keeps the path.
type routeDest struct {
	room string
	x, y int
}

// routeShowTicks is how long the viewer shows a cached moveTo path after it was found. The
// bot's own reusePath is not known outside moveTo, so a path is shown for at most this long.
const routeShowTicks = 50

// routeKeep is what moveTo's options say about its cache: reusePath, and serializeMemory,
// which stores the path as utils.serializePath's string rather than a list of steps.
type routeKeep struct {
	reuse     int
	serialize bool
}

// moveRoute is creeps.js memory._move: the path found at tick created from a tile in room.
type moveRoute struct {
	dest    routeDest
	room    string
	created int64
	// steps are the path's remaining tiles; each step's origin is (X-DX, Y-DY).
	steps []engine.PathStep
}

// creepMemory is creep.memory as creeps.js's getter gives it: Memory.creeps[name], made a
// table when absent. ok is false when Memory.creeps or the entry is something else.
func (vm *BotVM) creepMemory(name string) (*rt.Table, bool) {
	mem, ok := tableField(vm.screepsMod, "Memory")
	if !ok {
		return nil, false
	}
	section := vm.routeSection
	if section == "" {
		section = "creeps"
	}
	creeps, ok := tableField(mem, section)
	if !ok {
		return nil, false
	}
	return tableField(creeps, name)
}

// tableField is t[key], set to a new table when it is nil; ok is false for any other value.
func tableField(t *rt.Table, key string) (*rt.Table, bool) {
	v := tblGet(t, key)
	if v.IsNil() {
		sub := rt.NewTable()
		tblSet(t, key, rt.TableValue(sub))
		return sub, true
	}
	return v.TryTable()
}

// readMoveMemory reads a creep's memory._move. ok is false when there is none, or its path
// is neither a list of steps nor a valid serialized string.
func readMoveMemory(mv *rt.Table) (r moveRoute, ok bool) {
	if d, isTbl := tblGet(mv, "dest").TryTable(); isTbl {
		r.dest.x, _ = asInt(tblGet(d, "x"))
		r.dest.y, _ = asInt(tblGet(d, "y"))
		r.dest.room, _ = tblGet(d, "room").TryString()
	}
	created, _ := asInt(tblGet(mv, "time"))
	r.created = int64(created)
	r.room, _ = tblGet(mv, "room").TryString()
	switch p := tblGet(mv, "path"); p.Type() {
	case rt.StringType:
		r.steps, ok = deserializePath(p.AsString())
	case rt.TableType:
		r.steps, ok = readPathTable(p.AsTable()), true
	}
	return r, ok
}

// pathValue is a path as memory._move keeps it: serialized or as a list of steps.
func pathValue(steps []engine.PathStep, serialize bool) rt.Value {
	if serialize {
		return rt.StringValue(serializePath(steps))
	}
	return rt.TableValue(pathTable(steps))
}

// routeStep follows creeps.js moveTo's reuse of the creep's memory._move. A path older than
// reuse ticks, or found in another room, is deleted. With a path to dest, the tiles up to the
// creep's position are cut off (and written back), and the creep takes the step that starts
// where it stands, so a blocked creep keeps pushing the same way until the path expires. ok is
// false when the creep must search again: no path, another dest, or the creep is off the
// path. A path used up returns done, with code OK next to the target and ERR_NO_PATH
// otherwise. Called with the world read lock held.
func (vm *BotVM) routeStep(actor *engine.Entity, room *engine.Room, dest routeDest, keep routeKeep) (dir, code int, done, ok bool) {
	mv, r, found := vm.liveRoute(actor.Name, room.Name, keep.reuse)
	if !found || r.dest != dest {
		return 0, 0, false, false
	}
	for i, s := range r.steps {
		if s.X == actor.X && s.Y == actor.Y {
			r.steps = r.steps[i+1:]
			tblSet(mv, "path", pathValue(r.steps, keep.serialize))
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

// liveRoute reads the creep's memory._move as moveTo does before reusing it: one older than
// reuse ticks or found in another room is deleted. ok is false when there is no usable path.
func (vm *BotVM) liveRoute(name, room string, reuse int) (mv *rt.Table, r moveRoute, ok bool) {
	m, isTbl := vm.creepMemory(name)
	if !isTbl {
		return nil, r, false
	}
	if mv, ok = tblGet(m, "_move").TryTable(); !ok {
		return nil, r, false
	}
	r, ok = readMoveMemory(mv)
	if vm.world.GameTime > r.created+int64(reuse) || r.room != room {
		tblSet(m, "_move", rt.NilValue)
		return nil, r, false
	}
	return mv, r, ok
}

// rememberRoute writes a path just found from the creep's tile in room to its memory._move,
// as moveTo does: {dest = {x, y, room}, time, path, room}.
func (vm *BotVM) rememberRoute(name, room string, dest routeDest, path []engine.PathStep, keep routeKeep) {
	m, ok := vm.creepMemory(name)
	if !ok {
		return
	}
	d := rt.NewTableWithCapacity(0, 3)
	tblSet(d, "x", rt.IntValue(int64(dest.x)))
	tblSet(d, "y", rt.IntValue(int64(dest.y)))
	tblSet(d, "room", rt.StringValue(dest.room))
	mv := rt.NewTableWithCapacity(0, 4)
	tblSet(mv, "dest", rt.TableValue(d))
	tblSet(mv, "time", rt.IntValue(vm.world.GameTime))
	tblSet(mv, "path", pathValue(path, keep.serialize))
	tblSet(mv, "room", rt.StringValue(room))
	tblSet(m, "_move", rt.TableValue(mv))
}

// CreepRoute is the part of a creep's cached moveTo path still ahead of it: the room the
// path lies in, where it leads, and its steps from the creep's next tile on.
type CreepRoute struct {
	Room         string
	DestRoom     string
	DestX, DestY int
	Steps        []engine.PathStep
}

// CreepRoute returns what is left of the moveTo path in the memory._move of a bot's creep
// name standing at (x, y) in room. ok is false when the creep has no path found in the last
// routeShowTicks ticks, or it is off the path or at its end: then moveTo would search again,
// and there is nothing to show.
func (r *LocalRunner) CreepRoute(username, name, room string, x, y int) (CreepRoute, bool) {
	if r.lockStep() != nil {
		return CreepRoute{}, false
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return CreepRoute{}, false
	}
	route, found := vm.savedRoute(name)
	if !found || route.room != room || route.created+routeShowTicks < vm.world.GameTime {
		return CreepRoute{}, false
	}
	return routeAhead(route, x, y)
}

// savedRoute reads Memory.creeps[name]._move without creating anything.
func (vm *BotVM) savedRoute(name string) (moveRoute, bool) {
	mem, ok := tblGet(vm.screepsMod, "Memory").TryTable()
	if !ok {
		return moveRoute{}, false
	}
	creeps, ok := tblGet(mem, "creeps").TryTable()
	if !ok {
		return moveRoute{}, false
	}
	m, ok := tblGet(creeps, name).TryTable()
	if !ok {
		return moveRoute{}, false
	}
	mv, ok := tblGet(m, "_move").TryTable()
	if !ok {
		return moveRoute{}, false
	}
	return readMoveMemory(mv)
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
