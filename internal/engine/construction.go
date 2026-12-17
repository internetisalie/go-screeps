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

func completeConstructionSite(w *World, room *Room, site *Entity) {
	if o := w.output[site.User]; o != nil {
		o.StructuresCompleted++
	}
	delete(room.Entities, site.ID)

	st := site.StructureType
	if StructureKinds[st].Announced {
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

// initializeBuiltStructure gives e, just built, its type's store and first decay, a spawn its
// name.
func initializeBuiltStructure(w *World, room *Room, e *Entity) {
	kind := StructureKinds[e.Type]
	kind.setUpStore(e)
	if kind.Decay > 0 {
		e.NextDecayTime = w.GameTime + kind.Decay
	}
	switch e.Type {
	case StructureSpawn:
		e.Name = w.nextEntityID("Spawn")
	case StructureExtension:
		if ctrl := room.FindController(); ctrl != nil && ctrl.Level > 0 {
			e.StoreCapacityResource[ResourceEnergy] = ExtensionEnergyCapacity[ctrl.Level]
		}
	case StructureLab:
		e.syncLabStore()
	}
}
