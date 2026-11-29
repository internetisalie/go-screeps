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

func processTowers(w *World, intents []TowerAction, deltas *combatDeltas) {
	// One action per tower per tick, as towers/intents.js: heal, else repair, else attack,
	// whatever the call order. Within one kind the last call wins (intents.set).
	byTower := make(map[string]TowerAction, len(intents))
	order := make([]string, 0, len(intents))
	for _, in := range intents {
		id := in.endpoints().actorID
		prev, exists := byTower[id]
		if !exists {
			order = append(order, id)
		}
		if !exists || towerIntentRank(in) >= towerIntentRank(prev) {
			byTower[id] = in
		}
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
		target := room.Entities[in.endpoints().targetID]
		if target == nil {
			continue
		}

		in.applyTower(w, room, tower, target, deltas)
	}
}

// towerIntentRank orders tower intents by the reference's precedence: heal > repair > attack.
func towerIntentRank(a TowerAction) int {
	switch a.(type) {
	case TowerHealRequest:
		return 2
	case TowerRepairRequest:
		return 1
	default:
		return 0
	}
}
