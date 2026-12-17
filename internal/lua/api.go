package lua

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"

	rt "github.com/internetisalie/golua/runtime"
)

// --- Pre-interned rt.Value string keys & table helpers ---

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

// initAPI builds the built-in require("screeps") module table and reusable metatables.
// No Screeps globals are placed in _G.
func (vm *BotVM) initAPI() {
	vm.initMetatables()
	vm.screepsMod = vm.buildScreepsModule()
	vm.initRawMemory()
	if pkg, ok := vm.R.GlobalEnv().Get(rt.StringValue("package")).TryTable(); ok {
		if loaded, ok := pkg.Get(rt.StringValue("loaded")).TryTable(); ok {
			loaded.Set(rt.StringValue("screeps"), rt.TableValue(vm.screepsMod))
		}
	}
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

// tuningTables are the game's tuning constants, a table each for what they tune, named
// after the JS constant's prefix: CREEP_LIFE_TIME is CREEP.LIFE_TIME, MARKET_FEE is
// MARKET.FEE, and the action powers (HARVEST_POWER) are POWER.HARVEST. MAX_CREEP_SIZE
// is CREEP.MAX_SIZE and CARRY_CAPACITY, what one CARRY part holds, CREEP.CARRY_CAPACITY.
func tuningTables() map[string]map[string]rt.Value {
	i := func(n int) rt.Value { return rt.IntValue(int64(n)) }
	return map[string]map[string]rt.Value{
		"CREEP": {
			"MAX_SIZE":        i(engine.MaxCreepSize),
			"LIFE_TIME":       i(engine.CreepLifeTime),
			"CLAIM_LIFE_TIME": i(engine.CreepClaimLifeTime),
			"SPAWN_TIME":      i(engine.CreepSpawnTime),
			"CARRY_CAPACITY":  i(engine.CarryCapacity),
		},
		"POWER": {
			"HARVEST":            i(engine.HarvestPower),
			"REPAIR":             i(engine.RepairPower),
			"BUILD":              i(engine.BuildPower),
			"ATTACK":             i(engine.AttackPower),
			"UPGRADE_CONTROLLER": i(engine.UpgradeControllerPower),
			"RANGED_ATTACK":      i(engine.RangedAttackPower),
			"HEAL":               i(engine.HealPower),
			"RANGED_HEAL":        i(engine.RangedHealPower),
			"HARVEST_DEPOSIT":    i(engine.HarvestDepositPower),
		},
		"DEPOSIT": {
			"EXHAUST_MULTIPLY": rt.FloatValue(engine.DepositExhaustMultiply),
			"EXHAUST_POW":      rt.FloatValue(engine.DepositExhaustPow),
			"DECAY_TIME":       i(engine.DepositDecayTime),
		},
		"SOURCE":       {"ENERGY_CAPACITY": i(engine.SourceEnergyCapacity)},
		"SPAWN":        {"ENERGY_CAPACITY": i(engine.SpawnEnergyCapacity)},
		"STORAGE":      {"CAPACITY": i(engine.StorageCapacity)},
		"CONTAINER":    {"CAPACITY": i(engine.ContainerCapacity)},
		"LINK":         {"CAPACITY": i(engine.LinkCapacity)},
		"TOWER":        {"CAPACITY": i(engine.TowerCapacity)},
		"RUIN":         {"DECAY": i(engine.RuinDecay)},
		"INVADER_CORE": {"HITS": i(engine.InvaderCoreHits)},
		"POWER_SPAWN": {
			"HITS":            i(engine.PowerSpawnHits),
			"ENERGY_CAPACITY": i(engine.PowerSpawnEnergyCapacity),
			"POWER_CAPACITY":  i(engine.PowerSpawnPowerCapacity),
			"ENERGY_RATIO":    i(engine.PowerSpawnEnergyRatio),
		},
		"OBSERVER":    {"HITS": i(engine.ObserverHits), "RANGE": i(engine.ObserverRange)},
		"POWER_LEVEL": {"MULTIPLY": i(engine.PowerLevelMultiply), "POW": i(engine.PowerLevelPow)},
		"POWER_CREEP": {
			"LIFE_TIME":       i(engine.PowerCreepLifeTime),
			"MAX_LEVEL":       i(engine.PowerCreepMaxLevel),
			"SPAWN_COOLDOWN":  i(engine.PowerCreepSpawnCooldown),
			"DELETE_COOLDOWN": i(engine.PowerCreepDeleteCooldown),
		},
		"POWER_BANK": {
			"HITS":          i(engine.PowerBankHits),
			"CAPACITY_MAX":  i(engine.PowerBankCapacityMax),
			"CAPACITY_MIN":  i(engine.PowerBankCapacityMin),
			"CAPACITY_CRIT": rt.FloatValue(engine.PowerBankCapacityCrit),
			"DECAY":         i(engine.PowerBankDecay),
			"HIT_BACK":      rt.FloatValue(engine.PowerBankHitBack),
			"RESPAWN_TIME":  i(engine.PowerBankRespawnTime),
		},
		"FACTORY": {"CAPACITY": i(engine.FactoryCapacity), "HITS": i(engine.FactoryHits)},
		"TERMINAL": {
			"CAPACITY":  i(engine.TerminalCapacity),
			"HITS":      i(engine.TerminalHits),
			"MIN_SEND":  i(engine.TerminalMinSend),
			"COOLDOWN":  i(engine.TerminalCooldown),
			"SEND_COST": rt.FloatValue(engine.TerminalSendCost),
		},
		"LAB": {
			"HITS":             i(engine.LabHits),
			"MINERAL_CAPACITY": i(engine.LabMineralCapacity),
			"ENERGY_CAPACITY":  i(engine.LabEnergyCapacity),
			"BOOST_ENERGY":     i(engine.LabBoostEnergy),
			"BOOST_MINERAL":    i(engine.LabBoostMineral),
			"COOLDOWN":         i(engine.LabCooldown),
			"REACTION_AMOUNT":  i(engine.LabReactionAmount),
			"UNBOOST_ENERGY":   i(engine.LabUnboostEnergy),
			"UNBOOST_MINERAL":  i(engine.LabUnboostMineral),
		},
		// The fee is a fraction; ORDER_LIFE_TIME is in ticks here, not milliseconds.
		"MARKET": {
			"FEE":             rt.FloatValue(engine.MarketFee),
			"MAX_ORDERS":      i(engine.MarketMaxOrders),
			"ORDER_LIFE_TIME": i(engine.MarketOrderLifeTime),
		},
	}
}

// setTuningTables puts each of tuningTables in mod.
func setTuningTables(mod *rt.Table) {
	for name, entries := range tuningTables() {
		t := rt.NewTableWithCapacity(0, len(entries))
		for k, v := range entries {
			tblSet(t, k, v)
		}
		tblSet(mod, name, rt.TableValue(t))
	}
}

func (vm *BotVM) buildScreepsModule() *rt.Table {
	mod := rt.NewTable()

	// OK return code
	tblSet(mod, "OK", rt.IntValue(int64(engine.OK)))

	// ERR.* error codes
	tblSet(mod, "ERR", rt.TableValue(makeIntTable(map[string]int{
		"NOT_OWNER":             engine.ErrNotOwner,
		"NO_PATH":               engine.ErrNoPath,
		"NAME_EXISTS":           engine.ErrNameExists,
		"BUSY":                  engine.ErrBusy,
		"NOT_FOUND":             engine.ErrNotFound,
		"NOT_ENOUGH_ENERGY":     engine.ErrNotEnoughEnergy,
		"NOT_ENOUGH_RESOURCES":  engine.ErrNotEnoughResources,
		"NOT_ENOUGH_EXTENSIONS": engine.ErrNotEnoughExtensions,
		"INVALID_TARGET":        engine.ErrInvalidTarget,
		"FULL":                  engine.ErrFull,
		"NOT_IN_RANGE":          engine.ErrNotInRange,
		"INVALID_ARGS":          engine.ErrInvalidArgs,
		"TIRED":                 engine.ErrTired,
		"NO_BODYPART":           engine.ErrNoBodyPart,
		"RCL_NOT_ENOUGH":        engine.ErrRCLNotEnough,
		"GCL_NOT_ENOUGH":        engine.ErrGCLNotEnough,
	})))

	// DIR.* directions
	tblSet(mod, "DIR", rt.TableValue(makeIntTable(map[string]int{
		"TOP":          engine.Top,
		"TOP_RIGHT":    engine.TopRight,
		"RIGHT":        engine.Right,
		"BOTTOM_RIGHT": engine.BottomRight,
		"BOTTOM":       engine.Bottom,
		"BOTTOM_LEFT":  engine.BottomLeft,
		"LEFT":         engine.Left,
		"TOP_LEFT":     engine.TopLeft,
	})))

	// TERRAIN.* bitmasks
	tblSet(mod, "TERRAIN", rt.TableValue(makeIntTable(map[string]int{
		"PLAIN": engine.TerrainMaskPlain,
		"WALL":  engine.TerrainMaskWall,
		"SWAMP": engine.TerrainMaskSwamp,
	})))

	// FIND.* constants
	tblSet(mod, "FIND", rt.TableValue(makeIntTable(map[string]int{
		"EXIT_TOP":                   engine.FindExitTop,
		"EXIT_RIGHT":                 engine.FindExitRight,
		"EXIT_BOTTOM":                engine.FindExitBottom,
		"EXIT_LEFT":                  engine.FindExitLeft,
		"EXIT":                       engine.FindExit,
		"CREEPS":                     engine.FindCreeps,
		"MY_CREEPS":                  engine.FindMyCreeps,
		"HOSTILE_CREEPS":             engine.FindHostileCreeps,
		"SOURCES_ACTIVE":             engine.FindSourcesActive,
		"SOURCES":                    engine.FindSources,
		"DROPPED_RESOURCES":          engine.FindDroppedResources,
		"STRUCTURES":                 engine.FindStructures,
		"MY_STRUCTURES":              engine.FindMyStructures,
		"HOSTILE_STRUCTURES":         engine.FindHostileStructures,
		"FLAGS":                      engine.FindFlags,
		"CONSTRUCTION_SITES":         engine.FindConstructionSites,
		"MY_SPAWNS":                  engine.FindMySpawns,
		"HOSTILE_SPAWNS":             engine.FindHostileSpawns,
		"MY_CONSTRUCTION_SITES":      engine.FindMyConstructionSites,
		"HOSTILE_CONSTRUCTION_SITES": engine.FindHostileConstructionSites,
		"MINERALS":                   engine.FindMinerals,
		"TOMBSTONES":                 engine.FindTombstones,
		"RUINS":                      engine.FindRuins,
		"DEPOSITS":                   engine.FindDeposits,
		"POWER_CREEPS":               engine.FindPowerCreeps,
		"MY_POWER_CREEPS":            engine.FindMyPowerCreeps,
		"HOSTILE_POWER_CREEPS":       engine.FindHostilePowerCreeps,
	})))

	// PART.* body part constants
	tblSet(mod, "PART", rt.TableValue(makeStrTable(map[string]string{
		"MOVE":          engine.PartMove,
		"WORK":          engine.PartWork,
		"CARRY":         engine.PartCarry,
		"ATTACK":        engine.PartAttack,
		"RANGED_ATTACK": engine.PartRangedAttack,
		"TOUGH":         engine.PartTough,
		"HEAL":          engine.PartHeal,
		"CLAIM":         engine.PartClaim,
	})))

	// COST.* body part energy costs
	tblSet(mod, "COST", rt.TableValue(makeIntTable(engine.BodyPartCost)))

	// RESOURCE.* resource constants
	tblSet(mod, "RESOURCE", rt.TableValue(makeStrTable(engine.ResourceConstants)))

	// STRUCTURE.* structure type constants
	tblSet(mod, "STRUCTURE", rt.TableValue(makeStrTable(map[string]string{
		"SPAWN":        engine.StructureSpawn,
		"EXTENSION":    engine.StructureExtension,
		"ROAD":         engine.StructureRoad,
		"WALL":         engine.StructureWall,
		"RAMPART":      engine.StructureRampart,
		"LINK":         engine.StructureLink,
		"STORAGE":      engine.StructureStorage,
		"TOWER":        engine.StructureTower,
		"CONTAINER":    engine.StructureContainer,
		"CONTROLLER":   engine.StructureController,
		"EXTRACTOR":    engine.StructureExtractor,
		"TERMINAL":     engine.StructureTerminal,
		"LAB":          engine.StructureLab,
		"FACTORY":      engine.StructureFactory,
		"KEEPER_LAIR":  engine.StructureKeeperLair,
		"INVADER_CORE": engine.StructureInvaderCore,
		"POWER_BANK":   engine.StructurePowerBank,
		"POWER_SPAWN":  engine.StructurePowerSpawn,
		"OBSERVER":     engine.StructureObserver,
	})))

	// EFFECT.*: the ids in an object's effects list.
	tblSet(mod, "EFFECT", rt.TableValue(makeIntTable(map[string]int{
		"INVULNERABILITY": engine.EffectInvulnerability, "COLLAPSE_TIMER": engine.EffectCollapseTimer,
	})))

	// EVENT.*, EVENT_ATTACK_TYPE.* and EVENT_HEAL_TYPE.*: Room.getEventLog entries.
	tblSet(mod, "EVENT", rt.TableValue(makeIntTable(map[string]int{
		"ATTACK": engine.EventAttack, "OBJECT_DESTROYED": engine.EventObjectDestroyed,
		"ATTACK_CONTROLLER": engine.EventAttackController, "BUILD": engine.EventBuild,
		"HARVEST": engine.EventHarvest, "HEAL": engine.EventHeal, "REPAIR": engine.EventRepair,
		"RESERVE_CONTROLLER": engine.EventReserveController, "UPGRADE_CONTROLLER": engine.EventUpgradeController,
		"EXIT": engine.EventExit, "POWER": engine.EventPower, "TRANSFER": engine.EventTransfer,
	})))
	tblSet(mod, "EVENT_ATTACK_TYPE", rt.TableValue(makeIntTable(map[string]int{
		"MELEE": engine.EventAttackTypeMelee, "RANGED": engine.EventAttackTypeRanged,
		"RANGED_MASS": engine.EventAttackTypeRangedMass, "DISMANTLE": engine.EventAttackTypeDismantle,
		"HIT_BACK": engine.EventAttackTypeHitBack, "NUKE": engine.EventAttackTypeNuke,
	})))
	tblSet(mod, "EVENT_HEAL_TYPE", rt.TableValue(makeIntTable(map[string]int{
		"MELEE": engine.EventHealTypeMelee, "RANGED": engine.EventHealTypeRanged,
	})))

	tblSet(mod, "DENSITY", rt.TableValue(makeIntTable(map[string]int{
		"LOW": engine.DensityLow, "MODERATE": engine.DensityModerate, "HIGH": engine.DensityHigh, "ULTRA": engine.DensityUltra,
	})))

	tblSet(mod, "COLOR", rt.TableValue(makeIntTable(map[string]int{
		"RED": engine.ColorRed, "PURPLE": engine.ColorPurple, "BLUE": engine.ColorBlue, "CYAN": engine.ColorCyan,
		"GREEN": engine.ColorGreen, "YELLOW": engine.ColorYellow, "ORANGE": engine.ColorOrange,
		"BROWN": engine.ColorBrown, "GREY": engine.ColorGrey, "WHITE": engine.ColorWhite,
	})))

	tblSet(mod, "BOOSTS", rt.TableValue(makeBoostsTable()))
	// REACTIONS[a][b] is what reagents a and b make; REACTION_TIME[product] the lab's cooldown.
	reactions := rt.NewTable()
	for a, row := range engine.Reactions {
		tblSet(reactions, a, rt.TableValue(makeStrTable(row)))
	}
	tblSet(mod, "REACTIONS", rt.TableValue(reactions))
	tblSet(mod, "REACTION_TIME", rt.TableValue(makeIntTable(engine.ReactionTime)))
	// COMMODITIES[product] is {amount, cooldown, level (nil for none), components}.
	commodities := rt.NewTableWithCapacity(0, len(engine.Commodities))
	for product, c := range engine.Commodities {
		r := rt.NewTable()
		tblSet(r, "amount", rt.IntValue(int64(c.Amount)))
		tblSet(r, "cooldown", rt.IntValue(int64(c.Cooldown)))
		setOpt(r, "level", c.Level != 0, rt.IntValue(int64(c.Level)))
		tblSet(r, "components", rt.TableValue(makeIntTable(c.Components)))
		tblSet(commodities, product, rt.TableValue(r))
	}
	tblSet(mod, "COMMODITIES", rt.TableValue(commodities))

	// LOOK.* lookForAt type constants
	tblSet(mod, "LOOK", rt.TableValue(makeStrTable(map[string]string{
		"CREEPS":             "creep",
		"ENERGY":             "energy",
		"RESOURCES":          "resource",
		"SOURCES":            "source",
		"MINERALS":           "mineral",
		"STRUCTURES":         "structure",
		"FLAGS":              "flag",
		"CONSTRUCTION_SITES": "constructionSite",
		"TERRAIN":            "terrain",
		"TOMBSTONES":         "tombstone",
		"RUINS":              "ruin",
		"DEPOSITS":           "deposit",
		"POWER_CREEPS":       "powerCreep",
	})))

	setTuningTables(mod)
	tblSet(mod, "ORDER", rt.TableValue(makeStrTable(map[string]string{"SELL": engine.OrderSell, "BUY": engine.OrderBuy})))

	// CONTROLLER_STRUCTURES[type][rcl] is how many of a structure a room may
	// have at each controller level, 0 to 8; CONSTRUCTION_COST[type] is what
	// building one costs. As constants.js, for the types the engine has.
	controllerStructures := rt.NewTable()
	for st, byLevel := range engine.ControllerStructures {
		levels := rt.NewTable()
		for rcl, n := range byLevel {
			levels.Set(rt.IntValue(int64(rcl)), rt.IntValue(int64(n)))
		}
		tblSet(controllerStructures, st, rt.TableValue(levels))
	}
	tblSet(mod, "CONTROLLER_STRUCTURES", rt.TableValue(controllerStructures))
	tblSet(mod, "CONSTRUCTION_COST", rt.TableValue(makeIntTable(engine.ConstructionCost)))

	// RoomPosition(x, y, roomName) constructor
	roomStatics := rt.NewTable()
	tblSet(roomStatics, "serializePath", rt.FunctionValue(vm.newGoFunc("Room.serializePath", vm.roomSerializePath, 1, false)))
	tblSet(roomStatics, "deserializePath", rt.FunctionValue(vm.newGoFunc("Room.deserializePath", vm.roomDeserializePath, 1, false)))
	tblSet(mod, "Room", rt.TableValue(roomStatics))

	tblSet(mod, "RoomPosition", rt.FunctionValue(vm.newGoFunc("screeps.RoomPosition", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		x, err := checkInt(c, 0)
		if err != nil {
			return nil, err
		}
		y, err := checkInt(c, 1)
		if err != nil {
			return nil, err
		}
		roomName, err := checkString(c, 2)
		if err != nil {
			return nil, err
		}
		return c.PushingNext1(t.Runtime, rt.TableValue(vm.newRoomPosition(x, y, roomName))), nil
	}, 3, false)))

	// PathFinder namespace
	tblSet(mod, "PathFinder", rt.TableValue(vm.buildPathFinder()))

	// PowerCreep.create, POWER_CLASS, the PWR_* numbers and POWER_INFO.
	tblSet(mod, "PowerCreep", rt.TableValue(vm.buildPowerCreepModule()))
	tblSet(mod, "POWER_CLASS", rt.TableValue(makeStrTable(map[string]string{"OPERATOR": engine.PowerClassOperator})))
	pwr := make(map[string]int, len(engine.PowerInfoTable))
	for id, info := range engine.PowerInfoTable {
		pwr[info.Name] = id
	}
	tblSet(mod, "PWR", rt.TableValue(makeIntTable(pwr)))
	tblSet(mod, "POWER_INFO", rt.TableValue(powerInfoTable()))

	// log(...) console logger
	tblSet(mod, "log", rt.FunctionValue(vm.newGoFunc("screeps.log", vm.luaPrint, 0, true)))

	// Persistent Memory table
	mem := rt.NewTable()
	tblSet(mem, "creeps", rt.TableValue(rt.NewTable()))
	tblSet(mem, "rooms", rt.TableValue(rt.NewTable()))
	tblSet(mod, "Memory", rt.TableValue(mem))

	// Game placeholder (refreshed every tick in refreshGame)
	tblSet(mod, "Game", rt.TableValue(rt.NewTable()))

	return mod
}

