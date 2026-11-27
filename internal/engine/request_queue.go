package engine

// Step drains these queues together, then resolves each phase in simulation order.
type pendingRequests struct {
	moves     []MoveRequest
	creeps    []queuedCreepAction
	towers    []queuedTowerAction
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

func (w *World) queueActor(user, id string, requiresCreep bool, validate func(actorContext) int, enqueue func()) int {
	w.mu.Lock()
	defer w.mu.Unlock()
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

type creepAction interface {
	validate(actorContext) int
	apply(creepContext)
}

type queuedCreepAction struct {
	actorID, group string
	action         creepAction
}

func (w *World) queueCreepAction(user, id, group string, action creepAction) int {
	return w.queueActor(user, id, true, action.validate, func() { w.pending.creeps = append(w.pending.creeps, queuedCreepAction{id, group, action}) })
}

type towerAction interface {
	validate(actorContext) int
	applyTower(*World, *Room, *Entity, *Entity, *combatDeltas)
}

type queuedTowerAction struct {
	actorID, targetID string
	action            towerAction
}

func (w *World) queueTower(user, id, targetID string, action towerAction) int {
	return w.queueActor(user, id, false, action.validate, func() { w.pending.towers = append(w.pending.towers, queuedTowerAction{id, targetID, action}) })
}
