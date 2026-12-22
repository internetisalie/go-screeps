package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Room look queries (game/rooms.js).

func (vm *BotVM) roomLookForAt(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	resTbl := rt.NewTable()
	roomName, ok := vm.roomNameOf(self)
	lookType, err := checkString(c, 1)
	if err != nil {
		return nil, err
	}
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(resTbl)), nil
	}
	x, y, ok := lookForAtPos(c)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(resTbl)), nil
	}
	for _, h := range vm.lookArea(t, roomName, []string{lookType}, y, x, y, x) {
		if h.typ == "terrain" {
			appendList(resTbl, rt.StringValue(h.terrain))
		} else if obj := vm.lookObject(h); obj != nil {
			appendList(resTbl, rt.TableValue(obj))
		}
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(resTbl)), nil
}

// lookForAtPos reads lookForAt's position: (x, y) or a position or object, after the type.
func lookForAtPos(c *rt.GoCont) (x, y int, ok bool) {
	if argAt(c, 2).Type() == rt.TableType {
		x, y, _, ok = extractPos(argAt(c, 2))
		return x, y, ok
	}
	x, okX := asInt(argAt(c, 2))
	y, okY := asInt(argAt(c, 3))
	return x, y, okX && okY
}

func collectLookMatches(room *engine.Room, x int, y int, lookType string, ids []string) []string {
	if room != nil {
		for _, e := range room.EntitiesAt(x, y) {
			match := false
			switch lookType {
			case "creep":
				match = e.Type == engine.TypeCreep
			case "structure":
				match = e.IsStructure()
			case "source":
				match = e.Type == engine.TypeSource
			case "mineral":
				match = e.Type == engine.TypeMineral
			case "constructionSite":
				match = e.Type == engine.TypeConstructionSite
			case "resource":
				match = e.Type == engine.TypeResource
			case "energy":
				// LOOK_ENERGY holds every dropped resource in the reference (rooms.js
				// lookTypeSpatialRegisters), not only energy.
				match = e.Type == engine.TypeResource
			case "tombstone":
				match = e.Type == engine.TypeTombstone
			case "ruin":
				match = e.Type == engine.TypeRuin
			case "deposit":
				match = e.Type == engine.TypeDeposit
			case "powerCreep":
				match = e.Type == engine.TypePowerCreep
			}
			if match {
				ids = append(ids, e.ID)
			}
		}
	}
	return ids
}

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
