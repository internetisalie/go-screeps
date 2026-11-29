package engine

// Step drains these queues together, then resolves each phase in simulation order.
type pendingRequests struct {
	moves     []MoveRequest
	creeps    []CreepAction
	towers    []TowerAction
	links     []LinkTransferRequest
	spawns    []authorized[SpawnCreepRequest]
	safeModes []authorized[ActivateSafeModeRequest]
	sites     []authorized[CreateConstructionSiteRequest]
}

// Keep the submitting user for actions that check ownership again at execution.
type authorized[R any] struct {
	userID  string
	request R
}

type actorContext struct {
	w      *World
	userID string
	actor  *Entity
	room   *Room
}

// queueActor validates an intent against the world and queues it for Step.
// Validation only reads the world, so queuers share the read lock and one
// bot's intents never stall another bot's turn. pendingMu is held across
// validate and enqueue because some validators consult the queue itself
// (duplicate spawn names, construction site counts).
func (w *World) queueActor(user, id string, requiresCreep bool, validate func(actorContext) int, enqueue func()) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	actor := w.getEntityLocked(id)
	if actor == nil {
		return ErrInvalidTarget
	}
	if actor.User != user {
		return ErrNotOwner
	}
	room := w.Rooms[actor.Room]
	if room == nil {
		return ErrInvalidTarget
	}
	if requiresCreep {
		if actor.Type != TypeCreep {
			return ErrInvalidTarget
		}
		if actor.Spawning {
			return ErrBusy
		}
	}
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	if code := validate(actorContext{w, user, actor, room}); code != OK {
		return code
	}
	enqueue()
	return OK
}

type creepContext struct {
	w      *World
	room   *Room
	actor  *Entity
	deltas *combatDeltas
}

type CreepAction interface {
	key() creepActionKey
	validate(actorContext) int
	apply(creepContext)
}

// actionKind names a creep action. The order is creepActions in creeps/intents.js: a creep's
// actions are applied in this order each tick, whatever order the bot called them in, so a
// transfer frees space before a harvest fills it.
type actionKind uint8

const (
	kindDrop actionKind = iota
	kindTransfer
	kindWithdraw
	kindPickup
	kindHeal
	kindRangedHeal
	kindDismantle
	kindAttack
	kindHarvest
	kindRepair
	kindBuild
	kindRangedMassAttack
	kindRangedAttack
	kindSay
	kindClaimController
	kindUpgradeController
	kindReserveController
	kindAttackController
	numActionKinds
)

// actionPriorities is the priorities table in creeps/intents.js: an action is dropped for the
// tick when the creep also has an intent for any action listed against it. Actions not listed
// (drop, transfer, withdraw, pickup, heal, say, claim, upgrade, reserve) always run.
var actionPriorities = [numActionKinds][]actionKind{
	kindRangedHeal:       {kindHeal},
	kindAttackController: {kindRangedHeal, kindHeal},
	kindDismantle:        {kindAttackController, kindRangedHeal, kindHeal},
	kindRepair:           {kindDismantle, kindAttackController, kindRangedHeal, kindHeal},
	kindBuild:            {kindRepair, kindDismantle, kindAttackController, kindRangedHeal, kindHeal},
	kindAttack:           {kindBuild, kindRepair, kindDismantle, kindAttackController, kindRangedHeal, kindHeal},
	kindHarvest:          {kindAttack, kindBuild, kindRepair, kindDismantle, kindAttackController, kindRangedHeal, kindHeal},
	kindRangedMassAttack: {kindBuild, kindRepair, kindRangedHeal},
	kindRangedAttack:     {kindRangedMassAttack, kindBuild, kindRepair, kindRangedHeal},
}

// One intent per (creep, action kind): as with intents.set, a later call replaces an earlier one.
type creepActionKey struct {
	actorID string
	kind    actionKind
}

func (w *World) QueueCreepAction(user string, action CreepAction) int {
	return w.queueActor(user, action.key().actorID, true, action.validate, func() { w.pending.creeps = append(w.pending.creeps, action) })
}

type TowerAction interface {
	endpoints() towerEndpoints
	validate(actorContext) int
	applyTower(*World, *Room, *Entity, *Entity, *combatDeltas)
}

type towerEndpoints struct {
	actorID, targetID string
}

func (w *World) QueueTowerAction(user string, action TowerAction) int {
	return w.queueActor(user, action.endpoints().actorID, false, action.validate, func() { w.pending.towers = append(w.pending.towers, action) })
}
