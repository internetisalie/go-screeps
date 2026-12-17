package lua

import (
	"errors"
	"strconv"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// The everyday player API that ports of Screeps bots expect: path helpers on rooms and
// positions, finds by range and by path, look queries, moveByPath, suicide, cancelOrder,
// getActiveBodyparts and Game.map.findRoute. Each follows the reference in
// @screeps/engine/src/game (rooms.js, creeps.js, map.js); the cited function is named on
// each method.

var errBadSerializedPath = errors.New("`path` is not a valid serialized path string")

// --- argument helpers ---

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

// objectsFor is the object list shared by findInRange and findClosestByPath: a FIND_*
// constant searched in roomName (with opts.filter), or a list filtered by opts.filter.
func (vm *BotVM) objectsFor(t *rt.Thread, roomName string, typ, optsVal rt.Value) (*rt.Table, error) {
	if findConst, ok := asInt(typ); ok {
		return vm.findInRoom(t, roomName, findConst, optsVal)
	}
	list, ok := typ.TryTable()
	if !ok {
		return rt.NewTable(), nil
	}
	var filterFn rt.Value
	if optsTbl, ok := optsVal.TryTable(); ok {
		if f := tblGet(optsTbl, "filter"); f.Type() == rt.FunctionType {
			filterFn = f
		}
	}
	if filterFn.IsNil() {
		return list, nil
	}
	out := rt.NewTable()
	idx := 1
	for i := 1; i <= int(list.Len()); i++ {
		item := tblGetInt(list, i)
		keep, err := rt.Call1(t, filterFn, item)
		if err != nil {
			return nil, err
		}
		if rt.Truth(keep) {
			tblSetInt(out, idx, item)
			idx++
		}
	}
	return out, nil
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

// --- RoomPosition ---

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

// --- Room ---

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

// --- look ---

// lookTypes is the order Room.lookAt reports object types in (rooms.js). Dropped resources
// are reported twice, as "energy" and as "resource", since the reference keeps all of them
// in both registers.
var lookTypes = []string{"creep", "energy", "resource", "source", "mineral", "structure", "flag", "constructionSite", "terrain", "tombstone", "ruin", "deposit", "powerCreep"}

func terrainName(room *engine.Room, x, y int) string {
	switch room.TerrainAt(x, y) {
	case engine.TerrainMaskPlain:
		return "plain"
	case engine.TerrainMaskSwamp:
		return "swamp"
	}
	return "wall"
}

// lookIDs is the IDs of the objects of lookType on a tile, sorted. Caller holds the lock.
func lookIDs(room *engine.Room, x, y int, lookType string) []string {
	if lookType == "energy" {
		lookType = "resource"
	}
	ids := collectLookMatches(room, x, y, lookType, nil)
	sortStrings(ids)
	return ids
}

type lookHit struct {
	typ, id, terrain string
	x, y             int
}

// lookArea collects what is on each tile of the rectangle for each of types, type by type
// and row by row, as the reference's registers do.
func (vm *BotVM) lookArea(t *rt.Thread, roomName string, types []string, top, left, bottom, right int) []lookHit {
	top, left = max(top, 0), max(left, 0)
	bottom, right = min(bottom, engine.RoomSize-1), min(right, engine.RoomSize-1)
	t.RequireCPU(chargeFindCall)
	vm.rlockWorld()
	defer vm.runlockWorld()
	room := vm.world.Rooms[roomName]
	if room == nil {
		return nil
	}
	var hits []lookHit
	for _, typ := range types {
		for y := top; y <= bottom; y++ {
			for x := left; x <= right; x++ {
				if typ == "terrain" {
					hits = append(hits, lookHit{typ: typ, terrain: terrainName(room, x, y), x: x, y: y})
					continue
				}
				if typ == "flag" {
					for _, name := range vm.flagsAt(roomName, x, y) {
						hits = append(hits, lookHit{typ: typ, id: name, x: x, y: y})
					}
					continue
				}
				for _, id := range lookIDs(room, x, y, typ) {
					hits = append(hits, lookHit{typ: typ, id: id, x: x, y: y})
				}
			}
		}
	}
	t.RequireCPU(uint64(len(hits)) * chargeFindID)
	return hits
}

// lookItem is one look result: {type = t, [t] = object} (terrain: the terrain name), with x
// and y when withXY.
func (vm *BotVM) lookItem(h lookHit, withType, withXY bool) (*rt.Table, bool) {
	item := rt.NewTableWithCapacity(0, 4)
	if h.typ == "terrain" {
		tblSet(item, "type", rt.StringValue("terrain"))
		tblSet(item, "terrain", rt.StringValue(h.terrain))
	} else {
		obj := vm.lookObject(h)
		if obj == nil {
			return nil, false
		}
		if withType {
			tblSet(item, "type", rt.StringValue(h.typ))
		}
		tblSet(item, h.typ, rt.TableValue(obj))
	}
	if withXY {
		tblSet(item, "x", rt.IntValue(int64(h.x)))
		tblSet(item, "y", rt.IntValue(int64(h.y)))
	}
	return item, true
}

// lookObject is the object a look hit names: a flag by name, anything else by ID.
func (vm *BotVM) lookObject(h lookHit) *rt.Table {
	if h.typ == "flag" {
		return vm.flags.tables[h.id]
	}
	return vm.wrapEntityByID(h.id)
}

func appendList(t *rt.Table, v rt.Value) {
	tblSetInt(t, int(t.Len())+1, v)
}

// roomLookAt is Room.lookAt(x, y | target).
func (vm *BotVM) roomLookAt(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	out := rt.NewTable()
	roomName, ok := vm.roomNameOf(self)
	x, y, _, _, okP := posArgs(c, roomName)
	if !ok || !okP || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	for _, h := range vm.lookArea(t, roomName, lookTypes, y, x, y, x) {
		if item, ok := vm.lookItem(h, true, false); ok {
			appendList(out, rt.TableValue(item))
		}
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func areaArgs(c *rt.GoCont, n int) (top, left, bottom, right int, asArray, ok bool) {
	var oks [4]bool
	top, oks[0] = asInt(argAt(c, n))
	left, oks[1] = asInt(argAt(c, n+1))
	bottom, oks[2] = asInt(argAt(c, n+2))
	right, oks[3] = asInt(argAt(c, n+3))
	return top, left, bottom, right, rt.Truth(argAt(c, n+4)), oks[0] && oks[1] && oks[2] && oks[3]
}

// roomLookAtArea is Room.lookAtArea(top, left, bottom, right, asArray): with asArray a list
// of {x, y, type, [type]}, otherwise result[y][x] = list of {type, [type]} for every tile.
func (vm *BotVM) roomLookAtArea(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	out := rt.NewTable()
	roomName, ok := vm.roomNameOf(self)
	top, left, bottom, right, asArray, okA := areaArgs(c, 1)
	if !ok || !okA || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	hits := vm.lookArea(t, roomName, lookTypes, top, left, bottom, right)
	if asArray {
		for _, h := range hits {
			if item, ok := vm.lookItem(h, true, true); ok {
				appendList(out, rt.TableValue(item))
			}
		}
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	for y := top; y <= bottom; y++ {
		row := rt.NewTable()
		for x := left; x <= right; x++ {
			tblSetInt(row, x, rt.TableValue(rt.NewTable()))
		}
		tblSetInt(out, y, rt.TableValue(row))
	}
	for _, h := range hits {
		if item, ok := vm.lookItem(h, true, false); ok {
			cell, _ := tblGetInt(tblGetInt(out, h.y).AsTable(), h.x).TryTable()
			appendList(cell, rt.TableValue(item))
		}
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// roomLookForAtArea is Room.lookForAtArea(type, top, left, bottom, right, asArray): with
// asArray a list of {x, y, [type]} (terrain: {type, terrain, x, y}), otherwise
// result[y][x] = list of objects (terrain: of terrain names), only for tiles that have any.
func (vm *BotVM) roomLookForAtArea(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	out := rt.NewTable()
	roomName, ok := vm.roomNameOf(self)
	typ, okT := argAt(c, 1).TryString()
	top, left, bottom, right, asArray, okA := areaArgs(c, 2)
	if !ok || !okT || !okA || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	hits := vm.lookArea(t, roomName, []string{typ}, top, left, bottom, right)
	if asArray {
		for _, h := range hits {
			if item, ok := vm.lookItem(h, typ == "terrain", true); ok {
				appendList(out, rt.TableValue(item))
			}
		}
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	for y := top; y <= bottom; y++ {
		tblSetInt(out, y, rt.TableValue(rt.NewTable()))
	}
	for _, h := range hits {
		var v rt.Value
		if typ == "terrain" {
			v = rt.StringValue(h.terrain)
		} else if obj := vm.lookObject(h); obj != nil {
			v = rt.TableValue(obj)
		} else {
			continue
		}
		row, ok := tblGetInt(out, h.y).TryTable()
		if !ok {
			continue
		}
		cell, ok := tblGetInt(row, h.x).TryTable()
		if !ok {
			cell = rt.NewTable()
			tblSetInt(row, h.x, rt.TableValue(cell))
		}
		appendList(cell, v)
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// --- Creep ---

// creepGetActiveBodyparts is Creep.getActiveBodyparts: parts of the type that still have
// hits, counted from the back of the body (damage strips parts from the front).
func (vm *BotVM) creepGetActiveBodyparts(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	typ, err := checkString(c, 1)
	if err != nil {
		return nil, err
	}
	body, ok := tblGet(self, "body").TryTable()
	if !ok {
		return c.PushingNext1(t.Runtime, rt.IntValue(0)), nil
	}
	count := 0
	for i := int(body.Len()); i >= 1; i-- {
		part, ok := tblGetInt(body, i).TryTable()
		if !ok {
			continue
		}
		if hits, _ := asInt(tblGet(part, "hits")); hits <= 0 {
			break
		}
		if s, _ := tblGet(part, "type").TryString(); s == typ {
			count++
		}
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(count))), nil
}

// creepSuicide is Creep.suicide.
func (vm *BotVM) creepSuicide(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.SuicideRequest{ActorID: id})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// creepCancelOrder is Creep.cancelOrder(methodName).
func (vm *BotVM) creepCancelOrder(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	name, okN := argAt(c, 1).TryString()
	if !ok || !okN || vm.world == nil || !vm.world.CancelCreepOrder(vm.UserID, id, name) {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNotFound))), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.OK))), nil
}

// creepMoveByPath is Creep.moveByPath: given a list of positions, step toward the one after
// the creep's (or the first, from next to it); given a findPath list or its serialized
// string, take the step that starts on the creep's tile.
func (vm *BotVM) creepMoveByPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	cx, cy, cr, okP := selfPos(c)
	if !ok || !okP || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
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
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	for _, s := range steps {
		if s.X-s.DX == cx && s.Y-s.DY == cy {
			return vm.pushMove(t, c, id, s.Direction)
		}
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNotFound))), nil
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
			return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNotFound))), nil
		}
	}
	next++
	if next > n {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNotFound))), nil
	}
	x, y, r, _ := extractPos(tblGetInt(tbl, next))
	return vm.pushMove(t, c, id, directionBetween(cr, cx, cy, strings.ToUpper(r), x, y))
}

func (vm *BotVM) pushMove(t *rt.Thread, c *rt.GoCont, id string, dir int) (rt.Cont, error) {
	vm.charge(chargeIntent)
	code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// --- Game.map.findRoute ---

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
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNoPath))), nil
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
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrNoPath))), nil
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
