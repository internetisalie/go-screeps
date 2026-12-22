package lua

import (
	"slices"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// StructureSpawn (game/structures.js).

// initSpawnMT registers StructureSpawn's methods.
func (vm *BotVM) initSpawnMT() {
	vm.spawnMT = vm.structureTable(map[string]methodSpec{
		"spawnCreep":   {vm.spawnCreep, 4},
		"renewCreep":   {targetAction(vm, queueSpawnTarget[engine.RenewCreepRequest]), 2},
		"recycleCreep": {targetAction(vm, queueSpawnTarget[engine.RecycleCreepRequest]), 2},
	})
}

func queueSpawnTarget[R engine.SpawnAction](w *engine.World, user string, r R) int {
	return w.QueueSpawnAction(user, r)
}

// spawnCreep is StructureSpawn.spawnCreep(body, name, opts) (game/structures.js). On OK it
// sets Memory.creeps[name] at once, to opts.memory, the entry already there or {}, and puts a
// placeholder creep in Game.creeps until the real one appears next turn.
func (vm *BotVM) spawnCreep(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	fail := func(code int) (rt.Cont, error) { return pushCode(t, c, code) }
	spawnTbl, _ := argAt(c, 0).TryTable()
	spawnID, ok := vm.selfID(c)
	if !ok {
		return fail(engine.ErrInvalidTarget)
	}
	name, okName := spawnName(argAt(c, 2))
	optsVal := argAt(c, 3)
	optsTbl, okOpts := optsVal.TryTable()
	if !okName || (!okOpts && !optsVal.IsNil()) {
		return fail(engine.ErrInvalidArgs)
	}
	opts := parseSpawnOptions(optsTbl)
	request := engine.SpawnCreepRequest{
		ActorID:           spawnID,
		CreepName:         name,
		Body:              spawnBody(argAt(c, 1)),
		Directions:        opts.dirs,
		InvalidDirections: opts.badDirs,
		EnergyStructures:  opts.energyStructures,
	}
	if opts.dryRun {
		return fail(vm.world.ValidateSpawnCreep(vm.UserID, request))
	}

	vm.charge(chargeIntent)
	code := vm.world.QueueSpawnCreep(vm.UserID, request)
	if code != engine.OK {
		return fail(code)
	}
	creepsMem := vm.ensureMemorySubtable("creeps")
	mem := opts.memory
	if mem == nil {
		mem = vm.getOrCreateCreepMemory(name)
	}
	tblSet(creepsMem, name, rt.TableValue(mem))
	if game, ok := tblGet(vm.screepsMod, "Game").TryTable(); ok && spawnTbl != nil {
		if gc, ok := tblGet(game, "creeps").TryTable(); ok {
			tblSet(gc, name, rt.TableValue(vm.placeholderCreep(spawnTbl, name, request.Body, mem)))
		}
	}
	return fail(engine.OK)
}

// spawnName reads spawnCreep's name: a non-empty string, or a number as its text. Any other
// value is ERR_INVALID_ARGS, as a missing name is in the reference.
func spawnName(v rt.Value) (string, bool) {
	switch v.Type() {
	case rt.StringType:
		s, _ := v.TryString()
		return s, s != ""
	case rt.IntType, rt.FloatType:
		s, _ := v.ToString()
		return s, true
	}
	return "", false
}

// spawnBody reads spawnCreep's body. A non-string part becomes "", which the engine rejects
// as an unknown part, and a non-table body is nil, rejected as empty.
func spawnBody(v rt.Value) []string {
	tbl, ok := v.TryTable()
	if !ok {
		return nil
	}
	n := int(tbl.Len())
	body := make([]string, n)
	for i := range n {
		body[i], _ = tblGetInt(tbl, i+1).TryString()
	}
	return body
}

// placeholderCreep is the stand-in game/structures.js puts in Game.creeps for a creep just
// ordered: spawning, at the spawn, with a full-life, empty, undamaged body.
func (vm *BotVM) placeholderCreep(spawnTbl *rt.Table, name string, body []string, mem *rt.Table) *rt.Table {
	t := rt.NewTableWithCapacity(0, 16)
	tblSet(t, "name", rt.StringValue(name))
	tblSet(t, "spawning", rt.BoolValue(true))
	tblSet(t, "my", rt.BoolValue(true))
	tblSet(t, "owner", rt.TableValue(vm.ownerTable(vm.Username)))
	if x, y, room, ok := extractPos(rt.TableValue(spawnTbl)); ok {
		tblSet(t, "pos", rt.TableValue(vm.newRoomPosition(x, y, room)))
	}
	tblSet(t, "room", tblGet(spawnTbl, "room"))
	bt := rt.NewTableWithCapacity(len(body), 0)
	carry := 0
	for i, p := range body {
		part := rt.NewTableWithCapacity(0, 2)
		tblSet(part, "type", rt.StringValue(p))
		tblSet(part, "hits", rt.IntValue(100))
		tblSetInt(bt, i+1, rt.TableValue(part))
		if p == engine.PartCarry {
			carry += engine.CarryCapacity
		}
	}
	tblSet(t, "body", rt.TableValue(bt))
	tblSet(t, "hits", rt.IntValue(int64(100*len(body))))
	tblSet(t, "hitsMax", rt.IntValue(int64(100*len(body))))
	tblSet(t, "ticksToLive", rt.IntValue(engine.CreepLifeTime))
	tblSet(t, "carryCapacity", rt.IntValue(int64(carry)))
	tblSet(t, "fatigue", rt.IntValue(0))
	store := rt.NewTableWithCapacity(0, 1)
	tblSet(store, engine.ResourceEnergy, rt.IntValue(0))
	store.SetMetatable(vm.storeMT)
	tblSet(t, "store", rt.TableValue(store))
	tblSet(t, "memory", rt.TableValue(mem))
	t.SetMetatable(vm.creepMT)
	return t
}

type spawnOptions struct {
	memory           *rt.Table
	dryRun           bool
	dirs             []int
	badDirs          bool
	energyStructures []string
}

// parseSpawnOptions reads spawnCreep's options. energyStructures is nil when the option is
// absent, and non-nil (possibly empty) when it is given, as game/structures.js tells the two
// apart. directions, when given, must be a non-empty list of integers; duplicates are dropped.
func parseSpawnOptions(optsTbl *rt.Table) spawnOptions {
	var o spawnOptions
	if optsTbl == nil {
		return o
	}
	if esTbl, ok := tblGet(optsTbl, "energyStructures").TryTable(); ok {
		o.energyStructures = []string{}
		for i := 1; i <= int(esTbl.Len()); i++ {
			if id, ok := extractTargetID(tblGetInt(esTbl, i)); ok {
				o.energyStructures = append(o.energyStructures, id)
			}
		}
	}
	o.memory, _ = tblGet(optsTbl, "memory").TryTable()
	o.dryRun = rt.Truth(tblGet(optsTbl, "dryRun"))
	o.dirs, o.badDirs = spawnDirections(tblGet(optsTbl, "directions"))
	return o
}

func spawnDirections(v rt.Value) (dirs []int, bad bool) {
	if v.IsNil() {
		return nil, false
	}
	tbl, ok := v.TryTable()
	if !ok || tbl.Len() == 0 {
		return nil, true
	}
	for i := 1; i <= int(tbl.Len()); i++ {
		f, ok := asFloat(tblGetInt(tbl, i))
		if !ok || f != float64(int(f)) {
			return nil, true
		}
		if d := int(f); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs, false
}
