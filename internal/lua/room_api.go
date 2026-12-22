package lua

import (
	"sort"
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Room: finds, exits, terrain and construction sites (game/rooms.js).

// initRoomMT registers Room's methods and Room.Terrain's.
func (vm *BotVM) initRoomMT() {
	vm.roomMT = vm.methodTable(map[string]methodSpec{
		"find":                   {vm.roomFind, 3},
		"createConstructionSite": {vm.roomCreateConstructionSite, 5},
		"getTerrain":             {vm.roomGetTerrain, 1},
		"lookForAt":              {vm.roomLookForAt, 4},
		"findExitTo":             {vm.roomFindExitTo, 2},
		"findPath":               {vm.roomFindPath, 4},
		"lookAt":                 {vm.roomLookAt, 3},
		"lookAtArea":             {vm.roomLookAtArea, 6},
		"lookForAtArea":          {vm.roomLookForAtArea, 7},
		"createFlag":             {vm.roomCreateFlag, 6},
		"getEventLog":            {vm.roomGetEventLog, 2},
	})
	vm.terrainMT = vm.methodTable(map[string]methodSpec{
		"get": {vm.terrainGet, 3},
	})
}

func (vm *BotVM) roomNameOf(self *rt.Table) (string, bool) {
	if rn, ok := vm.roomMeta[self]; ok && vm.visibleRooms[rn] {
		return rn, true
	}
	return "", false
}

func (vm *BotVM) newRoomTerrain(roomName string) rt.Value {
	var grid *[engine.RoomSize * engine.RoomSize]uint8
	if vm.world != nil {
		vm.rlockWorld()
		if room := vm.world.Rooms[roomName]; room != nil {
			cp := room.Terrain
			grid = &cp
		}
		vm.runlockWorld()
	}
	return rt.UserDataValue(rt.NewUserData(grid, vm.terrainMT))
}

func (vm *BotVM) terrainGet(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	ud, err := checkUserData(c, 0)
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
	grid, _ := ud.Value().(*[engine.RoomSize * engine.RoomSize]uint8)
	if grid == nil || !engine.InBounds(x, y) {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.TerrainMaskWall))), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(grid[y*engine.RoomSize+x]))), nil
}

func (vm *BotVM) roomFind(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	findConst, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(rt.NewTable())), nil
	}
	resTbl, err := vm.findInRoom(t, roomName, findConst, argAt(c, 2))
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(resTbl)), nil
}

func (vm *BotVM) findInRoom(t *rt.Thread, roomName string, findConst int, optsVal rt.Value) (*rt.Table, error) {
	if vm.world == nil || !vm.visibleRooms[roomName] {
		return rt.NewTable(), nil
	}
	t.RequireCPU(chargeFindCall)

	if findConst == engine.FindFlags {
		return vm.findFlags(t, roomName, optsVal)
	}

	// Exit finds return RoomPosition tables.
	if isExitQuery(findConst) {
		return vm.findRoomExits(roomName, findConst, rt.NewTable()), nil
	}

	ids := vm.matchingRoomIDs(roomName, findConst)

	t.RequireCPU(uint64(len(ids)) * chargeFindID)

	var filterFn rt.Value
	if optsTbl, ok := optsVal.TryTable(); ok {
		if f := tblGet(optsTbl, "filter"); f.Type() == rt.FunctionType {
			filterFn = f
		}
	}

	resTbl := rt.NewTableWithCapacity(len(ids), 0)
	idx := 1
	for _, id := range ids {
		obj := vm.wrapEntityByID(id)
		if obj == nil {
			continue
		}
		objVal := rt.TableValue(obj)
		if !filterFn.IsNil() {
			keep, err := rt.Call1(t, filterFn, objVal)
			if err != nil {
				return nil, err
			}
			if !rt.Truth(keep) {
				continue
			}
		}
		tblSetInt(resTbl, idx, objVal)
		idx++
	}

	return resTbl, nil
}

