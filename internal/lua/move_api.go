package lua

import (
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Creep movement: move, moveTo and moveByPath (game/creeps.js).

func (vm *BotVM) creepMove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	if targetID, isObj := extractTargetID(argAt(c, 1)); isObj {
		// move(creep): step onto an adjacent creep's tile, how a towed creep follows its puller.
		vm.charge(chargeIntent)
		code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, TargetID: targetID})
		return pushCode(t, c, code)
	}
	dir, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	return pushCode(t, c, code)
}

func (vm *BotVM) creepMoveTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := vm.selfID(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}

	tx, ty, tr, optsVal, okPos, err := parseMoveToTarget(c)
	if err != nil {
		return nil, err
	}
	if !okPos {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}

	pathOpts := engine.PathOpts{
		MoverUser: vm.UserID,
	}
	hasRange, customRange, keep := parseMoveOptions(optsVal, &pathOpts)

	t.RequireCPU(chargeMoveCall)
	vm.rlockWorld()
	actor, room := vm.lookupActor(id)
	if code := checkMoveActor(actor, room, vm.UserID); code != engine.OK {
		vm.runlockWorld()
		return pushCode(t, c, code)
	}
	pathOpts.GameTime = vm.world.GameTime
	dest := routeDest{room: room.Name, x: tx, y: ty}
	if tr != "" {
		dest.room = strings.ToUpper(strings.TrimSpace(tr))
	}
	if dest.room == room.Name && (actor.X == tx && actor.Y == ty || vm.moveInRange(hasRange, customRange, room, actor, tx, ty)) {
		vm.runlockWorld()
		return pushCode(t, c, engine.OK)
	}
	dir, code, err := vm.moveToDirection(t, actor, room, dest, optsVal, pathOpts, hasRange, customRange, keep)
	if err != nil {
		return nil, err
	}
	if code == engine.OK && dir != 0 {
		vm.charge(chargeIntent)
		code = vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	}
	return pushCode(t, c, code)
}

// moveToDirection is the step moveTo takes: from the cached path while it lasts (a used-up
// path gives code with no step), otherwise from a new search; ERR_NO_PATH when the search
// finds none. Called with the world read lock held; it releases it.
func (vm *BotVM) moveToDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, optsVal rt.Value, pathOpts engine.PathOpts, hasRange bool, customRange int, keep routeKeep) (dir, code int, err error) {
	if keep.reuse > 0 {
		if dir, code, _, ok := vm.routeStep(actor, room, dest, keep); ok {
			vm.runlockWorld()
			return dir, code, nil
		}
	}
	switch optsTbl, _ := optsVal.TryTable(); {
	case optsTbl != nil && tblGet(optsTbl, "costCallback").Type() == rt.FunctionType:
		dir, err = vm.callbackMoveDirection(t, actor, room, dest, optsVal, keep)
	case dest.room != room.Name:
		dir, err = vm.crossRoomMoveDirection(t, actor, room, dest, hasRange, customRange, moveMaxRooms(optsVal), pathOpts, keep)
	default:
		var ops int
		dir, ops = vm.chooseMoveDirection(hasRange, customRange, room, dest, actor, pathOpts, keep)
		vm.runlockWorld()
		t.RequireCPU(uint64(ops) * chargePathOp)
	}
	if err != nil || dir == 0 {
		return 0, engine.ErrNoPath, err
	}
	return dir, engine.OK, nil
}

// moveInRange reports whether a creep is already where moveTo would take it in its own room:
// within range, or next to a target it cannot stand on. Caller holds the world read lock.
func (vm *BotVM) moveInRange(hasRange bool, customRange int, room *engine.Room, actor *engine.Entity, tx, ty int) bool {
	return engine.ChebyshevDist(actor.X, actor.Y, tx, ty) <= moveRange(hasRange, customRange, room, tx, ty, vm.UserID)
}

// moveRange is the range moveTo searches to in the creep's room: the option, or 1 for a
// target tile the creep cannot stand on, else 0.
func moveRange(hasRange bool, customRange int, room *engine.Room, tx, ty int, user string) int {
	if hasRange {
		return customRange
	}
	if !room.IsWalkableFor(tx, ty, user, true) {
		return 1
	}
	return 0
}

