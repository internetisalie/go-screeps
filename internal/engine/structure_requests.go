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

// QueueActivateSafeMode follows StructureController.activateSafeMode: a user activates at
// most one controller a tick, the last call winning.
func (w *World) QueueActivateSafeMode(user string, r ActivateSafeModeRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func(p *pendingRequests) {
		p.safeModes = append(p.safeModes[:0], authorized[ActivateSafeModeRequest]{user, r})
	})
}

// validate follows game/structures.js activateSafeMode: ERR_NOT_OWNER, then
// ERR_NOT_ENOUGH_RESOURCES, then ERR_TIRED (cooldown, blocked upgrades or a downgrade timer
// below half less CONTROLLER_DOWNGRADE_SAFEMODE_THRESHOLD), then ERR_BUSY when any of the
// user's controllers is in safe mode.
func (r ActivateSafeModeRequest) validate(v actorContext) int {
	ctrl, now := v.actor, v.w.GameTime
	if ctrl.Type != StructureController || ctrl.User != v.userID || ctrl.Level <= 0 {
		return ErrNotOwner
	}
	if ctrl.SafeModeAvailable <= 0 {
		return ErrNotEnoughResources
	}
	if !safeModeReady(ctrl, now) {
		return ErrTired
	}
	for _, room := range v.w.Rooms {
		if c := room.FindController(); c != nil && c.User == v.userID && c.SafeMode > now {
			return ErrBusy
		}
	}
	return OK
}

// safeModeReady is the timing half of activateSafeMode, shared by the API and the processor
// (controllers/activateSafeMode.js): no cooldown or upgrade block running, and the downgrade
// timer at least CONTROLLER_DOWNGRADE[level]/2 - CONTROLLER_DOWNGRADE_SAFEMODE_THRESHOLD.
func safeModeReady(ctrl *Entity, now int64) bool {
	return ctrl.SafeModeCooldown <= now && ctrl.UpgradeBlocked <= now &&
		ctrl.DowngradeTime-now >= int64(ControllerDowngrade[ctrl.Level]/2-ControllerDowngradeSafemodeThreshold)
}

type CreateConstructionSiteRequest struct {
	Room          string
	X, Y          int
	StructureType string
	// Name names a spawn site; empty for other types, and for a spawn the API names itself.
	Name string
}