func (vm *BotVM) roomCreateConstructionSite(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	if !ok || vm.world == nil {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	var x, y int
	var structType string
	nameArg := 4
	if argAt(c, 1).Type() == rt.TableType {
		nameArg = 3
		var okPos bool
		x, y, _, okPos = extractPos(argAt(c, 1))
		if !okPos {
			return pushCode(t, c, engine.ErrInvalidArgs)
		}
		structType, err = checkString(c, 2)
		if err != nil {
			return nil, err
		}
	} else {
		if x, err = checkInt(c, 1); err != nil {
			return nil, err
		}
		if y, err = checkInt(c, 2); err != nil {
			return nil, err
		}
		if structType, err = checkString(c, 3); err != nil {
			return nil, err
		}
	}
	// rooms.js: a name is read only for a spawn, and only when it is a string.
	name := ""
	if s, isStr := argAt(c, nameArg).TryString(); isStr && structType == engine.StructureSpawn {
		name = s
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreateConstructionSite(vm.UserID, engine.CreateConstructionSiteRequest{Room: roomName, X: x, Y: y, StructureType: structType, Name: name})
	return pushCode(t, c, code)
}

func (vm *BotVM) roomGetTerrain(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	t.RequireSize(engine.RoomSize * engine.RoomSize)
	t.RequireCPU(250)
	return c.PushingNext1(t.Runtime, vm.newRoomTerrain(roomName)), nil
}

func (vm *BotVM) roomFindExitTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	fromName, ok := vm.roomNameOf(self)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	target := strings.ToUpper(strings.TrimSpace(optString(c, 1)))
	if target == "" || vm.world == nil {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	fx, fy, ok1 := engine.ParseRoomCoords(fromName)
	tx, ty, ok2 := engine.ParseRoomCoords(target)
	if !ok1 || !ok2 {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	if fromName == target {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	// As in Screeps, the target need not be adjacent: route through rooms
	// and return the exit toward the first one.
	vm.rlockWorld()
	exitConst, expanded := firstExitToward(vm.world, fx, fy, tx, ty)
	vm.runlockWorld()
	t.RequireCPU(uint64(expanded) * chargeRouteRoom)
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(exitConst))), nil
}

// maxRouteRooms bounds a findExitTo route search.
const maxRouteRooms = 1000

var exitSteps = [...]struct{ exit, dx, dy int }{
	{engine.FindExitTop, 0, -1},
	{engine.FindExitRight, 1, 0},
	{engine.FindExitBottom, 0, 1},
	{engine.FindExitLeft, -1, 0},
}

// firstExitToward finds a shortest room route by breadth-first search over
// room exits and returns the exit constant of its first step (ErrNoPath when
// unreachable) and the number of rooms expanded. The caller holds the world
// read lock.
func firstExitToward(w *engine.World, fx, fy, tx, ty int) (int, int) {
	if w.Rooms[engine.FormatRoomCoords(tx, ty)] == nil {
		return engine.ErrNoPath, 0
	}
	type node struct{ x, y, first int }
	seen := map[[2]int]bool{{fx, fy}: true}
	queue := []node{{fx, fy, 0}}
	expanded := 0
	for len(queue) > 0 && expanded < maxRouteRooms {
		n := queue[0]
		queue = queue[1:]
		expanded++
		r := w.Rooms[engine.FormatRoomCoords(n.x, n.y)]
		if r == nil {
			continue
		}
		for _, st := range exitSteps {
			nx, ny := n.x+st.dx, n.y+st.dy
			if seen[[2]int{nx, ny}] || !r.RoomHasExitEdge(st.exit) || w.Rooms[engine.FormatRoomCoords(nx, ny)] == nil {
				continue
			}
			first := n.first
			if first == 0 {
				first = st.exit
			}
			if nx == tx && ny == ty {
				return first, expanded
			}
			seen[[2]int{nx, ny}] = true
			queue = append(queue, node{nx, ny, first})
		}
	}
	return engine.ErrNoPath, expanded
}

var roomQueries = map[int]func(*engine.Entity, string) bool{
	// Creeps still spawning are left out, as in game.js (Game.creeps keeps them).
	engine.FindCreeps: func(e *engine.Entity, user string) bool { return e.Type == engine.TypeCreep && !e.Spawning },
	engine.FindMyCreeps: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypeCreep && !e.Spawning && e.User == user
	},
	engine.FindHostileCreeps: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypeCreep && !e.Spawning && e.User != user
	},
	engine.FindSources:           func(e *engine.Entity, user string) bool { return e.Type == engine.TypeSource },
	engine.FindSourcesActive:     func(e *engine.Entity, user string) bool { return e.Type == engine.TypeSource && e.Energy > 0 },
	engine.FindDroppedResources:  func(e *engine.Entity, user string) bool { return e.Type == engine.TypeResource },
	engine.FindStructures:        func(e *engine.Entity, user string) bool { return e.IsStructure() },
	engine.FindMyStructures:      func(e *engine.Entity, user string) bool { return e.IsStructure() && e.User == user },
	engine.FindHostileStructures: func(e *engine.Entity, user string) bool { return e.IsStructure() && e.User != "" && e.User != user },
	engine.FindConstructionSites: func(e *engine.Entity, user string) bool { return e.Type == engine.TypeConstructionSite },
	engine.FindMyConstructionSites: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypeConstructionSite && e.User == user
	},
	engine.FindHostileConstructionSites: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypeConstructionSite && e.User != user
	},
	engine.FindMySpawns:      func(e *engine.Entity, user string) bool { return e.Type == engine.StructureSpawn && e.User == user },
	engine.FindHostileSpawns: func(e *engine.Entity, user string) bool { return e.Type == engine.StructureSpawn && e.User != user },
	engine.FindMinerals:      func(e *engine.Entity, user string) bool { return e.Type == engine.TypeMineral },
	engine.FindTombstones:    func(e *engine.Entity, user string) bool { return e.Type == engine.TypeTombstone },
	engine.FindRuins:         func(e *engine.Entity, user string) bool { return e.Type == engine.TypeRuin },
	engine.FindDeposits:      func(e *engine.Entity, user string) bool { return e.Type == engine.TypeDeposit },
	engine.FindPowerCreeps:   func(e *engine.Entity, user string) bool { return e.Type == engine.TypePowerCreep },
	engine.FindMyPowerCreeps: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypePowerCreep && e.User == user
	},
	engine.FindHostilePowerCreeps: func(e *engine.Entity, user string) bool {
		return e.Type == engine.TypePowerCreep && e.User != user
	},
}