// callbackMoveDirection is moveTo with a costCallback: rooms.js _findPath2, as Room.findPath
// runs it, with the callback given each room's grid, and no retry ignoring creeps. Called with
// the world read lock held; it releases it, since the callback runs bot code.
func (vm *BotVM) callbackMoveDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, optsVal rt.Value, keep routeKeep) (int, error) {
	actorID, name, from, ax, ay := actor.ID, actor.Name, room.Name, actor.X, actor.Y
	po := vm.parseFindPathOpts(optsVal)
	search := vm.beginSearch(actorID, from, ax, ay, dest, po.rng)
	search.Callback = callbackSource(po.costCB)
	vm.runlockWorld()
	prev := vm.searching
	vm.searching = search
	steps, err := vm.findPathSteps(t, from, ax, ay, dest.room, dest.x, dest.y, po)
	vm.searching = prev
	if err != nil {
		return 0, err
	}
	search.Steps = len(steps)
	vm.storeRoute(name, from, dest, keep, steps)
	if len(steps) == 0 {
		return 0, nil
	}
	return steps[0].Direction, nil
}

// storeRoute remembers a path moveTo just found when reuse is on.
func (vm *BotVM) storeRoute(name, room string, dest routeDest, keep routeKeep, steps []engine.PathStep) {
	if keep.reuse <= 0 {
		return
	}
	vm.rlockWorld()
	vm.rememberRoute(name, room, dest, steps, keep)
	vm.runlockWorld()
}

// parseMoveToTarget reads moveTo's target, given as (x, y[, opts]) or (target[, opts]), from
// the arguments after the creep. ok is false when the target is not a position or an object
// with one; err is set when x or y is not an integer.
func parseMoveToTarget(c *rt.GoCont) (tx, ty int, tr string, optsVal rt.Value, ok bool, err error) {
	if isNumber(argAt(c, 1)) {
		if tx, err = checkInt(c, 1); err != nil {
			return 0, 0, "", rt.NilValue, false, err
		}
		if ty, err = checkInt(c, 2); err != nil {
			return 0, 0, "", rt.NilValue, false, err
		}
		return tx, ty, "", argAt(c, 3), true, nil
	}
	tx, ty, tr, ok = extractPos(argAt(c, 1))
	return tx, ty, tr, argAt(c, 2), ok, nil
}

// lookupActor finds the entity id in the room the bot last saw it in, returning nil for
// either when it is gone. Caller holds the world read lock.
func (vm *BotVM) lookupActor(id string) (*engine.Entity, *engine.Room) {
	room := vm.world.Rooms[vm.entityRoom[id]]
	if room == nil {
		return nil, nil
	}
	return room.Entities[id], room
}

// crossRoomMoveDirection is moveTo toward another room (rooms.js _findPath2): a room-spanning
// search to range max(1, range), 20000 ops unless maxOps or maxRooms 1 says otherwise, and the
// path cut where it leaves the creep's room. Called with the world read lock held; it releases
// the lock, since the search loads each room under its own lock.
func (vm *BotVM) crossRoomMoveDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, hasRange bool, customRange, maxRooms int, pathOpts engine.PathOpts, keep routeKeep) (int, error) {
	rng := 1
	if hasRange {
		rng = max(1, customRange)
	}
	actorID, name, from, ax, ay := actor.ID, actor.Name, room.Name, actor.X, actor.Y
	record := vm.beginSearch(actorID, from, ax, ay, dest, rng)
	vm.runlockWorld()

	var ops int
	search := func(opts engine.PathOpts) ([]engine.PathStep, error) {
		maxOps := opts.MaxOps
		if maxOps == 0 && maxRooms != 1 {
			maxOps = maxPathFinderOps
		}
		roomCosts := vm.moveRoomCosts(opts)
		res, err := engine.SearchPathRooms(from, ax, ay, []engine.RoomGoal{{Room: dest.room, X: dest.x, Y: dest.y, Range: rng}},
			engine.RoomsPathOpts{MaxOps: maxOps, MaxRooms: maxRooms}, func(name string) (*[roomTiles]uint8, error) {
				costs, err := roomCosts(name)
				if name == from && costs != nil {
					vm.rlockWorld()
					if r := vm.world.Rooms[name]; r != nil {
						record.keepCosts(r, opts, costs)
					}
					vm.runlockWorld()
				}
				return costs, err
			})
		ops += res.Ops
		record.Ops, record.Cost, record.Incomplete = ops, res.Cost, res.Incomplete
		return engine.LeadingRoomSteps(res.Path, from, ax, ay), err
	}
	steps, err := search(pathOpts)
	if err == nil && len(steps) == 0 && !pathOpts.IgnoreCreeps {
		fallback := pathOpts
		fallback.IgnoreCreeps = true
		record.ThroughCreeps = true
		steps, err = search(fallback)
	}
	t.RequireCPU(uint64(ops) * chargePathOp)
	if err != nil {
		return 0, err
	}
	record.Steps = len(steps)
	vm.storeRoute(name, from, dest, keep, steps)
	if len(steps) == 0 {
		return 0, nil
	}
	return steps[0].Direction, nil
}