func makeBoostsTable() *rt.Table {
	outer := rt.NewTableWithCapacity(0, len(engine.Boosts))
	for part, compounds := range engine.Boosts {
		ct := rt.NewTableWithCapacity(0, len(compounds))
		for compound, effects := range compounds {
			et := rt.NewTableWithCapacity(0, len(effects))
			for method, mult := range effects {
				tblSet(et, method, rt.FloatValue(mult))
			}
			tblSet(ct, compound, rt.TableValue(et))
		}
		tblSet(outer, part, rt.TableValue(ct))
	}
	return outer
}

type methodSpec struct {
	fn    rt.GoFunctionFunc
	nArgs int
}

func (vm *BotVM) initMetatables() {
	makeMT := func(methods map[string]methodSpec) *rt.Table {
		mt := rt.NewTable()
		idx := rt.NewTable()
		for name, spec := range methods {
			tblSet(idx, name, rt.FunctionValue(vm.newGoFunc(name, spec.fn, spec.nArgs, false)))
		}
		tblSet(mt, "__index", rt.TableValue(idx))
		return mt
	}

	vm.roomPosMT = makeMT(map[string]methodSpec{
		"getRangeTo":         {vm.posGetRangeTo, 3},
		"isNearTo":           {vm.posIsNearTo, 3},
		"inRangeTo":          {vm.posInRangeTo, 4},
		"isEqualTo":          {vm.posIsEqualTo, 3},
		"findClosestByRange": {vm.posFindClosestByRange, 3},
		"findClosestByPath":  {vm.posFindClosestByPath, 3},
		"findInRange":        {vm.posFindInRange, 4},
		"findPathTo":         {vm.posFindPathTo, 4},
		"getDirectionTo":     {vm.posGetDirectionTo, 3},
		"createFlag":         {vm.posCreateFlag, 4},
	})

	vm.terrainMT = makeMT(map[string]methodSpec{
		"get": {vm.terrainGet, 3},
	})

	vm.visualMT = makeMT(map[string]methodSpec{
		"circle": {vm.visualCircle, 4},
		"line":   {vm.visualLine, 6},
		"rect":   {vm.visualRect, 6},
		"poly":   {vm.visualPoly, 3},
		"text":   {vm.visualText, 5},
	})

	vm.storeMT = makeMT(map[string]methodSpec{
		"getUsedCapacity": {vm.storeGetUsedCapacity, 2},
		"getFreeCapacity": {vm.storeGetFreeCapacity, 2},
		"getCapacity":     {vm.storeGetCapacity, 2},
	})
	// A store gives 0 for a known resource it holds none of, as Screeps'
	// Store proxy does (game/store.js); pairs still sees only what it holds.
	storeIdx := vm.storeMT.Get(rt.StringValue("__index")).AsTable()
	for _, res := range engine.ResourceConstants {
		tblSet(storeIdx, res, rt.IntValue(0))
	}

	vm.roomMT = makeMT(map[string]methodSpec{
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

	vm.creepMT = makeMT(map[string]methodSpec{
		"move":               {vm.creepMove, 2},
		"moveTo":             {vm.creepMoveTo, 4},
		"harvest":            {targetAction(vm, queueCreepTarget[engine.HarvestRequest]), 2},
		"transfer":           {vm.creepTransfer, 4},
		"withdraw":           {vm.creepWithdraw, 4},
		"pickup":             {targetAction(vm, queueCreepTarget[engine.PickupRequest]), 2},
		"drop":               {vm.creepDrop, 3},
		"build":              {targetAction(vm, queueCreepTarget[engine.BuildRequest]), 2},
		"repair":             {targetAction(vm, queueCreepTarget[engine.RepairRequest]), 2},
		"upgradeController":  {targetAction(vm, queueCreepTarget[engine.UpgradeControllerRequest]), 2},
		"claimController":    {targetAction(vm, queueCreepTarget[engine.ClaimControllerRequest]), 2},
		"reserveController":  {targetAction(vm, queueCreepTarget[engine.ReserveControllerRequest]), 2},
		"attackController":   {targetAction(vm, queueCreepTarget[engine.AttackControllerRequest]), 2},
		"attack":             {targetAction(vm, queueCreepTarget[engine.AttackRequest]), 2},
		"rangedAttack":       {targetAction(vm, queueCreepTarget[engine.RangedAttackRequest]), 2},
		"rangedMassAttack":   {vm.creepRangedMassAttack, 1},
		"heal":               {targetAction(vm, queueCreepTarget[engine.HealRequest]), 2},
		"rangedHeal":         {targetAction(vm, queueCreepTarget[engine.RangedHealRequest]), 2},
		"dismantle":          {targetAction(vm, queueCreepTarget[engine.DismantleRequest]), 2},
		"say":                {vm.creepSay, 2},
		"suicide":            {vm.creepSuicide, 1},
		"pull":               {targetAction(vm, queueCreepTarget[engine.PullRequest]), 2},
		"cancelOrder":        {vm.creepCancelOrder, 2},
		"moveByPath":         {vm.creepMoveByPath, 2},
		"getActiveBodyparts": {vm.creepGetActiveBodyparts, 2},
	})

	vm.spawnMT = makeMT(map[string]methodSpec{
		"spawnCreep":   {vm.spawnCreep, 4},
		"isActive":     {vm.structureIsActive, 1},
		"destroy":      {vm.structureDestroy, 1},
		"renewCreep":   {targetAction(vm, queueSpawnTarget[engine.RenewCreepRequest]), 2},
		"recycleCreep": {targetAction(vm, queueSpawnTarget[engine.RecycleCreepRequest]), 2},
	})

	vm.towerMT = makeMT(map[string]methodSpec{
		"attack":   {targetAction(vm, queueTowerTarget[engine.TowerAttackRequest]), 2},
		"heal":     {targetAction(vm, queueTowerTarget[engine.TowerHealRequest]), 2},
		"repair":   {targetAction(vm, queueTowerTarget[engine.TowerRepairRequest]), 2},
		"isActive": {vm.structureIsActive, 1},
		"destroy":  {vm.structureDestroy, 1},
	})

	vm.linkMT = makeMT(map[string]methodSpec{
		"transferEnergy": {vm.linkTransferEnergy, 3},
		"isActive":       {vm.structureIsActive, 1},
		"destroy":        {vm.structureDestroy, 1},
	})

	vm.terminalMT = makeMT(map[string]methodSpec{
		"send":     {vm.terminalSend, 5},
		"isActive": {vm.structureIsActive, 1},
		"destroy":  {vm.structureDestroy, 1},
	})

	vm.labMT = makeMT(map[string]methodSpec{
		"runReaction":     {vm.labReaction(engine.LabRunReaction), 3},
		"reverseReaction": {vm.labReaction(engine.LabReverseReaction), 3},
		"boostCreep":      {vm.labBoost(engine.LabBoostCreep), 3},
		"unboostCreep":    {vm.labBoost(engine.LabUnboostCreep), 2},
		"isActive":        {vm.structureIsActive, 1},
		"destroy":         {vm.structureDestroy, 1},
	})

	vm.initPowerCreepMT(makeMT)

	vm.observerMT = makeMT(map[string]methodSpec{
		"observeRoom": {vm.observerObserveRoom, 2},
		"isActive":    {vm.structureIsActive, 1},
		"destroy":     {vm.structureDestroy, 1},
	})

	vm.powerSpawnMT = makeMT(map[string]methodSpec{
		"processPower": {vm.powerSpawnProcess, 1},
		"isActive":     {vm.structureIsActive, 1},
		"destroy":      {vm.structureDestroy, 1},
	})

	vm.factoryMT = makeMT(map[string]methodSpec{
		"produce":  {vm.factoryProduce, 2},
		"isActive": {vm.structureIsActive, 1},
		"destroy":  {vm.structureDestroy, 1},
	})

	vm.initFlagMT()
	vm.initMarketMT()

	vm.structMT = makeMT(map[string]methodSpec{
		"isActive": {vm.structureIsActive, 1},
		"destroy":  {vm.structureDestroy, 1},
	})

	vm.rampartMT = makeMT(map[string]methodSpec{
		"isActive":  {vm.structureIsActive, 1},
		"destroy":   {vm.structureDestroy, 1},
		"setPublic": {vm.rampartSetPublic, 2},
	})

	vm.siteMT = makeMT(map[string]methodSpec{
		"remove": {vm.siteRemove, 1},
	})

	// CostMatrix userdata metatable
	vm.costMatMT = makeMT(map[string]methodSpec{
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

	tblSet(game, "getObjectById", rt.FunctionValue(vm.newGoFunc("Game.getObjectById", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		id := optString(c, 0)
		if id == "" {
			return c.PushingNext1(t.Runtime, rt.NilValue), nil
		}
		obj := vm.wrapEntityByID(id)
		if obj == nil {
			return c.PushingNext1(t.Runtime, rt.NilValue), nil
		}
		return c.PushingNext1(t.Runtime, rt.TableValue(obj)), nil
	}, 1, false)))

	cpuTbl := rt.NewTable()
	tblSet(cpuTbl, "limit", rt.FloatValue(vm.cpuLimit()))
	tblSet(cpuTbl, "tickLimit", rt.FloatValue(vm.turnLimit))
	tblSet(cpuTbl, "bucket", rt.IntValue(int64(math.Floor(vm.Bucket))))
	tblSet(cpuTbl, "getUsed", rt.FunctionValue(vm.newGoFunc("Game.cpu.getUsed", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		return c.PushingNext1(t.Runtime, rt.FloatValue(vm.usedCPU())), nil
	}, 0, false)))
	tblSet(game, "cpu", rt.TableValue(cpuTbl))

	vm.rlockWorld()
	gclLevel, gclProgress, gclTotal := world.UserGCLInfoLocked(vm.UserID)
	gplLevel, gplProgress, gplTotal := world.UserGPLInfoLocked(vm.UserID)
	vm.runlockWorld()
	gclTbl := rt.NewTable()
	tblSet(gclTbl, "level", rt.IntValue(int64(gclLevel)))
	tblSet(gclTbl, "progress", rt.IntValue(int64(gclProgress)))
	tblSet(gclTbl, "progressTotal", rt.IntValue(int64(gclTotal)))
	tblSet(game, "gcl", rt.TableValue(gclTbl))
	gplTbl := rt.NewTable()
	tblSet(gplTbl, "level", rt.IntValue(int64(gplLevel)))
	tblSet(gplTbl, "progress", rt.IntValue(int64(gplProgress)))
	tblSet(gplTbl, "progressTotal", rt.IntValue(int64(gplTotal)))
	tblSet(game, "gpl", rt.TableValue(gplTbl))
	tblSet(game, "market", vm.newMarket())

	mapTbl := rt.NewTable()
	tblSet(mapTbl, "describeExits", rt.FunctionValue(vm.newGoFunc("Game.map.describeExits", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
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
	}, 1, false)))
	tblSet(mapTbl, "findRoute", rt.FunctionValue(vm.newGoFunc("Game.map.findRoute", vm.mapFindRoute, 3, false)))
	tblSet(mapTbl, "getRoomLinearDistance", rt.FunctionValue(vm.newGoFunc("Game.map.getRoomLinearDistance", mapRoomLinearDistance, 3, false)))
	tblSet(game, "map", rt.TableValue(mapTbl))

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

// --- Memory helpers ---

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

// --- Object wrapping ---

func (vm *BotVM) newRoomPosition(x, y int, roomName string) *rt.Table {
	t := rt.NewTableWithCapacity(0, 3)
	tblSet(t, "x", rt.IntValue(int64(x)))
	tblSet(t, "y", rt.IntValue(int64(y)))
	tblSet(t, "roomName", rt.StringValue(roomName))
	t.SetMetatable(vm.roomPosMT)
	return t
}

func (vm *BotVM) roomNameOf(self *rt.Table) (string, bool) {
	if rn, ok := vm.roomMeta[self]; ok && vm.visibleRooms[rn] {
		return rn, true
	}
	return "", false
}

func (vm *BotVM) visualRoomNameOf(self *rt.Table) (string, bool) {
	if rn, ok := vm.visualMeta[self]; ok && vm.visibleRooms[rn] {
		return rn, true
	}
	return "", false
}

func (vm *BotVM) addVisualIfAllowed(roomName string, op screeps.VisualOp) {
	if vm.world == nil || !vm.visibleRooms[roomName] || vm.visualCount >= maxVisualsPerTick {
		return
	}
	vm.visualCount++
	vm.world.AddVisual(roomName, op)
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

func entityHasStore(e *engine.Entity, typ string) bool {
	hasStore := e.StoreCapacity > 0 || len(e.StoreCapacityResource) > 0 || len(e.Store) > 0 ||
		typ == engine.TypeCreep || typ == engine.StructureSpawn || typ == engine.StructureExtension ||
		typ == engine.StructureTower || typ == engine.StructureLink || typ == engine.StructureContainer ||
		typ == engine.StructureStorage || typ == engine.StructureTerminal || typ == engine.StructureLab || typ == engine.TypeTombstone || typ == engine.TypeRuin || typ == engine.TypePowerCreep
	return hasStore
}

// --- Coordinate extraction helpers ---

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

// --- RoomPosition methods ---

func (vm *BotVM) posGetRangeTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		x2, err = checkInt(c, 1)
		if err != nil {
			return nil, err
		}
		y2, err = checkInt(c, 2)
		if err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.FloatValue(math.Inf(1))), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ChebyshevDist(x1, y1, x2, y2)))), nil
}

