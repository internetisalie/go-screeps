package engine

import "slices"

type SpawnCreepRequest struct {
	ActorID, CreepName string
	Body               []string
	Directions         []int
}

func (w *World) QueueSpawnCreep(user string, r SpawnCreepRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func() {
		r.Body = slices.Clone(r.Body)
		r.Directions = slices.Clone(r.Directions)
		w.pending.spawns = append(w.pending.spawns, authorized[SpawnCreepRequest]{user, r})
	})
}

func (r SpawnCreepRequest) validate(v actorContext) int {
	return v.w.validateSpawnCreepLocked(v.userID, v.actor, v.room, r.Body, r.CreepName, r.Directions)
}

type LinkTransferRequest struct {
	ActorID, TargetID string
	Amount            int
}

func (w *World) QueueLinkTransfer(user string, r LinkTransferRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func() { w.pending.links = append(w.pending.links, r) })
}

func (r LinkTransferRequest) validate(v actorContext) int {
	if v.actor.Type != StructureLink {
		return ErrInvalidTarget
	}
	if v.actor.Cooldown > 0 {
		return ErrTired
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
	return w.queueActor(user, r.ActorID, false, r.validate, func() {
		w.pending.safeModes = append(w.pending.safeModes, authorized[ActivateSafeModeRequest]{user, r})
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
