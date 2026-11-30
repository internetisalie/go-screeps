package engine

type SpawnCreepRequest struct {
	ActorID, CreepName string
	Body               []string
	Directions         []int
	// EnergyStructures lists the spawns and extensions to draw from, in order. Nil draws in
	// the default order; an empty non-nil list draws from nothing.
	EnergyStructures []string
	// InvalidDirections marks a directions option that was given but is not a non-empty list
	// of integers; spawnCreep returns ERR_INVALID_ARGS for it at the directions check.
	InvalidDirections bool
}

// QueueSpawnCreep validates and queues a spawnCreep. A later call on the same spawn this
// tick replaces the earlier one, and both return OK, as in the reference.
func (w *World) QueueSpawnCreep(user string, r SpawnCreepRequest) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	if code := w.spawnCreepCodeLocked(user, r); code != OK {
		return code
	}
	p := w.pendingForLocked(user)
	p.spawns = append(p.spawns, authorized[SpawnAction]{user, r.clone()})
	return OK
}

func (r SpawnCreepRequest) validate(v actorContext) int {
	return v.w.spawnCreepCodeLocked(v.userID, r)
}

type LinkTransferRequest struct {
	ActorID, TargetID string
	Amount            int
}

func (w *World) QueueLinkTransfer(user string, r LinkTransferRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func(p *pendingRequests) { p.links = append(p.links, r) })
}

func (r LinkTransferRequest) validate(v actorContext) int {
	if v.actor.Type != StructureLink {
		return ErrInvalidTarget
	}
	if v.actor.Cooldown > 0 {
		return ErrTired
	}
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	if v.actor.UsedCapacity(ResourceEnergy) <= 0 {
		return ErrNotEnoughResources
	}
	target := v.room.Entities[r.TargetID]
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

type ActivateSafeModeRequest struct{ ActorID string }

func (w *World) QueueActivateSafeMode(user string, r ActivateSafeModeRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func(p *pendingRequests) {
		p.safeModes = append(p.safeModes, authorized[ActivateSafeModeRequest]{user, r})
	})
}

func (r ActivateSafeModeRequest) validate(v actorContext) int {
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

type CreateConstructionSiteRequest struct {
	Room          string
	X, Y          int
	StructureType string
}