func (vm *BotVM) posIsNearTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		x2, err = checkInt(c, 1)
		if err != nil {
			return nil, err
		}
		y2, err = checkInt(c, 2)
		if err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(engine.ChebyshevDist(x1, y1, x2, y2) <= 1)), nil
}

func (vm *BotVM) posInRangeTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2, rng int
	var r2 string
	var err error
	if isNumber(argAt(c, 1)) {
		if x2, err = checkInt(c, 1); err != nil {
			return nil, err
		}
		if y2, err = checkInt(c, 2); err != nil {
			return nil, err
		}
		if rng, err = checkInt(c, 3); err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
		if rng, err = checkInt(c, 2); err != nil {
			return nil, err
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(engine.ChebyshevDist(x1, y1, x2, y2) <= rng)), nil
}

func (vm *BotVM) posIsEqualTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	var x2, y2 int
	var r2 string
	if isNumber(argAt(c, 1)) {
		var err error
		if x2, err = checkInt(c, 1); err != nil {
			return nil, err
		}
		if y2, err = checkInt(c, 2); err != nil {
			return nil, err
		}
		r2 = r1
	} else {
		var ok2 bool
		x2, y2, r2, ok2 = extractPos(argAt(c, 1))
		if !ok2 {
			return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
		}
	}
	if r1 != "" && r2 != "" && r1 != r2 {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(x1 == x2 && y1 == y2)), nil
}

