package engine

import (
	"fmt"
	"sort"
)

const (
	CREEP_LIFE_TIME       = 1500
	CREEP_CLAIM_LIFE_TIME = 600
	CREEP_SPAWN_TIME      = 3
	SPAWN_ENERGY_START    = 300
	SPAWN_ENERGY_CAPACITY = 300
)

// SpawningInfo holds active spawning state on a StructureSpawn.
type SpawningInfo struct {
	Name       string
	NeedTime   int
	SpawnTime  int64
	CreepID    string
	Directions []int
}

// EnergyAvailable returns total energy across all spawns and extensions owned by user in this room.
func (r *Room) EnergyAvailable(user string) int {
	total := 0
	for _, e := range r.Entities {
		if e.User == user && (e.Type == STRUCTURE_SPAWN || e.Type == STRUCTURE_EXTENSION) {
			total += e.UsedCapacity(RESOURCE_ENERGY)
		}
	}
	return total
}

// EnergyCapacityAvailable returns total energy capacity across all spawns and extensions owned by user.
func (r *Room) EnergyCapacityAvailable(user string) int {
	total := 0
	for _, e := range r.Entities {
		if e.User == user && (e.Type == STRUCTURE_SPAWN || e.Type == STRUCTURE_EXTENSION) {
			total += e.Capacity(RESOURCE_ENERGY)
		}
	}
	return total
}

func processSpawns(w *World, roomNames []string, spawnIntents []Intent) {
	// Start newly queued spawns.
	for _, in := range spawnIntents {
		spawn := w.getEntityLocked(in.ActorID)
		if spawn == nil || spawn.Type != STRUCTURE_SPAWN || spawn.User != in.UserID || spawn.SpawningInfo != nil {
			continue
		}
		room := w.Rooms[spawn.Room]
		if room == nil {
			continue
		}
		cost := BodyCost(in.Body)
		if cost <= 0 || room.EnergyAvailable(in.UserID) < cost {
			continue
		}

		// Deduct energy from the spawning spawn first, then other owned spawns and extensions sorted by ID.
		rem := cost
		rem -= spawn.SubStore(RESOURCE_ENERGY, rem)
		if rem > 0 {
			var srcIDs []string
			for id, e := range room.Entities {
				if id != spawn.ID && (e.Type == STRUCTURE_EXTENSION || e.Type == STRUCTURE_SPAWN) && e.User == in.UserID && e.UsedCapacity(RESOURCE_ENERGY) > 0 {
					srcIDs = append(srcIDs, id)
				}
			}
			sort.Strings(srcIDs)
			for _, id := range srcIDs {
				if rem <= 0 {
					break
				}
				rem -= room.Entities[id].SubStore(RESOURCE_ENERGY, rem)
			}
		}
		if rem > 0 {
			// Should not happen since EnergyAvailable was checked, but never allow unpaid spawns.
			continue
		}

		// Build creep body & entity (initially spawning at spawn's coordinates).
		body := make([]BodyPart, len(in.Body))
		carryParts := 0
		for i, pt := range in.Body {
			body[i] = BodyPart{Type: pt, Hits: 100}
			if pt == CARRY {
				carryParts++
			}
		}
		creepID := w.nextEntityID("creep")
		creep := &Entity{
			ID:            creepID,
			Type:          TYPE_CREEP,
			Room:          room.Name,
			X:             spawn.X,
			Y:             spawn.Y,
			User:          in.UserID,
			Name:          in.CreepName,
			Hits:          len(body) * 100,
			HitsMax:       len(body) * 100,
			Body:          body,
			Store:         make(map[string]int),
			StoreCapacity: carryParts * CARRY_CAPACITY,
			Spawning:      true,
		}
		room.Entities[creepID] = creep

		needTime := len(body) * CREEP_SPAWN_TIME
		spawn.SpawningInfo = &SpawningInfo{
			Name:       in.CreepName,
			NeedTime:   needTime,
			SpawnTime:  w.GameTime + int64(needTime),
			CreepID:    creepID,
			Directions: in.Directions,
		}
	}

	// Complete any spawns whose timer has elapsed.
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		var spawnIDs []string
		for id, e := range room.Entities {
			if e.Type == STRUCTURE_SPAWN && e.SpawningInfo != nil {
				spawnIDs = append(spawnIDs, id)
			}
		}
		sort.Strings(spawnIDs)

		for _, sid := range spawnIDs {
			spawn := room.Entities[sid]
			info := spawn.SpawningInfo
			if w.GameTime < info.SpawnTime {
				continue
			}
			creep := room.Entities[info.CreepID]
			if creep == nil {
				spawn.SpawningInfo = nil
				continue
			}

			var dirs []int
			for _, d := range info.Directions {
				if d >= TOP && d <= TOP_LEFT {
					dirs = append(dirs, d)
				}
			}
			if len(dirs) == 0 {
				dirs = []int{TOP, TOP_RIGHT, RIGHT, BOTTOM_RIGHT, BOTTOM, BOTTOM_LEFT, LEFT, TOP_LEFT}
			}
			placed := false
			for _, d := range dirs {
				if d < TOP || d > TOP_LEFT {
					continue
				}
				nx, ny := spawn.X+DirDX[d], spawn.Y+DirDY[d]
				if room.IsWalkableFor(nx, ny, creep.User, false) {
					creep.X = nx
					creep.Y = ny
					creep.Spawning = false
					ttl := int64(CREEP_LIFE_TIME)
					if creep.CountActiveParts(CLAIM) > 0 {
						ttl = int64(CREEP_CLAIM_LIFE_TIME)
					}
					creep.AgeTime = w.GameTime + ttl
					spawn.SpawningInfo = nil
					w.recordEventLocked(room.Name, "spawn", fmt.Sprintf("Spawned: %s", creep.Name))
					placed = true
					break
				}
			}
			if !placed {
				// Delay completion by 1 tick if all adjacent tiles are occupied.
				info.SpawnTime = w.GameTime + 1
			}
		}
	}
}
