package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// Power creeps (game/power-creeps.js). One in the world is wrapped like any room object, with
// powerCreepMT; one that is not has a table of its own in Game.powerCreeps, with no pos or room.

func (vm *BotVM) initPowerCreepMT(makeMT func(map[string]methodSpec) *rt.Table) {
	vm.powerCreepMT = makeMT(map[string]methodSpec{
		"move":               {vm.inWorld(vm.creepMove), 2},
		"moveTo":             {vm.inWorld(vm.powerCreepMoveTo), 4},
		"moveByPath":         {vm.inWorld(vm.powerCreepMoveByPath), 2},
		"transfer":           {vm.inWorld(vm.creepTransfer), 4},
		"withdraw":           {vm.inWorld(vm.creepWithdraw), 4},
		"drop":               {vm.inWorld(vm.creepDrop), 3},
		"pickup":             {vm.inWorld(targetAction(vm, queueCreepTarget[engine.PickupRequest])), 2},
		"say":                {vm.inWorld(vm.creepSay), 2},
		"cancelOrder":        {vm.inWorld(vm.creepCancelOrder), 2},
		"renew":              {vm.inWorld(targetAction(vm, queueCreepTarget[engine.RenewRequest])), 2},
		"enableRoom":         {vm.inWorld(targetAction(vm, queueCreepTarget[engine.EnableRoomRequest])), 2},
		"usePower":           {vm.inWorld(vm.powerCreepUsePower), 3},
		"notifyWhenAttacked": {vm.inWorld(vm.powerCreepNotify), 2},
		"spawn":              {vm.powerCreepSpawn, 2},
		"suicide":            {vm.powerCreepSuicide, 1},
		"delete":             {vm.powerCreepDelete, 2},
		"upgrade":            {vm.powerCreepUpgrade, 2},
		"rename":             {vm.powerCreepRename, 2},
	})
}

func pushCode(t *rt.Thread, c *rt.GoCont, code int) (rt.Cont, error) {
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// powerCreepRecord is the record of the power creep a method was called on, or nil.
func (vm *BotVM) powerCreepRecord(c *rt.GoCont) (id string, pc engine.PowerCreep, ok bool) {
	id, ok = extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return id, pc, false
	}
	vm.rlockWorld()
	defer vm.runlockWorld()
	if p := vm.world.PowerCreepLocked(id); p != nil {
		return id, *p, true
	}
	return id, pc, false
}

// inWorld is a method a power creep has only in the world: ERR_BUSY otherwise.
func (vm *BotVM) inWorld(fn rt.GoFunctionFunc) rt.GoFunctionFunc {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		if _, pc, ok := vm.powerCreepRecord(c); ok && !pc.Spawned {
			return pushCode(t, c, engine.ErrBusy)
		}
		return fn(t, c)
	}
}

// powerCreepMoveTo is moveTo with the path kept in Memory.powerCreeps[name]._move.
func (vm *BotVM) powerCreepMoveTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	vm.routeSection = "powerCreeps"
	defer func() { vm.routeSection = "" }()
	return vm.creepMoveTo(t, c)
}

func (vm *BotVM) powerCreepMoveByPath(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	vm.routeSection = "powerCreeps"
	defer func() { vm.routeSection = "" }()
	return vm.creepMoveByPath(t, c)
}

// powerCreepNotify is notifyWhenAttacked(enabled): the owner and a boolean are checked, and
// nothing more is done, as there are no notifications.
func (vm *BotVM) powerCreepNotify(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	_, pc, ok := vm.powerCreepRecord(c)
	if !ok || pc.User != vm.UserID {
		return pushCode(t, c, engine.ErrNotOwner)
	}
	if argAt(c, 1).Type() != rt.BoolType {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	return pushCode(t, c, engine.OK)
}

// powerCreepSpawn is spawn(powerSpawn). The reference sets Memory.powerCreeps[name] to {} if
// unset; Game.powerCreeps has already done so here, as it does for each creep's memory.
func (vm *BotVM) powerCreepSpawn(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	spawnID, _ := extractTargetID(argAt(c, 1))
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueSpawnPowerCreep(vm.UserID, id, spawnID))
}

