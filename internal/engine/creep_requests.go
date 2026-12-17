package engine

import (
	"fmt"
	"math"
)

// MoveRequest is Creep.move: a direction, or (TargetID) a step onto an adjacent creep's tile,
// the form a pulled creep uses to follow its puller.
type MoveRequest struct {
	ActorID   string
	Direction int
	TargetID  string
}

func (w *World) QueueMove(user string, r MoveRequest) int {
	return w.queueActor(user, r.ActorID, true, r.validate, func(p *pendingRequests) { p.moves = append(p.moves, r) })
}

func (r MoveRequest) validate(v actorContext) int {
	if r.TargetID != "" {
		// game/creeps.js: a move toward a creep checks only that it is next to this one.
		target := v.room.Entities[r.TargetID]
		if target == nil || target.Type != TypeCreep {
			return ErrInvalidTarget
		}
		if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		return OK
	}
	if r.Direction < Top || r.Direction > TopLeft {
		return ErrInvalidArgs
	}
	if v.actor.Type == TypeCreep && v.actor.CountActiveParts(PartMove) == 0 {
		return ErrNoBodyPart
	}
	if v.actor.Fatigue > 0 {
		return ErrTired
	}
	return OK
}

type HarvestRequest struct{ ActorID, TargetID string }

func (r HarvestRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindHarvest}
}

func (r HarvestRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || (target.Type != TypeSource && target.Type != TypeMineral && target.Type != TypeDeposit) {
		return ErrInvalidTarget
	}
	if target.Type == TypeDeposit {
		return depositHarvestCode(v, target)
	}
	// game/creeps.js: an empty target is reported before one out of range.
	if target.Type == TypeSource && target.Energy <= 0 || target.Type == TypeMineral && target.MineralAmount <= 0 {
		return ErrNotEnoughResources
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if target.Type == TypeSource && sourcesClaimedByOther(v.room, v.userID) {
		return ErrNotOwner
	}
	if target.Type == TypeMineral {
		return mineralHarvestCode(v.room, target, v.userID)
	}
	return OK
}

// depositHarvestCode is game/creeps.js's deposit checks: range, then the deposit's cooldown as
// the bot sees it.
func depositHarvestCode(v actorContext, deposit *Entity) int {
	if ChebyshevDist(v.actor.X, v.actor.Y, deposit.X, deposit.Y) > 1 {
		return ErrNotInRange
	}
	if deposit.CooldownTime > v.w.GameTime {
		return ErrTired
	}
	return OK
}

// sourcesClaimedByOther follows harvest.js: a source cannot be harvested in a room another
// player owns or has reserved.
func sourcesClaimedByOther(room *Room, user string) bool {
	ctrl := room.FindController()
	return ctrl != nil && (ctrl.User != "" && ctrl.User != user || ctrl.ReservationUser != "" && ctrl.ReservationUser != user)
}

func (r HarvestRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	target := room.Entities[r.TargetID]
	if target != nil && target.Type == TypeSource && sourcesClaimedByOther(room, actor.User) {
		return
	}
	harvest(w, room, actor, target)
}

type PickupRequest struct{ ActorID, TargetID string }

func (r PickupRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindPickup}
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
	if taken > 0 {
		a.w.notePowerTaken(actor, target, target.ResourceType, taken)
		noteCarried(actor, target.ResourceType, endOf(target))
		actor.SetAction("pickup", target.X, target.Y)
	}
}

type DropRequest struct {
	ActorID, ResourceType string
	Amount                int
}

func (r DropRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindDrop}
}

func (r DropRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	// game/creeps.js drop: an explicit amount above what the creep holds is refused.
	if held := v.actor.UsedCapacity(res); held <= 0 || r.Amount > held {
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
	if amt < 0 {
		return // game/creeps.js queues it, and drop.js moves nothing
	}
	if amt == 0 {
		amt = actor.UsedCapacity(res)
	}
	dropped := actor.SubStore(res, amt)
	if dropped > 0 {
		w.noteFlow(room.Name, FlowMove, res, carried(actor, res), groundEnd(room, actor.X, actor.Y), dropped)
		dropResource(w, room, actor.X, actor.Y, res, dropped)
	}
}

type TransferRequest struct {
	ActorID, TargetID string
	ResourceType      string
	Amount            int
}

func (r TransferRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindTransfer}
}

