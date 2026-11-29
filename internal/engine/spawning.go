package engine

import (
	"fmt"
	"sort"
)

const (
	CreepLifeTime       = 1500
	CreepClaimLifeTime  = 600
	CreepSpawnTime      = 3
	SpawnEnergyStart    = 300
	SpawnEnergyCapacity = 300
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
		if e.User == user && (e.Type == StructureSpawn || e.Type == StructureExtension) {
			total += e.UsedCapacity(ResourceEnergy)
		}
	}
	return total
}

// EnergyCapacityAvailable returns total energy capacity across all spawns and extensions owned by user.
func (r *Room) EnergyCapacityAvailable(user string) int {
	total := 0
	for _, e := range r.Entities {
		if e.User == user && (e.Type == StructureSpawn || e.Type == StructureExtension) {
			total += e.Capacity(ResourceEnergy)
		}
	}
	return total
}

// startSpawns applies the tick's spawnCreep intents.
func startSpawns(w *World, spawnIntents []authorized[SpawnCreepRequest]) {
	for _, in := range spawnIntents {
		startSpawn(w, in.userID, in.request)
	}
}

// completeSpawns finishes every spawn whose timer has elapsed (spawns/tick.js).
func completeSpawns(w *World, roomNames []string) {
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		var spawnIDs []string
		for id, e := range room.Entities {
			if e.Type == StructureSpawn && e.SpawningInfo != nil {
				spawnIDs = append(spawnIDs, id)
			}
		}
		sort.Strings(spawnIDs)

		for _, sid := range spawnIDs {
			completeSpawn(w, room, room.Entities[sid])
		}
	}
}

func paySpawnCost(spawn *Entity, room *Room, userID string, cost int) bool {
	// Deduct energy from the spawning spawn first, then other owned spawns and extensions sorted by ID.
	rem := cost
	rem -= spawn.SubStore(ResourceEnergy, rem)
	if rem > 0 {
		var srcIDs []string
		for id, e := range room.Entities {
			if id != spawn.ID && (e.Type == StructureExtension || e.Type == StructureSpawn) && e.User == userID && e.UsedCapacity(ResourceEnergy) > 0 {
				srcIDs = append(srcIDs, id)
			}
		}
		sort.Strings(srcIDs)
		for _, id := range srcIDs {
			if rem <= 0 {
				break
			}
			rem -= room.Entities[id].SubStore(ResourceEnergy, rem)
		}
	}
	if rem > 0 {
		// Should not happen since EnergyAvailable was checked, but never allow unpaid spawns.
		return false
	}
	return true
}

func startSpawn(w *World, userID string, in SpawnCreepRequest) {
	spawn := w.getEntityLocked(in.ActorID)
	if spawn == nil || spawn.Type != StructureSpawn || spawn.User != userID || spawn.SpawningInfo != nil {
		return
	}
	room := w.Rooms[spawn.Room]
	if room == nil {
		return
	}
	cost := BodyCost(in.Body)
	if cost <= 0 || room.EnergyAvailable(userID) < cost {
		return
	}

	if !paySpawnCost(spawn, room, userID, cost) {
		return
	}

	// Build creep body & entity (initially spawning at spawn's coordinates).
	body := make([]BodyPart, len(in.Body))
	carryParts := 0
	for i, pt := range in.Body {
		body[i] = BodyPart{Type: pt, Hits: 100}
		if pt == PartCarry {
			carryParts++
		}
	}
	creepID := w.nextEntityID("creep")
	creep := &Entity{
		ID:            creepID,
		Type:          TypeCreep,
		Room:          room.Name,
		X:             spawn.X,
		Y:             spawn.Y,
		User:          userID,
		Name:          in.CreepName,
		Hits:          len(body) * 100,
		HitsMax:       len(body) * 100,
		Body:          body,
		Store:         make(map[string]int),
		StoreCapacity: carryParts * CarryCapacity,
		Spawning:      true,
	}
	room.Entities[creepID] = creep

	// SpawnTime holds the reference's absolute tick (create-creep.js: gameTime + needTime).
	// Go processes the turn at GameTime+1, so the reference's gameTime is GameTime-1 and its
	// "gameTime >= spawnTime-1" completion test becomes "GameTime >= SpawnTime" here: issued
	// at Game.time T, the creep is out at T+needTime.
	needTime := len(body) * CreepSpawnTime
	spawn.SpawningInfo = &SpawningInfo{
		Name:       in.CreepName,
		NeedTime:   needTime,
		SpawnTime:  w.GameTime - 1 + int64(needTime),
		CreepID:    creepID,
		Directions: in.Directions,
	}
}

func completeSpawn(w *World, room *Room, spawn *Entity) {
	info := spawn.SpawningInfo
	if w.GameTime < info.SpawnTime {
		return
	}
	creep := room.Entities[info.CreepID]
	if creep == nil {
		spawn.SpawningInfo = nil
		return
	}

	var dirs []int
	for _, d := range info.Directions {
		if d >= Top && d <= TopLeft {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		dirs = []int{Top, TopRight, Right, BottomRight, Bottom, BottomLeft, Left, TopLeft}
	}
	placed := false
	for _, d := range dirs {
		if d < Top || d > TopLeft {
			continue
		}
		nx, ny := spawn.X+DirDX[d], spawn.Y+DirDY[d]
		if room.IsWalkableFor(nx, ny, creep.User, false) {
			creep.X = nx
			creep.Y = ny
			creep.Spawning = false
			if o := w.output[creep.User]; o != nil {
				o.CreepsSpawned++
			}
			ttl := int64(CreepLifeTime)
			if creep.CountActiveParts(PartClaim) > 0 {
				ttl = int64(CreepClaimLifeTime)
			}
			creep.AgeTime = w.GameTime + ttl
			spawn.SpawningInfo = nil
			w.recordEventLocked(room.Name, "spawn", fmt.Sprintf("Spawned: %s", creep.Name), creep)
			placed = true
			break
		}
	}
	if !placed {
		// Every adjacent tile is occupied: retry next tick (tick.js: spawnTime = 1+gameTime).
		info.SpawnTime = w.GameTime
	}
}