func (vm *BotVM) posFindClosestByRange(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	x1, y1, r1, ok1 := extractPos(argAt(c, 0))
	if !ok1 {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	var list *rt.Table
	if tbl, ok := argAt(c, 1).TryTable(); ok {
		list = tbl
	} else if findConst, ok := asInt(argAt(c, 1)); ok && r1 != "" && vm.visibleRooms[r1] {
		var err error
		list, err = vm.findInRoom(t, r1, findConst, argAt(c, 2))
		if err != nil {
			return nil, err
		}
	} else {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}

	best := rt.NilValue
	bestDist := 1 << 30
	n := int(list.Len())
	for i := 1; i <= n; i++ {
		item := tblGetInt(list, i)
		x2, y2, r2, ok2 := extractPos(item)
		if !ok2 {
			continue
		}
		if r1 != "" && r2 != "" && r1 != r2 {
			continue
		}
		d := engine.ChebyshevDist(x1, y1, x2, y2)
		if d < bestDist {
			bestDist = d
			best = item
		}
	}
	return c.PushingNext1(t.Runtime, best), nil
}

// --- Store methods ---

func (vm *BotVM) storeEntityRef(c *rt.GoCont) (storeRef, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return storeRef{}, err
	}
	if ref, ok := vm.storeMeta[self]; ok {
		return ref, nil
	}
	return storeRef{}, nil
}

