package lua

import (
	"fmt"
	"strings"

	rt "github.com/internetisalie/golua/runtime"
)

// Values shared by the bindings: Lua table and argument helpers, and what a method returns.

var internedKeys = func() map[string]rt.Value {
	keys := []string{
		"__index", "__call", "__id",
		"id", "pos", "room", "roomName", "name", "x", "y",
		"hits", "hitsMax", "my", "owner", "username", "store",
		"structureType", "ticksToDecay", "fatigue", "spawning", "ticksToLive",
		"body", "type", "boost", "memory", "needTime", "remainingTime",
		"level", "progress", "progressTotal", "safeMode", "safeModeAvailable",
		"safeModeCooldown", "ticksToDowngrade", "activateSafeMode",
		"energy", "energyCapacity", "ticksToRegeneration",
		"mineralType", "mineralAmount", "resourceType", "amount", "cooldown",
		"energyAvailable", "energyCapacityAvailable", "visual", "controller",
		"time", "rooms", "creeps", "spawns", "structures", "constructionSites",
		"getObjectById", "cpu", "limit", "tickLimit", "bucket", "getUsed",
		"map", "describeExits", "Memory", "Game", "PathFinder", "CostMatrix",
		"loop", "log", "screeps",
		"new", "search", "range", "filter", "plainCost", "swampCost", "flee",
		"maxOps", "maxRooms", "maxCost", "heuristicWeight", "roomCallback",
		"path", "ops", "cost", "incomplete", "ignoreCreeps", "reusePath",
		"dryRun", "color", "fill", "stroke", "strokeWidth", "width", "radius",
		"opacity", "lineStyle", "font", "align",
		"1", "3", "5", "7",
	}
	m := make(map[string]rt.Value, len(keys))
	for _, k := range keys {
		m[k] = rt.StringValue(k)
	}
	return m
}()

func strKey(key string) rt.Value {
	if v, ok := internedKeys[key]; ok {
		return v
	}
	return rt.StringValue(key)
}

func tblGet(t *rt.Table, key string) rt.Value {
	return t.Get(strKey(key))
}

func tblSet(t *rt.Table, key string, val rt.Value) {
	t.Set(strKey(key), val)
}

func tblGetInt(t *rt.Table, idx int) rt.Value {
	return t.Get(rt.IntValue(int64(idx)))
}

func tblSetInt(t *rt.Table, idx int, val rt.Value) {
	t.Set(rt.IntValue(int64(idx)), val)
}

func argAt(c *rt.GoCont, n int) rt.Value {
	if n < 0 || n >= c.NArgs() {
		return rt.NilValue
	}
	return c.Arg(n)
}

func isNumber(v rt.Value) bool {
	tp := v.Type()
	return tp == rt.IntType || tp == rt.FloatType
}

func asInt(v rt.Value) (int, bool) {
	switch v.Type() {
	case rt.IntType:
		return int(v.AsInt()), true
	case rt.FloatType:
		return int(v.AsFloat()), true
	default:
		return 0, false
	}
}

func asFloat(v rt.Value) (float64, bool) {
	switch v.Type() {
	case rt.IntType:
		return float64(v.AsInt()), true
	case rt.FloatType:
		return v.AsFloat(), true
	default:
		return 0, false
	}
}

