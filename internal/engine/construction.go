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
	StructureSpawn:     {0: 0, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 2, 8: 3},
	StructureExtension: {0: 0, 1: 0, 2: 5, 3: 10, 4: 20, 5: 30, 6: 40, 7: 50, 8: 60},
	StructureLink:      {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 2, 6: 3, 7: 4, 8: 6},
	StructureRoad:      {0: 2500, 1: 2500, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureWall:      {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureRampart:   {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	StructureStorage:   {0: 0, 1: 0, 2: 0, 3: 0, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1},
	StructureTower:     {0: 0, 1: 0, 2: 0, 3: 1, 4: 1, 5: 2, 6: 2, 7: 3, 8: 6},
	StructureContainer: {0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5},
	StructureExtractor: {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 1, 8: 1},
}

// ConstructionCost maps structure type to energy required to construct it.
var ConstructionCost = map[string]int{
	StructureSpawn:     15000,
	StructureExtension: 3000,
	StructureRoad:      300,
	StructureWall:      1,
	StructureRampart:   1,
	StructureLink:      5000,
	StructureStorage:   30000,
	StructureTower:     5000,
	StructureContainer: 5000,
	StructureExtractor: 5000,
}

// StructureHits maps structure type to initial hits when constructed.
var StructureHits = map[string]int{
	StructureSpawn:     5000,
	StructureExtension: 1000,
	StructureRoad:      5000,
	StructureWall:      1,
	StructureRampart:   1,
	StructureLink:      1000,
	StructureStorage:   10000,
	StructureTower:     3000,
	StructureContainer: 250000,
	StructureExtractor: 500,
}

// StructureHitsMax maps structure type to maximum hits.
var StructureHitsMax = map[string]int{
	StructureSpawn:     5000,
	StructureExtension: 1000,
	StructureRoad:      5000,
	StructureWall:      300000000,
	StructureRampart:   300000000,
	StructureLink:      1000,
	StructureStorage:   10000,
	StructureTower:     3000,
	StructureContainer: 250000,
	StructureExtractor: 500,
}

func completeConstructionSite(w *World, room *Room, site *Entity) {
	if o := w.output[site.User]; o != nil {
		o.StructuresCompleted++
	}
	delete(room.Entities, site.ID)

	st := site.StructureType
	if st == StructureSpawn || st == StructureTower || st == StructureStorage || st == StructureLink {
		w.recordEventLocked(room.Name, "build", fmt.Sprintf("%s built %s", w.userNameLocked(site.User), st), site)
	}
	id := w.nextEntityID(st)
	e := &Entity{
		ID:      id,
		Type:    st,
		Room:    room.Name,
		X:       site.X,
		Y:       site.Y,
		Hits:    StructureHits[st],
		HitsMax: StructureHitsMax[st],
	}

	// Roads, containers, and walls are neutral; other structures belong to the builder.
	if st != StructureRoad && st != StructureContainer && st != StructureWall {
		e.User = site.User
	}

	initializeBuiltStructure(w, room, e)

	room.Entities[id] = e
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