func (vm *BotVM) findStoreEntityLocked(ref storeRef) *engine.Entity {
	if ref.id == "" {
		return nil
	}
	if ref.room != "" {
		if r := vm.world.Rooms[ref.room]; r != nil {
			if e, ok := r.Entities[ref.id]; ok {
				return e
			}
		}
	}
	for _, r := range vm.world.Rooms {
		if e, ok := r.Entities[ref.id]; ok {
			return e
		}
	}
	return nil
}

// storeMethod is a store method's value for e, as game/store.js gives it: ok false where it
// gives null.
type storeMethod func(e *engine.Entity, res string) (val int, ok bool)

// storeUsed is getUsedCapacity: a resource's amount, or every resource's with none; null for a
// resource a per-resource store cannot hold, and with no resource for one with no room beyond
// its per-resource capacities (a spawn, or a lab holding a mineral).
func storeUsed(e *engine.Entity, res string) (int, bool) {
	perRes := e.StoreCapacityResource != nil
	if res == "" {
		return e.UsedCapacity(""), !perRes || e.CapacityFor("") != 0
	}
	if n := e.Store[res]; n != 0 {
		return n, true
	}
	return 0, !perRes || e.CapacityFor(res) != 0
}

// storeCapacity is getCapacity: a resource's capacity, or with none the store's total; null
// where that is 0, and with no resource for a per-resource store.
func storeCapacity(e *engine.Entity, res string) (int, bool) {
	if res == "" {
		return e.StoreCapacity, e.StoreCapacityResource == nil && e.StoreCapacity != 0
	}
	c := e.CapacityFor(res)
	return c, c != 0
}

// storeFree is getFreeCapacity: capacity less what is used, not clamped at 0; null for a
// resource the store cannot hold, and where getCapacity is null.
func storeFree(e *engine.Entity, res string) (int, bool) {
	if e.CapacityFor(res) == 0 {
		return 0, false
	}
	capacity, ok := storeCapacity(e, res)
	if e.StoreCapacity == 0 {
		used, _ := storeUsed(e, res)
		return capacity - used, true
	}
	if !ok {
		return 0, false
	}
	if e.StoreCapacityResource != nil {
		used, _ := storeUsed(e, res)
		return capacity - used, true
	}
	return capacity - e.UsedCapacity(""), true
}

// storeCall answers a store method from c's store, 0 for a store that is gone.
func (vm *BotVM) storeCall(t *rt.Thread, c *rt.GoCont, method storeMethod) (rt.Cont, error) {
	ref, err := vm.storeEntityRef(c)
	if err != nil {
		return nil, err
	}
	res := optString(c, 1)
	if ref.id == "" || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(0)), nil
	}
	vm.rlockWorld()
	val, ok := 0, true
	if e := vm.findStoreEntityLocked(ref); e != nil {
		val, ok = method(e, res)
	}
	vm.runlockWorld()
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(val))), nil
}

func (vm *BotVM) storeGetUsedCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeUsed)
}

func (vm *BotVM) storeGetFreeCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeFree)
}

func (vm *BotVM) storeGetCapacity(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return vm.storeCall(t, c, storeCapacity)
}

// --- RoomTerrain methods ---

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

// --- RoomVisual methods ---

func parseVisualStyle(styleVal rt.Value) (radius float32, fill, col string, opac, sw float32) {
	opac = 0.5
	sw = 0.1
	tbl, ok := styleVal.TryTable()
	if !ok {
		return
	}
	if v, ok := asFloat(tblGet(tbl, "radius")); ok {
		radius = float32(v)
	}
	if v, ok := tblGet(tbl, "fill").TryString(); ok {
		fill = v
	}
	if v, ok := tblGet(tbl, "stroke").TryString(); ok {
		col = v
	}
	if v, ok := tblGet(tbl, "color").TryString(); ok && col == "" {
		col = v
	}
	if v, ok := asFloat(tblGet(tbl, "opacity")); ok {
		opac = float32(v)
	}
	if v, ok := asFloat(tblGet(tbl, "strokeWidth")); ok {
		sw = float32(v)
	} else if v, ok := asFloat(tblGet(tbl, "width")); ok {
		sw = float32(v)
	}
	return
}