func (r TransferRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if target.Capacity(res) <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	held, free := v.actor.UsedCapacity(res), target.FreeCapacity(res)
	if held <= 0 {
		return ErrNotEnoughResources
	}
	if free <= 0 {
		return ErrFull
	}
	// game/creeps.js transfer: an explicit amount must be held, and must fit.
	if r.Amount > held {
		return ErrNotEnoughResources
	}
	if r.Amount > free {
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
		if o := a.w.output[actor.User]; o != nil && res == ResourceEnergy {
			o.EnergyDelivered += int64(taken)
		}
		if target.Type == TypeCreep {
			noteCarried(target, res, carried(actor, res))
		} else {
			a.w.noteFlow(room.Name, FlowMove, res, carried(actor, res), endOf(target), taken)
		}
		actor.SetAction("transfer", target.X, target.Y)
		room.logTransfer(actor, target, res, taken)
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

func (r WithdrawRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindWithdraw}
}

func (r WithdrawRequest) validate(v actorContext) int {
	res := r.ResourceType
	if res == "" {
		res = ResourceEnergy
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || (!target.IsStructure() && target.Type != TypeTombstone && target.Type != TypeRuin) {
		return ErrInvalidTarget
	}
	if code := withdrawOwnerCode(v, target); code != OK {
		return code
	}
	if target.Type == StructurePowerBank {
		return ErrInvalidTarget // game/creeps.js, withdraw.js: a bank's power is had by breaking it
	}
	// game/creeps.js: a target with no room for the resource and none of it, a tombstone
	// aside, is no target; a road, wall or controller has no store at all.
	if target.Type != TypeTombstone && target.Capacity(res) <= 0 && target.Store[res] <= 0 {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return withdrawAmountCode(v.actor, target, res, r.Amount)
}

// withdrawOwnerCode is game/creeps.js withdraw's owner checks: another player's structure
// can be emptied unless a rampart that is not yours covers it, and nothing can be withdrawn
// under another player's safe mode. A ruin has no my, so no rampart stops it here.
func withdrawOwnerCode(v actorContext, target *Entity) int {
	if target.Type != TypeRuin && target.User != "" && target.User != v.userID && hostileRampartAt(v.room, target.X, target.Y, v.userID) {
		return ErrNotOwner
	}
	if ctrl := v.room.FindController(); ctrl != nil && ctrl.User != v.userID && ctrl.SafeMode > v.w.GameTime {
		return ErrNotOwner
	}
	return OK
}

// withdrawAmountCode is the end of game/creeps.js withdraw: room in the creep first, then
// what the target holds; an explicit amount must fit and be held.
func withdrawAmountCode(actor, target *Entity, res string, amount int) int {
	free, held := actor.FreeCapacity(""), target.UsedCapacity(res)
	if free <= 0 || amount > free {
		return ErrFull
	}
	if held <= 0 || amount > held {
		return ErrNotEnoughResources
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
	if target == nil || (!target.IsStructure() && target.Type != TypeTombstone && target.Type != TypeRuin) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	// withdraw.js: blocked under another player's safe mode, and for anything not the
	// creep's own when a rampart that is not the creep's covers it.
	if safeModeBlocks(a.w, room, actor.User) || (target.User != actor.User && hostileRampartAt(room, target.X, target.Y, actor.User)) {
		return
	}
	if target.Type == StructurePowerBank {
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
		a.w.notePowerTaken(actor, target, res, taken)
		noteCarried(actor, res, endOf(target))
		actor.SetAction("withdraw", target.X, target.Y)
		room.logTransfer(target, actor, res, taken)
	}
}

type BuildRequest struct{ ActorID, TargetID string }

func (r BuildRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindBuild}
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
	if buildBlocked(v.w, v.room, target, v.userID) {
		return ErrInvalidTarget
	}
	return OK
}

// hostileRampartAt reports a rampart on the tile that user does not own and that is not public.
func hostileRampartAt(room *Room, x, y int, user string) bool {
	for _, e := range room.Entities {
		if e.Type == StructureRampart && e.X == x && e.Y == y && e.User != user && !e.IsPublic {
			return true
		}
	}
	return false
}

// obstacleTypes is OBSTACLE_OBJECT_TYPES, limited to the object types go-screeps has.
var obstacleTypes = map[string]bool{
	StructureSpawn: true, TypeCreep: true, TypeSource: true, TypeMineral: true, StructureController: true,
	StructureWall: true, StructureExtension: true, StructureLink: true, StructureStorage: true, StructureTower: true,
	StructureInvaderCore: true, StructureTerminal: true, StructureLab: true, StructureFactory: true, TypeDeposit: true,
	StructurePowerBank: true, StructurePowerSpawn: true, StructureObserver: true, TypePowerCreep: true,
}

// buildBlocked follows creeps/build.js (and the API check in game/creeps.js): an obstacle-type
// site makes no progress while an obstacle or a creep stands on it. Under the builder's own
// safe mode only the builder's own creeps block.
func buildBlocked(w *World, room *Room, site *Entity, user string) bool {
	if !obstacleTypes[site.StructureType] {
		return false
	}
	ctrl := room.FindController()
	mySafeMode := ctrl != nil && ctrl.User == user && ctrl.SafeMode > w.GameTime
	for _, e := range room.Entities {
		if e.X != site.X || e.Y != site.Y || e == site {
			continue
		}
		if e.IsCreepLike() {
			if !mySafeMode || e.User == user {
				return true
			}
		} else if obstacleTypes[e.Type] {
			return true
		}
	}
	return false
}

// buildTileOccupied reports whether a construction site's tile cannot take build progress:
// the structure it would become already stands there, or the tile is a wall.
func buildTileOccupied(room *Room, target *Entity) bool {
	// build.js: no progress on a tile that already has that structure, or on a wall tile
	// (roads and extractors excepted).
	for _, e := range room.Entities {
		if e.X == target.X && e.Y == target.Y && e.Type == target.StructureType {
			return true
		}
	}
	return target.StructureType != StructureRoad && target.StructureType != StructureExtractor && room.TerrainAt(target.X, target.Y) == TerrainMaskWall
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
	if buildBlocked(w, room, target, actor.User) {
		return
	}
	if buildTileOccupied(room, target) {
		return
	}
	work := actor.CountActiveParts(PartWork)
	energy := actor.UsedCapacity(ResourceEnergy)
	rem := target.ProgressTotal - target.Progress
	if work == 0 || energy <= 0 || rem <= 0 {
		return
	}
	baseEffect := min(work*BuildPower, energy, rem)
	bonus := workBoostBonus(actor.Body, "build", BuildPower, baseEffect)
	amt := min(int(math.Floor(float64(baseEffect)+bonus)), rem)
	actor.SubStore(ResourceEnergy, baseEffect)
	w.noteSpent(actor.User, baseEffect)
	w.noteFlow(room.Name, FlowBuild, ResourceEnergy, carried(actor, ResourceEnergy), endOf(target), baseEffect)
	target.Progress += amt
	actor.SetAction("build", target.X, target.Y)
	if o := w.output[actor.User]; o != nil {
		o.BuildProgress += int64(amt)
	}
	room.logEvent(EventBuild, actor.ID, map[string]any{
		"targetId": target.ID, "amount": amt, "structureType": target.StructureType,
		"x": target.X, "y": target.Y, "incomplete": target.Progress < target.ProgressTotal,
	})
	if target.Progress >= target.ProgressTotal {
		completeConstructionSite(w, room, target)
	}
}

type RepairRequest struct{ ActorID, TargetID string }

func (r RepairRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindRepair}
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
	needed := target.HitsMax - target.Hits
	baseEffect := min(work*RepairPower, int(float64(energy)/RepairCost), needed)
	energyNeeded := min(energy, int(math.Ceil(float64(baseEffect)*RepairCost)))
	bonus := workBoostBonus(actor.Body, "repair", RepairPower, baseEffect)
	maxHits := min(int(math.Floor(float64(baseEffect)+bonus)), needed)
	if energyNeeded > 0 && maxHits > 0 {
		actor.SubStore(ResourceEnergy, energyNeeded)
		a.w.noteSpent(actor.User, energyNeeded)
		a.w.noteFlow(room.Name, FlowRepair, ResourceEnergy, carried(actor, ResourceEnergy), endOf(target), energyNeeded)
		target.Hits += maxHits
		if target.Hits > target.HitsMax {
			target.Hits = target.HitsMax
		}
		actor.SetAction("repair", target.X, target.Y)
		room.logEvent(EventRepair, actor.ID, map[string]any{"targetId": target.ID, "amount": maxHits, "energySpent": energyNeeded})
	}
}

type UpgradeControllerRequest struct{ ActorID, TargetID string }

func (r UpgradeControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindUpgradeController}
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
	if target.Level == 0 {
		return
	}
	energySpent := min(work*UpgradeControllerPower, energy)
	if target.Level == 8 {
		rem := max(0, ControllerMaxUpgradePerTick-target.upgraded)
		energySpent = min(energySpent, rem)
		if energySpent <= 0 {
			return
		}
	}
	bonus := workBoostBonus(actor.Body, "upgradeController", UpgradeControllerPower, energySpent)
	wantAmt := int(math.Floor(float64(energySpent) + bonus))
	amt := upgradeController(w, room, target, wantAmt)
	if amt <= 0 {
		return
	}
	actor.SubStore(ResourceEnergy, energySpent)
	w.noteSpent(actor.User, energySpent)
	w.noteFlow(room.Name, FlowUpgrade, ResourceEnergy, carried(actor, ResourceEnergy), endOf(target), energySpent)
	if w.UserGCL == nil {
		w.UserGCL = make(map[string]int)
	}
	w.UserGCL[actor.User] += amt
	if o := w.output[actor.User]; o != nil {
		o.UpgradeProgress += int64(amt)
	}
	actor.SetAction("upgradeController", target.X, target.Y)
	room.logEvent(EventUpgradeController, actor.ID, map[string]any{"amount": amt, "energySpent": energySpent})
}

type ClaimControllerRequest struct{ ActorID, TargetID string }

func (r ClaimControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindClaimController}
}

