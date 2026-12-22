package lua

import (
	"math"
	"slices"
	"sort"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// screeps.Game, rebuilt each turn, and the parts of Memory kept for creeps and rooms.

// gameGetObjectByID is Game.getObjectById(id).
func (vm *BotVM) gameGetObjectByID(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id := optString(c, 0)
	if id == "" {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	obj := vm.wrapEntityByID(id)
	if obj == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(obj)), nil
}

// newCPU is Game.cpu.
func (vm *BotVM) newCPU() *rt.Table {
	cpuTbl := rt.NewTable()
	tblSet(cpuTbl, "limit", rt.FloatValue(vm.cpuLimit()))
	tblSet(cpuTbl, "tickLimit", rt.FloatValue(vm.turnLimit))
	tblSet(cpuTbl, "bucket", rt.IntValue(int64(math.Floor(vm.Bucket))))
	tblSet(cpuTbl, "getUsed", rt.FunctionValue(vm.newGoFunc("Game.cpu.getUsed", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		return c.PushingNext1(t.Runtime, rt.FloatValue(vm.usedCPU())), nil
	}, 0, false)))
	return cpuTbl
}

// levelTable is Game.gcl or Game.gpl.
func levelTable(level, progress, total int) *rt.Table {
	t := rt.NewTable()
	tblSet(t, "level", rt.IntValue(int64(level)))
	tblSet(t, "progress", rt.IntValue(int64(progress)))
	tblSet(t, "progressTotal", rt.IntValue(int64(total)))
	return t
}

// refreshGame rebuilds the screeps.Game table from world for this VM's UserID.
func (vm *BotVM) refreshGame(world *engine.World) {
	clear(vm.findIDs)
	vm.beginWrapTick()
	clear(vm.entityRoom)
	clear(vm.visibleRooms)
	clear(vm.visualMeta)
	vm.visualCount = 0
	vm.requireCount = 0

	game := rt.NewTable()
	roomsTbl := rt.NewTable()
	creepsTbl := rt.NewTable()
	spawnsTbl := rt.NewTable()
	structsTbl := rt.NewTable()
	sitesTbl := rt.NewTable()

	vm.rlockWorld()
	gameTime := world.GameTime
	vm.expireSearches(gameTime)
	var visibleRooms []string
	visibleRooms = collectVisibleRooms(world, vm, visibleRooms)

	ownedEntities := vm.ownedEntitiesLocked(world, visibleRooms)

	vm.runlockWorld()

	tblSet(game, "time", rt.IntValue(gameTime))

	for _, rName := range visibleRooms {
		rTbl := vm.wrapRoomByName(rName)
		if rTbl != nil {
			tblSet(roomsTbl, rName, rt.TableValue(rTbl))
		}
	}

	vm.bindOwnedEntities(ownedEntities, creepsTbl, spawnsTbl, structsTbl, sitesTbl)
	tblSet(game, "flags", rt.TableValue(vm.beginFlags(world)))
	clear(vm.eventLogs)
	vm.beginSegments(world)

	tblSet(game, "rooms", rt.TableValue(roomsTbl))
	tblSet(game, "creeps", rt.TableValue(creepsTbl))
	tblSet(game, "spawns", rt.TableValue(spawnsTbl))
	tblSet(game, "structures", rt.TableValue(structsTbl))
	tblSet(game, "constructionSites", rt.TableValue(sitesTbl))
	tblSet(game, "powerCreeps", rt.TableValue(vm.bindPowerCreeps(world)))

	tblSet(game, "getObjectById", rt.FunctionValue(vm.newGoFunc("Game.getObjectById", vm.gameGetObjectByID, 1, false)))
	tblSet(game, "cpu", rt.TableValue(vm.newCPU()))

	vm.rlockWorld()
	gclLevel, gclProgress, gclTotal := world.UserGCLInfoLocked(vm.UserID)
	gplLevel, gplProgress, gplTotal := world.UserGPLInfoLocked(vm.UserID)
	vm.runlockWorld()
	tblSet(game, "gcl", rt.TableValue(levelTable(gclLevel, gclProgress, gclTotal)))
	tblSet(game, "gpl", rt.TableValue(levelTable(gplLevel, gplProgress, gplTotal)))
	tblSet(game, "market", vm.newMarket())
	tblSet(game, "map", rt.TableValue(vm.newMap()))

	tblSet(vm.screepsMod, "Game", rt.TableValue(game))
}

