package lua

import (
	"errors"
	"strconv"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Room.findPath and serialized paths (game/rooms.js, utils.js).

// buildRoomModule is screeps.Room, the functions that take no room.
func (vm *BotVM) buildRoomModule() *rt.Table {
	roomStatics := rt.NewTable()
	tblSet(roomStatics, "serializePath", rt.FunctionValue(vm.newGoFunc("Room.serializePath", vm.roomSerializePath, 1, false)))
	tblSet(roomStatics, "deserializePath", rt.FunctionValue(vm.newGoFunc("Room.deserializePath", vm.roomDeserializePath, 1, false)))
	return roomStatics
}

var errBadSerializedPath = errors.New("`path` is not a valid serialized path string")

// roomFindPath is Room.findPath(fromPos, toPos, opts).
func (vm *BotVM) roomFindPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	fx, fy, fr, okF := extractPos(argAt(c, 1))
	tx, ty, tr, okT := extractPos(argAt(c, 2))
	if fr == "" {
		fr = roomName
	}
	if tr == "" {
		tr = roomName
	}
	if !ok || !okF || !okT || !strings.EqualFold(fr, roomName) {
		return vm.pushPath(t, c, nil, argAt(c, 3))
	}
	return vm.pushFindPath(t, c, roomName, fx, fy, strings.ToUpper(tr), tx, ty, argAt(c, 3))
}

type findPathOpts struct {
	path        engine.PathOpts
	maxRooms    int
	rng         int
	hasMaxOps   bool
	costCB      rt.Value
	serialize   bool
	maxRoomsSet bool
}

// parseFindPathOpts reads Room.findPath's options. Without ignoreRoads, plains cost 2 and
// swamps 10 so roads (1) are preferred; with it, PathFinder's 1 and 5.
func (vm *BotVM) parseFindPathOpts(optsVal rt.Value) findPathOpts {
	po := findPathOpts{path: engine.PathOpts{MoverUser: vm.UserID}}
	optsTbl, _ := optsVal.TryTable()
	if optsTbl != nil {
		po.path.IgnoreCreeps = rt.Truth(tblGet(optsTbl, "ignoreCreeps"))
		po.path.IgnoreRoads = rt.Truth(tblGet(optsTbl, "ignoreRoads"))
		po.serialize = rt.Truth(tblGet(optsTbl, "serialize"))
		if v, ok := asInt(tblGet(optsTbl, "maxOps")); ok {
			po.path.MaxOps = min(v, maxPathFinderOps)
			po.hasMaxOps = true
		}
		if v, ok := asInt(tblGet(optsTbl, "maxRooms")); ok {
			po.maxRooms = max(1, min(v, engine.MaxRoomsLimit))
			po.maxRoomsSet = true
		}
		if v, ok := asInt(tblGet(optsTbl, "range")); ok {
			po.rng = max(0, v)
		}
		if cb := tblGet(optsTbl, "costCallback"); cb.Type() == rt.FunctionType {
			po.costCB = cb
		}
	}
	if po.path.IgnoreRoads {
		po.path.PlainCost, po.path.SwampCost = 1, 5
	} else {
		po.path.PlainCost, po.path.SwampCost = 2, 10
	}
	if optsTbl != nil {
		if v, ok := asInt(tblGet(optsTbl, "plainCost")); ok && v > 0 {
			po.path.PlainCost = clampUint8(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "swampCost")); ok && v > 0 {
			po.path.SwampCost = clampUint8(v)
		}
	}
	return po
}

