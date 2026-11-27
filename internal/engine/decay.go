package engine

const (
	ROAD_DECAY_AMOUNT        = 100
	ROAD_DECAY_TIME          = 1000
	CONTAINER_DECAY          = 5000
	CONTAINER_DECAY_TIME     = 100
	CONTAINER_DECAY_TIME_OWN = 500
	RAMPART_DECAY_AMOUNT     = 300
	RAMPART_DECAY_TIME       = 100
	TOMBSTONE_DECAY_PER_PART = 5
)

func spawnTombstone(w *World, room *Room, creep *Entity) {
	storeCopy := make(map[string]int, len(creep.Store))
	for k, v := range creep.Store {
		if v > 0 {
			storeCopy[k] = v
		}
	}
	decayTicks := int64(len(creep.Body) * TOMBSTONE_DECAY_PER_PART)
	if decayTicks < 5 {
		decayTicks = 5
	}
	id := w.nextEntityID("tomb")
	room.Entities[id] = &Entity{
		ID:        id,
		Type:      TYPE_TOMBSTONE,
		Room:      room.Name,
		X:         creep.X,
		Y:         creep.Y,
		CreepID:   creep.ID,
		CreepName: creep.Name,
		DeathTime: w.GameTime,
		DecayTime: w.GameTime + decayTicks,
		Store:     storeCopy,
	}
}
