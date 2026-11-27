package engine

type TowerAttackRequest struct{ ActorID, TargetID string }

func (w *World) QueueTowerAttack(user string, r TowerAttackRequest) int {
	return w.queueTower(user, r)
}

func (r TowerAttackRequest) endpoints() towerEndpoints { return towerEndpoints{r.ActorID, r.TargetID} }

func (r TowerAttackRequest) validate(v actorContext) int {
	if v.actor.Type != StructureTower {
		return ErrInvalidTarget
	}
	if v.actor.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
		return ErrNotEnoughEnergy
	}
	target := v.room.Entities[r.TargetID]
	if target == nil {
		return ErrInvalidTarget
	}
	if target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	return OK
}

func (r TowerAttackRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if target.ID == tower.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	if effective := resolveCombatTarget(w, room, tower.User, target); effective != nil {
		deltas.addDamage(effective, towerEffectPower(TowerPowerAttack, dist))
	}
	tower.SetAction("attack", target.X, target.Y)
}

type TowerHealRequest struct{ ActorID, TargetID string }

func (w *World) QueueTowerHeal(user string, r TowerHealRequest) int {
	return w.queueTower(user, r)
}

func (r TowerHealRequest) endpoints() towerEndpoints { return towerEndpoints{r.ActorID, r.TargetID} }

func (r TowerHealRequest) validate(v actorContext) int {
	if v.actor.Type != StructureTower {
		return ErrInvalidTarget
	}
	if v.actor.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
		return ErrNotEnoughEnergy
	}
	target := v.room.Entities[r.TargetID]
	if target == nil {
		return ErrInvalidTarget
	}
	if target.Type != TypeCreep || target.Spawning {
		return ErrInvalidTarget
	}
	return OK
}

func (r TowerHealRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if target.Type != TypeCreep || target.Spawning || target.Hits <= 0 {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	deltas.addHeal(target, towerEffectPower(TowerPowerHeal, dist))
	tower.SetAction("heal", target.X, target.Y)
}

type TowerRepairRequest struct{ ActorID, TargetID string }

func (w *World) QueueTowerRepair(user string, r TowerRepairRequest) int {
	return w.queueTower(user, r)
}

func (r TowerRepairRequest) endpoints() towerEndpoints { return towerEndpoints{r.ActorID, r.TargetID} }

func (r TowerRepairRequest) validate(v actorContext) int {
	if v.actor.Type != StructureTower {
		return ErrInvalidTarget
	}
	if v.actor.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
		return ErrNotEnoughEnergy
	}
	target := v.room.Entities[r.TargetID]
	if target == nil {
		return ErrInvalidTarget
	}
	if !target.IsStructure() || target.HitsMax <= 0 {
		return ErrInvalidTarget
	}
	return OK
}

func (r TowerRepairRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	deltas.addHeal(target, towerEffectPower(TowerPowerRepair, dist))
	tower.SetAction("repair", target.X, target.Y)
}