func (vm *BotVM) visualCircle(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x, y float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 1))
		x, y = float32(px), float32(py)
		styleVal = argAt(c, 2)
	} else {
		xf, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		x, y = float32(xf), float32(yf)
		styleVal = argAt(c, 3)
	}
	r, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "c", X: x, Y: y, R: r, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualLine(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x1, y1, x2, y2 float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px1, py1, _, _ := extractPos(argAt(c, 1))
		px2, py2, _, _ := extractPos(argAt(c, 2))
		x1, y1, x2, y2 = float32(px1), float32(py1), float32(px2), float32(py2)
		styleVal = argAt(c, 3)
	} else {
		f1, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		f2, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		f3, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		f4, err := checkFloat(c, 4)
		if err != nil {
			return nil, err
		}
		x1, y1, x2, y2 = float32(f1), float32(f2), float32(f3), float32(f4)
		styleVal = argAt(c, 5)
	}
	_, _, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "l", X: x1, Y: y1, X2: x2, Y2: y2, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualRect(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	var x, y, w, h float32
	var styleVal rt.Value
	if argAt(c, 1).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 1))
		x, y = float32(px), float32(py)
		wf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		hf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		w, h = float32(wf), float32(hf)
		styleVal = argAt(c, 4)
	} else {
		xf, err := checkFloat(c, 1)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		wf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		hf, err := checkFloat(c, 4)
		if err != nil {
			return nil, err
		}
		x, y, w, h = float32(xf), float32(yf), float32(wf), float32(hf)
		styleVal = argAt(c, 5)
	}
	_, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "r", X: x, Y: y, W: w, H: h, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualPoly(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	ptsTbl, err := checkTable(c, 1)
	if err != nil {
		return nil, err
	}
	styleVal := argAt(c, 2)
	n := min(int(ptsTbl.Len()), maxVisualPolyPoints)
	pts := make([][2]float32, 0, n)
	for i := 1; i <= n; i++ {
		item := tblGetInt(ptsTbl, i)
		if pair, ok := item.TryTable(); ok {
			if px, py, _, ok2 := extractPos(item); ok2 {
				pts = append(pts, [2]float32{float32(px), float32(py)})
			} else if xv, okX := asFloat(tblGetInt(pair, 1)); okX {
				if yv, okY := asFloat(tblGetInt(pair, 2)); okY {
					pts = append(pts, [2]float32{float32(xv), float32(yv)})
				}
			}
		}
	}
	_, fill, col, opac, sw := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "p", Pts: pts, Fill: fill, Col: col, Opac: opac, SW: sw,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

func (vm *BotVM) visualText(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.visualRoomNameOf(self)
	if !ok {
		return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
	}
	text, err := checkString(c, 1)
	if err != nil {
		return nil, err
	}
	if len(text) > maxLogLineLen {
		text = text[:maxLogLineLen]
	}
	var x, y float32
	var styleVal rt.Value
	if argAt(c, 2).Type() == rt.TableType {
		px, py, _, _ := extractPos(argAt(c, 2))
		x, y = float32(px), float32(py)
		styleVal = argAt(c, 3)
	} else {
		xf, err := checkFloat(c, 2)
		if err != nil {
			return nil, err
		}
		yf, err := checkFloat(c, 3)
		if err != nil {
			return nil, err
		}
		x, y = float32(xf), float32(yf)
		styleVal = argAt(c, 4)
	}
	_, _, col, opac, _ := parseVisualStyle(styleVal)
	vm.addVisualIfAllowed(roomName, screeps.VisualOp{
		Type: "t", Text: text, X: x, Y: y, Col: col, Opac: opac,
	})
	return c.PushingNext1(t.Runtime, rt.TableValue(self)), nil
}

// --- Room methods ---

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
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	var x, y int
	var structType string
	nameArg := 4
	if argAt(c, 1).Type() == rt.TableType {
		nameArg = 3
		var okPos bool
		x, y, _, okPos = extractPos(argAt(c, 1))
		if !okPos {
			return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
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
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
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
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	target := strings.ToUpper(strings.TrimSpace(optString(c, 1)))
	if target == "" || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	fx, fy, ok1 := engine.ParseRoomCoords(fromName)
	tx, ty, ok2 := engine.ParseRoomCoords(target)
	if !ok1 || !ok2 {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	if fromName == target {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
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

// --- Creep methods ---

func (vm *BotVM) creepMove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	if targetID, isObj := extractTargetID(argAt(c, 1)); isObj {
		// move(creep): step onto an adjacent creep's tile, how a towed creep follows its puller.
		vm.charge(chargeIntent)
		code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, TargetID: targetID})
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
	}
	dir, err := checkInt(c, 1)
	if err != nil {
		return nil, err
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func (vm *BotVM) creepMoveTo(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}

	tx, ty, tr, optsVal, okPos, err := parseMoveToTarget(c)
	if err != nil {
		return nil, err
	}
	if !okPos {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}

	pathOpts := engine.PathOpts{
		MoverUser: vm.UserID,
	}
	hasRange, customRange, keep := parseMoveOptions(optsVal, &pathOpts)

	t.RequireCPU(chargeMoveCall)
	vm.rlockWorld()
	actor, room := vm.lookupActor(id)
	if code := checkMoveActor(actor, room, vm.UserID); code != engine.OK {
		vm.runlockWorld()
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
	}
	pathOpts.GameTime = vm.world.GameTime
	dest := routeDest{room: room.Name, x: tx, y: ty}
	if tr != "" {
		dest.room = strings.ToUpper(strings.TrimSpace(tr))
	}
	if dest.room == room.Name && (actor.X == tx && actor.Y == ty || vm.moveInRange(hasRange, customRange, room, actor, tx, ty)) {
		vm.runlockWorld()
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.OK))), nil
	}
	dir, code, err := vm.moveToDirection(t, actor, room, dest, optsVal, pathOpts, hasRange, customRange, keep)
	if err != nil {
		return nil, err
	}
	if code == engine.OK && dir != 0 {
		vm.charge(chargeIntent)
		code = vm.world.QueueMove(vm.UserID, engine.MoveRequest{ActorID: id, Direction: dir})
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// moveToDirection is the step moveTo takes: from the cached path while it lasts (a used-up
// path gives code with no step), otherwise from a new search; ERR_NO_PATH when the search
// finds none. Called with the world read lock held; it releases it.
func (vm *BotVM) moveToDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, optsVal rt.Value, pathOpts engine.PathOpts, hasRange bool, customRange int, keep routeKeep) (dir, code int, err error) {
	if keep.reuse > 0 {
		if dir, code, _, ok := vm.routeStep(actor, room, dest, keep); ok {
			vm.runlockWorld()
			return dir, code, nil
		}
	}
	switch optsTbl, _ := optsVal.TryTable(); {
	case optsTbl != nil && tblGet(optsTbl, "costCallback").Type() == rt.FunctionType:
		dir, err = vm.callbackMoveDirection(t, actor, room, dest, optsVal, keep)
	case dest.room != room.Name:
		dir, err = vm.crossRoomMoveDirection(t, actor, room, dest, hasRange, customRange, moveMaxRooms(optsVal), pathOpts, keep)
	default:
		var ops int
		dir, ops = vm.chooseMoveDirection(hasRange, customRange, room, dest, actor, pathOpts, keep)
		vm.runlockWorld()
		t.RequireCPU(uint64(ops) * chargePathOp)
	}
	if err != nil || dir == 0 {
		return 0, engine.ErrNoPath, err
	}
	return dir, engine.OK, nil
}

// moveInRange reports whether a creep is already where moveTo would take it in its own room:
// within range, or next to a target it cannot stand on. Caller holds the world read lock.
func (vm *BotVM) moveInRange(hasRange bool, customRange int, room *engine.Room, actor *engine.Entity, tx, ty int) bool {
	return engine.ChebyshevDist(actor.X, actor.Y, tx, ty) <= moveRange(hasRange, customRange, room, tx, ty, vm.UserID)
}

// moveRange is the range moveTo searches to in the creep's room: the option, or 1 for a
// target tile the creep cannot stand on, else 0.
func moveRange(hasRange bool, customRange int, room *engine.Room, tx, ty int, user string) int {
	if hasRange {
		return customRange
	}
	if !room.IsWalkableFor(tx, ty, user, true) {
		return 1
	}
	return 0
}

// callbackMoveDirection is moveTo with a costCallback: rooms.js _findPath2, as Room.findPath
// runs it, with the callback given each room's grid, and no retry ignoring creeps. Called with
// the world read lock held; it releases it, since the callback runs bot code.
func (vm *BotVM) callbackMoveDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, optsVal rt.Value, keep routeKeep) (int, error) {
	actorID, name, from, ax, ay := actor.ID, actor.Name, room.Name, actor.X, actor.Y
	po := vm.parseFindPathOpts(optsVal)
	search := vm.beginSearch(actorID, from, ax, ay, dest, po.rng)
	search.Callback = callbackSource(po.costCB)
	vm.runlockWorld()
	prev := vm.searching
	vm.searching = search
	steps, err := vm.findPathSteps(t, from, ax, ay, dest.room, dest.x, dest.y, po)
	vm.searching = prev
	if err != nil {
		return 0, err
	}
	search.Steps = len(steps)
	vm.storeRoute(name, from, dest, keep, steps)
	if len(steps) == 0 {
		return 0, nil
	}
	return steps[0].Direction, nil
}

// storeRoute remembers a path moveTo just found when reuse is on.
func (vm *BotVM) storeRoute(name, room string, dest routeDest, keep routeKeep, steps []engine.PathStep) {
	if keep.reuse <= 0 {
		return
	}
	vm.rlockWorld()
	vm.rememberRoute(name, room, dest, steps, keep)
	vm.runlockWorld()
}

// parseMoveToTarget reads moveTo's target, given as (x, y[, opts]) or (target[, opts]), from
// the arguments after the creep. ok is false when the target is not a position or an object
// with one; err is set when x or y is not an integer.
func parseMoveToTarget(c *rt.GoCont) (tx, ty int, tr string, optsVal rt.Value, ok bool, err error) {
	if isNumber(argAt(c, 1)) {
		if tx, err = checkInt(c, 1); err != nil {
			return 0, 0, "", rt.NilValue, false, err
		}
		if ty, err = checkInt(c, 2); err != nil {
			return 0, 0, "", rt.NilValue, false, err
		}
		return tx, ty, "", argAt(c, 3), true, nil
	}
	tx, ty, tr, ok = extractPos(argAt(c, 1))
	return tx, ty, tr, argAt(c, 2), ok, nil
}