// moveRoomCosts is the per-room costs a moveTo search reads: roads, structures and creeps in
// rooms the bot can see, terrain only in the rest. Rooms outside the world are blocked.
func (vm *BotVM) moveRoomCosts(opts engine.PathOpts) engine.RoomCostsFunc {
	return func(name string) (*[engine.RoomSize * engine.RoomSize]uint8, error) {
		vm.rlockWorld()
		defer vm.runlockWorld()
		room := vm.world.Rooms[name]
		if room == nil {
			return nil, nil
		}
		var costs [engine.RoomSize * engine.RoomSize]uint8
		if vm.visibleRooms[name] {
			costs = engine.RoomCosts(room, opts)
		} else {
			costs = engine.TerrainCosts(room, opts)
		}
		return &costs, nil
	}
}

// moveMaxRooms reads moveTo's maxRooms option (0 when absent).
func moveMaxRooms(optsVal rt.Value) int {
	if optsTbl, ok := optsVal.TryTable(); ok {
		if v, ok := asInt(tblGet(optsTbl, "maxRooms")); ok {
			return max(1, min(v, engine.MaxRoomsLimit))
		}
	}
	return 0
}

// defaultReusePath matches Screeps: moveTo reuses a found path for 5 ticks
// unless opts.reusePath says otherwise (0 disables reuse). The path is kept in
// creep.memory._move, serialized unless opts.serializeMemory is false.
const defaultReusePath = 5

func parseMoveOptions(optsVal rt.Value, pathOpts *engine.PathOpts) (hasRange bool, customRange int, keep routeKeep) {
	keep = routeKeep{reuse: defaultReusePath, serialize: true}
	if optsTbl, ok := optsVal.TryTable(); ok {
		if v := tblGet(optsTbl, "ignoreCreeps"); !v.IsNil() {
			pathOpts.IgnoreCreeps = rt.Truth(v)
		}
		if v := tblGet(optsTbl, "ignoreRoads"); !v.IsNil() {
			pathOpts.IgnoreRoads = rt.Truth(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "maxOps")); ok {
			if v > maxPathFinderOps {
				v = maxPathFinderOps
			}
			pathOpts.MaxOps = v
		}
		if v, ok := asInt(tblGet(optsTbl, "plainCost")); ok {
			pathOpts.PlainCost = clampUint8(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "swampCost")); ok {
			pathOpts.SwampCost = clampUint8(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "range")); ok {
			hasRange = true
			customRange = v
		}
		if v, ok := asInt(tblGet(optsTbl, "reusePath")); ok {
			keep.reuse = max(0, v)
		}
		if v := tblGet(optsTbl, "serializeMemory"); !v.IsNil() {
			keep.serialize = rt.Truth(v)
		}
	}
	return hasRange, customRange, keep
}

type MoveSample struct {
	Name, Room                    string
	X, Y, TargetX, TargetY, Range int
	Incomplete, Fallback          bool
	Steps                         int
}

