package engine

import "sort"

const (
	RoadDecayAmount       = 100
	RoadDecayTime         = 1000
	RoadWearout           = 1 // ROAD_WEAROUT: decay ticks a road loses per body part per step
	ContainerDecay        = 5000
	ContainerDecayTime    = 100
	ContainerDecayTimeOwn = 500
	RampartDecayAmount    = 300
	RampartDecayTime      = 100
	TombstoneDecayPerPart = 5
)

// A road's construction cost, hits and decay are multiplied on swamp and on a wall (a tunnel).
const (
	ConstructionCostRoadSwampRatio = 5
	ConstructionCostRoadWallRatio  = 150
)

const (
	CreepCorpseRate    = 0.2
	CreepPartMaxEnergy = 125
)

// spawnTombstone follows creeps/_die.js. The body returns dropRate of its cost
// (CREEP_CORPSE_RATE, or 1.0 for recycleCreep), scaled by the life left (at most
// CREEP_PART_MAX_ENERGY a part). That energy, then the cargo, goes into a container on the
// tile while it has room; the rest is left in the tombstone.
func spawnTombstone(w *World, room *Room, creep *Entity, dropRate float64) {
	var container *Entity
	for _, e := range room.Entities {
		if e.Type == StructureContainer && e.X == creep.X && e.Y == creep.Y && e.Hits > 0 {
			container = e
			break
		}
	}
	store := make(map[string]int, len(creep.Store)+1)
	keep := func(res string, amount int) {
		if container != nil {
			amount -= container.AddStore(res, amount)
		}
		if amount > 0 {
			store[res] += amount
		}
	}
	if body := corpseEnergy(w, creep, dropRate); body > 0 {
		keep(ResourceEnergy, body)
	}
	for _, res := range sortedStoreKeys(creep.Store) {
		if amount := creep.Store[res]; amount > 0 {
			keep(res, amount)
		}
	}
	decayTicks := max(int64(len(creep.Body)*TombstoneDecayPerPart), 5)
	id := w.nextEntityID("tomb")
	room.Entities[id] = &Entity{
		ID:        id,
		Type:      TypeTombstone,
		Room:      room.Name,
		X:         creep.X,
		Y:         creep.Y,
		User:      creep.User,
		CreepID:   creep.ID,
		CreepName: creep.Name,
		DeathTime: w.GameTime,
		DecayTime: w.GameTime + decayTicks,
		Store:     store,
	}
}

// corpseEnergy is the body energy _die.js returns. ticksToLive is the value the creep's
// owner saw this turn (Go processes the turn at GameTime+1).
func corpseEnergy(w *World, creep *Entity, dropRate float64) int {
	if creep.AgeTime <= 0 {
		return 0
	}
	lifeTime := float64(CreepLifeTime)
	if hasPart(creep, PartClaim) {
		lifeTime = CreepClaimLifeTime
	}
	lifeRate := dropRate * float64(creep.AgeTime-(w.GameTime-1)) / lifeTime
	total := 0.0
	for _, p := range creep.Body {
		total += min(CreepPartMaxEnergy, float64(BodyPartCost[p.Type])*lifeRate)
	}
	return max(int(total), 0)
}

func hasPart(e *Entity, part string) bool {
	for _, p := range e.Body {
		if p.Type == part {
			return true
		}
	}
	return false
}

// sortedStoreKeys lists a store's resources, energy first, for deterministic transfers.
func sortedStoreKeys(store map[string]int) []string {
	keys := make([]string, 0, len(store))
	for res := range store {
		if res != ResourceEnergy {
			keys = append(keys, res)
		}
	}
	sort.Strings(keys)
	if _, ok := store[ResourceEnergy]; ok {
		keys = append([]string{ResourceEnergy}, keys...)
	}
	return keys
}