func collectVisibleRooms(world *engine.World, vm *BotVM, visibleRooms []string) []string {
	for name, r := range world.Rooms {
		hasOwned := false
		for _, e := range r.Entities {
			// driver/data.js: any owned object gives vision except a flag or construction site.
			if e.User == vm.UserID && e.Type != engine.TypeConstructionSite {
				hasOwned = true
				break
			}
		}
		if hasOwned {
			visibleRooms = append(visibleRooms, name)
		}
	}
	// data.js: an observer adds the room it was told to watch last tick.
	for _, name := range world.ObservedRoomsLocked(vm.UserID) {
		if world.Rooms[name] != nil && !slices.Contains(visibleRooms, name) {
			visibleRooms = append(visibleRooms, name)
		}
	}
	sort.Strings(visibleRooms)
	for _, rName := range visibleRooms {
		vm.visibleRooms[rName] = true
	}
	return visibleRooms
}

func (vm *BotVM) ensureMemorySubtable(key string) *rt.Table {
	mem, ok := tblGet(vm.screepsMod, "Memory").TryTable()
	if !ok {
		mem = rt.NewTable()
		tblSet(vm.screepsMod, "Memory", rt.TableValue(mem))
	}
	sub, ok := tblGet(mem, key).TryTable()
	if !ok {
		sub = rt.NewTable()
		tblSet(mem, key, rt.TableValue(sub))
	}
	return sub
}

func (vm *BotVM) getOrCreateCreepMemory(name string) *rt.Table {
	creepsMem := vm.ensureMemorySubtable("creeps")
	cm, ok := tblGet(creepsMem, name).TryTable()
	if !ok {
		cm = rt.NewTable()
		tblSet(creepsMem, name, rt.TableValue(cm))
	}
	return cm
}

func (vm *BotVM) getOrCreateRoomMemory(roomName string) *rt.Table {
	roomsMem := vm.ensureMemorySubtable("rooms")
	rm, ok := tblGet(roomsMem, roomName).TryTable()
	if !ok {
		rm = rt.NewTable()
		tblSet(roomsMem, roomName, rt.TableValue(rm))
	}
	return rm
}

type entitySnap struct {
	id       string
	roomName string
	typ      string
	name     string
	user     string
	isStruct bool
}

func (vm *BotVM) ownedEntitiesLocked(world *engine.World, visibleRooms []string) []entitySnap {
	var ownedEntities []entitySnap
	for _, rName := range ownedObjectRooms(world, vm.UserID, visibleRooms) {
		r := world.Rooms[rName]
		visible := vm.visibleRooms[rName]
		ids := make([]string, 0, len(r.Entities))
		for id, e := range r.Entities {
			if !visible && (e.User != vm.UserID || e.Type != engine.TypeConstructionSite) {
				continue
			}
			vm.entityRoom[id] = rName
			if e.User == vm.UserID {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			e := r.Entities[id]
			ownedEntities = append(ownedEntities, entitySnap{
				id:       e.ID,
				roomName: rName,
				typ:      e.Type,
				name:     e.Name,
				user:     e.User,
				isStruct: e.IsStructure(),
			})
		}
	}
	return ownedEntities
}

// ownedObjectRooms is visibleRooms followed, in name order, by the rooms where userID has a
// construction site but no vision: the player's sites are in Game.constructionSites and
// Game.getObjectById wherever they are, with no room (game/construction-sites.js).
func ownedObjectRooms(world *engine.World, userID string, visibleRooms []string) []string {
	seen := make(map[string]bool, len(visibleRooms))
	for _, r := range visibleRooms {
		seen[r] = true
	}
	var extra []string
	for name, r := range world.Rooms {
		if seen[name] {
			continue
		}
		for _, e := range r.Entities {
			if e.User == userID && e.Type == engine.TypeConstructionSite {
				extra = append(extra, name)
				break
			}
		}
	}
	sort.Strings(extra)
	return append(slices.Clone(visibleRooms), extra...)
}

func (vm *BotVM) bindOwnedEntities(ownedEntities []entitySnap, creepsTbl, spawnsTbl, structsTbl, sitesTbl *rt.Table) {
	for _, es := range ownedEntities {
		obj := vm.wrapEntityByID(es.id)
		if obj == nil {
			continue
		}
		objVal := rt.TableValue(obj)
		switch {
		case es.typ == engine.TypeCreep:
			if es.name != "" {
				tblSet(creepsTbl, es.name, objVal)
			}
		case es.typ == engine.StructureSpawn:
			if es.name != "" {
				tblSet(spawnsTbl, es.name, objVal)
			}
			tblSet(structsTbl, es.id, objVal)
		case es.typ == engine.TypeConstructionSite:
			tblSet(sitesTbl, es.id, objVal)
		case es.isStruct:
			tblSet(structsTbl, es.id, objVal)
		}
	}
}
