package engine

import "math"

// Power spawns and Global Power Level (power-spawns/process-power.js, game/structures.js,
// game/game.js): a power spawn turns power and energy into the player's power total, which sets
// their GPL.

const StructurePowerSpawn = "powerSpawn"

const (
	PowerSpawnHits           = 5000
	PowerSpawnEnergyCapacity = 5000
	PowerSpawnPowerCapacity  = 100
	PowerSpawnEnergyRatio    = 50
	PowerLevelMultiply       = 1000
	PowerLevelPow            = 2
)

// ProcessPowerRequest is StructurePowerSpawn.processPower().
type ProcessPowerRequest struct{ SpawnID string }

// QueueProcessPower validates processPower as game/structures.js does and queues it. A second
// call on a power spawn this tick is the same intent, as intents.set makes it.
func (w *World) QueueProcessPower(user string, r ProcessPowerRequest) int {
	return w.queueActor(user, r.SpawnID, false, r.validate, func(p *pendingRequests) {
		for _, id := range p.processPowers {
			if id == r.SpawnID {
				return
			}
		}
		p.processPowers = append(p.processPowers, r.SpawnID)
	})
}

func (r ProcessPowerRequest) validate(v actorContext) int {
	if v.actor.Type != StructurePowerSpawn {
		return ErrInvalidTarget
	}
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	return processPowerStoreCode(v.actor)
}

// processPowerStoreCode is processPower's store check: 1 power and POWER_SPAWN_ENERGY_RATIO
// energy. PWR_OPERATE_POWER, which raises the amount, is not modelled yet.
func processPowerStoreCode(s *Entity) int {
	if s.Store[ResourcePower] < 1 || s.Store[ResourceEnergy] < PowerSpawnEnergyRatio {
		return ErrNotEnoughResources
	}
	return OK
}

// processPowerSpawns runs power-spawns/process-power.js for each queued power spawn, checking
// again against the store as it now is.
func processPowerSpawns(w *World, ids []string) {
	for _, id := range ids {
		s := w.getEntityLocked(id)
		if s == nil || s.Type != StructurePowerSpawn {
			continue
		}
		room := w.Rooms[s.Room]
		if room == nil || !structureActive(room, s) || processPowerStoreCode(s) != OK {
			continue
		}
		s.SubStore(ResourcePower, 1)
		s.SubStore(ResourceEnergy, PowerSpawnEnergyRatio)
		if w.UserPower == nil {
			w.UserPower = make(map[string]int)
		}
		w.UserPower[s.User]++
		addCount(&s.Made, ResourcePower, 1)
		if o := w.output[s.User]; o != nil {
			o.PowerProcessed++
		}
		s.SetAction("processPower", s.X, s.Y)
	}
}

// UserGPLInfoLocked is game.js's Game.gpl for userID: the level its power total reaches, the
// power past that level, and the power from that level to the next.
func (w *World) UserGPLInfoLocked(userID string) (level, progress, progressTotal int) {
	return GPLInfo(w.UserPower[userID])
}

// GPLInfo is Game.gpl for a power total: level floor((power/1000)^(1/2)), progress past
// 1000×level², and 1000×(level+1)² less that for the next.
func GPLInfo(power int) (level, progress, progressTotal int) {
	power = max(power, 0)
	level = int(math.Floor(math.Pow(float64(power)/PowerLevelMultiply, 1.0/PowerLevelPow)))
	base := int(math.Pow(float64(level), PowerLevelPow)) * PowerLevelMultiply
	return level, power - base, (level+1)*(level+1)*PowerLevelMultiply - base
}
