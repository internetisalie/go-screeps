package engine

// StructureKind is what the engine knows of one structure type, from the reference's constants.
// Every structure type has one, and the lists of types the engine, the Lua API and the viewer
// keep are read from these rather than written out again.
type StructureKind struct {
	// Const is the type's STRUCTURE_ constant, less the prefix.
	Const string
	// Cost is CONSTRUCTION_COST, Hits what it is built with and HitsMax its most (a rampart's
	// comes from RampartHitsMax), and Limits CONTROLLER_STRUCTURES by controller level. Types
	// no player builds have none.
	Cost, Hits, HitsMax int
	Limits              *[9]int
	// StoreTotal is the store's capacity for all resources together, and StoreEach its
	// capacity for single resources; a type with neither has no store. An extension's energy
	// capacity is by level, and a lab's follows its mineral (syncLabStore).
	StoreTotal int
	StoreEach  map[string]int
	// Decay is the ticks between its decays, from when it is built.
	Decay int64
	// Natural types are placed by the world, not a player or a stronghold.
	Natural bool
	// Obstacle types are in OBSTACLE_OBJECT_TYPES: no creep stands on one, and an owner's
	// construction site of one blocks the owner's creeps.
	Obstacle bool
	// Announced types are logged as events when built and when destroyed (an extension only
	// when destroyed).
	Announced bool
}

// isNatural reports whether objects of typ are placed by the world rather than a player or a
// stronghold: sources, minerals, deposits, power banks and keeper lairs.
func isNatural(typ string) bool {
	return typ == TypeSource || typ == TypeMineral || typ == TypeDeposit || StructureKinds[typ].Natural
}

// IsObstacleType reports whether objects of typ block movement: OBSTACLE_OBJECT_TYPES, limited to
// the types go-screeps has.
func IsObstacleType(typ string) bool {
	switch typ {
	case TypeCreep, TypePowerCreep, TypeSource, TypeMineral, TypeDeposit:
		return true
	}
	return StructureKinds[typ].Obstacle
}

// HasStore reports whether the type has a store.
func (k StructureKind) HasStore() bool { return k.StoreTotal > 0 || len(k.StoreEach) > 0 }

// HoldsEnergyOnly reports whether the type's store holds energy and nothing else; such
// structures also carry the legacy energy field.
func (k StructureKind) HoldsEnergyOnly() bool {
	_, ok := k.StoreEach[ResourceEnergy]
	return k.StoreTotal == 0 && len(k.StoreEach) == 1 && ok
}

// Buildable reports whether a player can build the type.
func (k StructureKind) Buildable() bool { return k.Cost > 0 }

func levels(l ...int) *[9]int { return (*[9]int)(l) }

