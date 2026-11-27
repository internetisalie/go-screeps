package engine

type intentValidation struct {
	w      *World
	userID string
	actor  *Entity
	room   *Room
	intent *Intent
}

func isStructureIntent(t IntentType) bool {
	switch t {
	case IntentSpawnCreep, IntentTowerAttack, IntentTowerHeal, IntentTowerRepair, IntentLinkTransfer, IntentActivateSafeMode:
		return true
	}
	return false
}

var intentValidators = map[IntentType]func(intentValidation) int{
	IntentSpawnCreep:        intentValidation.checkSpawnCreep,
	IntentTowerAttack:       intentValidation.checkTowerAction,
	IntentTowerHeal:         intentValidation.checkTowerAction,
	IntentTowerRepair:       intentValidation.checkTowerAction,
	IntentLinkTransfer:      intentValidation.checkLinkTransfer,
	IntentActivateSafeMode:  intentValidation.checkActivateSafeMode,
	IntentMove:              intentValidation.checkMove,
	IntentHarvest:           intentValidation.checkHarvest,
	IntentPickup:            intentValidation.checkPickup,
	IntentDrop:              intentValidation.checkDrop,
	IntentTransfer:          intentValidation.checkTransfer,
	IntentWithdraw:          intentValidation.checkWithdraw,
	IntentBuild:             intentValidation.checkBuild,
	IntentRepair:            intentValidation.checkRepair,
	IntentUpgradeController: intentValidation.checkUpgradeController,
	IntentClaimController:   intentValidation.checkClaimController,
	IntentReserveController: intentValidation.checkReserveController,
	IntentAttackController:  intentValidation.checkAttackController,
	IntentRangedMassAttack:  intentValidation.checkRangedMassAttack,
	IntentAttack:            intentValidation.checkAttack,
	IntentRangedAttack:      intentValidation.checkRangedAttack,
	IntentHeal:              intentValidation.checkHeal,
	IntentRangedHeal:        intentValidation.checkRangedHeal,
	IntentDismantle:         intentValidation.checkDismantle,
	IntentSay:               intentValidation.checkSay,
}

func (v intentValidation) checkSpawnCreep() int {
	if code := v.w.validateSpawnCreepLocked(v.userID, v.actor, v.room, v.intent.Body, v.intent.CreepName, v.intent.Directions); code != OK {
		return code
	}
	// Copy slice to avoid external mutation.
	bodyCopy := make([]string, len(v.intent.Body))
	copy(bodyCopy, v.intent.Body)
	v.intent.Body = bodyCopy
	if len(v.intent.Directions) > 0 {
		dirCopy := make([]int, len(v.intent.Directions))
		copy(dirCopy, v.intent.Directions)
		v.intent.Directions = dirCopy
	}
	return OK
}

func (v intentValidation) checkTowerAction() int {
	if v.actor.Type != StructureTower {
		return ErrInvalidTarget
	}
	if v.actor.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
		return ErrNotEnoughEnergy
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil {
		return ErrInvalidTarget
	}
	switch v.intent.Type {
	case IntentTowerAttack:
		if target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
			return ErrInvalidTarget
		}
	case IntentTowerHeal:
		if target.Type != TypeCreep || target.Spawning {
			return ErrInvalidTarget
		}
	case IntentTowerRepair:
		if !target.IsStructure() || target.HitsMax <= 0 {
			return ErrInvalidTarget
		}
	}
	return OK
}

func (v intentValidation) checkLinkTransfer() int {
	if v.actor.Type != StructureLink {
		return ErrInvalidTarget
	}
	if v.actor.Cooldown > 0 {
		return ErrTired
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != StructureLink || target.ID == v.actor.ID {
		return ErrInvalidTarget
	}
	if target.User != v.userID {
		return ErrNotOwner
	}
	if target.FreeCapacity(ResourceEnergy) <= 0 {
		return ErrFull
	}
	return OK
}

func (v intentValidation) checkActivateSafeMode() int {
	if v.actor.Type != StructureController || v.actor.User != v.userID || v.actor.Level <= 0 {
		return ErrNotOwner
	}
	if v.actor.SafeMode > v.w.GameTime {
		return ErrBusy
	}
	if v.actor.SafeModeCooldown > v.w.GameTime {
		return ErrTired
	}
	if v.actor.SafeModeAvailable <= 0 {
		return ErrNotEnoughResources
	}
	return OK
}

func (v intentValidation) checkMove() int {
	if v.intent.Direction < Top || v.intent.Direction > TopLeft {
		return ErrInvalidArgs
	}
	if v.actor.CountActiveParts(PartMove) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.Fatigue > 0 {
		return ErrTired
	}
	return OK
}

func (v intentValidation) checkHarvest() int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || (target.Type != TypeSource && target.Type != TypeMineral) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if target.Type == TypeSource && target.Energy <= 0 {
		return ErrNotEnoughResources
	}
	if target.Type == TypeMineral && target.MineralAmount <= 0 {
		return ErrNotEnoughResources
	}
	return OK
}

