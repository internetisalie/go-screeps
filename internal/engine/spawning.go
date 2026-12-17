package engine

import (
	"fmt"
	"slices"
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

// EnergyAvailable returns total energy across the spawns and extensions owned by user in this
// room that are not off (game.js).
func (r *Room) EnergyAvailable(user string) int {
	total := 0
	for _, e := range r.Entities {
		if e.User == user && !e.Off && (e.Type == StructureSpawn || e.Type == StructureExtension) {
			total += e.UsedCapacity(ResourceEnergy)
		}
	}
	return total
}

// EnergyCapacityAvailable returns total energy capacity across the user's spawns and extensions
// that are not off.
func (r *Room) EnergyCapacityAvailable(user string) int {
	total := 0
	for _, e := range r.Entities {
		if e.User == user && !e.Off && (e.Type == StructureSpawn || e.Type == StructureExtension) {
			total += e.Capacity(ResourceEnergy)
		}
	}
	return total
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

// nearestEnergySources returns the spawn owner's spawns then extensions in room, each group
// ordered by Chebyshev distance from spawn (ties by ID): the default charge order.
func nearestEnergySources(spawn *Entity, room *Room) []*Entity {
	var spawns, exts []*Entity
	for _, e := range room.Entities {
		if e.User != spawn.User || e.Off {
			continue
		}
		switch e.Type {
		case StructureSpawn:
			spawns = append(spawns, e)
		case StructureExtension:
			exts = append(exts, e)
		}
	}
	byDistance := func(list []*Entity) {
		sort.Slice(list, func(i, j int) bool {
			di := ChebyshevDist(list[i].X, list[i].Y, spawn.X, spawn.Y)
			dj := ChebyshevDist(list[j].X, list[j].Y, spawn.X, spawn.Y)
			if di != dj {
				return di < dj
			}
			return list[i].ID < list[j].ID
		})
	}
	byDistance(spawns)
	byDistance(exts)
	return append(spawns, exts...)
}

// listedEnergySources returns the distinct entries of energyStructures that are spawns or
// extensions in room owned by the spawn's owner, in the listed order.
func listedEnergySources(spawn *Entity, room *Room, energyStructures []string) []*Entity {
	var sources []*Entity
	seen := make(map[string]bool, len(energyStructures))
	for _, id := range energyStructures {
		e := room.Entities[id]
		if e == nil || seen[id] || e.User != spawn.User || e.Off || (e.Type != StructureSpawn && e.Type != StructureExtension) {
			continue
		}
		seen[id] = true
		sources = append(sources, e)
	}
	return sources
}

// chargeEnergy follows spawns/_charge-energy.js. With no energyStructures list it takes the
// owner's spawns nearest the spawning spawn first (itself included), then the extensions
// nearest it. With a list it takes the owner's spawns and extensions in the listed order.
// Nothing is taken unless the whole cost is there.
func chargeEnergy(spawn *Entity, room *Room, cost int, energyStructures []string) bool {
	var sources []*Entity
	if energyStructures == nil {
		sources = nearestEnergySources(spawn, room)
	} else {
		sources = listedEnergySources(spawn, room, energyStructures)
	}
	total := 0
	for _, e := range sources {
		total += e.UsedCapacity(ResourceEnergy)
	}
	if total < cost {
		return false
	}
	for _, e := range sources {
		if cost <= 0 {
			break
		}
		cost -= e.SubStore(ResourceEnergy, cost)
	}
	return true
}

func startSpawn(w *World, userID string, in SpawnCreepRequest) {
	spawn := w.getEntityLocked(in.ActorID)
	if spawn == nil || spawn.Type != StructureSpawn || spawn.User != userID || spawn.SpawningInfo != nil {
		return
	}
	room := w.Rooms[spawn.Room]
	if room == nil || !structureActive(room, spawn) {
		return
	}
	cost := BodyCost(in.Body)
	if cost <= 0 || !chargeEnergy(spawn, room, cost, in.EnergyStructures) {
		return
	}
	w.noteSpent(userID, cost)
	w.noteFlow(room.Name, FlowSpawn, ResourceEnergy, endOf(spawn), endOf(spawn), cost)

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
		Directions: UniqueDirections(in.Directions),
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

	if !bornCreep(w, room, spawn, creep) {
		// Every allowed tile is blocked: retry next tick (tick.js: spawnTime = 1+gameTime).
		info.SpawnTime = w.GameTime
		return
	}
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
}

// bornCreep follows spawns/_born-creep.js. The newborn takes the first allowed direction
// whose tile holds no obstacle, obstacle-type site or creep, and is not wall terrain without
// a road. If none is free and one of them holds a hostile creep, that creep is killed and the
// newborn takes its tile (spawn-stomp), unless a direction the bot left out is open. Spawns
// complete after movement, so creeps are already on the tiles they moved to.
func bornCreep(w *World, room *Room, spawn, creep *Entity) bool {
	all := []int{Top, TopRight, Right, BottomRight, Bottom, BottomLeft, Left, TopLeft}
	dirs := all
	if len(spawn.SpawningInfo.Directions) > 0 {
		dirs = spawn.SpawningInfo.Directions
	}
	var hostile *Entity
	for _, d := range dirs {
		x, y := spawn.X+DirDX[d], spawn.Y+DirDY[d]
		if !bornTileBlocked(room, x, y, true) {
			creep.X, creep.Y = x, y
			return true
		}
		if hostile == nil {
			for _, e := range room.Entities {
				if e.Type == TypeCreep && e.X == x && e.Y == y && e.User != spawn.User {
					hostile = e
					break
				}
			}
		}
	}
	if hostile == nil {
		return false
	}
	for _, d := range all {
		if slices.Contains(dirs, d) {
			continue
		}
		if !bornTileBlocked(room, spawn.X+DirDX[d], spawn.Y+DirDY[d], false) {
			return false
		}
	}
	w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed", w.userNameLocked(hostile.User), hostile.Name), hostile)
	spawnTombstone(w, room, hostile, CreepCorpseRate)
	delete(room.Entities, hostile.ID)
	creep.X, creep.Y = hostile.X, hostile.Y
	return true
}

// bornTileBlocked reports whether a newborn cannot appear on the tile. roadOverWall is false
// for the spawn-stomp check of the unchosen directions, which ignores roads on walls.
func bornTileBlocked(room *Room, x, y int, roadOverWall bool) bool {
	if !InBounds(x, y) {
		return true
	}
	road := false
	for _, e := range room.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		if IsObstacleType(e.Type) || (e.Type == TypeConstructionSite && IsObstacleType(e.StructureType)) {
			return true
		}
		if e.Type == StructureRoad {
			road = true
		}
	}
	return room.TerrainAt(x, y) == TerrainMaskWall && (!roadOverWall || !road)
}
