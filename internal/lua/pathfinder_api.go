package lua

import (
	"errors"
	"math"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// PathFinder and CostMatrix (game/path-finder.js).

// initCostMatrixMT registers CostMatrix's methods.
func (vm *BotVM) initCostMatrixMT() {
	vm.costMatMT = vm.methodTable(map[string]methodSpec{
		"set":       {vm.costMatrixSet, 4},
		"get":       {vm.costMatrixGet, 3},
		"clone":     {vm.costMatrixClone, 1},
		"serialize": {vm.costMatrixSerialize, 1},
	})
}

func (vm *BotVM) buildPathFinder() *rt.Table {
	pf := rt.NewTable()

	newCM := vm.newGoFunc("PathFinder.CostMatrix", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		t.RequireSize(engine.RoomSize * engine.RoomSize)
		t.RequireCPU(250)
		ud := rt.NewUserData(engine.NewCostMatrix(), vm.costMatMT)
		return c.PushingNext1(t.Runtime, rt.UserDataValue(ud)), nil
	}, 1, false)

	cmCtor := rt.NewTable()
	tblSet(cmCtor, "new", rt.FunctionValue(newCM))
	tblSet(cmCtor, "deserialize", rt.FunctionValue(vm.newGoFunc("PathFinder.CostMatrix.deserialize", vm.costMatrixDeserialize, 1, false)))
	cmCtorMT := rt.NewTable()
	tblSet(cmCtorMT, "__call", rt.FunctionValue(newCM))
	cmCtor.SetMetatable(cmCtorMT)

	tblSet(pf, "CostMatrix", rt.TableValue(cmCtor))
	tblSet(pf, "search", rt.FunctionValue(vm.newGoFunc("PathFinder.search", vm.pathFinderSearch, 3, false)))
	return pf
}

func checkCostMatrix(c *rt.GoCont) (*engine.CostMatrix, error) {
	ud, err := checkUserData(c, 0)
	if err != nil {
		return nil, err
	}
	cm, ok := ud.Value().(*engine.CostMatrix)
	if !ok {
		return nil, errors.New("bad argument #1 (expected PathFinder.CostMatrix)")
	}
	return cm, nil
}

func (vm *BotVM) costMatrixSet(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	cm, err := checkCostMatrix(c)
	if err != nil {
		return nil, err
	}
	x, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	y, err := checkInt(c, 2)
	if err != nil {
		return nil, err
	}
	val, err := checkInt(c, 3)
	if err != nil {
		return nil, err
	}
	if val < 0 {
		val = 0
	} else if val > 255 {
		val = 255
	}
	cm.Set(x, y, uint8(val))
	return c.Next(), nil
}

func (vm *BotVM) costMatrixGet(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	cm, err := checkCostMatrix(c)
	if err != nil {
		return nil, err
	}
	x, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	y, err := checkInt(c, 2)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(cm.Get(x, y)))), nil
}

func (vm *BotVM) costMatrixClone(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	cm, err := checkCostMatrix(c)
	if err != nil {
		return nil, err
	}
	t.RequireSize(engine.RoomSize * engine.RoomSize)
	t.RequireCPU(250)
	ud := rt.NewUserData(cm.Clone(), vm.costMatMT)
	return c.PushingNext1(t.Runtime, rt.UserDataValue(ud)), nil
}

