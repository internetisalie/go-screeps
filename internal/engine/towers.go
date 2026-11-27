package engine

const (
	TowerCapacity     = 1000
	TowerEnergyCost   = 10
	TowerPowerAttack  = 600
	TowerPowerHeal    = 400
	TowerPowerRepair  = 800
	TowerOptimalRange = 5
	TowerFalloffRange = 20
	TowerFalloff      = 0.75
)

// towerEffectPower computes Screeps tower falloff power based on Chebyshev distance.
func towerEffectPower(basePower, dist int) int {
	if dist <= TowerOptimalRange {
		return basePower
	}
	if dist >= TowerFalloffRange {
		return int(float64(basePower) * (1.0 - TowerFalloff))
	}
	ratio := float64(dist-TowerOptimalRange) / float64(TowerFalloffRange-TowerOptimalRange)
	return int(float64(basePower) * (1.0 - TowerFalloff*ratio))
}

func processTowers(w *World, intents []queuedTowerAction, deltas *combatDeltas) {
	// One action per tower per tick (last wins).
	byTower := make(map[string]queuedTowerAction, len(intents))
	order := make([]string, 0, len(intents))
	for _, in := range intents {
		if _, exists := byTower[in.actorID]; !exists {
			order = append(order, in.actorID)
		}
		byTower[in.actorID] = in
	}

	for _, tid := range order {
		in := byTower[tid]
		tower := w.getEntityLocked(tid)
		if tower == nil || tower.Type != StructureTower || tower.Hits <= 0 {
			continue
		}
		if tower.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
			continue
		}
		room := w.Rooms[tower.Room]
		if room == nil {
			continue
		}
		target := room.Entities[in.targetID]
		if target == nil {
			continue
		}

		in.action.applyTower(w, room, tower, target, deltas)
	}
}