func (vm *BotVM) powerCreepSuicide(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueSuicidePowerCreep(vm.UserID, id))
}

func (vm *BotVM) powerCreepDelete(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueDeletePowerCreep(vm.UserID, id, rt.Truth(argAt(c, 1))))
}

func (vm *BotVM) powerCreepUpgrade(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	power, isNum := asInt(argAt(c, 1))
	if !isNum {
		power = 0 // POWER_INFO[power] is undefined: ERR_INVALID_ARGS, after the earlier checks
	}
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueUpgradePowerCreep(vm.UserID, id, power))
}

// powerCreepUsePower is usePower(power, target); the target matters only to powers with a range.
func (vm *BotVM) powerCreepUsePower(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	power, isNum := asInt(argAt(c, 1))
	if !isNum {
		power = 0 // POWER_INFO[power] is undefined: ERR_NO_BODYPART
	}
	targetID, _ := extractTargetID(argAt(c, 2))
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueCreepAction(vm.UserID, engine.UsePowerRequest{ActorID: id, Power: power, TargetID: targetID}))
}

func (vm *BotVM) powerCreepRename(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, _, ok := vm.powerCreepRecord(c)
	if !ok {
		return pushCode(t, c, engine.ErrInvalidTarget)
	}
	name, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueRenamePowerCreep(vm.UserID, id, name))
}

// powerCreepCreate is PowerCreep.create(name, className).
func (vm *BotVM) powerCreepCreate(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushCode(t, c, engine.ErrInvalidArgs)
	}
	name, _ := argAt(c, 0).TryString()
	class, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	return pushCode(t, c, vm.world.QueueCreatePowerCreep(vm.UserID, name, class))
}

// powerInfoTable is POWER_INFO: each power's entry by PWR_* number, its per-level lists as
// arrays and its single values as numbers, as constants.js has them.
func powerInfoTable() *rt.Table {
	t := rt.NewTable()
	ints := func(xs []int) rt.Value {
		if len(xs) == 1 {
			return rt.IntValue(int64(xs[0]))
		}
		a := rt.NewTable()
		for i, x := range xs {
			a.Set(rt.IntValue(int64(i+1)), rt.IntValue(int64(x)))
		}
		return rt.TableValue(a)
	}
	for id, info := range engine.PowerInfoTable {
		e := rt.NewTable()
		tblSet(e, "className", rt.StringValue(info.ClassName))
		tblSet(e, "level", ints(info.Level[:]))
		tblSet(e, "cooldown", rt.IntValue(int64(info.Cooldown)))
		setOpt(e, "duration", info.Duration != nil, ints(info.Duration))
		setOpt(e, "range", info.Range > 0, rt.IntValue(int64(info.Range)))
		setOpt(e, "ops", info.Ops != nil, ints(info.Ops))
		setOpt(e, "period", info.Period > 0, rt.IntValue(int64(info.Period)))
		setOpt(e, "energy", info.Energy > 0, rt.IntValue(int64(info.Energy)))
		if info.Effect != nil {
			a := rt.NewTable()
			for i, x := range info.Effect {
				a.Set(rt.IntValue(int64(i+1)), numberValue(x))
			}
			tblSet(e, "effect", rt.TableValue(a))
		}
		t.Set(rt.IntValue(int64(id)), rt.TableValue(e))
	}
	return t
}

// buildPowerCreepModule is screeps.PowerCreep: create, and POWER_CLASS's classes.
func (vm *BotVM) buildPowerCreepModule() *rt.Table {
	m := rt.NewTable()
	tblSet(m, "create", rt.FunctionValue(vm.newGoFunc("PowerCreep.create", vm.powerCreepCreate, 2, false)))
	return m
}

