package engine

const (
	TOWER_CAPACITY      = 1000
	TOWER_ENERGY_COST   = 10
	TOWER_POWER_ATTACK  = 600
	TOWER_POWER_HEAL    = 400
	TOWER_POWER_REPAIR  = 800
	TOWER_OPTIMAL_RANGE = 5
	TOWER_FALLOFF_RANGE = 20
	TOWER_FALLOFF       = 0.75
)

// towerEffectPower computes Screeps tower falloff power based on Chebyshev distance.
func towerEffectPower(basePower, dist int) int {
	if dist <= TOWER_OPTIMAL_RANGE {
		return basePower
	}
	if dist >= TOWER_FALLOFF_RANGE {
		return int(float64(basePower) * (1.0 - TOWER_FALLOFF))
	}
	ratio := float64(dist-TOWER_OPTIMAL_RANGE) / float64(TOWER_FALLOFF_RANGE-TOWER_OPTIMAL_RANGE)
	return int(float64(basePower) * (1.0 - TOWER_FALLOFF*ratio))
}

func processTowers(w *World, intents []Intent, deltas *combatDeltas) {
	// One action per tower per tick (last wins).
	byTower := make(map[string]Intent, len(intents))
	order := make([]string, 0, len(intents))
	for _, in := range intents {
		if _, exists := byTower[in.ActorID]; !exists {
			order = append(order, in.ActorID)
		}
		byTower[in.ActorID] = in
	}

	for _, tid := range order {
		in := byTower[tid]
		tower := w.getEntityLocked(tid)
		if tower == nil || tower.Type != STRUCTURE_TOWER || tower.Hits <= 0 {
			continue
		}
		if tower.UsedCapacity(RESOURCE_ENERGY) < TOWER_ENERGY_COST {
			continue
		}
		room := w.Rooms[tower.Room]
		if room == nil {
			continue
		}
		target := room.Entities[in.TargetID]
		if target == nil {
			continue
		}

		dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
		switch in.Type {
		case IntentTowerAttack:
			if target.ID == tower.ID || target.HitsMax <= 0 || (target.Type == TYPE_CREEP && target.Spawning) {
				continue
			}
			tower.SubStore(RESOURCE_ENERGY, TOWER_ENERGY_COST)
			if effective := resolveCombatTarget(w, room, tower.User, target); effective != nil {
				deltas.addDamage(effective, towerEffectPower(TOWER_POWER_ATTACK, dist))
			}
			tower.SetAction("attack", target.X, target.Y)
		case IntentTowerHeal:
			if target.Type != TYPE_CREEP || target.Spawning || target.Hits <= 0 {
				continue
			}
			tower.SubStore(RESOURCE_ENERGY, TOWER_ENERGY_COST)
			deltas.addHeal(target, towerEffectPower(TOWER_POWER_HEAL, dist))
			tower.SetAction("heal", target.X, target.Y)
		case IntentTowerRepair:
			if !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
				continue
			}
			tower.SubStore(RESOURCE_ENERGY, TOWER_ENERGY_COST)
			deltas.addHeal(target, towerEffectPower(TOWER_POWER_REPAIR, dist))
			tower.SetAction("repair", target.X, target.Y)
		}
	}
}