func (vm *BotVM) findRoomExits(roomName string, findConst int, resTbl *rt.Table) *rt.Table {
	vm.rlockWorld()
	room := vm.world.Rooms[roomName]
	var coords [][2]int
	if room != nil {
		addEdge := func(edge int) { coords = appendRoomEdge(coords, room, edge) }

		if findConst == engine.FindExit {
			addEdge(engine.FindExitTop)
			addEdge(engine.FindExitRight)
			addEdge(engine.FindExitBottom)
			addEdge(engine.FindExitLeft)
		} else {
			addEdge(findConst)
		}
	}
	vm.runlockWorld()
	for i, coord := range coords {
		tblSetInt(resTbl, i+1, rt.TableValue(vm.newRoomPosition(coord[0], coord[1], roomName)))
	}
	return resTbl
}

type roomQuery struct {
	room string
	kind int
}

func (vm *BotVM) matchingRoomIDs(roomName string, findConst int) []string {
	query := roomQueries[findConst]
	if query == nil {
		return nil
	}
	key := roomQuery{roomName, findConst}
	if ids, ok := vm.findIDs[key]; ok {
		return ids
	}
	vm.rlockWorld()
	room := vm.world.Rooms[roomName]
	var ids []string
	if room != nil {
		for _, e := range room.Entities {
			if query(e, vm.UserID) {
				ids = append(ids, e.ID)
			}
		}
	}
	vm.runlockWorld()
	sort.Strings(ids)
	if vm.findIDs == nil {
		vm.findIDs = make(map[roomQuery][]string)
	}
	vm.findIDs[key] = ids
	return ids
}

func isExitQuery(kind int) bool {
	switch kind {
	case engine.FindExitTop, engine.FindExitRight, engine.FindExitBottom, engine.FindExitLeft, engine.FindExit:
		return true
	}
	return false
}

func appendRoomEdge(coords [][2]int, room *engine.Room, edge int) [][2]int {
	for i := range engine.RoomSize {
		var x, y int
		switch edge {
		case engine.FindExitTop:
			x = i
		case engine.FindExitRight:
			x, y = engine.RoomSize-1, i
		case engine.FindExitBottom:
			x, y = i, engine.RoomSize-1
		case engine.FindExitLeft:
			y = i
		}
		if room.TerrainAt(x, y) != engine.TerrainMaskWall {
			coords = append(coords, [2]int{x, y})
		}
	}
	return coords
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