// costMatrixSerialize is path-finder.js serialize: the matrix's bytes, x*50+y order, read
// as 625 little-endian uint32s.
func (vm *BotVM) costMatrixSerialize(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	cm, err := checkCostMatrix(c)
	if err != nil {
		return nil, err
	}
	t.RequireSize(engine.CostMatrixWords * 16)
	t.RequireCPU(250)
	words := cm.Serialize()
	out := rt.NewTableWithCapacity(len(words), 0)
	for i, w := range words {
		tblSetInt(out, i+1, rt.IntValue(int64(w)))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// costMatrixDeserialize is path-finder.js CostMatrix.deserialize: a matrix from serialize's
// list. Each entry is taken as JS's Uint32Array takes it (modulo 2^32, a non-number as 0);
// missing entries are 0 and entries past the 625th are ignored.
func (vm *BotVM) costMatrixDeserialize(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	data, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	t.RequireSize(engine.RoomSize * engine.RoomSize)
	t.RequireCPU(250)
	var words [engine.CostMatrixWords]uint32
	for i := range words {
		if f, ok := asFloat(tblGetInt(data, i+1)); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
			words[i] = uint32(int64(math.Trunc(math.Mod(f, 1<<32))))
		}
	}
	ud := rt.NewUserData(engine.DeserializeCostMatrix(words), vm.costMatMT)
	return c.PushingNext1(t.Runtime, rt.UserDataValue(ud)), nil
}

func (vm *BotVM) pathFinderSearch(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	incompleteResult := func() (rt.Cont, error) {
		res := rt.NewTable()
		tblSet(res, "path", rt.TableValue(rt.NewTable()))
		tblSet(res, "ops", rt.IntValue(0))
		tblSet(res, "cost", rt.IntValue(0))
		tblSet(res, "incomplete", rt.BoolValue(true))
		return c.PushingNext1(t.Runtime, rt.TableValue(res)), nil
	}

	ox, oy, roomName, ok := extractPos(argAt(c, 0))
	if !ok || vm.world == nil {
		return incompleteResult()
	}
	normRoom := strings.ToUpper(strings.TrimSpace(roomName))

	goals := parsePathGoals(normRoom, c)

	// driver/path-finder.js: plain 1 and swamp 5 unless set, and only terrain and the
	// roomCallback matrix count. Roads, structures and creeps cost nothing extra unless the
	// callback says so. IgnoreRoads keeps the heuristic to the terrain costs.
	opts := engine.PathOpts{PlainCost: 1, SwampCost: 5, IgnoreRoads: true}
	roomsOpts := engine.RoomsPathOpts{}
	roomCallback := rt.NilValue
	if optsTbl, ok := argAt(c, 2).TryTable(); ok {
		roomCallback = parsePathFinderOptions(optsTbl, &opts, &roomsOpts)
	}

	var sameRoom []engine.Goal
	for _, g := range goals {
		if g.Room == normRoom {
			sameRoom = append(sameRoom, engine.Goal{X: g.X, Y: g.Y, Range: g.Range})
		}
	}
	// Goals all in the origin room keep the single-room search: the reference would also look
	// through neighbouring rooms, which only matters when a detour outside is shorter.
	if len(goals) == 0 || len(sameRoom) == len(goals) {
		return vm.pathFinderSearchRoom(t, c, normRoom, roomName, ox, oy, sameRoom, opts, roomCallback, incompleteResult)
	}

	// A goal in another room (or maxRooms > 1): search across rooms, as the native PathFinder
	// does. roomCallback is asked once per room the search enters.
	t.RequireCPU(chargeMoveCall)
	roomsOpts.MaxOps = opts.MaxOps
	roomsOpts.Flee = opts.Flee
	costs := vm.searchRoomCosts(t, opts, roomCallback)
	res, err := engine.SearchPathRooms(normRoom, ox, oy, goals, roomsOpts, costs)
	if err != nil {
		return nil, err
	}
	t.RequireCPU(uint64(res.Ops) * chargePathOp)

	pathTbl := rt.NewTable()
	for i, step := range res.Path {
		tblSetInt(pathTbl, i+1, rt.TableValue(vm.newRoomPosition(step.X, step.Y, step.Room)))
	}
	out := rt.NewTable()
	tblSet(out, "path", rt.TableValue(pathTbl))
	tblSet(out, "ops", rt.IntValue(int64(res.Ops)))
	tblSet(out, "cost", rt.IntValue(int64(res.Cost)))
	tblSet(out, "incomplete", rt.BoolValue(res.Incomplete))
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// parsePathFinderOptions reads PathFinder.search's opts table into opts and roomsOpts, leaving
// a field as it is when its key is absent, 0 or the wrong type: plainCost and swampCost
// clamped to 1..254, maxOps capped at maxPathFinderOps, flee when not
// nil, maxRooms clamped to 1..MaxRoomsLimit and heuristicWeight to 1..9. It returns
// roomCallback when that is a function, otherwise nil.
func parsePathFinderOptions(optsTbl *rt.Table, opts *engine.PathOpts, roomsOpts *engine.RoomsPathOpts) rt.Value {
	if v, ok := asInt(tblGet(optsTbl, "plainCost")); ok && v != 0 {
		opts.PlainCost = uint8(max(1, min(v, 254)))
	}
	if v, ok := asInt(tblGet(optsTbl, "swampCost")); ok && v != 0 {
		opts.SwampCost = uint8(max(1, min(v, 254)))
	}
	if v, ok := asInt(tblGet(optsTbl, "maxOps")); ok {
		if v > maxPathFinderOps {
			v = maxPathFinderOps
		}
		opts.MaxOps = v
	}
	if v := tblGet(optsTbl, "flee"); !v.IsNil() {
		opts.Flee = rt.Truth(v)
	}
	if v, ok := asInt(tblGet(optsTbl, "maxRooms")); ok {
		roomsOpts.MaxRooms = max(1, min(v, engine.MaxRoomsLimit))
	}
	if v, ok := tblGet(optsTbl, "heuristicWeight").TryFloat(); ok {
		roomsOpts.HeuristicWeight = max(1, min(v, 9))
	} else if v, ok := asInt(tblGet(optsTbl, "heuristicWeight")); ok {
		roomsOpts.HeuristicWeight = float64(max(1, min(v, 9)))
	}
	if cb := tblGet(optsTbl, "roomCallback"); cb.Type() == rt.FunctionType {
		return cb
	}
	return rt.NilValue
}

// searchRoomCosts builds the per-room costs a room-spanning PathFinder.search reads: terrain,
// with the CostMatrix roomCallback returns laid over it. roomCallback may return false to
// block the room. Rooms outside the world are blocked.
func (vm *BotVM) searchRoomCosts(t *rt.Thread, opts engine.PathOpts, roomCallback rt.Value) engine.RoomCostsFunc {
	return func(name string) (*[engine.RoomSize * engine.RoomSize]uint8, error) {
		roomOpts := opts
		if roomCallback.Type() == rt.FunctionType {
			ret, err := rt.Call1(t, roomCallback, rt.StringValue(name))
			if err != nil {
				return nil, err
			}
			if ret == rt.BoolValue(false) {
				return nil, nil
			}
			roomOpts.CostMatrix = nil
			if ud, ok := ret.TryUserData(); ok {
				if cm, ok := ud.Value().(*engine.CostMatrix); ok {
					roomOpts.CostMatrix = cm
				}
			}
		}
		vm.rlockWorld()
		defer vm.runlockWorld()
		room := vm.world.Rooms[name]
		if room == nil {
			return nil, nil
		}
		costs := engine.TerrainCosts(room, roomOpts)
		return &costs, nil
	}
}

// pathFinderSearchRoom is PathFinder.search confined to the origin room.
func (vm *BotVM) pathFinderSearchRoom(t *rt.Thread, c *rt.GoCont, normRoom, roomName string, ox, oy int, goals []engine.Goal, opts engine.PathOpts, roomCallback rt.Value, incompleteResult func() (rt.Cont, error)) (rt.Cont, error) {
	if roomCallback.Type() == rt.FunctionType {
		ret, err := rt.Call1(t, roomCallback, rt.StringValue(roomName))
		if err != nil {
			return nil, err
		}
		if ret == rt.BoolValue(false) {
			return incompleteResult()
		}
		if ud, ok := ret.TryUserData(); ok {
			if cm, ok := ud.Value().(*engine.CostMatrix); ok {
				opts.CostMatrix = cm
			}
		}
	}

	t.RequireCPU(chargeMoveCall)
	vm.rlockWorld()
	var pathRes engine.PathResult
	if room := vm.world.Rooms[normRoom]; room != nil {
		pathRes = engine.SearchPath(&engine.Room{Name: room.Name, Terrain: room.Terrain}, ox, oy, goals, opts)
	} else {
		pathRes = engine.SearchPath(nil, ox, oy, goals, opts)
	}
	vm.runlockWorld()
	t.RequireCPU(uint64(pathRes.Ops) * chargePathOp)

	pathTbl := rt.NewTable()
	for i, step := range pathRes.Path {
		tblSetInt(pathTbl, i+1, rt.TableValue(vm.newRoomPosition(step.X, step.Y, roomName)))
	}

	out := rt.NewTable()
	tblSet(out, "path", rt.TableValue(pathTbl))
	tblSet(out, "ops", rt.IntValue(int64(pathRes.Ops)))
	tblSet(out, "cost", rt.IntValue(int64(pathRes.Cost)))
	tblSet(out, "incomplete", rt.BoolValue(pathRes.Incomplete))
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func parsePathGoals(normRoom string, c *rt.GoCont) []engine.RoomGoal {
	var goals []engine.RoomGoal
	parseGoal := func(v rt.Value) { goals = appendPathGoal(goals, normRoom, v) }

	goalArg := argAt(c, 1)
	if gTbl, ok := goalArg.TryTable(); ok {
		gLen := int(gTbl.Len())
		if gLen > 0 {
			if gLen > maxPathFinderGoals {
				gLen = maxPathFinderGoals
			}
			for i := 1; i <= gLen; i++ {
				parseGoal(tblGetInt(gTbl, i))
			}
		} else {
			parseGoal(goalArg)
		}
	}
	return goals
}

// appendPathGoal reads a RoomPosition or {pos, range} goal. A goal with no room name is in
// the origin room.
func appendPathGoal(goals []engine.RoomGoal, normRoom string, v rt.Value) []engine.RoomGoal {
	if len(goals) >= maxPathFinderGoals {
		return goals
	}
	tbl, ok := v.TryTable()
	if !ok {
		return goals
	}
	gx, gy, gr, okPos := extractPos(v)
	if !okPos {
		return goals
	}
	room := normRoom
	if gr != "" {
		room = strings.ToUpper(strings.TrimSpace(gr))
	}
	rng := 0
	if rv, ok := asInt(tblGet(tbl, "range")); ok {
		rng = rv
	}
	return append(goals, engine.RoomGoal{Room: room, X: gx, Y: gy, Range: rng})
}