// validate follows game/creeps.js claimController: GCL_NOT_ENOUGH first, counting the rooms
// owned and the claims made this tick, then the target, NO_BODYPART, NOT_IN_RANGE, the
// controller's owner and reservation, and NO_BODYPART in another player's safe mode. Every
// call that passes counts as a claim, as controllersClaimedInTick does.
func (r ClaimControllerRequest) validate(v actorContext) int {
	gclLevel, _, _ := v.w.UserGCLInfoLocked(v.userID)
	if v.w.OwnedRoomCountLocked(v.userID)+v.w.pendingForLocked(v.userID).claims >= gclLevel {
		return ErrGCLNotEnough
	}
	target := v.w.getEntityLocked(r.TargetID)
	if target == nil || !target.IsStructure() {
		return ErrInvalidTarget
	}
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	if !nearSameRoom(v.actor, target) {
		return ErrNotInRange
	}
	if target.Type != StructureController || target.User != "" {
		return ErrInvalidTarget
	}
	if target.ReservationUser != "" && target.ReservationUser != v.userID && target.ReservationEndTime > v.w.GameTime {
		return ErrInvalidTarget
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	v.w.pendingForLocked(v.userID).claims++
	return OK
}

// nearSameRoom is RoomPosition.isNearTo: the same room and at most one tile apart.
func nearSameRoom(a, b *Entity) bool {
	return a.Room == b.Room && ChebyshevDist(a.X, a.Y, b.X, b.Y) <= 1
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
	w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s claimed %s!", w.userNameLocked(actor.User), room.Name), target)
	actor.SetAction("claimController", target.X, target.Y)
}

type ReserveControllerRequest struct{ ActorID, TargetID string }

func (r ReserveControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindReserveController}
}

