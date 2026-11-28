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

// Actions sharing a slot compete for the same creep's turn within a tick.
type actionSlot uint8

const (
	slotWork actionSlot = iota
	slotPickup
	slotDrop
	slotTransfer
	slotWithdraw
	slotAttack
	slotRanged
	slotHeal
	slotSay
)

type creepActionKey struct {
	actorID string
	slot    actionSlot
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