// findPathCosts is the room grid findPath searches (rooms.js getPathfindingGrid2): roads,
// obstacles and, unless ignoreCreeps, creeps, as a CostMatrix that costCallback may change
// or replace; then the terrain under it. A room the bot cannot see has terrain only.
func (vm *BotVM) findPathCosts(t *rt.Thread, po findPathOpts) engine.RoomCostsFunc {
	return func(name string) (*[engine.RoomSize * engine.RoomSize]uint8, error) {
		vm.rlockWorld()
		room := vm.world.Rooms[name]
		if room == nil {
			vm.runlockWorld()
			return nil, nil
		}
		terrain := &engine.Room{Terrain: room.Terrain}
		cm := engine.NewCostMatrix()
		if vm.visibleRooms[name] {
			objOpts := po.path
			objOpts.GameTime = vm.world.GameTime
			cm = engine.ObjectCostMatrix(room, objOpts)
		}
		vm.runlockWorld()
		record := vm.searching
		if record != nil && name != record.Room {
			record = nil
		}
		if record != nil && po.costCB.Type() == rt.FunctionType {
			opts := po.path
			opts.CostMatrix = cm
			base := engine.TerrainCosts(terrain, opts)
			record.Base = &base
		}
		if po.costCB.Type() == rt.FunctionType {
			ud := rt.NewUserData(cm, vm.costMatMT)
			ret, err := rt.Call1(t, po.costCB, rt.StringValue(name), rt.UserDataValue(ud))
			if err != nil {
				return nil, err
			}
			if rud, ok := ret.TryUserData(); ok {
				if m, ok := rud.Value().(*engine.CostMatrix); ok {
					cm = m
				}
			}
		}
		opts := po.path
		opts.CostMatrix = cm
		costs := engine.TerrainCosts(terrain, opts)
		if record != nil {
			record.keepCosts(terrain, opts, &costs)
		}
		return &costs, nil
	}
}

// findPathSteps is rooms.js _findPath2: a PathFinder search to range max(1, range) (20000
// ops when crossing rooms unless maxOps or maxRooms 1 say otherwise), the target appended
// when range is 0 and the path ends next to it, and the path cut where it leaves the room.
func (vm *BotVM) findPathSteps(t *rt.Thread, room string, fx, fy int, tr string, tx, ty int, po findPathOpts) ([]engine.PathStep, error) {
	if room == tr && fx == tx && fy == ty {
		return nil, nil
	}
	maxOps := po.path.MaxOps
	if !po.hasMaxOps && (!po.maxRoomsSet || po.maxRooms > 1) && room != tr {
		maxOps = maxPathFinderOps
	}
	t.RequireCPU(chargeMoveCall)
	res, err := engine.SearchPathRooms(room, fx, fy, []engine.RoomGoal{{Room: tr, X: tx, Y: ty, Range: max(1, po.rng)}},
		engine.RoomsPathOpts{MaxOps: maxOps, MaxRooms: po.maxRooms}, vm.findPathCosts(t, po))
	if err != nil {
		return nil, err
	}
	t.RequireCPU(uint64(res.Ops) * chargePathOp)
	if s := vm.searching; s != nil {
		s.Ops, s.Cost, s.Incomplete = res.Ops, res.Cost, res.Incomplete
	}
	path := res.Path
	if po.rng == 0 {
		path = appendAdjacentTarget(path, room, fx, fy, tr, tx, ty)
	}
	return stepsInRoom(path, room, fx, fy), nil
}

// appendAdjacentTarget adds the target to a path that ends next to it (or is empty with the
// start next to it), as findPath does without a range.
func appendAdjacentTarget(path []engine.RoomPathStep, room string, fx, fy int, tr string, tx, ty int) []engine.RoomPathStep {
	near := func(s engine.RoomPathStep) bool {
		return s.Room == tr && engine.ChebyshevDist(s.X, s.Y, tx, ty) <= 1
	}
	n := len(path)
	if n > 0 && near(path[n-1]) && (path[n-1].X != tx || path[n-1].Y != ty) ||
		n == 0 && near(engine.RoomPathStep{Room: room, X: fx, Y: fy}) {
		path = append(path, engine.RoomPathStep{Room: tr, X: tx, Y: ty})
	}
	return path
}

// stepsInRoom turns a path into findPath steps from (fx, fy), up to where it leaves room.
func stepsInRoom(path []engine.RoomPathStep, room string, fx, fy int) []engine.PathStep {
	steps := make([]engine.PathStep, 0, len(path))
	cx, cy := fx, fy
	for _, p := range path {
		if p.Room != room {
			break
		}
		steps = append(steps, engine.PathStep{X: p.X, Y: p.Y, DX: p.X - cx, DY: p.Y - cy, Direction: engine.DirectionTo(cx, cy, p.X, p.Y)})
		cx, cy = p.X, p.Y
	}
	return steps
}

