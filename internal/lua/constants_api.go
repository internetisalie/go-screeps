package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// The constants of the screeps module, as the reference's constants.js names them.

// setConstants puts the constants in mod.
func setConstants(mod *rt.Table) {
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
	tblSet(mod, "STRUCTURE", rt.TableValue(makeStrTable(structureConstants())))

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

	// POWER_CLASS, the PWR_* numbers and POWER_INFO.
	tblSet(mod, "POWER_CLASS", rt.TableValue(makeStrTable(map[string]string{"OPERATOR": engine.PowerClassOperator})))
	pwr := make(map[string]int, len(engine.PowerInfoTable))
	for id, info := range engine.PowerInfoTable {
		pwr[info.Name] = id
	}
	tblSet(mod, "PWR", rt.TableValue(makeIntTable(pwr)))
	tblSet(mod, "POWER_INFO", rt.TableValue(powerInfoTable()))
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

// structureConstants are the STRUCTURE_ constants, by name less the prefix.
func structureConstants() map[string]string {
	m := make(map[string]string, len(engine.StructureKinds))
	for typ, k := range engine.StructureKinds {
		m[k.Const] = typ
	}
	return m
}