// validate follows game/creeps.js reserveController: the target, NOT_IN_RANGE, the
// controller's owner and reservation, and NO_BODYPART last.
func (r ReserveControllerRequest) validate(v actorContext) int {
	target := v.w.getEntityLocked(r.TargetID)
	if target == nil || !target.IsStructure() {
		return ErrInvalidTarget
	}
	if !nearSameRoom(v.actor, target) {
		return ErrNotInRange
	}
	if target.Type != StructureController || target.User != "" {
		return ErrInvalidTarget
	}
	if target.ReservationUser != "" && target.ReservationUser != v.userID && target.ReservationEndTime > v.w.GameTime {
		return ErrInvalidTarget
	}
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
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
	room.logEvent(EventReserveController, actor.ID, map[string]any{"amount": parts * ControllerReserve})
	maxEnd := w.GameTime + ControllerReserveMax
	if target.ReservationEndTime > maxEnd {
		target.ReservationEndTime = maxEnd
	}
	actor.SetAction("reserveController", target.X, target.Y)
}

type AttackControllerRequest struct{ ActorID, TargetID string }

func (r AttackControllerRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindAttackController}
}

// validate follows game/creeps.js attackController: the target, NO_BODYPART, NOT_IN_RANGE,
// a controller neither owned nor reserved, TIRED while upgrades are blocked, NO_BODYPART in
// another player's safe mode, then invulnerability.
func (r AttackControllerRequest) validate(v actorContext) int {
	target := v.w.getEntityLocked(r.TargetID)
	if target == nil || target.Type != StructureController {
		return ErrInvalidTarget
	}
	if v.actor.CountActiveParts(PartClaim) == 0 {
		return ErrNoBodyPart
	}
	if !nearSameRoom(v.actor, target) {
		return ErrNotInRange
	}
	hasOwner := target.User != ""
	hasRes := target.ReservationUser != "" && target.ReservationEndTime > v.w.GameTime
	if !hasOwner && !hasRes {
		return ErrInvalidTarget
	}
	if target.UpgradeBlocked > v.w.GameTime {
		return ErrTired
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	if target.invulnerableFor(v.w) {
		return ErrInvalidTarget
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
	if target.invulnerableAt(w.GameTime-1, false) {
		return
	}
	if target.User != "" {
		target.DowngradeTime -= int64(parts * ControllerClaimDowngrade)
		target.upgradeBlockedNext = w.GameTime + ControllerAttackBlockedUpgrade
	} else if target.ReservationUser != "" && target.ReservationEndTime > w.GameTime {
		target.ReservationEndTime -= int64(parts * ControllerReserve)
		if target.ReservationEndTime <= w.GameTime {
			target.ReservationUser = ""
			target.ReservationEndTime = 0
		}
	}
	actor.SetAction("attackController", target.X, target.Y)
	room.logEvent(EventAttackController, actor.ID, nil)
}

type AttackRequest struct{ ActorID, TargetID string }

func (r AttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindAttack}
}

func (r AttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartAttack) == 0 {
		return ErrNoBodyPart
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) || target.invulnerableFor(v.w) {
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
	if target == nil || target.ID == actor.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	dmg := bodyPower(actor.Body, PartAttack, "attack", AttackPower)
	if dmg == 0 || safeModeBlocks(w, room, actor.User) {
		return
	}
	effective := combatTarget(room, target)
	deltas.addDamage(effective, dmg)
	// _damage.js: a creep struck in melee hits back with its ATTACK parts, unless the attacker
	// stands on a rampart or is the room's owner under safe mode.
	if effective.Type == TypeCreep && rampartAt(room, actor.X, actor.Y) == nil {
		ctrl := room.FindController()
		if back := bodyPower(effective.Body, PartAttack, "attack", AttackPower); back > 0 && (ctrl == nil || ctrl.User != actor.User || ctrl.SafeMode <= w.GameTime) {
			deltas.addDamage(actor, back)
			room.logAttack(effective, actor, back, EventAttackTypeHitBack)
		}
	}
	powerBankHitBack(w, room, actor, effective, dmg, deltas)
	room.logAttack(actor, effective, dmg, EventAttackTypeMelee)
	actor.SetAction("attack", target.X, target.Y)
}

type RangedAttackRequest struct{ ActorID, TargetID string }

func (r RangedAttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindRangedAttack}
}

