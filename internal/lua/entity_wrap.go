package lua

import (
	"strings"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Game object wrappers (not rooms) live in the VM across ticks. Each tick, the first
// lookup of an object rewrites its fields in place from the engine entity,
// so Lua sees current values without the VM allocating a new table graph
// (object, position, store, body, owner) for every object every tick.
//
// Consequence for bot code: a field a bot assigns to a game object survives
// into later ticks, and a reference held from an earlier tick reads current
// values once the object is looked up again. The stock bots keep their own
// state in Memory and in caches keyed by name, never on game objects. Room
// tables are still rebuilt every tick, so per-tick caches stored on a room
// (room_scan, builder candidates) expire with it.

// wrapPruneAge is how many ticks an unseen wrapper is kept before release.
const wrapPruneAge = 128

type entWrap struct {
	tbl, pos, store *rt.Table
	serial          uint64 // vm.wrapSerial when last refreshed
	storeKeys       []string
	storeNext       []string
	body            *rt.Table
	parts           []*rt.Table
	spawning        *rt.Table
	reservation     *rt.Table
}

type roomWrap struct {
	tbl, visual *rt.Table
	serial      uint64
}

// beginWrapTick starts a new refresh generation and releases wrappers for
// objects that have not been looked up recently.
func (vm *BotVM) beginWrapTick() {
	vm.wrapSerial++
	if vm.ents == nil {
		vm.ents = make(map[string]*entWrap, 128)
	}
	if vm.rooms == nil {
		vm.rooms = make(map[string]*roomWrap, 8)
	}
	if vm.storeMeta == nil {
		vm.storeMeta = make(map[*rt.Table]storeRef, 64)
	}
	if vm.roomMeta == nil {
		vm.roomMeta = make(map[*rt.Table]string, 8)
	}
	clear(vm.roomMeta)
	if vm.wrapSerial%wrapPruneAge != 0 {
		return
	}
	for id, w := range vm.ents {
		if vm.wrapSerial-w.serial > wrapPruneAge {
			if w.store != nil {
				delete(vm.storeMeta, w.store)
			}
			delete(vm.ents, id)
		}
	}
}

func (vm *BotVM) ownerTable(name string) *rt.Table {
	if t, ok := vm.ownerTbls[name]; ok {
		return t
	}
	if vm.ownerTbls == nil {
		vm.ownerTbls = make(map[string]*rt.Table, 4)
	}
	t := rt.NewTableWithCapacity(0, 1)
	tblSet(t, "username", rt.StringValue(name))
	vm.ownerTbls[name] = t
	return t
}

func (vm *BotVM) wrapRoomByName(roomName string) *rt.Table {
	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	w := vm.rooms[roomName]
	if w != nil && w.serial == vm.wrapSerial {
		return w.tbl
	}
	if vm.world == nil {
		return nil
	}
	vm.charge(chargeRoomWrap)

	vm.rlockWorld()
	room := vm.world.Rooms[roomName]
	if room == nil {
		vm.runlockWorld()
		return nil
	}
	energyAvail := room.EnergyAvailable(vm.UserID)
	energyCap := room.EnergyCapacityAvailable(vm.UserID)
	var ctrlID, storageID, terminalID string
	if ctrl := room.FindController(); ctrl != nil {
		ctrlID = ctrl.ID
	}
	storageID = firstOfType(room, engine.StructureStorage)
	terminalID = firstOfType(room, engine.StructureTerminal)
	vm.runlockWorld()

	// Rooms are rebuilt each tick: bots cache per-tick scans on room tables.
	if w == nil || w.serial != vm.wrapSerial {
		if vm.rooms == nil {
			vm.rooms = make(map[string]*roomWrap, 8)
		}
		if vm.roomMeta == nil {
			vm.roomMeta = make(map[*rt.Table]string, 8)
		}
		w = &roomWrap{tbl: rt.NewTableWithCapacity(0, 8), visual: rt.NewTableWithCapacity(0, 1)}
		tblSet(w.visual, "roomName", rt.StringValue(roomName))
		w.visual.SetMetatable(vm.visualMT)
		tblSet(w.tbl, "name", rt.StringValue(roomName))
		tblSet(w.tbl, "visual", rt.TableValue(w.visual))
		w.tbl.SetMetatable(vm.roomMT)
		vm.rooms[roomName] = w
		vm.roomMeta[w.tbl] = roomName
	}
	// Mark fresh before wrapping the controller, which refers back to this room.
	w.serial = vm.wrapSerial
	if vm.visualMeta == nil {
		vm.visualMeta = make(map[*rt.Table]string, 8)
	}
	vm.visualMeta[w.visual] = roomName

	t := w.tbl
	tblSet(t, "energyAvailable", rt.IntValue(int64(energyAvail)))
	tblSet(t, "energyCapacityAvailable", rt.IntValue(int64(energyCap)))
	tblSet(t, "memory", rt.TableValue(vm.getOrCreateRoomMemory(roomName)))
	tblSet(t, "controller", vm.wrapOptional(ctrlID))
	// structures.js sets room.storage for any storage the player can see, owned or not.
	tblSet(t, "storage", vm.wrapOptional(storageID))
	tblSet(t, "terminal", vm.wrapOptional(terminalID))
	return t
}

// wrapOptional is the wrapped object with this ID, or nil for "" or an object gone.
func (vm *BotVM) wrapOptional(id string) rt.Value {
	if id == "" {
		return rt.NilValue
	}
	if tbl := vm.wrapEntityByID(id); tbl != nil {
		return rt.TableValue(tbl)
	}
	return rt.NilValue
}

// firstOfType is the lowest ID among the room's objects of typ, or "". Caller holds the lock.
func firstOfType(room *engine.Room, typ string) string {
	id := ""
	for _, e := range room.Entities {
		if e.Type == typ && (id == "" || e.ID < id) {
			id = e.ID
		}
	}
	return id
}

func (vm *BotVM) wrapEntityByID(id string) *rt.Table {
	w := vm.ents[id]
	if w != nil && w.serial == vm.wrapSerial {
		return w.tbl
	}
	if vm.world == nil {
		return nil
	}
	roomName, visible := vm.entityRoom[id]
	if !visible {
		return nil
	}
	vm.charge(chargeEntityWrap)

	vm.rlockWorld()
	e := vm.world.Rooms[roomName].Entities[id]
	var typ string
	if e != nil {
		typ = e.Type
	}
	vm.runlockWorld()
	if e == nil {
		return nil
	}

	if w == nil {
		if vm.ents == nil {
			vm.ents = make(map[string]*entWrap, 128)
		}
		w = vm.newEntWrap(id, typ)
		vm.ents[id] = w
	}
	// Mark fresh before wrapping the room: a room wraps its controller.
	w.serial = vm.wrapSerial
	var rTbl *rt.Table
	if vm.visibleRooms[roomName] {
		rTbl = vm.wrapRoomByName(roomName)
	}

	vm.rlockWorld()
	defer vm.runlockWorld()
	e = vm.world.Rooms[roomName].Entities[id]
	if e == nil {
		w.serial = 0
		return nil
	}
	vm.fillEntity(w, e, rTbl, vm.world.GameTime)
	return w.tbl
}

// newEntWrap makes the wrapper table for a game object, with the metatable
// that carries its type's methods.
func (vm *BotVM) newEntWrap(id, typ string) *entWrap {
	w := &entWrap{tbl: rt.NewTableWithCapacity(0, 16)}
	tblSet(w.tbl, "id", rt.StringValue(id))
	switch typ {
	case engine.TypeCreep:
		w.tbl.SetMetatable(vm.creepMT)
	case engine.TypePowerCreep:
		w.tbl.SetMetatable(vm.powerCreepMT)
	case engine.StructureSpawn:
		w.tbl.SetMetatable(vm.spawnMT)
	case engine.StructureTower:
		w.tbl.SetMetatable(vm.towerMT)
	case engine.StructureLink:
		w.tbl.SetMetatable(vm.linkMT)
	case engine.StructureController:
		w.tbl.SetMetatable(vm.structMT)
		vm.bindActivateSafeMode(w.tbl, id)
	case engine.StructureRampart:
		w.tbl.SetMetatable(vm.rampartMT)
	case engine.TypeConstructionSite:
		w.tbl.SetMetatable(vm.siteMT)
	case engine.StructureExtension, engine.StructureRoad, engine.StructureWall,
		engine.StructureStorage, engine.StructureContainer, engine.StructureExtractor, engine.StructureKeeperLair,
		engine.StructureInvaderCore, engine.StructurePowerBank:
		w.tbl.SetMetatable(vm.structMT)
	case engine.StructurePowerSpawn:
		w.tbl.SetMetatable(vm.powerSpawnMT)
	case engine.StructureObserver:
		w.tbl.SetMetatable(vm.observerMT)
	case engine.StructureFactory:
		w.tbl.SetMetatable(vm.factoryMT)
	case engine.StructureLab:
		w.tbl.SetMetatable(vm.labMT)
	case engine.StructureTerminal:
		w.tbl.SetMetatable(vm.terminalMT)
	}
	return w
}

func setOpt(t *rt.Table, key string, ok bool, v rt.Value) {
	if !ok {
		v = rt.NilValue
	}
	tblSet(t, key, v)
}

// fillEntity rewrites every field of w from e. Conditional fields are cleared
// when absent so values from an earlier tick never linger. Caller holds the
// world read lock.
func (vm *BotVM) fillEntity(w *entWrap, e *engine.Entity, rTbl *rt.Table, gameTime int64) {
	t := w.tbl
	if w.pos == nil {
		w.pos = rt.NewTableWithCapacity(0, 3)
		w.pos.SetMetatable(vm.roomPosMT)
		tblSet(t, "pos", rt.TableValue(w.pos))
	}
	tblSet(w.pos, "x", rt.IntValue(int64(e.X)))
	tblSet(w.pos, "y", rt.IntValue(int64(e.Y)))
	tblSet(w.pos, "roomName", rt.StringValue(e.Room))

	room := rt.NilValue
	if rTbl != nil {
		room = rt.TableValue(rTbl)
	}
	tblSet(t, "room", room)
	if e.Name != "" {
		tblSet(t, "name", rt.StringValue(e.Name))
	}
	hasHits := e.HasHits()
	setOpt(t, "hits", hasHits, rt.IntValue(int64(e.Hits)))
	setOpt(t, "hitsMax", hasHits, rt.IntValue(int64(e.HitsMax)))
	tblSet(t, "my", rt.BoolValue(e.User != "" && e.User == vm.UserID))
	owner := rt.NilValue
	if e.User != "" {
		if name := vm.world.Users[e.User]; name != "" {
			owner = rt.TableValue(vm.ownerTable(name))
		}
	}
	tblSet(t, "owner", owner)
	if entityHasStore(e, e.Type) {
		vm.fillStore(w, e)
	} else {
		tblSet(t, "store", rt.NilValue)
	}
	if e.IsStructure() {
		tblSet(t, "structureType", rt.StringValue(e.Type))
		setOpt(t, "ticksToDecay", e.NextDecayTime > 0, rt.IntValue(max(e.NextDecayTime-gameTime, 0)))
	}
	vm.fillEffects(t, e, gameTime)
	vm.fillTypeFields(w, e, gameTime)
}

// fillTypeFields writes the fields particular to e's type, after fillEntity has written the
// ones every object shares. Caller holds the world read lock.
func (vm *BotVM) fillTypeFields(w *entWrap, e *engine.Entity, gameTime int64) {
	t := w.tbl
	switch e.Type {
	case engine.TypeCreep, engine.TypePowerCreep:
		vm.fillMover(w, e, gameTime)
	case engine.StructureSpawn:
		vm.fillSpawn(w, e, gameTime)
	case engine.StructureLink, engine.StructureExtractor:
		tblSet(t, "cooldown", rt.IntValue(int64(e.Cooldown)))
	case engine.StructureTerminal, engine.StructureLab:
		fillCooldownTime(t, e, gameTime)
	case engine.StructureFactory:
		// structures.js: level is undefined until PWR_OPERATE_FACTORY sets it.
		fillCooldownTime(t, e, gameTime)
		setOpt(t, "level", e.Level > 0, rt.IntValue(int64(e.Level)))
	case engine.StructureController:
		vm.fillController(w, e, gameTime)
	case engine.StructurePowerSpawn:
		// structures.js StructurePowerSpawn: energy and power held, and the capacity for each.
		tblSet(t, "energy", rt.IntValue(int64(e.Store[engine.ResourceEnergy])))
		tblSet(t, "energyCapacity", rt.IntValue(int64(e.StoreCapacityResource[engine.ResourceEnergy])))
		tblSet(t, "power", rt.IntValue(int64(e.Store[engine.ResourcePower])))
		tblSet(t, "powerCapacity", rt.IntValue(int64(e.StoreCapacityResource[engine.ResourcePower])))
	case engine.TypeSource, engine.TypeMineral, engine.TypeDeposit:
		fillNatural(t, e, gameTime)
	case engine.StructureKeeperLair, engine.StructureInvaderCore, engine.StructurePowerBank:
		vm.fillWorldStructure(w, e, gameTime)
	case engine.TypeConstructionSite:
		tblSet(t, "structureType", rt.StringValue(e.StructureType))
		tblSet(t, "progress", rt.IntValue(int64(e.Progress)))
		tblSet(t, "progressTotal", rt.IntValue(int64(e.ProgressTotal)))
	case engine.TypeResource:
		tblSet(t, "resourceType", rt.StringValue(e.ResourceType))
		tblSet(t, "amount", rt.IntValue(int64(e.Amount)))
	case engine.TypeTombstone:
		vm.fillTombstoneCreep(t, e)
		tblSet(t, "creepId", rt.StringValue(e.CreepID))
		tblSet(t, "deathTime", rt.IntValue(e.DeathTime))
		setOpt(t, "ticksToDecay", e.DecayTime > 0, rt.IntValue(max(e.DecayTime-gameTime, 0)))
	case engine.TypeRuin:
		vm.fillRuin(t, e, gameTime)
	case engine.StructureRampart:
		tblSet(t, "isPublic", rt.BoolValue(e.IsPublic))
	}
}

// fillWorldStructure writes the fields of a structure the world places rather than a player:
// a keeper lair, an invader core or a power bank.
func (vm *BotVM) fillWorldStructure(w *entWrap, e *engine.Entity, gameTime int64) {
	t := w.tbl
	switch e.Type {
	case engine.StructureKeeperLair:
		// structures.js: nextSpawnTime - Game.time, undefined while no keeper is due.
		setOpt(t, "ticksToSpawn", e.NextSpawnTime > 0, rt.IntValue(e.NextSpawnTime-gameTime))
	case engine.StructureInvaderCore:
		vm.fillInvaderCore(w, e, gameTime)
	case engine.StructurePowerBank:
		// structures.js StructurePowerBank: power, decayTime - Game.time, never my, owned by
		// "Power Bank".
		tblSet(t, "power", rt.IntValue(int64(e.Store[engine.ResourcePower])))
		setOpt(t, "ticksToDecay", e.DecayTime != 0, rt.IntValue(e.DecayTime-gameTime))
		tblSet(t, "owner", rt.TableValue(vm.ownerTable(powerBankOwner)))
	}
}

// powerBankOwner is the username a power bank's owner gives.
const powerBankOwner = "Power Bank"

// fillNatural writes a source's, mineral's or deposit's own fields.
func fillNatural(t *rt.Table, e *engine.Entity, gameTime int64) {
	switch e.Type {
	case engine.TypeSource:
		tblSet(t, "energy", rt.IntValue(int64(e.Energy)))
		tblSet(t, "energyCapacity", rt.IntValue(int64(e.EnergyCapacity)))
		setOpt(t, "ticksToRegeneration", e.NextRegenerationTime > 0, rt.IntValue(max(e.NextRegenerationTime-gameTime, 0)))
	case engine.TypeMineral:
		tblSet(t, "mineralType", rt.StringValue(e.MineralType))
		tblSet(t, "mineralAmount", rt.IntValue(int64(e.MineralAmount)))
		tblSet(t, "density", rt.IntValue(int64(e.Density)))
		setOpt(t, "ticksToRegeneration", e.NextRegenerationTime > 0, rt.IntValue(max(e.NextRegenerationTime-gameTime, 0)))
	case engine.TypeDeposit:
		// game/deposits.js: cooldown is 0 once over; ticksToDecay is undefined before the first harvest
		// in a db.json import with no decayTime.
		tblSet(t, "depositType", rt.StringValue(e.DepositType))
		tblSet(t, "cooldown", rt.IntValue(max(e.CooldownTime-gameTime, 0)))
		tblSet(t, "lastCooldown", rt.IntValue(int64(engine.DepositCooldown(e.Harvested))))
		setOpt(t, "ticksToDecay", e.DecayTime != 0, rt.IntValue(e.DecayTime-gameTime))
	}
}

func (vm *BotVM) fillInvaderCore(w *entWrap, e *engine.Entity, gameTime int64) {
	tblSet(w.tbl, "level", rt.IntValue(int64(e.Level)))
	deploy := int64(0)
	if e.Core != nil {
		deploy = e.Core.DeployTime
	}
	setOpt(w.tbl, "ticksToDeploy", deploy > 0, rt.IntValue(deploy-gameTime))
	vm.fillSpawn(w, e, gameTime) // structures.js: a core's spawning is a StructureSpawn.Spawning
}

// fillEffects writes RoomObject.effects: each effect with ticks remaining, as rooms.js lists
// them; nil for an object that never had any.
func (vm *BotVM) fillEffects(t *rt.Table, e *engine.Entity, gameTime int64) {
	if len(e.Effects) == 0 {
		tblSet(t, "effects", rt.NilValue)
		return
	}
	list := rt.NewTable()
	n := int64(0)
	for _, f := range e.Effects {
		if left := f.EndTime - gameTime; left > 0 {
			n++
			ft := rt.NewTableWithCapacity(0, 2)
			tblSet(ft, "effect", rt.IntValue(int64(f.Effect)))
			if f.Power != 0 {
				tblSet(ft, "power", rt.IntValue(int64(f.Power)))
				tblSet(ft, "level", rt.IntValue(int64(f.Level)))
			}
			tblSet(ft, "ticksRemaining", rt.IntValue(left))
			list.Set(rt.IntValue(n), rt.TableValue(ft))
		}
	}
	tblSet(t, "effects", rt.TableValue(list))
}

// fillTombstoneCreep follows game/tombstones.js: the tombstone has no owner of its own; its
// creep is a table for the creep that died, with the dead creep's owner.
func (vm *BotVM) fillTombstoneCreep(t *rt.Table, e *engine.Entity) {
	tblSet(t, "my", rt.NilValue)
	tblSet(t, "owner", rt.NilValue)
	if e.CreepID == "" {
		tblSet(t, "creep", rt.NilValue)
		return
	}
	cr := rt.NewTableWithCapacity(0, 5)
	tblSet(cr, "id", rt.StringValue(e.CreepID))
	tblSet(cr, "name", rt.StringValue(e.CreepName))
	if !e.PowerCreepTomb {
		tblSet(cr, "spawning", rt.BoolValue(false))
	}
	tblSet(cr, "my", rt.BoolValue(e.User != "" && e.User == vm.UserID))
	if name := vm.world.Users[e.User]; e.User != "" && name != "" {
		tblSet(cr, "owner", rt.TableValue(vm.ownerTable(name)))
	}
	tblSet(t, "creep", rt.TableValue(cr))
}

// fillRuin writes game/ruins.js: a ruin has no owner of its own; its structure is a table
// for the structure it was, with 0 hits.
func (vm *BotVM) fillRuin(t *rt.Table, e *engine.Entity, gameTime int64) {
	tblSet(t, "my", rt.NilValue)
	tblSet(t, "owner", rt.NilValue)
	tblSet(t, "destroyTime", rt.IntValue(e.DestroyTime))
	tblSet(t, "ticksToDecay", rt.IntValue(e.DecayTime-gameTime))
	if e.Ruin == nil {
		tblSet(t, "structure", rt.NilValue)
		return
	}
	st := rt.NewTableWithCapacity(0, 6)
	tblSet(st, "id", rt.StringValue(e.Ruin.ID))
	tblSet(st, "structureType", rt.StringValue(e.Ruin.Type))
	tblSet(st, "hits", rt.IntValue(0))
	tblSet(st, "hitsMax", rt.IntValue(int64(e.Ruin.HitsMax)))
	if e.Ruin.User != "" {
		tblSet(st, "my", rt.BoolValue(e.Ruin.User == vm.UserID))
		if name := vm.world.Users[e.Ruin.User]; name != "" {
			tblSet(st, "owner", rt.TableValue(vm.ownerTable(name)))
		}
	}
	tblSet(t, "structure", rt.TableValue(st))
}

func (vm *BotVM) fillStore(w *entWrap, e *engine.Entity) {
	if w.store == nil {
		w.store = rt.NewTableWithCapacity(0, 2+len(e.Store))
		w.store.SetMetatable(vm.storeMT)
		tblSet(w.tbl, "store", rt.TableValue(w.store))
	} else {
		tblSet(w.tbl, "store", rt.TableValue(w.store))
	}
	if vm.storeMeta == nil {
		vm.storeMeta = make(map[*rt.Table]storeRef, 64)
	}
	vm.storeMeta[w.store] = storeRef{room: e.Room, id: e.ID}

	next := w.storeNext[:0]
	if e.Capacity(engine.ResourceEnergy) > 0 {
		tblSet(w.store, engine.ResourceEnergy, rt.IntValue(int64(e.UsedCapacity(engine.ResourceEnergy))))
		next = append(next, engine.ResourceEnergy)
	}
	for res, amt := range e.Store {
		tblSet(w.store, res, rt.IntValue(int64(amt)))
		next = append(next, res)
	}
	for _, old := range w.storeKeys {
		if !containsString(next, old) {
			tblSet(w.store, old, rt.NilValue)
		}
	}
	w.storeKeys, w.storeNext = next, w.storeKeys
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (vm *BotVM) fillCreep(w *entWrap, e *engine.Entity, gameTime int64) {
	t := w.tbl
	tblSet(t, "fatigue", rt.IntValue(int64(e.Fatigue)))
	tblSet(t, "spawning", rt.BoolValue(e.Spawning))
	setOpt(t, "ticksToLive", e.AgeTime > 0, rt.IntValue(max(e.AgeTime-gameTime, 0)))
	if w.body == nil || len(w.parts) != len(e.Body) {
		w.body = rt.NewTableWithCapacity(len(e.Body), 0)
		w.parts = w.parts[:0]
		for i := range e.Body {
			bt := rt.NewTableWithCapacity(0, 2)
			w.parts = append(w.parts, bt)
			tblSetInt(w.body, i+1, rt.TableValue(bt))
		}
		tblSet(t, "body", rt.TableValue(w.body))
	}
	for i, bp := range e.Body {
		bt := w.parts[i]
		tblSet(bt, "type", rt.StringValue(bp.Type))
		tblSet(bt, "hits", rt.IntValue(int64(bp.Hits)))
		setOpt(bt, "boost", bp.Boost != "", rt.StringValue(bp.Boost))
	}
	if e.User == vm.UserID && e.Name != "" {
		tblSet(t, "memory", rt.TableValue(vm.getOrCreateCreepMemory(e.Name)))
	}
}

func (vm *BotVM) fillSpawn(w *entWrap, e *engine.Entity, gameTime int64) {
	if e.SpawningInfo == nil {
		tblSet(w.tbl, "spawning", rt.NilValue)
		return
	}
	if w.spawning == nil {
		w.spawning = rt.NewTableWithCapacity(0, 4)
		w.spawning.SetMetatable(vm.spawningMeta(w.tbl, e.ID))
	}
	sp := w.spawning
	tblSet(sp, "name", rt.StringValue(e.SpawningInfo.Name))
	tblSet(sp, "needTime", rt.IntValue(int64(e.SpawningInfo.NeedTime)))
	tblSet(sp, "remainingTime", rt.IntValue(max(e.SpawningInfo.SpawnTime-gameTime, 0)))
	dirs := rt.NilValue
	if len(e.SpawningInfo.Directions) > 0 {
		dt := rt.NewTableWithCapacity(len(e.SpawningInfo.Directions), 0)
		for i, d := range e.SpawningInfo.Directions {
			dt.Set(rt.IntValue(int64(i+1)), rt.IntValue(int64(d)))
		}
		dirs = rt.TableValue(dt)
	}
	tblSet(sp, "directions", dirs)
	tblSet(w.tbl, "spawning", rt.TableValue(sp))
}

func (vm *BotVM) fillController(w *entWrap, e *engine.Entity, gameTime int64) {
	t := w.tbl
	tblSet(t, "level", rt.IntValue(int64(e.Level)))
	tblSet(t, "progress", rt.IntValue(int64(e.Progress)))
	tblSet(t, "progressTotal", rt.IntValue(int64(e.ProgressTotal)))
	tblSet(t, "safeModeAvailable", rt.IntValue(int64(e.SafeModeAvailable)))
	setOpt(t, "safeMode", e.SafeMode > gameTime, rt.IntValue(e.SafeMode-gameTime))
	setOpt(t, "safeModeCooldown", e.SafeModeCooldown > gameTime, rt.IntValue(e.SafeModeCooldown-gameTime))
	tblSet(t, "isPowerEnabled", rt.BoolValue(e.IsPowerEnabled))
	if e.ReservationUser != "" && e.ReservationEndTime > gameTime {
		resOwner := vm.world.Users[e.ReservationUser]
		if resOwner == "" {
			resOwner = e.ReservationUser
		}
		if w.reservation == nil {
			w.reservation = rt.NewTableWithCapacity(0, 2)
		}
		tblSet(w.reservation, "username", rt.StringValue(resOwner))
		tblSet(w.reservation, "ticksToEnd", rt.IntValue(e.ReservationEndTime-gameTime))
		tblSet(t, "reservation", rt.TableValue(w.reservation))
	} else {
		tblSet(t, "reservation", rt.NilValue)
	}
	setOpt(t, "upgradeBlocked", e.UpgradeBlocked > gameTime, rt.IntValue(e.UpgradeBlocked-gameTime))
	setOpt(t, "ticksToDowngrade", e.DowngradeTime > 0, rt.IntValue(max(e.DowngradeTime-gameTime, 0)))
}

// spawningMeta gives a StructureSpawn.Spawning table its spawn (not enumerable, as in
// game/structures.js) and its setDirections and cancel methods.
func (vm *BotVM) spawningMeta(spawnTbl *rt.Table, spawnID string) *rt.Table {
	idx := rt.NewTableWithCapacity(0, 3)
	tblSet(idx, "spawn", rt.TableValue(spawnTbl))
	tblSet(idx, "setDirections", rt.FunctionValue(vm.newGoFunc("Spawning.setDirections", func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		if vm.world == nil {
			return c.PushingNext1(th.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
		}
		var dirs []int
		if dt, ok := argAt(c, 1).TryTable(); ok {
			for i := 1; i <= int(dt.Len()); i++ {
				d, ok := asInt(tblGetInt(dt, i))
				if !ok {
					return c.PushingNext1(th.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
				}
				dirs = append(dirs, d)
			}
		}
		vm.charge(chargeIntent)
		code := vm.world.QueueSpawnAction(vm.UserID, engine.SetSpawnDirectionsRequest{ActorID: spawnID, Directions: dirs})
		return c.PushingNext1(th.Runtime, rt.IntValue(int64(code))), nil
	}, 2, false)))
	tblSet(idx, "cancel", rt.FunctionValue(vm.newGoFunc("Spawning.cancel", func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		if vm.world == nil {
			return c.PushingNext1(th.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
		}
		vm.charge(chargeIntent)
		code := vm.world.QueueSpawnAction(vm.UserID, engine.CancelSpawningRequest{ActorID: spawnID})
		return c.PushingNext1(th.Runtime, rt.IntValue(int64(code))), nil
	}, 1, false)))
	mt := rt.NewTableWithCapacity(0, 1)
	tblSet(mt, "__index", rt.TableValue(idx))
	return mt
}

func (vm *BotVM) bindActivateSafeMode(t *rt.Table, ctrlID string) {
	tblSet(t, "activateSafeMode", rt.FunctionValue(vm.newGoFunc("Controller.activateSafeMode", func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		if vm.world == nil {
			return c.PushingNext1(th.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
		}
		vm.charge(chargeIntent)
		code := vm.world.QueueActivateSafeMode(vm.UserID, engine.ActivateSafeModeRequest{ActorID: ctrlID})
		return c.PushingNext1(th.Runtime, rt.IntValue(int64(code))), nil
	}, 1, false)))
}

// fillCooldownTime writes a terminal's or lab's fields as structures.js has them: cooldown is
// cooldownTime - Game.time while it is ahead, else 0; a lab adds the mineral it holds (nil for
// none) and how much, and its energy.
func fillCooldownTime(t *rt.Table, e *engine.Entity, gameTime int64) {
	tblSet(t, "cooldown", rt.IntValue(max(e.CooldownTime-gameTime, 0)))
	if e.Type != engine.StructureLab {
		return
	}
	mineral := e.LabMineral()
	setOpt(t, "mineralType", mineral != "", rt.StringValue(mineral))
	tblSet(t, "mineralAmount", rt.IntValue(int64(e.UsedCapacity("")-e.Store[engine.ResourceEnergy])))
	tblSet(t, "mineralCapacity", rt.IntValue(engine.LabMineralCapacity))
	tblSet(t, "energy", rt.IntValue(int64(e.Store[engine.ResourceEnergy])))
	tblSet(t, "energyCapacity", rt.IntValue(engine.LabEnergyCapacity))
}