func (v intentValidation) checkPickup() int {
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != TypeResource {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if v.actor.FreeCapacity(target.ResourceType) <= 0 {
		return ErrFull
	}
	return OK
}

func (v intentValidation) checkDrop() int {
	res := v.intent.ResourceType
	if res == "" {
		res = ResourceEnergy
		v.intent.ResourceType = res
	}
	if v.actor.UsedCapacity(res) <= 0 {
		return ErrNotEnoughResources
	}
	return OK
}

func (v intentValidation) checkTransfer() int {
	res := v.intent.ResourceType
	if res == "" {
		res = ResourceEnergy
		v.intent.ResourceType = res
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.ID == v.actor.ID {
		return ErrInvalidTarget
	}
	if target.Capacity(res) <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if v.actor.UsedCapacity(res) <= 0 {
		return ErrNotEnoughResources
	}
	if target.FreeCapacity(res) <= 0 {
		return ErrFull
	}
	return OK
}

func (v intentValidation) checkWithdraw() int {
	res := v.intent.ResourceType
	if res == "" {
		res = ResourceEnergy
		v.intent.ResourceType = res
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.ID == v.actor.ID || (!target.IsStructure() && target.Type != TypeTombstone) {
		return ErrInvalidTarget
	}
	if target.User != "" && target.User != v.userID && target.Type != TypeTombstone && target.Type != StructureContainer {
		return ErrNotOwner
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if target.UsedCapacity(res) <= 0 {
		return ErrNotEnoughResources
	}
	if v.actor.FreeCapacity(res) <= 0 {
		return ErrFull
	}
	return OK
}

func (v intentValidation) checkBuild() int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != TypeConstructionSite {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkRepair() int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkUpgradeController() int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != StructureController {
		return ErrInvalidTarget
	}
	if target.User != v.userID {
		return ErrNotOwner
	}
	if target.UpgradeBlocked > v.w.GameTime {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkClaimController() int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != StructureController {
		return ErrInvalidTarget
	}
	if target.User != "" {
		return ErrInvalidTarget
	}
	if target.ReservationUser != "" && target.ReservationUser != v.userID && target.ReservationEndTime > v.w.GameTime {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	gclLevel, _, _ := v.w.UserGCLInfoLocked(v.userID)
	if v.w.OwnedRoomCountLocked(v.userID) >= gclLevel {
		return ErrGCLNotEnough
	}
	return OK
}

func (v intentValidation) checkReserveController() int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != StructureController {
		return ErrInvalidTarget
	}
	if target.User != "" {
		return ErrInvalidTarget
	}
	if target.ReservationUser != "" && target.ReservationUser != v.userID && target.ReservationEndTime > v.w.GameTime {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkAttackController() int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != StructureController {
		return ErrInvalidTarget
	}
	hasOwner := target.User != ""
	hasRes := target.ReservationUser != "" && target.ReservationEndTime > v.w.GameTime
	if !hasOwner && !hasRes {
		return ErrInvalidTarget
	}
	if target.UpgradeBlocked > v.w.GameTime || (target.SafeMode > v.w.GameTime && target.User != v.userID) {
		return ErrTired
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkRangedMassAttack() int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	return OK
}

func (v intentValidation) checkAttack() int {
	if v.actor.CountActiveParts(PartAttack) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkRangedAttack() int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkHeal() int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkRangedHeal() int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkDismantle() int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[v.intent.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (v intentValidation) checkSay() int {
	// Always valid for an owned non-spawning creep.
	return OK
}
