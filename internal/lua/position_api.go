package lua

import (
	"math"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// RoomPosition (game/rooms.js).

// initPositionMT registers RoomPosition's methods.
func (vm *BotVM) initPositionMT() {
	vm.roomPosMT = vm.methodTable(map[string]methodSpec{
		"getRangeTo":         {vm.posGetRangeTo, 3},
		"isNearTo":           {vm.posIsNearTo, 3},
		"inRangeTo":          {vm.posInRangeTo, 4},
		"isEqualTo":          {vm.posIsEqualTo, 3},
		"findClosestByRange": {vm.posFindClosestByRange, 3},
		"findClosestByPath":  {vm.posFindClosestByPath, 3},
		"findInRange":        {vm.posFindInRange, 4},
		"findPathTo":         {vm.posFindPathTo, 4},
		"getDirectionTo":     {vm.posGetDirectionTo, 3},
		"createFlag":         {vm.posCreateFlag, 4},
	})
}

// posNew is the constructor RoomPosition(x, y, roomName).
func (vm *BotVM) posNew(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, err := checkInt(c, 0)
	if err != nil {
		return nil, err
	}
	y, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	roomName, err := checkString(c, 2)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(vm.newRoomPosition(x, y, roomName))), nil
}

func (vm *BotVM) newRoomPosition(x, y int, roomName string) *rt.Table {
	t := rt.NewTableWithCapacity(0, 3)
	tblSet(t, "x", rt.IntValue(int64(x)))
	tblSet(t, "y", rt.IntValue(int64(y)))
	tblSet(t, "roomName", rt.StringValue(roomName))
	t.SetMetatable(vm.roomPosMT)
	return t
}

func (vm *BotVM) posGetRangeTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		x2, err = checkInt(c, 1)
		if err != nil {
			return nil, err
		}
		y2, err = checkInt(c, 2)
		if err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ChebyshevDist(x1, y1, x2, y2)))), nil
}

func (vm *BotVM) posIsNearTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		x2, err = checkInt(c, 1)
		if err != nil {
			return nil, err
		}
		y2, err = checkInt(c, 2)
		if err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(engine.ChebyshevDist(x1, y1, x2, y2) <= 1)), nil
}

func (vm *BotVM) posInRangeTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2, rng int
	var r2 string
	var err error
	if isNumber(argAt(c, 1)) {
		if x2, err = checkInt(c, 1); err != nil {
			return nil, err
		}
		if y2, err = checkInt(c, 2); err != nil {
			return nil, err
		}
		if rng, err = checkInt(c, 3); err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
		if rng, err = checkInt(c, 2); err != nil {
			return nil, err
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(engine.ChebyshevDist(x1, y1, x2, y2) <= rng)), nil
}

func (vm *BotVM) posIsEqualTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		if x2, err = checkInt(c, 1); err != nil {
			return nil, err
		}
		if y2, err = checkInt(c, 2); err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(x1 == x2 && y1 == y2)), nil
}

func (vm *BotVM) posFindClosestByRange(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	var list *rt.Table
	if tbl, ok := argAt(c, 1).TryTable(); ok {
		list = tbl
	} else if findConst, ok := asInt(argAt(c, 1)); ok && r1 != "" && vm.visibleRooms[r1] {
		var err error
		list, err = vm.findInRoom(t, r1, findConst, argAt(c, 2))
		if err != nil {
			return nil, err
		}
	} else {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}

	best := rt.NilValue
	bestDist := 1 << 30
	n := int(list.Len())
	for i := 1; i <= n; i++ {
		item := tblGetInt(list, i)
		x2, y2, r2, ok2 := extractPos(item)
		if !ok2 {
			continue
		}
		if r1 != "" && r2 != "" && r1 != r2 {
			continue
		}
		d := engine.ChebyshevDist(x1, y1, x2, y2)
		if d < bestDist {
			bestDist = d
			best = item
		}
	}
	return c.PushingNext1(t.Runtime, best), nil
}

// worldXY places a room tile on the world grid, so directions work across room edges.
func worldXY(roomName string, x, y int) (int, int) {
	wx, wy, _ := engine.ParseRoomCoords(roomName)
	return wx*engine.RoomSize + x, wy*engine.RoomSize + y
}

func directionBetween(fromRoom string, fx, fy int, toRoom string, tx, ty int) int {
	if fromRoom != toRoom && fromRoom != "" && toRoom != "" {
		fx, fy = worldXY(fromRoom, fx, fy)
		tx, ty = worldXY(toRoom, tx, ty)
	}
	return getDirection(tx-fx, ty-fy)
}