func clampUint8(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func checkInt(c *rt.GoCont, n int) (int, error) {
	v := argAt(c, n)
	if f, ok := rt.ToFloat(v); ok {
		return int(f), nil
	}
	return 0, fmt.Errorf("bad argument #%d (number expected, got %s)", n+1, v.TypeName())
}

func checkFloat(c *rt.GoCont, n int) (float64, error) {
	v := argAt(c, n)
	if f, ok := rt.ToFloat(v); ok {
		return f, nil
	}
	return 0, fmt.Errorf("bad argument #%d (number expected, got %s)", n+1, v.TypeName())
}

func checkString(c *rt.GoCont, n int) (string, error) {
	v := argAt(c, n)
	if s, ok := v.TryString(); ok {
		return s, nil
	}
	return "", fmt.Errorf("bad argument #%d (string expected, got %s)", n+1, v.TypeName())
}

func checkTable(c *rt.GoCont, n int) (*rt.Table, error) {
	v := argAt(c, n)
	if t, ok := v.TryTable(); ok {
		return t, nil
	}
	return nil, fmt.Errorf("bad argument #%d (table expected, got %s)", n+1, v.TypeName())
}

func checkUserData(c *rt.GoCont, n int) (*rt.UserData, error) {
	v := argAt(c, n)
	if ud, ok := v.TryUserData(); ok {
		return ud, nil
	}
	return nil, fmt.Errorf("bad argument #%d (userdata expected, got %s)", n+1, v.TypeName())
}

// optString is argument n as a string, or "" when it is missing or not one.
func optString(c *rt.GoCont, n int) string {
	if s, ok := argAt(c, n).TryString(); ok {
		return s
	}
	return ""
}

func optInt(c *rt.GoCont, n int) int {
	v := argAt(c, n)
	if v.IsNil() {
		return 0
	}
	if f, ok := rt.ToFloat(v); ok {
		return int(f)
	}
	return 0
}

func makeIntTable(entries map[string]int) *rt.Table {
	t := rt.NewTableWithCapacity(0, len(entries))
	for k, v := range entries {
		tblSet(t, k, rt.IntValue(int64(v)))
	}
	return t
}

func makeStrTable(entries map[string]string) *rt.Table {
	t := rt.NewTableWithCapacity(0, len(entries))
	for k, v := range entries {
		tblSet(t, k, rt.StringValue(v))
	}
	return t
}

// methodSpec is a method of an API object: its function and how many arguments it takes, self included.
type methodSpec struct {
	fn    rt.GoFunctionFunc
	nArgs int
}

// methodTable is a metatable whose objects have methods.
func (vm *BotVM) methodTable(methods map[string]methodSpec) *rt.Table {
	idx := rt.NewTable()
	for name, spec := range methods {
		tblSet(idx, name, rt.FunctionValue(vm.newGoFunc(name, spec.fn, spec.nArgs, false)))
	}
	mt := rt.NewTable()
	tblSet(mt, "__index", rt.TableValue(idx))
	return mt
}

// selfID is the id of the object a method was called on; ok is false for no object, or outside a world.
func (vm *BotVM) selfID(c *rt.GoCont) (id string, ok bool) {
	id, ok = extractTargetID(argAt(c, 0))
	return id, ok && vm.world != nil
}

// pushCode returns a result code, OK or an ERR_ constant, from a method.
func pushCode(t *rt.Thread, c *rt.GoCont, code int) (rt.Cont, error) {
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func extractPos(v rt.Value) (x, y int, roomName string, ok bool) {
	tbl, isTbl := v.TryTable()
	if !isTbl {
		return 0, 0, "", false
	}
	if posVal := tblGet(tbl, "pos"); !posVal.IsNil() {
		if posTbl, ok2 := posVal.TryTable(); ok2 {
			tbl = posTbl
		}
	}
	xv, okX := asInt(tblGet(tbl, "x"))
	yv, okY := asInt(tblGet(tbl, "y"))
	if !okX || !okY {
		return 0, 0, "", false
	}
	rn, _ := tblGet(tbl, "roomName").TryString()
	return xv, yv, rn, true
}

func extractTargetID(v rt.Value) (string, bool) {
	tbl, ok := v.TryTable()
	if !ok {
		return "", false
	}
	id, ok := tblGet(tbl, "id").TryString()
	if !ok || id == "" {
		return "", false
	}
	return id, true
}

// posArgs reads a position given as (x, y) or as a position or object, from the argument
// after self, the form utils.fetchXYArguments accepts. roomName defaults to defRoom; next is
// the index of the argument after the position.
func posArgs(c *rt.GoCont, defRoom string) (x, y int, roomName string, next int, ok bool) {
	const n = 1
	if isNumber(argAt(c, n)) {
		x, okX := asInt(argAt(c, n))
		y, okY := asInt(argAt(c, n+1))
		return x, y, defRoom, n + 2, okX && okY
	}
	x, y, roomName, ok = extractPos(argAt(c, n))
	if roomName == "" {
		roomName = defRoom
	}
	return x, y, strings.ToUpper(roomName), n + 1, ok
}

// selfPos is the position of a RoomPosition or game object passed as self, with its room.
func selfPos(c *rt.GoCont) (x, y int, roomName string, ok bool) {
	x, y, roomName, ok = extractPos(argAt(c, 0))
	return x, y, strings.ToUpper(roomName), ok && roomName != ""
}

func appendList(t *rt.Table, v rt.Value) {
	tblSetInt(t, int(t.Len())+1, v)
}