func (vm *BotVM) chooseMoveDirection(hasRange bool, customRange int, room *engine.Room, dest routeDest, actor *engine.Entity, pathOpts engine.PathOpts, keep routeKeep) (dir, ops int) {
	tx, ty := dest.x, dest.y
	rng := moveRange(hasRange, customRange, room, tx, ty, vm.UserID)
	goal := engine.Goal{X: tx, Y: ty, Range: rng}
	var res engine.PathResult
	var fallback bool
	if !pathOpts.IgnoreCreeps && engine.ChebyshevDist(actor.X, actor.Y, tx, ty) == rng+1 && engine.GoalTilesBlocked(room, goal, pathOpts) {
		// One step from a fully occupied goal: the creep-aware search could only
		// flood the room and return an empty path, so go straight to the fallback.
		fallback = true
	} else {
		res = engine.SearchPath(room, actor.X, actor.Y, []engine.Goal{goal}, pathOpts)
		ops = res.Ops
		fallback = len(res.Path) == 0 && !pathOpts.IgnoreCreeps
	}
	used := pathOpts
	if fallback {
		used.IgnoreCreeps = true
		res = engine.SearchPath(room, actor.X, actor.Y, []engine.Goal{goal}, used)
		ops += res.Ops
	}
	record := vm.beginSearch(actor.ID, room.Name, actor.X, actor.Y, dest, rng)
	costs := engine.RoomCosts(room, used)
	record.keepCosts(room, used, &costs)
	record.Steps, record.Ops, record.Cost, record.Incomplete, record.ThroughCreeps = len(res.Path), ops, res.Cost, res.Incomplete, fallback
	if vm.MoveTrace != nil {
		vm.MoveTrace(MoveSample{Name: actor.Name, Room: room.Name, X: actor.X, Y: actor.Y, TargetX: tx, TargetY: ty, Range: rng, Fallback: fallback, Incomplete: res.Incomplete, Steps: len(res.Path)})
	}
	if keep.reuse > 0 {
		vm.rememberRoute(actor.Name, room.Name, dest, res.Path, keep)
	}
	if len(res.Path) > 0 {
		dir = res.Path[0].Direction
	}
	return dir, ops
}

func checkMoveActor(actor *engine.Entity, room *engine.Room, user string) int {
	if actor == nil || room == nil {
		return engine.ErrNoPath
	}

	if actor.User != user {
		return engine.ErrNotOwner
	}
	if actor.Spawning {
		return engine.ErrBusy
	}
	if actor.Type == engine.TypeCreep && actor.CountActiveParts(engine.PartMove) == 0 {
		return engine.ErrNoBodyPart
	}
	if actor.Fatigue > 0 {
		return engine.ErrTired
	}
	return engine.OK
}

// creepMoveByPath is Creep.moveByPath: given a list of positions, step toward the one after
// the creep's (or the first, from next to it); given a findPath list or its serialized
// string, take the step that starts on the creep's tile.
func (vm *BotVM) creepMoveByPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	cx, cy, cr, okP := selfPos(c)
	if !ok || !okP || vm.world == nil {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	pathVal := argAt(c, 1)
	var steps []engine.PathStep
	if s, isStr := pathVal.TryString(); isStr {
		var valid bool
		if steps, valid = deserializePath(s); !valid {
			return nil, errBadSerializedPath
		}
	} else if tbl, isTbl := pathVal.TryTable(); isTbl {
		if first, ok := tblGetInt(tbl, 1).TryTable(); ok && !tblGet(first, "roomName").IsNil() {
			return vm.moveAlongPositions(t, c, id, cx, cy, cr, tbl)
		}
		steps = readPathTable(tbl)
	} else {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	for _, s := range steps {
		if s.X-s.DX == cx && s.Y-s.DY == cy {
			return vm.pushMove(t, c, id, s.Direction)
		}
	}
	return pushCode(t, c, engine.ErrNotFound)
}

func (vm *BotVM) moveAlongPositions(t *rt.Thread, c *rt.GoCont, id string, cx, cy int, cr string, tbl *rt.Table) (rt.Cont, error) {
	n := int(tbl.Len())
	next := 0
	for i := 1; i <= n; i++ {
		x, y, r, ok := extractPos(tblGetInt(tbl, i))
		if ok && x == cx && y == cy && strings.EqualFold(r, cr) {
			next = i
			break
		}
	}
	if next == 0 {
		x, y, r, ok := extractPos(tblGetInt(tbl, 1))
		if !ok || !strings.EqualFold(r, cr) || engine.ChebyshevDist(x, y, cx, cy) > 1 {
			return pushCode(t, c, engine.ErrNotFound)
		}
	}
	next++
	if next > n {
		return pushCode(t, c, engine.ErrNotFound)
	}
	x, y, r, _ := extractPos(tblGetInt(tbl, next))
	return vm.pushMove(t, c, id, directionBetween(cr, cx, cy, strings.ToUpper(r), x, y))
}

func (vm *BotVM) pushMove(t *rt.Thread, c *rt.GoCont, id string, dir int) (rt.Cont, error) {
	vm.charge(chargeIntent)
	code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	return pushCode(t, c, code)
}