func (r RangedAttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || target.ID == v.actor.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	if target.invulnerableFor(v.w) {
		return ErrInvalidTarget
	}
	return OK
}

func (r RangedAttackRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || target.ID == actor.ID || !target.HasHits() || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	dmg := bodyPower(actor.Body, PartRangedAttack, "rangedAttack", RangedAttackPower)
	if dmg == 0 || safeModeBlocks(w, room, actor.User) {
		return
	}
	effective := combatTarget(room, target)
	deltas.addDamage(effective, dmg)
	powerBankHitBack(w, room, actor, effective, dmg, deltas)
	room.logAttack(actor, effective, dmg, EventAttackTypeRanged)
	actor.SetAction("rangedAttack", target.X, target.Y)
}

type RangedMassAttackRequest struct{ ActorID string }

func (r RangedMassAttackRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindRangedMassAttack}
}

func (r RangedMassAttackRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartRangedAttack) == 0 {
		return ErrNoBodyPart
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	return OK
}

func (r RangedMassAttackRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	parts := actor.CountActiveParts(PartRangedAttack)
	if parts == 0 || safeModeBlocks(w, room, actor.User) {
		return
	}
	// rangedMassAttack.js: every other player's object and any power bank within 3, a rampart
	// once, and nothing standing under a rampart.
	for _, target := range room.Entities {
		if (target.User == "" && target.Type != StructurePowerBank) || target.User == actor.User || target.Hits <= 0 || (target.Type == TypeCreep && target.Spawning) {
			continue
		}
		dist := ChebyshevDist(actor.X, actor.Y, target.X, target.Y)
		if dist > 3 {
			continue
		}
		if target.Type != StructureRampart && rampartAt(room, target.X, target.Y) != nil {
			continue
		}
		if target.invulnerableAt(w.GameTime-1, true) {
			continue
		}
		dmg := bodyPower(actor.Body, PartRangedAttack, "rangedMassAttack", RangedMassAttackPower[dist])
		deltas.addDamage(target, dmg)
		powerBankHitBack(w, room, actor, target, dmg, deltas)
		room.logAttack(actor, target, dmg, EventAttackTypeRangedMass)
	}
	actor.SetAction("rangedMassAttack", actor.X, actor.Y)
}