// fillPowerCreepRecord writes the fields that come from a power creep's record, in the world or
// not. Caller holds the world read lock.
func (vm *BotVM) fillPowerCreepRecord(t *rt.Table, pc *engine.PowerCreep, gameTime int64) {
	tblSet(t, "id", rt.StringValue(pc.ID))
	tblSet(t, "name", rt.StringValue(pc.Name))
	tblSet(t, "className", rt.StringValue(pc.ClassName))
	tblSet(t, "level", rt.IntValue(int64(pc.Level)))
	tblSet(t, "hitsMax", rt.IntValue(int64(pc.HitsMax)))
	tblSet(t, "carryCapacity", rt.IntValue(int64(pc.StoreCapacity)))
	tblSet(t, "my", rt.BoolValue(pc.User == vm.UserID))
	if name := vm.world.Users[pc.User]; name != "" {
		tblSet(t, "owner", rt.TableValue(vm.ownerTable(name)))
	}
	setOpt(t, "spawnCooldownTime", !pc.Spawned && pc.SpawnCooldownTime > gameTime, rt.IntValue(pc.SpawnCooldownTime))
	setOpt(t, "deleteTime", pc.DeleteTime > 0, rt.IntValue(pc.DeleteTime))
	powers := rt.NewTable()
	for id, p := range pc.Powers {
		pt := rt.NewTableWithCapacity(0, 2)
		tblSet(pt, "level", rt.IntValue(int64(p.Level)))
		tblSet(pt, "cooldown", rt.IntValue(max(p.CooldownTime-gameTime, 0)))
		powers.Set(rt.IntValue(int64(id)), rt.TableValue(pt))
	}
	tblSet(t, "powers", rt.TableValue(powers))
	if pc.User == vm.UserID {
		mem := vm.ensureMemorySubtable("powerCreeps")
		m, ok := tblGet(mem, pc.Name).TryTable()
		if !ok {
			m = rt.NewTable()
			tblSet(mem, pc.Name, rt.TableValue(m))
		}
		tblSet(t, "memory", rt.TableValue(m))
	}
}

// fillMover writes a creep's or a power creep's own fields.
func (vm *BotVM) fillMover(w *entWrap, e *engine.Entity, gameTime int64) {
	if e.Type == engine.TypePowerCreep {
		vm.fillPowerCreep(w, e, gameTime)
		return
	}
	vm.fillCreep(w, e, gameTime)
}

// fillPowerCreep is the fields of a power creep in the world. Caller holds the world read lock.
func (vm *BotVM) fillPowerCreep(w *entWrap, e *engine.Entity, gameTime int64) {
	if pc := vm.world.PowerCreepLocked(e.ID); pc != nil {
		vm.fillPowerCreepRecord(w.tbl, pc, gameTime)
	}
	tblSet(w.tbl, "ticksToLive", rt.IntValue(e.AgeTime-gameTime))
}

// bindPowerCreeps fills Game.powerCreeps: every power creep of the player's, by name.
func (vm *BotVM) bindPowerCreeps(world *engine.World) *rt.Table {
	out := rt.NewTable()
	vm.rlockWorld()
	pcs := world.PowerCreepsOfLocked(vm.UserID)
	vm.runlockWorld()
	for _, pc := range pcs {
		if pc.Spawned {
			if obj := vm.wrapEntityByID(pc.ID); obj != nil {
				tblSet(out, pc.Name, rt.TableValue(obj))
				continue
			}
		}
		t := rt.NewTableWithCapacity(0, 16)
		t.SetMetatable(vm.powerCreepMT)
		vm.rlockWorld()
		vm.fillPowerCreepRecord(t, pc, world.GameTime)
		vm.runlockWorld()
		tblSet(out, pc.Name, rt.TableValue(t))
	}
	return out
}

// numberValue is x as a Lua integer when it is whole, else as a float.
func numberValue(x float64) rt.Value {
	if x == float64(int64(x)) {
		return rt.IntValue(int64(x))
	}
	return rt.FloatValue(x)
}
