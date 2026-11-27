package engine

import "fmt"

const (
	REPAIR_POWER              = 100
	DISMANTLE_POWER           = 50
	BUILD_POWER               = 5
	REPAIR_COST               = 0.01
	DISMANTLE_COST            = 0.005
	CONSTRUCTION_SITE_MAX_NUM = 100
)

// CONTROLLER_STRUCTURES maps structure type -> RCL -> maximum allowed count.
var CONTROLLER_STRUCTURES = map[string]map[int]int{
	STRUCTURE_SPAWN:     {0: 0, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 2, 8: 3},
	STRUCTURE_EXTENSION: {0: 0, 1: 0, 2: 5, 3: 10, 4: 20, 5: 30, 6: 40, 7: 50, 8: 60},
	STRUCTURE_LINK:      {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 2, 6: 3, 7: 4, 8: 6},
	STRUCTURE_ROAD:      {0: 2500, 1: 2500, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	STRUCTURE_WALL:      {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	STRUCTURE_RAMPART:   {0: 0, 1: 0, 2: 2500, 3: 2500, 4: 2500, 5: 2500, 6: 2500, 7: 2500, 8: 2500},
	STRUCTURE_STORAGE:   {0: 0, 1: 0, 2: 0, 3: 0, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1},
	STRUCTURE_TOWER:     {0: 0, 1: 0, 2: 0, 3: 1, 4: 1, 5: 2, 6: 2, 7: 3, 8: 6},
	STRUCTURE_CONTAINER: {0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5},
	STRUCTURE_EXTRACTOR: {0: 0, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 1, 8: 1},
}

// CONSTRUCTION_COST maps structure type to energy required to construct it.
var CONSTRUCTION_COST = map[string]int{
	STRUCTURE_SPAWN:     15000,
	STRUCTURE_EXTENSION: 3000,
	STRUCTURE_ROAD:      300,
	STRUCTURE_WALL:      1,
	STRUCTURE_RAMPART:   1,
	STRUCTURE_LINK:      5000,
	STRUCTURE_STORAGE:   30000,
	STRUCTURE_TOWER:     5000,
	STRUCTURE_CONTAINER: 5000,
	STRUCTURE_EXTRACTOR: 5000,
}

// STRUCTURE_HITS maps structure type to initial hits when constructed.
var STRUCTURE_HITS = map[string]int{
	STRUCTURE_SPAWN:     5000,
	STRUCTURE_EXTENSION: 1000,
	STRUCTURE_ROAD:      5000,
	STRUCTURE_WALL:      1,
	STRUCTURE_RAMPART:   1,
	STRUCTURE_LINK:      1000,
	STRUCTURE_STORAGE:   10000,
	STRUCTURE_TOWER:     3000,
	STRUCTURE_CONTAINER: 250000,
	STRUCTURE_EXTRACTOR: 500,
}

// STRUCTURE_HITS_MAX maps structure type to maximum hits.
var STRUCTURE_HITS_MAX = map[string]int{
	STRUCTURE_SPAWN:     5000,
	STRUCTURE_EXTENSION: 1000,
	STRUCTURE_ROAD:      5000,
	STRUCTURE_WALL:      300000000,
	STRUCTURE_RAMPART:   300000000,
	STRUCTURE_LINK:      1000,
	STRUCTURE_STORAGE:   10000,
	STRUCTURE_TOWER:     3000,
	STRUCTURE_CONTAINER: 250000,
	STRUCTURE_EXTRACTOR: 500,
}

func completeConstructionSite(w *World, room *Room, site *Entity) {
	delete(room.Entities, site.ID)

	st := site.StructureType
	if st == STRUCTURE_SPAWN || st == STRUCTURE_TOWER || st == STRUCTURE_STORAGE || st == STRUCTURE_LINK {
		w.recordEventLocked(room.Name, "build", fmt.Sprintf("%s built %s", w.userNameLocked(site.User), st))
	}
	id := w.nextEntityID(st)
	e := &Entity{
		ID:      id,
		Type:    st,
		Room:    room.Name,
		X:       site.X,
		Y:       site.Y,
		Hits:    STRUCTURE_HITS[st],
		HitsMax: STRUCTURE_HITS_MAX[st],
	}

	// Roads, containers, and walls are neutral; other structures belong to the builder.
	if st != STRUCTURE_ROAD && st != STRUCTURE_CONTAINER && st != STRUCTURE_WALL {
		e.User = site.User
	}

	switch st {
	case STRUCTURE_SPAWN:
		e.Name = w.nextEntityID("Spawn")
		e.Store = map[string]int{RESOURCE_ENERGY: 0}
		e.StoreCapacityResource = map[string]int{RESOURCE_ENERGY: SPAWN_ENERGY_CAPACITY}
	case STRUCTURE_EXTENSION:
		rcl := 2
		if ctrl := room.FindController(); ctrl != nil && ctrl.Level > 0 {
			rcl = ctrl.Level
		}
		e.Store = map[string]int{RESOURCE_ENERGY: 0}
		e.StoreCapacityResource = map[string]int{RESOURCE_ENERGY: EXTENSION_ENERGY_CAPACITY[rcl]}
	case STRUCTURE_TOWER:
		e.Store = map[string]int{RESOURCE_ENERGY: 0}
		e.StoreCapacityResource = map[string]int{RESOURCE_ENERGY: TOWER_CAPACITY}
	case STRUCTURE_LINK:
		e.Store = map[string]int{RESOURCE_ENERGY: 0}
		e.StoreCapacityResource = map[string]int{RESOURCE_ENERGY: LINK_CAPACITY}
	case STRUCTURE_STORAGE:
		e.Store = make(map[string]int)
		e.StoreCapacity = STORAGE_CAPACITY
	case STRUCTURE_CONTAINER:
		e.Store = make(map[string]int)
		e.StoreCapacity = CONTAINER_CAPACITY
		e.NextDecayTime = w.GameTime + CONTAINER_DECAY_TIME_OWN
	case STRUCTURE_ROAD:
		e.NextDecayTime = w.GameTime + ROAD_DECAY_TIME
	case STRUCTURE_RAMPART:
		e.NextDecayTime = w.GameTime + RAMPART_DECAY_TIME
	}

	room.Entities[id] = e
}