type HealRequest struct{ ActorID, TargetID string }

func (r HealRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindHeal}
}

func (r HealRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsCreepLike() || target.Spawning {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	return OK
}

func (r HealRequest) apply(a creepContext) {
	room, actor, deltas := a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || !target.IsCreepLike() || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	heal := bodyPower(actor.Body, PartHeal, "heal", HealPower)
	if heal == 0 || safeModeBlocks(a.w, room, actor.User) {
		return
	}
	deltas.addHeal(target, heal)
	room.logEvent(EventHeal, actor.ID, map[string]any{"targetId": target.ID, "amount": heal, "healType": EventHealTypeMelee})
	actor.SetAction("heal", target.X, target.Y)
}

type RangedHealRequest struct{ ActorID, TargetID string }

func (r RangedHealRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindRangedHeal}
}

func (r RangedHealRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartHeal) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsCreepLike() || target.Spawning {
		return ErrInvalidTarget
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 3 {
		return ErrNotInRange
	}
	return OK
}

func (r RangedHealRequest) apply(a creepContext) {
	room, actor, deltas := a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || !target.IsCreepLike() || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
		return
	}
	heal := bodyPower(actor.Body, PartHeal, "rangedHeal", RangedHealPower)
	if heal == 0 || safeModeBlocks(a.w, room, actor.User) {
		return
	}
	deltas.addHeal(target, heal)
	room.logEvent(EventHeal, actor.ID, map[string]any{"targetId": target.ID, "amount": heal, "healType": EventHealTypeRanged})
	actor.SetAction("rangedHeal", target.X, target.Y)
}