// StructureKinds is every structure type.
var StructureKinds = map[string]StructureKind{
	StructureSpawn: {
		Const: "SPAWN", Cost: 15000, Hits: 5000, HitsMax: 5000, Limits: levels(0, 1, 1, 1, 1, 1, 1, 2, 3),
		StoreEach: map[string]int{ResourceEnergy: SpawnEnergyCapacity}, Announced: true,
		Obstacle: true,
	},
	StructureExtension: {
		Const: "EXTENSION", Cost: 3000, Hits: 1000, HitsMax: 1000, Limits: levels(0, 0, 5, 10, 20, 30, 40, 50, 60),
		StoreEach: map[string]int{ResourceEnergy: ExtensionEnergyCapacity[2]},
		Obstacle:  true,
	},
	StructureRoad: {
		Const: "ROAD", Cost: 300, Hits: 5000, HitsMax: 5000, Limits: levels(2500, 2500, 2500, 2500, 2500, 2500, 2500, 2500, 2500),
		Decay: RoadDecayTime,
	},
	StructureWall: {
		Const: "WALL", Cost: 1, Hits: 1, HitsMax: 300000000, Limits: levels(0, 0, 2500, 2500, 2500, 2500, 2500, 2500, 2500),
		Obstacle: true,
	},
	StructureRampart: {
		Const: "RAMPART", Cost: 1, Hits: 1, HitsMax: 300000000, Limits: levels(0, 0, 2500, 2500, 2500, 2500, 2500, 2500, 2500),
		Decay: RampartDecayTime,
	},
	StructureLink: {
		Const: "LINK", Cost: 5000, Hits: 1000, HitsMax: 1000, Limits: levels(0, 0, 0, 0, 0, 2, 3, 4, 6),
		StoreEach: map[string]int{ResourceEnergy: LinkCapacity}, Announced: true,
		Obstacle: true,
	},
	StructureStorage: {
		Const: "STORAGE", Cost: 30000, Hits: 10000, HitsMax: 10000, Limits: levels(0, 0, 0, 0, 1, 1, 1, 1, 1),
		StoreTotal: StorageCapacity, Announced: true,
		Obstacle: true,
	},
	StructureTower: {
		Const: "TOWER", Cost: 5000, Hits: 3000, HitsMax: 3000, Limits: levels(0, 0, 0, 1, 1, 2, 2, 3, 6),
		StoreEach: map[string]int{ResourceEnergy: TowerCapacity}, Announced: true,
		Obstacle: true,
	},
	StructureContainer: {
		Const: "CONTAINER", Cost: 5000, Hits: 250000, HitsMax: 250000, Limits: levels(5, 5, 5, 5, 5, 5, 5, 5, 5),
		StoreTotal: ContainerCapacity, Decay: ContainerDecayTimeOwn,
	},
	StructureController: {Const: "CONTROLLER", Obstacle: true},
	StructureExtractor: {
		Const: "EXTRACTOR", Cost: 5000, Hits: 500, HitsMax: 500, Limits: levels(0, 0, 0, 0, 0, 0, 1, 1, 1),
	},
	StructureTerminal: {
		Const: "TERMINAL", Cost: 100000, Hits: TerminalHits, HitsMax: TerminalHits, Limits: levels(0, 0, 0, 0, 0, 0, 1, 1, 1),
		StoreTotal: TerminalCapacity, Announced: true,
		Obstacle: true,
	},
	StructureLab: {
		Const: "LAB", Cost: 50000, Hits: LabHits, HitsMax: LabHits, Limits: levels(0, 0, 0, 0, 0, 0, 3, 6, 10),
		StoreTotal: LabEnergyCapacity + LabMineralCapacity, StoreEach: map[string]int{ResourceEnergy: LabEnergyCapacity},
		Announced: true,
		Obstacle:  true,
	},
	StructureFactory: {
		Const: "FACTORY", Cost: 100000, Hits: FactoryHits, HitsMax: FactoryHits, Limits: levels(0, 0, 0, 0, 0, 0, 0, 1, 1),
		StoreTotal: FactoryCapacity, Announced: true,
		Obstacle: true,
	},
	StructurePowerSpawn: {
		Const: "POWER_SPAWN", Cost: 100000, Hits: PowerSpawnHits, HitsMax: PowerSpawnHits, Limits: levels(0, 0, 0, 0, 0, 0, 0, 0, 1),
		StoreEach: map[string]int{ResourceEnergy: PowerSpawnEnergyCapacity, ResourcePower: PowerSpawnPowerCapacity},
		Announced: true,
		Obstacle:  true,
	},
	StructureObserver: {
		Const: "OBSERVER", Cost: 8000, Hits: ObserverHits, HitsMax: ObserverHits, Limits: levels(0, 0, 0, 0, 0, 0, 0, 0, 1),
		Announced: true,
		Obstacle:  true,
	},
	StructureKeeperLair:  {Const: "KEEPER_LAIR", Natural: true},
	StructurePowerBank:   {Const: "POWER_BANK", Natural: true, Obstacle: true},
	StructureInvaderCore: {Const: "INVADER_CORE", Obstacle: true},
}

// buildableKinds is fn of each type a player can build.
func buildableKinds[V any](fn func(StructureKind) V) map[string]V {
	m := map[string]V{}
	for typ, k := range StructureKinds {
		if k.Buildable() {
			m[typ] = fn(k)
		}
	}
	return m
}

func limitsByLevel(k StructureKind) map[int]int {
	m := make(map[int]int, len(k.Limits))
	for level, n := range k.Limits {
		m[level] = n
	}
	return m
}

// ControllerStructures maps structure type -> RCL -> maximum allowed count.
var ControllerStructures = buildableKinds(limitsByLevel)

// ConstructionCost maps structure type to energy required to construct it.
var ConstructionCost = buildableKinds(func(k StructureKind) int { return k.Cost })

// StructureHits maps structure type to initial hits when constructed.
var StructureHits = buildableKinds(func(k StructureKind) int { return k.Hits })

// StructureHitsMax maps structure type to maximum hits. A rampart's comes from
// RampartHitsMax instead.
var StructureHitsMax = buildableKinds(func(k StructureKind) int { return k.HitsMax })

// setUpStore gives e, a new structure, the store its type is built with.
func (k StructureKind) setUpStore(e *Entity) {
	if !k.HasStore() {
		return
	}
	e.Store = map[string]int{}
	e.StoreCapacity = k.StoreTotal
	if len(k.StoreEach) > 0 {
		e.StoreCapacityResource = make(map[string]int, len(k.StoreEach))
		for res, n := range k.StoreEach {
			e.StoreCapacityResource[res] = n
		}
	}
}
