package engine

const (
	RoadDecayAmount       = 100
	RoadDecayTime         = 1000
	ContainerDecay        = 5000
	ContainerDecayTime    = 100
	ContainerDecayTimeOwn = 500
	RampartDecayAmount    = 300
	RampartDecayTime      = 100
	TombstoneDecayPerPart = 5
)

func spawnTombstone(w *World, room *Room, creep *Entity) {
	storeCopy := make(map[string]int, len(creep.Store))
	for k, v := range creep.Store {
		if v > 0 {
			storeCopy[k] = v
		}
	}
	decayTicks := int64(len(creep.Body) * TombstoneDecayPerPart)
	if decayTicks < 5 {
		decayTicks = 5
	}
	id := w.nextEntityID("tomb")
	room.Entities[id] = &Entity{
		ID:        id,
		Type:      TypeTombstone,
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
