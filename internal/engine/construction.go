package engine

import "fmt"

const (
	RepairPower            = 100
	DismantlePower         = 50
	BuildPower             = 5
	RepairCost             = 0.01
	DismantleCost          = 0.005
	ConstructionSiteMaxNum = 100
)

// ControllerStructures maps structure type -> RCL -> maximum allowed count.
var ControllerStructures = map[string]map[int]int{
	StructureSpawn:      {0: 0, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 2, 8: 3},
	StructureExtension:  {0: 0, 1: 0, 2: 5, 3: 10, 4: 20, 5: 30, 6: 40, 7: 50, 8: 60},
	StructureLink:       {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 2, 6: 3, 7: 4, 8: 6},
	StructureRoad:       {0: 2500, 1: 2500, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureWall:       {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureRampart:    {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureStorage:    {0: 0, 1: 0, 2: 0, 3: 0, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1},
	StructureTower:      {0: 0, 1: 0, 2: 0, 3: 1, 4: 1, 5: 2, 6: 2, 7: 3, 8: 6},
	StructureContainer:  {0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5},
	StructureExtractor:  {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 1, 8: 1},
	StructureTerminal:   {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 1, 8: 1},
	StructureLab:        {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 3, 7: 6, 8: 10},
	StructureFactory:    {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 1, 8: 1},
	StructurePowerSpawn: {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 1},
	StructureObserver:   {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0, 8: 1},
}

// ConstructionCost maps structure type to energy required to construct it.
var ConstructionCost = map[string]int{
	StructureSpawn:      15000,
	StructureExtension:  3000,
	StructureRoad:       300,
	StructureWall:       1,
	StructureRampart:    1,
	StructureLink:       5000,
	StructureStorage:    30000,
	StructureTower:      5000,
	StructureContainer:  5000,
	StructureExtractor:  5000,
	StructureTerminal:   100000,
	StructureLab:        50000,
	StructureFactory:    100000,
	StructurePowerSpawn: 100000,
	StructureObserver:   8000,
}

// StructureHits maps structure type to initial hits when constructed.
var StructureHits = map[string]int{
	StructureSpawn:      5000,
	StructureExtension:  1000,
	StructureRoad:       5000,
	StructureWall:       1,
	StructureRampart:    1,
	StructureLink:       1000,
	StructureStorage:    10000,
	StructureTower:      3000,
	StructureContainer:  250000,
	StructureExtractor:  500,
	StructureTerminal:   TerminalHits,
	StructureLab:        LabHits,
	StructureFactory:    FactoryHits,
	StructurePowerSpawn: PowerSpawnHits,
	StructureObserver:   ObserverHits,
}

// RampartHitsMax is RAMPART_HITS_MAX by controller level; levels below 2 have none (0).
var RampartHitsMax = map[int]int{2: 300000, 3: 1000000, 4: 3000000, 5: 10000000, 6: 30000000, 7: 100000000, 8: 300000000}

// rampartHitsMax follows ramparts/tick.js and creeps/build.js: the owner's RCL sets it, and a
// rampart in a room its owner does not control has 0. With no controller it is left alone.
func rampartHitsMax(e, ctrl *Entity) int {
	if ctrl == nil {
		return e.HitsMax
	}
	if ctrl.User != e.User {
		return 0
	}
	return RampartHitsMax[ctrl.Level]
}

// HasHits reports whether the object can take damage. A rampart's hitsMax drops to 0 in a
// room its owner no longer controls, yet it still has hits, decays and can be attacked.
func (e *Entity) HasHits() bool {
	return e.HitsMax > 0 || e.Type == StructureRampart
}

// StructureHitsMax maps structure type to maximum hits. A rampart's comes from
// RampartHitsMax instead.
var StructureHitsMax = map[string]int{
	StructureSpawn:      5000,
	StructureExtension:  1000,
	StructureRoad:       5000,
	StructureWall:       300000000,
	StructureRampart:    300000000,
	StructureLink:       1000,
	StructureStorage:    10000,
	StructureTower:      3000,
	StructureContainer:  250000,
	StructureExtractor:  500,
	StructureTerminal:   TerminalHits,
	StructureLab:        LabHits,
	StructureFactory:    FactoryHits,
	StructurePowerSpawn: PowerSpawnHits,
	StructureObserver:   ObserverHits,
}

func completeConstructionSite(w *World, room *Room, site *Entity) {
	if o := w.output[site.User]; o != nil {
		o.StructuresCompleted++
	}
	delete(room.Entities, site.ID)

	st := site.StructureType
	if st == StructureSpawn || st == StructureTower || st == StructureStorage || st == StructureLink || st == StructureTerminal || st == StructureLab || st == StructureFactory || st == StructurePowerSpawn {
		w.recordEventLocked(room.Name, "build", fmt.Sprintf("%s built %s", w.userNameLocked(site.User), st), site)
	}
	e := newBuiltStructure(w, room, site.User, st, site.X, site.Y)
	if st == StructureSpawn && site.Name != "" { // creeps/build.js: the spawn takes the site's name
		e.Name = site.Name
	}

	room.Entities[e.ID] = e
}

// newBuiltStructure is a structure of type st at x, y as construction leaves it: full hits and
// an empty store, owned by user unless it is a road, container or wall.
func newBuiltStructure(w *World, room *Room, user, st string, x, y int) *Entity {
	e := &Entity{
		ID:      w.nextEntityID(st),
		Type:    st,
		Room:    room.Name,
		X:       x,
		Y:       y,
		Hits:    StructureHits[st],
		HitsMax: StructureHitsMax[st],
	}

	// Roads, containers, and walls are neutral; other structures belong to the builder.
	if st != StructureRoad && st != StructureContainer && st != StructureWall {
		e.User = user
	}

	if st == StructureRampart {
		e.HitsMax = rampartHitsMax(e, room.FindController())
	}
	if st == StructureRoad { // creeps/build.js: ROAD_HITS ×5 on swamp, ×150 on a wall
		ratio := roadTerrainRatio(room, e.X, e.Y)
		e.Hits *= ratio
		e.HitsMax *= ratio
	}
	initializeBuiltStructure(w, room, e)
	return e
}

func initializeBuiltStructure(w *World, room *Room, e *Entity) {
	switch e.Type {
	case StructureSpawn:
		e.Name = w.nextEntityID("Spawn")
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacityResource = map[string]int{ResourceEnergy: SpawnEnergyCapacity}
	case StructureExtension:
		rcl := 2
		if ctrl := room.FindController(); ctrl != nil && ctrl.Level > 0 {
			rcl = ctrl.Level
		}
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacityResource = map[string]int{ResourceEnergy: ExtensionEnergyCapacity[rcl]}
	case StructureTower:
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacityResource = map[string]int{ResourceEnergy: TowerCapacity}
	case StructureLink:
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacityResource = map[string]int{ResourceEnergy: LinkCapacity}
	case StructureStorage:
		e.Store = make(map[string]int)
		e.StoreCapacity = StorageCapacity
	case StructureTerminal:
		e.Store = make(map[string]int)
		e.StoreCapacity = TerminalCapacity
	case StructureLab:
		e.Store = map[string]int{ResourceEnergy: 0}
		e.syncLabStore()
	case StructureFactory:
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacity = FactoryCapacity
	case StructurePowerSpawn:
		e.Store = map[string]int{ResourceEnergy: 0}
		e.StoreCapacityResource = map[string]int{ResourceEnergy: PowerSpawnEnergyCapacity, ResourcePower: PowerSpawnPowerCapacity}
	case StructureContainer:
		e.Store = make(map[string]int)
		e.StoreCapacity = ContainerCapacity
		e.NextDecayTime = w.GameTime + ContainerDecayTimeOwn
	case StructureRoad:
		e.NextDecayTime = w.GameTime + RoadDecayTime
	case StructureRampart:
		e.NextDecayTime = w.GameTime + RampartDecayTime
	}
}
