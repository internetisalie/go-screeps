package engine

type TowerAttackRequest struct{ ActorID, TargetID string }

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
	if target.ID == v.actor.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	return OK
}

func (r TowerAttackRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if target.ID == tower.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	w.noteSpent(tower.User, TowerEnergyCost)
	w.noteFlow(room.Name, FlowTower, ResourceEnergy, endOf(tower), endOf(target), TowerEnergyCost)
	// towers/attack.js has no safe-mode check, and a rampart on the tile takes the hit.
	effective, dmg := combatTarget(room, target), towerEffectPower(TowerPowerAttack, dist)
	deltas.addDamage(effective, dmg)
	room.logAttack(tower, effective, dmg, EventAttackTypeRanged)
	tower.SetAction("attack", target.X, target.Y)
}

type TowerHealRequest struct{ ActorID, TargetID string }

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
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	return OK
}

func (r TowerHealRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if target.Type != TypeCreep || target.Spawning || target.Hits <= 0 {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	w.noteSpent(tower.User, TowerEnergyCost)
	w.noteFlow(room.Name, FlowTower, ResourceEnergy, endOf(tower), endOf(target), TowerEnergyCost)
	amount := towerEffectPower(TowerPowerHeal, dist)
	deltas.addHeal(target, amount)
	room.logEvent(EventHeal, tower.ID, map[string]any{"targetId": target.ID, "amount": amount, "healType": EventHealTypeRanged})
	tower.SetAction("heal", target.X, target.Y)
}

type TowerRepairRequest struct{ ActorID, TargetID string }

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
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	return OK
}

func (r TowerRepairRequest) applyTower(w *World, room *Room, tower, target *Entity, deltas *combatDeltas) {
	dist := ChebyshevDist(tower.X, tower.Y, target.X, target.Y)
	if !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
		return
	}
	tower.SubStore(ResourceEnergy, TowerEnergyCost)
	w.noteSpent(tower.User, TowerEnergyCost)
	w.noteFlow(room.Name, FlowTower, ResourceEnergy, endOf(tower), endOf(target), TowerEnergyCost)
	amount := towerEffectPower(TowerPowerRepair, dist)
	deltas.addHeal(target, amount)
	room.logEvent(EventRepair, tower.ID, map[string]any{"targetId": target.ID, "amount": amount, "energySpent": TowerEnergyCost})
	tower.SetAction("repair", target.X, target.Y)
}
