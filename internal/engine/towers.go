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
		target := room.Entities[in.TargetID]
		if target == nil {
			continue
		}

		applyTowerAction(w, room, tower, target, in.Type, deltas)
	}
}

func applyTowerAction(w *World, room *Room, tower, target *Entity, kind IntentType, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	switch kind {
	case IntentTowerAttack:
		if target.ID == tower.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
			return
		}
		tower.SubStore(ResourceEnergy, TowerEnergyCost)
		if effective := resolveCombatTarget(w, room, tower.User, target); effective != nil {
			deltas.addDamage(effective, towerEffectPower(TowerPowerAttack, dist))
		}
		tower.SetAction("attack", target.X, target.Y)
	case IntentTowerHeal:
		if target.Type != TypeCreep || target.Spawning || target.Hits <= 0 {
			return
		}
		tower.SubStore(ResourceEnergy, TowerEnergyCost)
		deltas.addHeal(target, towerEffectPower(TowerPowerHeal, dist))
		tower.SetAction("heal", target.X, target.Y)
	case IntentTowerRepair:
		if !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
			return
		}
		tower.SubStore(ResourceEnergy, TowerEnergyCost)
		deltas.addHeal(target, towerEffectPower(TowerPowerRepair, dist))
		tower.SetAction("repair", target.X, target.Y)
	}
}
