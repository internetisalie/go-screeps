package lua

import (
	"strconv"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Game.map (game/map.js).

// newMap is Game.map.
func (vm *BotVM) newMap() *rt.Table {
	mapTbl := rt.NewTable()
	tblSet(mapTbl, "describeExits", rt.FunctionValue(vm.newGoFunc("Game.map.describeExits", vm.mapDescribeExits, 1, false)))
	tblSet(mapTbl, "findRoute", rt.FunctionValue(vm.newGoFunc("Game.map.findRoute", vm.mapFindRoute, 3, false)))
	tblSet(mapTbl, "getRoomLinearDistance", rt.FunctionValue(vm.newGoFunc("Game.map.getRoomLinearDistance", mapRoomLinearDistance, 3, false)))
	return mapTbl
}

// mapDescribeExits is Game.map.describeExits(roomName).
func (vm *BotVM) mapDescribeExits(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	rName := strings.ToUpper(strings.TrimSpace(optString(c, 0)))
	if rName == "" || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	vm.rlockWorld()
	defer vm.runlockWorld()
	if vm.world.Rooms[rName] == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	exits := rt.NewTable()
	for _, e := range roomExitsLocked(vm.world, rName) {
		tblSet(exits, strconv.Itoa(e.exit), rt.StringValue(e.room))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(exits)), nil
}

// mapRoomLinearDistance is Game.map.getRoomLinearDistance (utils.js
// calcRoomsDistance): the most of the column and row steps between two rooms,
// exits ignored. The world does not wrap, so continuous changes nothing. A
// name that is not a room's gives nil.
func mapRoomLinearDistance(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, ok1 := engine.ParseRoomCoords(optString(c, 0))
	x2, y2, ok2 := engine.ParseRoomCoords(optString(c, 1))
	if !ok1 || !ok2 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(max(abs(x1-x2), abs(y1-y2))))), nil
}

// mapFindRoute is Game.map.findRoute(from, to, opts) (map.js): A* over the room grid with
// Manhattan distance, each room costing routeCallback(roomName, fromRoomName) or 1
// (Infinity blocks it). It returns a list of {exit, room}, or ERR_NO_PATH.
func (vm *BotVM) mapFindRoute(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	from, to := roomArgName(argAt(c, 0)), roomArgName(argAt(c, 1))
	if from == to && from != "" {
		return c.PushingNext1(t.Runtime, rt.TableValue(rt.NewTable())), nil
	}
	fx, fy, okF := engine.ParseRoomCoords(from)
	tx, ty, okT := engine.ParseRoomCoords(to)
	if !okF || !okT || vm.world == nil {
		return pushCode(t, c, engine.ErrNoPath)
	}
	var routeCB rt.Value
	if optsTbl, ok := argAt(c, 2).TryTable(); ok {
		if cb := tblGet(optsTbl, "routeCallback"); cb.Type() == rt.FunctionType {
			routeCB = cb
		}
	}
	t.RequireCPU(chargeFindCall)
	cost := func(room, fromRoom string) (float64, error) {
		if routeCB.IsNil() {
			return 1, nil
		}
		v, err := rt.Call1(t, routeCB, rt.StringValue(room), rt.StringValue(fromRoom))
		if err != nil {
			return 0, err
		}
		f, ok := asFloat(v)
		if !ok || f == 0 {
			return 1, nil // Number(x) || 1
		}
		return f, nil
	}
	route, err := findRoute(vm.world, fx, fy, tx, ty, cost)
	if err != nil {
		return nil, err
	}
	if route == nil {
		return pushCode(t, c, engine.ErrNoPath)
	}
	out := rt.NewTableWithCapacity(len(route), 0)
	for i, s := range route {
		st := rt.NewTableWithCapacity(0, 2)
		tblSet(st, "exit", rt.IntValue(int64(s.exit)))
		tblSet(st, "room", rt.StringValue(s.room))
		tblSetInt(out, i+1, rt.TableValue(st))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func roomArgName(v rt.Value) string {
	if tbl, ok := v.TryTable(); ok {
		v = tblGet(tbl, "name")
	}
	s, _ := v.TryString()
	return strings.ToUpper(strings.TrimSpace(s))
}