func (vm *BotVM) pushFindPath(t *rt.Thread, c *rt.GoCont, room string, fx, fy int, tr string, tx, ty int, optsVal rt.Value) (rt.Cont, error) {
	if vm.world == nil {
		return vm.pushPath(t, c, nil, optsVal)
	}
	steps, err := vm.findPathSteps(t, room, fx, fy, tr, tx, ty, vm.parseFindPathOpts(optsVal))
	if err != nil {
		return nil, err
	}
	return vm.pushPath(t, c, steps, optsVal)
}

// pushPath returns a path as findPath does: a list of {x, y, dx, dy, direction}, or with
// opts.serialize its serialized string.
func (vm *BotVM) pushPath(t *rt.Thread, c *rt.GoCont, steps []engine.PathStep, optsVal rt.Value) (rt.Cont, error) {
	if optsTbl, ok := optsVal.TryTable(); ok && rt.Truth(tblGet(optsTbl, "serialize")) {
		return c.PushingNext1(t.Runtime, rt.StringValue(serializePath(steps))), nil
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(pathTable(steps))), nil
}

func pathTable(steps []engine.PathStep) *rt.Table {
	out := rt.NewTableWithCapacity(len(steps), 0)
	for i, s := range steps {
		st := rt.NewTableWithCapacity(0, 5)
		tblSet(st, "x", rt.IntValue(int64(s.X)))
		tblSet(st, "y", rt.IntValue(int64(s.Y)))
		tblSet(st, "dx", rt.IntValue(int64(s.DX)))
		tblSet(st, "dy", rt.IntValue(int64(s.DY)))
		tblSet(st, "direction", rt.IntValue(int64(s.Direction)))
		tblSetInt(out, i+1, rt.TableValue(st))
	}
	return out
}

// serializePath is utils.serializePath: the first step's x and y as two digits each, then
// one digit per step's direction.
func serializePath(steps []engine.PathStep) string {
	if len(steps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(twoDigits(steps[0].X))
	b.WriteString(twoDigits(steps[0].Y))
	for _, s := range steps {
		b.WriteByte(byte('0' + s.Direction))
	}
	return b.String()
}

func twoDigits(v int) string {
	if v > 9 {
		return strconv.Itoa(v)
	}
	return "0" + strconv.Itoa(v)
}

// deserializePath is utils.deserializePath; ok is false for a malformed string.
func deserializePath(s string) (steps []engine.PathStep, ok bool) {
	if s == "" {
		return nil, true
	}
	if len(s) < 4 {
		return nil, false
	}
	x, errX := strconv.Atoi(s[:2])
	y, errY := strconv.Atoi(s[2:4])
	if errX != nil || errY != nil {
		return nil, false
	}
	for i := 4; i < len(s); i++ {
		d := int(s[i] - '0')
		if d < engine.Top || d > engine.TopLeft {
			return nil, false
		}
		dx, dy := engine.DirDX[d], engine.DirDY[d]
		if i > 4 {
			x += dx
			y += dy
		}
		steps = append(steps, engine.PathStep{X: x, Y: y, DX: dx, DY: dy, Direction: d})
	}
	return steps, true
}

// readPathTable reads a findPath-style list back into steps.
func readPathTable(tbl *rt.Table) []engine.PathStep {
	n := int(tbl.Len())
	steps := make([]engine.PathStep, 0, n)
	for i := 1; i <= n; i++ {
		st, ok := tblGetInt(tbl, i).TryTable()
		if !ok {
			continue
		}
		x, _ := asInt(tblGet(st, "x"))
		y, _ := asInt(tblGet(st, "y"))
		dx, _ := asInt(tblGet(st, "dx"))
		dy, _ := asInt(tblGet(st, "dy"))
		d, _ := asInt(tblGet(st, "direction"))
		steps = append(steps, engine.PathStep{X: x, Y: y, DX: dx, DY: dy, Direction: d})
	}
	return steps
}

func (vm *BotVM) roomSerializePath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	tbl, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(serializePath(readPathTable(tbl)))), nil
}

func (vm *BotVM) roomDeserializePath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	s, err := checkString(c, 0)
	if err != nil {
		return nil, err
	}
	steps, ok := deserializePath(s)
	if !ok {
		return nil, errBadSerializedPath
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(pathTable(steps))), nil
}
