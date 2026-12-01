package engine

import "sort"

// CoreCreateCreepRequest is invader-core/create-creep.js: a core of a level that can spawn
// starts a creep of up to MAX_CREEP_SIZE parts (with optional per-part boosts) on its own
// tile, which lives until the stronghold collapses.
type CoreCreateCreepRequest struct {
	CoreID string
	Name   string
	Body   []string
	Boosts []string
}

func (r CoreCreateCreepRequest) coreKey() coreActionKey {
	return coreActionKey{r.CoreID, coreCreateCreep}
}

func (r CoreCreateCreepRequest) applyCore(w *World, room *Room, core *Entity) {
	perPart := InvaderCoreCreepSpawnTime[core.Level]
	if core.SpawningInfo != nil || perPart == 0 {
		return
	}
	parts := r.Body[:min(len(r.Body), MaxCreepSize)]
	var body []BodyPart
	for i, p := range parts {
		if _, ok := BodyPartCost[p]; !ok {
			continue
		}
		bp := BodyPart{Type: p, Hits: 100}
		if i < len(r.Boosts) && ValidBoost(p, r.Boosts[i]) {
			bp.Boost = r.Boosts[i]
		}
		body = append(body, bp)
	}
	id := w.nextEntityID("creep")
	room.Entities[id] = &Entity{
		ID: id, Type: TypeCreep, Room: room.Name, X: core.X, Y: core.Y, User: core.User, Name: r.Name,
		Body: body, Hits: len(body) * 100, HitsMax: len(body) * 100,
		Store: map[string]int{ResourceEnergy: 0}, StoreCapacity: bodyPower(body, PartCarry, "capacity", CarryCapacity),
		Spawning: true, AgeTime: core.DecayTime, StrongholdID: core.StrongholdID,
	}
	// As startSpawn: SpawnTime is the reference's gameTime + needTime.
	need := perPart * len(body)
	core.SpawningInfo = &SpawningInfo{Name: r.Name, NeedTime: need, SpawnTime: w.GameTime - 1 + int64(need), CreepID: id}
}

// completeCoreSpawns is the spawning half of invader-core/tick.js: a core's creep comes out
// as a spawn's does (_born-creep.js), or tries again next tick. Its ageTime stays the
// stronghold's collapse.
func completeCoreSpawns(w *World, roomNames []string) {
	for _, name := range roomNames {
		room := w.Rooms[name]
		var ids []string
		for id, e := range room.Entities {
			if e.Type == StructureInvaderCore && e.SpawningInfo != nil {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			core := room.Entities[id]
			info := core.SpawningInfo
			if w.GameTime < info.SpawnTime {
				continue
			}
			creep := room.Entities[info.CreepID]
			if creep == nil {
				core.SpawningInfo = nil
				continue
			}
			if !bornCreep(w, room, core, creep) {
				info.SpawnTime = w.GameTime
				continue
			}
			creep.Spawning = false
			core.SpawningInfo = nil
		}
	}
}
