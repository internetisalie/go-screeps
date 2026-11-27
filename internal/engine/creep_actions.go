package engine

import (
	"fmt"
	"math"
)

type creepAction struct {
	w      *World
	room   *Room
	actor  *Entity
	in     Intent
	deltas *combatDeltas
}

var actionHandlers = map[IntentType]func(creepAction){
	IntentHarvest:           creepAction.applyHarvest,
	IntentPickup:            creepAction.applyPickup,
	IntentDrop:              creepAction.applyDrop,
	IntentTransfer:          creepAction.applyTransfer,
	IntentWithdraw:          creepAction.applyWithdraw,
	IntentBuild:             creepAction.applyBuild,
	IntentRepair:            creepAction.applyRepair,
	IntentUpgradeController: creepAction.applyUpgradeController,
	IntentClaimController:   creepAction.applyClaimController,
	IntentReserveController: creepAction.applyReserveController,
	IntentAttackController:  creepAction.applyAttackController,
	IntentDismantle:         creepAction.applyDismantle,
	IntentAttack:            creepAction.applyAttack,
	IntentRangedAttack:      creepAction.applyRangedAttack,
	IntentRangedMassAttack:  creepAction.applyRangedMassAttack,
	IntentHeal:              creepAction.applyHeal,
	IntentRangedHeal:        creepAction.applyRangedHeal,
	IntentSay:               creepAction.applySay,
}

func (a creepAction) applyHarvest() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	harvest(w, room, actor, room.Entities[in.TargetID])
}

func (a creepAction) applyPickup() {
	room, actor, in := a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyDrop() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	res := in.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	amt := in.Amount
	if amt <= 0 {
		amt = actor.UsedCapacity(res)
	}
	dropped := actor.SubStore(res, amt)
	if dropped > 0 {
		dropResource(w, room, actor.X, actor.Y, res, dropped)
	}
}

func (a creepAction) applyTransfer() {
	room, actor, in := a.room, a.actor, a.in
	res := in.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := room.Entities[in.TargetID]
	if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	amt := in.Amount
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

func (a creepAction) applyWithdraw() {
	room, actor, in := a.room, a.actor, a.in
	res := in.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := room.Entities[in.TargetID]
	if target == nil || (!target.IsStructure() && target.Type != TypeTombstone) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	amt := in.Amount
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

func (a creepAction) applyBuild() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyRepair() {
	room, actor, in := a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyUpgradeController() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyClaimController() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyReserveController() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyAttackController() {
	w, room, actor, in := a.w, a.room, a.actor, a.in
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyDismantle() {
	w, room, actor, in, deltas := a.w, a.room, a.actor, a.in, a.deltas
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyAttack() {
	w, room, actor, in, deltas := a.w, a.room, a.actor, a.in, a.deltas
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyRangedAttack() {
	w, room, actor, in, deltas := a.w, a.room, a.actor, a.in, a.deltas
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyRangedMassAttack() {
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

func (a creepAction) applyHeal() {
	room, actor, in, deltas := a.room, a.actor, a.in, a.deltas
	target := room.Entities[in.TargetID]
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

func (a creepAction) applyRangedHeal() {
	room, actor, in, deltas := a.room, a.actor, a.in, a.deltas
	target := room.Entities[in.TargetID]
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

func (a creepAction) applySay() {
	actor, in := a.actor, a.in
	actor.SayText = in.Message
}
