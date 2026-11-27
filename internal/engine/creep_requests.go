package engine

import (
	"fmt"
	"math"
)

type MoveRequest struct {
	ActorID   string
	Direction int
}

func (w *World) QueueMove(user string, r MoveRequest) int {
	return w.queueActor(user, r.ActorID, true, r.validate, func() { w.pending.moves = append(w.pending.moves, r) })
}

func (r MoveRequest) validate(v actorContext) int {
	if r.Direction < Top || r.Direction > TopLeft {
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

type HarvestRequest struct{ ActorID, TargetID string }

func (w *World) QueueHarvest(user string, r HarvestRequest) int {
	return w.queueCreepAction(user, r)
}

func (r HarvestRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r HarvestRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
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

func (r HarvestRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	harvest(w, room, actor, room.Entities[r.TargetID])
}

type PickupRequest struct{ ActorID, TargetID string }

func (w *World) QueuePickup(user string, r PickupRequest) int {
	return w.queueCreepAction(user, r)
}

func (r PickupRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotPickup}
}

func (r PickupRequest) validate(v actorContext) int {
	target := v.room.Entities[r.TargetID]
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

func (r PickupRequest) apply(a creepContext) {
	room, actor := a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != TypeResource || target.Amount <= 0 {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	taken := actor.AddStore(target.ResourceType, target.Amount)
	target.Amount -= taken
	if target.Amount <= 0 {
		delete(room.Entities, target.ID)
	}
}

type DropRequest struct {
	ActorID, ResourceType string
	Amount                int
}

func (w *World) QueueDrop(user string, r DropRequest) int {
	return w.queueCreepAction(user, r)
}

func (r DropRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotDrop}
}

func (r DropRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	if v.actor.UsedCapacity(res) <= 0 {
		return ErrNotEnoughResources
	}
	return OK
}

func (r DropRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	amt := r.Amount
	if amt <= 0 {
		amt = actor.UsedCapacity(res)
	}
	dropped := actor.SubStore(res, amt)
	if dropped > 0 {
		dropResource(w, room, actor.X, actor.Y, res, dropped)
	}
}

type TransferRequest struct {
	ActorID, TargetID string
	ResourceType      string
	Amount            int
}

func (w *World) QueueTransfer(user string, r TransferRequest) int {
	return w.queueCreepAction(user, r)
}

func (r TransferRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotTransfer}
}

func (r TransferRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := v.room.Entities[r.TargetID]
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

func (r TransferRequest) apply(a creepContext) {
	room, actor := a.room, a.actor
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := room.Entities[r.TargetID]
	if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	amt := r.Amount
	if amt <= 0 {
		amt = actor.UsedCapacity(res)
	}
	free := target.FreeCapacity(res)
	if amt > free {
		amt = free
	}
	taken := actor.SubStore(res, amt)
	if taken > 0 {
		target.AddStore(res, taken)
		actor.SetAction("transfer", target.X, target.Y)
		if target.Type == TypeCreep {
			target.SetAction("receive", actor.X, actor.Y)
		}
	}
}

type WithdrawRequest struct {
	ActorID, TargetID string
	ResourceType      string
	Amount            int
}

func (w *World) QueueWithdraw(user string, r WithdrawRequest) int {
	return w.queueCreepAction(user, r)
}

func (r WithdrawRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWithdraw}
}

func (r WithdrawRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := v.room.Entities[r.TargetID]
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

func (r WithdrawRequest) apply(a creepContext) {
	room, actor := a.room, a.actor
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := room.Entities[r.TargetID]
	if target == nil || (!target.IsStructure() && target.Type != TypeTombstone) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	amt := r.Amount
	if amt <= 0 {
		amt = target.UsedCapacity(res)
	}
	free := actor.FreeCapacity(res)
	if amt > free {
		amt = free
	}
	taken := target.SubStore(res, amt)
	if taken > 0 {
		actor.AddStore(res, taken)
		actor.SetAction("withdraw", target.X, target.Y)
	}
}

type BuildRequest struct{ ActorID, TargetID string }

func (w *World) QueueBuild(user string, r BuildRequest) int {
	return w.queueCreepAction(user, r)
}

func (r BuildRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r BuildRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.Type != TypeConstructionSite {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (r BuildRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != TypeConstructionSite {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	work := actor.CountActiveParts(PartWork)
	energy := actor.UsedCapacity(ResourceEnergy)
	rem := target.ProgressTotal - target.Progress
	if work == 0 || energy <= 0 || rem <= 0 {
		return
	}
	amt := work * BuildPower
	if amt > energy {
		amt = energy
	}
	if amt > rem {
		amt = rem
	}
	actor.SubStore(ResourceEnergy, amt)
	target.Progress += amt
	actor.SetAction("build", target.X, target.Y)
	if target.Progress >= target.ProgressTotal {
		completeConstructionSite(w, room, target)
	}
}

type RepairRequest struct{ ActorID, TargetID string }

func (w *World) QueueRepair(user string, r RepairRequest) int {
	return w.queueCreepAction(user, r)
}

func (r RepairRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r RepairRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (r RepairRequest) apply(a creepContext) {
	room, actor := a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 || target.Hits >= target.HitsMax {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	work := actor.CountActiveParts(PartWork)
	energy := actor.UsedCapacity(ResourceEnergy)
	if work == 0 || energy <= 0 {
		return
	}
	maxHits := work * RepairPower
	needed := target.HitsMax - target.Hits
	if maxHits > needed {
		maxHits = needed
	}
	energyNeeded := int(math.Ceil(float64(maxHits) * RepairCost))
	if energyNeeded > energy {
		energyNeeded = energy
		maxHits = int(float64(energyNeeded) / RepairCost)
		if maxHits > needed {
			maxHits = needed
		}
	}
	if energyNeeded > 0 && maxHits > 0 {
		actor.SubStore(ResourceEnergy, energyNeeded)
		target.Hits += maxHits
		if target.Hits > target.HitsMax {
			target.Hits = target.HitsMax
		}
		actor.SetAction("repair", target.X, target.Y)
	}
}

type UpgradeControllerRequest struct{ ActorID, TargetID string }

func (w *World) QueueUpgradeController(user string, r UpgradeControllerRequest) int {
	return w.queueCreepAction(user, r)
}

func (r UpgradeControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r UpgradeControllerRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[r.TargetID]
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

func (r UpgradeControllerRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.User != actor.User || target.UpgradeBlocked > w.GameTime {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	work := actor.CountActiveParts(PartWork)
	energy := actor.UsedCapacity(ResourceEnergy)
	if work == 0 || energy <= 0 {
		return
	}
	amt := work * UpgradeControllerPower
	if amt > energy {
		amt = energy
	}
	actor.SubStore(ResourceEnergy, amt)
	target.Progress += amt
	if w.UserGCL == nil {
		w.UserGCL = make(map[string]int)
	}
	w.UserGCL[actor.User] += amt
	if dg, ok := ControllerDowngrade[target.Level]; ok {
		target.DowngradeTime = w.GameTime + int64(dg)
	}
	actor.SetAction("upgradeController", target.X, target.Y)
	checkControllerUpgrade(w, room, target)
}

type ClaimControllerRequest struct{ ActorID, TargetID string }

func (w *World) QueueClaimController(user string, r ClaimControllerRequest) int {
	return w.queueCreepAction(user, r)
}

func (r ClaimControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r ClaimControllerRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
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

func (r ClaimControllerRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.User != "" {
		return
	}
	if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || actor.CountActiveParts(PartClaim) == 0 {
		return
	}
	gclLevel, _, _ := w.UserGCLInfoLocked(actor.User)
	if w.OwnedRoomCountLocked(actor.User) >= gclLevel {
		return
	}
	target.User = actor.User
	target.Level = 1
	target.Progress = 0
	target.ProgressTotal = ControllerLevels[1]
	target.DowngradeTime = w.GameTime + int64(ControllerDowngrade[1])
	target.SafeModeAvailable = 1
	target.ReservationUser = ""
	target.ReservationEndTime = 0
	syncRoomSourceCapacities(room, true)
	w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s claimed %s!", w.userNameLocked(actor.User), room.Name))
	actor.SetAction("claimController", target.X, target.Y)
}

type ReserveControllerRequest struct{ ActorID, TargetID string }

func (w *World) QueueReserveController(user string, r ReserveControllerRequest) int {
	return w.queueCreepAction(user, r)
}

func (r ReserveControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r ReserveControllerRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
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

func (r ReserveControllerRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.User != "" {
		return
	}
	if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
		return
	}
	parts := actor.CountActiveParts(PartClaim)
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
		return
	}
	if target.ReservationUser != actor.User || target.ReservationEndTime < w.GameTime {
		target.ReservationUser = actor.User
		target.ReservationEndTime = w.GameTime
	}
	target.ReservationEndTime += int64(parts * ControllerReserve)
	maxEnd := w.GameTime + ControllerReserveMax
	if target.ReservationEndTime > maxEnd {
		target.ReservationEndTime = maxEnd
	}
	syncRoomSourceCapacities(room, true)
	actor.SetAction("reserveController", target.X, target.Y)
}

type AttackControllerRequest struct{ ActorID, TargetID string }

func (w *World) QueueAttackController(user string, r AttackControllerRequest) int {
	return w.queueCreepAction(user, r)
}

func (r AttackControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r AttackControllerRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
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

func (r AttackControllerRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController {
		return
	}
	parts := actor.CountActiveParts(PartClaim)
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
		return
	}
	if target.UpgradeBlocked > w.GameTime || (target.SafeMode > w.GameTime && target.User != actor.User) {
		return
	}
	if target.User != "" {
		target.DowngradeTime -= int64(parts * ControllerClaimDowngrade)
		target.UpgradeBlocked = w.GameTime + ControllerAttackBlockedUpgrade
	} else if target.ReservationUser != "" && target.ReservationEndTime > w.GameTime {
		target.ReservationEndTime -= int64(parts * ControllerReserve)
		if target.ReservationEndTime <= w.GameTime {
			target.ReservationUser = ""
			target.ReservationEndTime = 0
			syncRoomSourceCapacities(room, false)
		}
	}
	actor.SetAction("attackController", target.X, target.Y)
}

type AttackRequest struct{ ActorID, TargetID string }

func (w *World) QueueAttack(user string, r AttackRequest) int {
	return w.queueCreepAction(user, r)
}

func (r AttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotAttack}
}

func (r AttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartAttack) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (r AttackRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	parts := actor.CountActiveParts(PartAttack)
	if parts == 0 {
		return
	}
	if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
		deltas.addDamage(effective, parts*AttackPower)
	}
	actor.SetAction("attack", target.X, target.Y)
}

type RangedAttackRequest struct{ ActorID, TargetID string }

func (w *World) QueueRangedAttack(user string, r RangedAttackRequest) int {
	return w.queueCreepAction(user, r)
}

func (r RangedAttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotRanged}
}

func (r RangedAttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (r RangedAttackRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	parts := actor.CountActiveParts(PartRangedAttack)
	if parts == 0 {
		return
	}
	if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
		deltas.addDamage(effective, parts*RangedAttackPower)
	}
	actor.SetAction("rangedAttack", target.X, target.Y)
}

type RangedMassAttackRequest struct{ ActorID string }

func (w *World) QueueRangedMassAttack(user string, r RangedMassAttackRequest) int {
	return w.queueCreepAction(user, r)
}

func (r RangedMassAttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotRanged}
}

func (r RangedMassAttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	return OK
}

func (r RangedMassAttackRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	parts := actor.CountActiveParts(PartRangedAttack)
	if parts == 0 {
		return
	}
	for _, target := range room.Entities {
		if target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
			continue
		}
		if target.User == "" || target.User == actor.User {
			continue
		}
		dist := ChebyshevDist(actor.X, actor.Y, target.X, target.Y)
		if dist < 1 || dist > 3 {
			continue
		}
		dmg := parts * RangedMassAttackPower[dist]
		if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
			deltas.addDamage(effective, dmg)
		}
	}
	actor.SetAction("rangedMassAttack", actor.X, actor.Y)
}

type HealRequest struct{ ActorID, TargetID string }

func (w *World) QueueHeal(user string, r HealRequest) int {
	return w.queueCreepAction(user, r)
}

func (r HealRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotHeal}
}

func (r HealRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (r HealRequest) apply(a creepContext) {
	room, actor, deltas := a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	parts := actor.CountActiveParts(PartHeal)
	if parts == 0 {
		return
	}
	deltas.addHeal(target, parts*HealPower)
	actor.SetAction("heal", target.X, target.Y)
}

type RangedHealRequest struct{ ActorID, TargetID string }

func (w *World) QueueRangedHeal(user string, r RangedHealRequest) int {
	return w.queueCreepAction(user, r)
}

func (r RangedHealRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotHeal}
}

func (r RangedHealRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (r RangedHealRequest) apply(a creepContext) {
	room, actor, deltas := a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	parts := actor.CountActiveParts(PartHeal)
	if parts == 0 {
		return
	}
	deltas.addHeal(target, parts*RangedHealPower)
	actor.SetAction("rangedHeal", target.X, target.Y)
}

type DismantleRequest struct{ ActorID, TargetID string }

func (w *World) QueueDismantle(user string, r DismantleRequest) int {
	return w.queueCreepAction(user, r)
}

func (r DismantleRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotWork}
}

func (r DismantleRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (r DismantleRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	work := actor.CountActiveParts(PartWork)
	if work == 0 {
		return
	}
	effective := resolveCombatTarget(w, room, actor.User, target)
	if effective == nil {
		return
	}
	dmg := work * DismantlePower
	if dmg > effective.Hits {
		dmg = effective.Hits
	}
	deltas.addDamage(effective, dmg)
	gained := int(float64(dmg) * DismantleCost)
	if gained > 0 {
		stored := actor.AddStore(ResourceEnergy, gained)
		if overflow := gained - stored; overflow > 0 {
			dropResource(w, room, actor.X, actor.Y, ResourceEnergy, overflow)
		}
	}
	actor.SetAction("dismantle", target.X, target.Y)
}

type SayRequest struct{ ActorID, Message string }

func (w *World) QueueSay(user string, r SayRequest) int {
	return w.queueCreepAction(user, r)
}

func (r SayRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, slotSay}
}

func (r SayRequest) validate(v actorContext) int {
	// Always valid for an owned non-spawning creep.
	return OK
}

func (r SayRequest) apply(ctx creepContext) {
	ctx.actor.SayText = r.Message
}