// dismantleable: dismantle.js takes only what has a CONSTRUCTION_COST, so not an invader core.
func dismantleable(e *Entity) bool {
	_, ok := ConstructionCost[e.Type]
	return ok
}

type DismantleRequest struct{ ActorID, TargetID string }

func (r DismantleRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindDismantle}
}

func (r DismantleRequest) validate(v actorContext) int {
	if v.actor.CountActiveParts(PartWork) == 0 {
		return ErrNoBodyPart
	}
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || !target.HasHits() || !dismantleable(target) {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if safeModeBlocks(v.w, v.room, v.userID) {
		return ErrNoBodyPart
	}
	if target.invulnerableFor(v.w) {
		return ErrInvalidTarget
	}
	return OK
}

func (r DismantleRequest) apply(a creepContext) {
	w, room, actor, deltas := a.w, a.room, a.actor, a.deltas
	target := room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() || !target.HasHits() || target.Hits <= 0 || !dismantleable(target) {
		return
	}
	if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
		return
	}
	power := bodyPower(actor.Body, PartWork, "dismantle", DismantlePower)
	if power == 0 {
		return
	}
	if safeModeBlocks(w, room, actor.User) {
		return
	}
	effective := combatTarget(room, target)
	dmg := min(power, effective.Hits)
	deltas.addDamage(effective, dmg)
	room.logAttack(actor, effective, dmg, EventAttackTypeDismantle)
	gained := int(float64(dmg) * DismantleCost)
	if target.invulnerableAt(w.GameTime-1, true) {
		gained = 0 // dismantle.js
	}
	if gained > 0 {
		stored := actor.AddStore(ResourceEnergy, gained)
		if overflow := gained - stored; overflow > 0 {
			dropResource(w, room, actor.X, actor.Y, ResourceEnergy, overflow)
		}
	}
	actor.SetAction("dismantle", target.X, target.Y)
}

type SayRequest struct{ ActorID, Message string }

func (r SayRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindSay}
}

func (r SayRequest) validate(v actorContext) int {
	// Always valid for an owned non-spawning creep.
	return OK
}

func (r SayRequest) apply(ctx creepContext) {
	ctx.actor.SayText = r.Message
}

// SuicideRequest is Creep.suicide: the creep dies when its actions run (creeps/suicide.js),
// before movement, leaving a tombstone as any death does.
type SuicideRequest struct{ ActorID string }

func (r SuicideRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindSuicide}
}

func (r SuicideRequest) validate(v actorContext) int {
	return OK
}

func (r SuicideRequest) apply(ctx creepContext) {
	spawnTombstone(ctx.w, ctx.room, ctx.actor, CreepCorpseRate)
	delete(ctx.room.Entities, ctx.actor.ID)
	ctx.room.logDestroyed(ctx.actor, "creep")
}

// PullRequest is Creep.pull (creeps/pull.js): the creep tows an adjacent creep this tick. The
// towed creep moves onto the puller's tile with move(puller), even when tired or without
// MOVE parts, and its fatigue goes to the puller.
type PullRequest struct{ ActorID, TargetID string }

func (r PullRequest) key() creepActionKey {
	return creepActionKey{r.ActorID, kindPull}
}

func (r PullRequest) validate(v actorContext) int {
	target := v.room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning || target.ID == r.ActorID {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	return OK
}

func (r PullRequest) apply(ctx creepContext) {
	target := ctx.room.Entities[r.TargetID]
	if target == nil || target.Type != TypeCreep || target.Spawning || ChebyshevDist(ctx.actor.X, ctx.actor.Y, target.X, target.Y) > 1 {
		return
	}
	ctx.w.pulls.add(ctx.actor.ID, target.ID)
}