// lookupActor finds the entity id in the room the bot last saw it in, returning nil for
// either when it is gone. Caller holds the world read lock.
func (vm *BotVM) lookupActor(id string) (*engine.Entity, *engine.Room) {
	room := vm.world.Rooms[vm.entityRoom[id]]
	if room == nil {
		return nil, nil
	}
	return room.Entities[id], room
}

// crossRoomMoveDirection is moveTo toward another room (rooms.js _findPath2): a room-spanning
// search to range max(1, range), 20000 ops unless maxOps or maxRooms 1 says otherwise, and the
// path cut where it leaves the creep's room. Called with the world read lock held; it releases
// the lock, since the search loads each room under its own lock.
func (vm *BotVM) crossRoomMoveDirection(t *rt.Thread, actor *engine.Entity, room *engine.Room, dest routeDest, hasRange bool, customRange, maxRooms int, pathOpts engine.PathOpts, keep routeKeep) (int, error) {
	rng := 1
	if hasRange {
		rng = max(1, customRange)
	}
	actorID, name, from, ax, ay := actor.ID, actor.Name, room.Name, actor.X, actor.Y
	record := vm.beginSearch(actorID, from, ax, ay, dest, rng)
	vm.runlockWorld()

	var ops int
	search := func(opts engine.PathOpts) ([]engine.PathStep, error) {
		maxOps := opts.MaxOps
		if maxOps == 0 && maxRooms != 1 {
			maxOps = maxPathFinderOps
		}
		roomCosts := vm.moveRoomCosts(opts)
		res, err := engine.SearchPathRooms(from, ax, ay, []engine.RoomGoal{{Room: dest.room, X: dest.x, Y: dest.y, Range: rng}},
			engine.RoomsPathOpts{MaxOps: maxOps, MaxRooms: maxRooms}, func(name string) (*[roomTiles]uint8, error) {
				costs, err := roomCosts(name)
				if name == from && costs != nil {
					vm.rlockWorld()
					if r := vm.world.Rooms[name]; r != nil {
						record.keepCosts(r, opts, costs)
					}
					vm.runlockWorld()
				}
				return costs, err
			})
		ops += res.Ops
		record.Ops, record.Cost, record.Incomplete = ops, res.Cost, res.Incomplete
		return engine.LeadingRoomSteps(res.Path, from, ax, ay), err
	}
	steps, err := search(pathOpts)
	if err == nil && len(steps) == 0 && !pathOpts.IgnoreCreeps {
		fallback := pathOpts
		fallback.IgnoreCreeps = true
		record.ThroughCreeps = true
		steps, err = search(fallback)
	}
	t.RequireCPU(uint64(ops) * chargePathOp)
	if err != nil {
		return 0, err
	}
	record.Steps = len(steps)
	vm.storeRoute(name, from, dest, keep, steps)
	if len(steps) == 0 {
		return 0, nil
	}
	return steps[0].Direction, nil
}

// moveRoomCosts is the per-room costs a moveTo search reads: roads, structures and creeps in
// rooms the bot can see, terrain only in the rest. Rooms outside the world are blocked.
func (vm *BotVM) moveRoomCosts(opts engine.PathOpts) engine.RoomCostsFunc {
	return func(name string) (*[engine.RoomSize * engine.RoomSize]uint8, error) {
		vm.rlockWorld()
		defer vm.runlockWorld()
		room := vm.world.Rooms[name]
		if room == nil {
			return nil, nil
		}
		var costs [engine.RoomSize * engine.RoomSize]uint8
		if vm.visibleRooms[name] {
			costs = engine.RoomCosts(room, opts)
		} else {
			costs = engine.TerrainCosts(room, opts)
		}
		return &costs, nil
	}
}

// moveMaxRooms reads moveTo's maxRooms option (0 when absent).
func moveMaxRooms(optsVal rt.Value) int {
	if optsTbl, ok := optsVal.TryTable(); ok {
		if v, ok := asInt(tblGet(optsTbl, "maxRooms")); ok {
			return max(1, min(v, engine.MaxRoomsLimit))
		}
	}
	return 0
}

// defaultReusePath matches Screeps: moveTo reuses a found path for 5 ticks
// unless opts.reusePath says otherwise (0 disables reuse). The path is kept in
// creep.memory._move, serialized unless opts.serializeMemory is false.
const defaultReusePath = 5

func parseMoveOptions(optsVal rt.Value, pathOpts *engine.PathOpts) (hasRange bool, customRange int, keep routeKeep) {
	keep = routeKeep{reuse: defaultReusePath, serialize: true}
	if optsTbl, ok := optsVal.TryTable(); ok {
		if v := tblGet(optsTbl, "ignoreCreeps"); !v.IsNil() {
			pathOpts.IgnoreCreeps = rt.Truth(v)
		}
		if v := tblGet(optsTbl, "ignoreRoads"); !v.IsNil() {
			pathOpts.IgnoreRoads = rt.Truth(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "maxOps")); ok {
			if v > maxPathFinderOps {
				v = maxPathFinderOps
			}
			pathOpts.MaxOps = v
		}
		if v, ok := asInt(tblGet(optsTbl, "plainCost")); ok {
			pathOpts.PlainCost = clampUint8(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "swampCost")); ok {
			pathOpts.SwampCost = clampUint8(v)
		}
		if v, ok := asInt(tblGet(optsTbl, "range")); ok {
			hasRange = true
			customRange = v
		}
		if v, ok := asInt(tblGet(optsTbl, "reusePath")); ok {
			keep.reuse = max(0, v)
		}
		if v := tblGet(optsTbl, "serializeMemory"); !v.IsNil() {
			keep.serialize = rt.Truth(v)
		}
	}
	return hasRange, customRange, keep
}

type MoveSample struct {
	Name, Room                    string
	X, Y, TargetX, TargetY, Range int
	Incomplete, Fallback          bool
	Steps                         int
}

func (vm *BotVM) chooseMoveDirection(hasRange bool, customRange int, room *engine.Room, dest routeDest, actor *engine.Entity, pathOpts engine.PathOpts, keep routeKeep) (dir, ops int) {
	tx, ty := dest.x, dest.y
	rng := moveRange(hasRange, customRange, room, tx, ty, vm.UserID)
	goal := engine.Goal{X: tx, Y: ty, Range: rng}
	var res engine.PathResult
	var fallback bool
	if !pathOpts.IgnoreCreeps && engine.ChebyshevDist(actor.X, actor.Y, tx, ty) == rng+1 && engine.GoalTilesBlocked(room, goal, pathOpts) {
		// One step from a fully occupied goal: the creep-aware search could only
		// flood the room and return an empty path, so go straight to the fallback.
		fallback = true
	} else {
		res = engine.SearchPath(room, actor.X, actor.Y, []engine.Goal{goal}, pathOpts)
		ops = res.Ops
		fallback = len(res.Path) == 0 && !pathOpts.IgnoreCreeps
	}
	used := pathOpts
	if fallback {
		used.IgnoreCreeps = true
		res = engine.SearchPath(room, actor.X, actor.Y, []engine.Goal{goal}, used)
		ops += res.Ops
	}
	record := vm.beginSearch(actor.ID, room.Name, actor.X, actor.Y, dest, rng)
	costs := engine.RoomCosts(room, used)
	record.keepCosts(room, used, &costs)
	record.Steps, record.Ops, record.Cost, record.Incomplete, record.ThroughCreeps = len(res.Path), ops, res.Cost, res.Incomplete, fallback
	if vm.MoveTrace != nil {
		vm.MoveTrace(MoveSample{Name: actor.Name, Room: room.Name, X: actor.X, Y: actor.Y, TargetX: tx, TargetY: ty, Range: rng, Fallback: fallback, Incomplete: res.Incomplete, Steps: len(res.Path)})
	}
	if keep.reuse > 0 {
		vm.rememberRoute(actor.Name, room.Name, dest, res.Path, keep)
	}
	if len(res.Path) > 0 {
		dir = res.Path[0].Direction
	}
	return dir, ops
}

func queueCreepTarget[R engine.CreepAction](w *engine.World, user string, r R) int {
	return w.QueueCreepAction(user, r)
}

func queueSpawnTarget[R engine.SpawnAction](w *engine.World, user string, r R) int {
	return w.QueueSpawnAction(user, r)
}

func queueTowerTarget[R engine.TowerAction](w *engine.World, user string, r R) int {
	return w.QueueTowerAction(user, r)
}