// getDirection is utils.getDirection: a straight direction when one axis is more than twice
// the other, else the diagonal; 0 for no offset.
func getDirection(dx, dy int) int {
	adx, ady := abs(dx), abs(dy)
	switch {
	case adx > ady*2:
		if dx > 0 {
			return engine.Right
		}
		return engine.Left
	case ady > adx*2:
		if dy > 0 {
			return engine.Bottom
		}
		return engine.Top
	case dx > 0 && dy > 0:
		return engine.BottomRight
	case dx > 0 && dy < 0:
		return engine.TopRight
	case dx < 0 && dy > 0:
		return engine.BottomLeft
	case dx < 0 && dy < 0:
		return engine.TopLeft
	}
	return 0
}

// posGetDirectionTo is RoomPosition.getDirectionTo.
func (vm *BotVM) posGetDirectionTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, r, ok := selfPos(c)
	tx, ty, tr, _, ok2 := posArgs(c, r)
	if !ok || !ok2 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	d := directionBetween(r, x, y, tr, tx, ty)
	if d == 0 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(d))), nil
}

// posFindInRange is RoomPosition.findInRange: the objects within range of the position, in
// the same room.
func (vm *BotVM) posFindInRange(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, r, ok := selfPos(c)
	rng, okR := asInt(argAt(c, 2))
	if !ok || !okR || !vm.visibleRooms[r] {
		return c.PushingNext1(t.Runtime, rt.TableValue(rt.NewTable())), nil
	}
	list, err := vm.objectsFor(t, r, argAt(c, 1), argAt(c, 3))
	if err != nil {
		return nil, err
	}
	out := rt.NewTable()
	idx := 1
	for i := 1; i <= int(list.Len()); i++ {
		item := tblGetInt(list, i)
		ox, oy, or, ok := extractPos(item)
		if !ok || (or != "" && !strings.EqualFold(or, r)) || engine.ChebyshevDist(x, y, ox, oy) > rng {
			continue
		}
		tblSetInt(out, idx, item)
		idx++
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// posFindClosestByPath is RoomPosition.findClosestByPath (rooms.js _findClosestByPath2): one
// search in the position's room toward every object at range 1; the result is the object
// next to where the path ends (the last such in the list), or nil.
func (vm *BotVM) posFindClosestByPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, r, ok := selfPos(c)
	if !ok || !vm.visibleRooms[r] || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	optsVal := argAt(c, 2)
	list, err := vm.objectsFor(t, r, argAt(c, 1), optsVal)
	if err != nil {
		return nil, err
	}
	onTile, objs, goals := pathCandidates(list, x, y, r)
	if !onTile.IsNil() {
		return c.PushingNext1(t.Runtime, onTile), nil
	}
	if len(objs) == 0 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	po := vm.parseFindPathOpts(optsVal)
	po.maxRooms = 1
	costs := vm.findPathCosts(t, po)
	t.RequireCPU(chargeMoveCall)
	res, err := engine.SearchPathRooms(r, x, y, roomGoals(r, goals), engine.RoomsPathOpts{MaxOps: po.path.MaxOps, MaxRooms: 1}, costs)
	if err != nil {
		return nil, err
	}
	t.RequireCPU(uint64(res.Ops) * chargePathOp)
	lx, ly := x, y
	if len(res.Path) > 0 {
		last := res.Path[len(res.Path)-1]
		lx, ly = last.X, last.Y
	}
	best := rt.NilValue
	for _, o := range objs {
		if engine.ChebyshevDist(lx, ly, o.x, o.y) <= 1 {
			best = o.v
		}
	}
	return c.PushingNext1(t.Runtime, best), nil
}

type pathCandidate struct {
	v    rt.Value
	x, y int
}

// pathCandidates is findClosestByPath's objects in room r with a range-1 goal each, or the
// object standing on (x, y) when there is one.
func pathCandidates(list *rt.Table, x, y int, r string) (onTile rt.Value, objs []pathCandidate, goals []engine.Goal) {
	n := int(list.Len())
	for i := 1; i <= n; i++ {
		item := tblGetInt(list, i)
		ox, oy, or, ok := extractPos(item)
		if !ok || (or != "" && !strings.EqualFold(or, r)) {
			continue
		}
		if ox == x && oy == y {
			return item, nil, nil
		}
		objs = append(objs, pathCandidate{item, ox, oy})
		goals = append(goals, engine.Goal{X: ox, Y: oy, Range: 1})
	}
	return rt.NilValue, objs, goals
}

func roomGoals(room string, goals []engine.Goal) []engine.RoomGoal {
	out := make([]engine.RoomGoal, len(goals))
	for i, g := range goals {
		out[i] = engine.RoomGoal{Room: room, X: g.X, Y: g.Y, Range: g.Range}
	}
	return out
}

// posFindPathTo is RoomPosition.findPathTo: Room.findPath from this position.
func (vm *BotVM) posFindPathTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x, y, r, ok := selfPos(c)
	tx, ty, tr, next, ok2 := posArgs(c, r)
	if !ok || !ok2 || !vm.visibleRooms[r] {
		return c.PushingNext1(t.Runtime, rt.TableValue(rt.NewTable())), nil
	}
	return vm.pushFindPath(t, c, r, x, y, tr, tx, ty, argAt(c, next))
}