func targetAction[R ~struct{ ActorID, TargetID string }](vm *BotVM, queue func(*engine.World, string, R) int) rt.GoFunctionFunc {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		actorID, ok := extractTargetID(argAt(c, 0))
		if !ok || vm.world == nil {
			return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
		}
		targetID, ok := extractTargetID(argAt(c, 1))
		if !ok {
			return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
		}
		request := R{
			ActorID:  actorID,
			TargetID: targetID,
		}
		vm.charge(chargeIntent)
		code := queue(vm.world, vm.UserID, request)
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
	}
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

// resourceArgs reads a resource type at argument n and an amount after it, as
// transfer, withdraw and drop take them. game/creeps.js refuses a type that is
// missing or unknown, and a negative amount, with ERR_INVALID_ARGS; drop alone
// accepts a negative amount (and drops nothing). A nil amount is 0, all.
func resourceArgs(c *rt.GoCont, n int) (res string, amount, code int) {
	res = optString(c, n)
	amount = optInt(c, n+1)
	if !engine.IsResource(res) || amount < 0 {
		return res, amount, engine.ErrInvalidArgs
	}
	return res, amount, engine.OK
}

func (vm *BotVM) creepTransfer(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	resType, amount, code := resourceArgs(c, 2)
	if code != engine.OK {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
	}
	vm.charge(chargeIntent)
	// game/creeps.js: energy transferred to a controller is upgradeController.
	if resType == engine.ResourceEnergy {
		if tgt := vm.world.GetEntity(targetID); tgt != nil && tgt.Type == engine.StructureController {
			code = vm.world.QueueCreepAction(vm.UserID, engine.UpgradeControllerRequest{ActorID: actorID, TargetID: targetID})
			return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
		}
	}
	code = vm.world.QueueCreepAction(vm.UserID, engine.TransferRequest{
		ActorID:      actorID,
		TargetID:     targetID,
		ResourceType: resType,
		Amount:       amount,
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func (vm *BotVM) creepWithdraw(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	resType, amount, code := resourceArgs(c, 2)
	if code != engine.OK {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
	}
	vm.charge(chargeIntent)
	code = vm.world.QueueCreepAction(vm.UserID, engine.WithdrawRequest{
		ActorID:      actorID,
		TargetID:     targetID,
		ResourceType: resType,
		Amount:       amount,
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func (vm *BotVM) creepDrop(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	resType, amount, _ := resourceArgs(c, 1)
	if !engine.IsResource(resType) { // a negative amount is let through: drop.js drops nothing
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.DropRequest{
		ActorID:      actorID,
		ResourceType: resType,
		Amount:       amount,
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func (vm *BotVM) creepRangedMassAttack(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.RangedMassAttackRequest{ActorID: actorID})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

func (vm *BotVM) creepSay(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	msg := optString(c, 1)
	vm.charge(chargeIntent)
	code := vm.world.QueueCreepAction(vm.UserID, engine.SayRequest{
		ActorID: actorID,
		Message: msg,
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// --- StructureSpawn, StructureTower, StructureLink methods ---

// spawnCreep is StructureSpawn.spawnCreep(body, name, opts) (game/structures.js). On OK it
// sets Memory.creeps[name] at once, to opts.memory, the entry already there or {}, and puts a
// placeholder creep in Game.creeps until the real one appears next turn.
func (vm *BotVM) spawnCreep(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	fail := func(code int) (rt.Cont, error) { return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil }
	spawnTbl, _ := argAt(c, 0).TryTable()
	spawnID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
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

// structureIsActive is Structure.isActive (game/structures.js): false for an
// owned structure beyond its controller's allowance, counted from the controller.
func (vm *BotVM) structureIsActive(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.BoolValue(false)), nil
	}
	vm.charge(chargeFindCall)
	return c.PushingNext1(t.Runtime, rt.BoolValue(vm.world.StructureActive(id))), nil
}

// structureDestroy is Structure.destroy.
func (vm *BotVM) structureDestroy(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(vm.world.QueueDestroyStructure(vm.UserID, id)))), nil
}

// rampartSetPublic is StructureRampart.setPublic; any truthy value makes the rampart public.
func (vm *BotVM) rampartSetPublic(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueSetPublic(vm.UserID, engine.SetPublicRequest{ID: id, IsPublic: rt.Truth(argAt(c, 1))})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// siteRemove is ConstructionSite.remove.
func (vm *BotVM) siteRemove(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(vm.world.QueueRemoveConstructionSite(vm.UserID, id)))), nil
}

func (vm *BotVM) linkTransferEnergy(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	targetID, ok := extractTargetID(argAt(c, 1))
	if !ok {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	amount := optInt(c, 2)
	vm.charge(chargeIntent)
	code := vm.world.QueueLinkTransfer(vm.UserID, engine.LinkTransferRequest{
		ActorID:  actorID,
		TargetID: targetID,
		Amount:   amount,
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// terminalSend is StructureTerminal.send(resourceType, amount, destination, description).
// A description that is given but not a string is ERR_INVALID_ARGS.
func (vm *BotVM) terminalSend(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	actorID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	desc := argAt(c, 4)
	if _, isStr := desc.TryString(); !desc.IsNil() && !isStr {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidArgs))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueTerminalSend(vm.UserID, engine.TerminalSendRequest{
		ActorID:      actorID,
		ResourceType: optString(c, 1),
		Amount:       optInt(c, 2),
		TargetRoom:   optString(c, 3),
		Description:  optString(c, 4),
	})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// --- PathFinder & CostMatrix methods ---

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

type entitySnap struct {
	id       string
	roomName string
	typ      string
	name     string
	user     string
	isStruct bool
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

func checkMoveActor(actor *engine.Entity, room *engine.Room, user string) int {
	if actor == nil || room == nil {
		return engine.ErrNoPath
	}

	if actor.User != user {
		return engine.ErrNotOwner
	}
	if actor.Spawning {
		return engine.ErrBusy
	}
	if actor.Type == engine.TypeCreep && actor.CountActiveParts(engine.PartMove) == 0 {
		return engine.ErrNoBodyPart
	}
	if actor.Fatigue > 0 {
		return engine.ErrTired
	}
	return engine.OK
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

// factoryProduce is StructureFactory.produce(resourceType).
func (vm *BotVM) factoryProduce(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	res, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	code := vm.world.QueueProduce(vm.UserID, engine.ProduceRequest{FactoryID: id, ResourceType: res})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// observerObserveRoom is StructureObserver.observeRoom(roomName). A name that is not a string
// is ERR_INVALID_ARGS, as in the reference.
func (vm *BotVM) observerObserveRoom(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	name, _ := argAt(c, 1).TryString()
	vm.charge(chargeIntent)
	code := vm.world.QueueObserveRoom(vm.UserID, engine.ObserveRoomRequest{ObserverID: id, RoomName: name})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// powerSpawnProcess is StructurePowerSpawn.processPower().
func (vm *BotVM) powerSpawnProcess(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	id, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueProcessPower(vm.UserID, engine.ProcessPowerRequest{SpawnID: id})
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// labCall queues a lab method built from its arguments. A reagent lab or creep that is no
// object leaves its id empty, so the engine answers it in the reference's check order.
func (vm *BotVM) labCall(t *rt.Thread, c *rt.GoCont, build func(labID string) engine.LabAction) (rt.Cont, error) {
	labID, ok := extractTargetID(argAt(c, 0))
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.IntValue(int64(engine.ErrInvalidTarget))), nil
	}
	vm.charge(chargeIntent)
	code := vm.world.QueueLabAction(vm.UserID, build(labID))
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(code))), nil
}

// labReaction is StructureLab.runReaction(lab1, lab2) or reverseReaction(lab1, lab2).
func (vm *BotVM) labReaction(kind string) func(*rt.Thread, *rt.GoCont) (rt.Cont, error) {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		lab1, _ := extractTargetID(argAt(c, 1))
		lab2, _ := extractTargetID(argAt(c, 2))
		return vm.labCall(t, c, func(id string) engine.LabAction {
			return engine.LabAction{Kind: kind, LabID: id, Lab1: lab1, Lab2: lab2}
		})
	}
}

// labBoost is StructureLab.boostCreep(creep, bodyPartsCount) or unboostCreep(creep).
func (vm *BotVM) labBoost(kind string) func(*rt.Thread, *rt.GoCont) (rt.Cont, error) {
	return func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		creep, _ := extractTargetID(argAt(c, 1))
		parts := 0
		if kind == engine.LabBoostCreep {
			parts = optInt(c, 2)
		}
		return vm.labCall(t, c, func(id string) engine.LabAction {
			return engine.LabAction{Kind: kind, LabID: id, CreepID: creep, BodyParts: parts}
		})
	}
}
