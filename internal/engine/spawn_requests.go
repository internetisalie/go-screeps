package engine

import (
	"math"
	"slices"
)

// SpawnRenewRatio is SPAWN_RENEW_RATIO.
const SpawnRenewRatio = 1.2

// spawnKind orders a spawn's intents as spawns/intents.js applies them.
type spawnKind int

const (
	spawnCreate spawnKind = iota
	spawnRenew
	spawnRecycle
	spawnSetDirections
	spawnCancel
	numSpawnKinds
)

// SpawnAction is an intent issued by a StructureSpawn.
type SpawnAction interface {
	spawnKey() (actorID string, kind spawnKind)
	clone() SpawnAction
	validate(actorContext) int
	applySpawn(w *World, room *Room, spawn *Entity, userID string)
}

// QueueSpawnAction validates and queues a spawn intent.
func (w *World) QueueSpawnAction(user string, a SpawnAction) int {
	id, _ := a.spawnKey()
	return w.queueActor(user, id, false, func(v actorContext) int {
		if v.actor.Type != StructureSpawn {
			return ErrInvalidTarget
		}
		return a.validate(v)
	}, func(p *pendingRequests) {
		p.spawns = append(p.spawns, authorized[SpawnAction]{user, a.clone()})
	})
}

// processSpawnIntents follows spawns/intents.js: spawns in the order their first intent
// arrived, each running createCreep, renewCreep, recycleCreep, setSpawnDirections and
// cancelSpawning in that order. A later intent of the same kind replaces an earlier one.
func processSpawnIntents(w *World, intents []authorized[SpawnAction]) {
	type spawnIntents struct {
		actorID string
		byKind  [numSpawnKinds]*authorized[SpawnAction]
	}
	index := make(map[string]int, len(intents))
	var spawns []spawnIntents
	for i := range intents {
		id, kind := intents[i].request.spawnKey()
		n, ok := index[id]
		if !ok {
			n = len(spawns)
			index[id] = n
			spawns = append(spawns, spawnIntents{actorID: id})
		}
		spawns[n].byKind[kind] = &intents[i]
	}
	for _, s := range spawns {
		for _, in := range s.byKind {
			if in == nil {
				continue
			}
			spawn := w.getEntityLocked(s.actorID)
			if spawn == nil || spawn.Type != StructureSpawn || spawn.User != in.userID {
				break
			}
			room := w.Rooms[spawn.Room]
			if room == nil {
				break
			}
			in.request.applySpawn(w, room, spawn, in.userID)
		}
	}
}

func (r SpawnCreepRequest) spawnKey() (string, spawnKind) { return r.ActorID, spawnCreate }

func (r SpawnCreepRequest) clone() SpawnAction {
	r.Body = slices.Clone(r.Body)
	r.Directions = slices.Clone(r.Directions)
	r.EnergyStructures = slices.Clone(r.EnergyStructures)
	return r
}

func (r SpawnCreepRequest) applySpawn(w *World, room *Room, spawn *Entity, userID string) {
	startSpawn(w, userID, r)
}

// renewEffect and renewCost are the ticks and energy renew-creep.js adds and charges.
func renewEffect(creep *Entity) int64 {
	return int64(math.Floor(SpawnRenewRatio * CreepLifeTime / CreepSpawnTime / float64(len(creep.Body))))
}

func renewCost(creep *Entity) int {
	cost := 0
	for _, p := range creep.Body {
		cost += BodyPartCost[p.Type]
	}
	return int(math.Ceil(SpawnRenewRatio * float64(cost) / CreepSpawnTime / float64(len(creep.Body))))
}

// spawnTarget returns the creep a renew or recycle targets: the user's own, not spawning,
// adjacent to the spawn. code is the API error when it is not.
func spawnTarget(room *Room, spawn *Entity, targetID, user string) (*Entity, int) {
	t := room.Entities[targetID]
	if t == nil || t.Type != TypeCreep || t.Spawning {
		return nil, ErrInvalidTarget
	}
	if t.User != user {
		return nil, ErrNotOwner
	}
	if ChebyshevDist(t.X, t.Y, spawn.X, spawn.Y) > 1 {
		return nil, ErrNotInRange
	}
	return t, OK
}

// RenewCreepRequest is StructureSpawn.renewCreep.
type RenewCreepRequest struct{ ActorID, TargetID string }

func (r RenewCreepRequest) spawnKey() (string, spawnKind) { return r.ActorID, spawnRenew }
func (r RenewCreepRequest) clone() SpawnAction            { return r }

// validate follows game/structures.js renewCreep. ticksToLive is the value the bot sees.
func (r RenewCreepRequest) validate(v actorContext) int {
	if v.actor.SpawningInfo != nil {
		return ErrBusy
	}
	t := v.room.Entities[r.TargetID]
	if t == nil || t.Type != TypeCreep || t.Spawning || hasPart(t, PartClaim) {
		return ErrInvalidTarget
	}
	target, code := spawnTarget(v.room, v.actor, r.TargetID, v.userID)
	if code = offAfterOwner(v.actor, code); code != OK {
		return code
	}
	if v.room.EnergyAvailable(v.userID) < renewCost(target) {
		return ErrNotEnoughEnergy
	}
	if target.AgeTime-v.w.GameTime+renewEffect(target) > CreepLifeTime {
		return ErrFull
	}
	return OK
}

// applySpawn follows spawns/renew-creep.js. Boosts are stripped.
func (r RenewCreepRequest) applySpawn(w *World, room *Room, spawn *Entity, userID string) {
	if spawn.SpawningInfo != nil {
		return
	}
	target, code := spawnTarget(room, spawn, r.TargetID, userID)
	if code != OK || hasPart(target, PartClaim) || target.AgeTime <= 0 {
		return
	}
	effect := renewEffect(target)
	if target.AgeTime+effect > w.GameTime-1+CreepLifeTime {
		return
	}
	cost := renewCost(target)
	if !chargeEnergy(spawn, room, cost, nil) {
		return
	}
	w.noteSpent(userID, cost)
	w.noteFlow(room.Name, FlowSpawn, ResourceEnergy, endOf(spawn), endOf(spawn), cost)
	target.SetAction("healed", spawn.X, spawn.Y)
	target.AgeTime += effect
	for i := range target.Body {
		target.Body[i].Boost = ""
	}
}

// RecycleCreepRequest is StructureSpawn.recycleCreep.
type RecycleCreepRequest struct{ ActorID, TargetID string }

func (r RecycleCreepRequest) spawnKey() (string, spawnKind) { return r.ActorID, spawnRecycle }
func (r RecycleCreepRequest) clone() SpawnAction            { return r }

func (r RecycleCreepRequest) validate(v actorContext) int {
	_, code := spawnTarget(v.room, v.actor, r.TargetID, v.userID)
	return offAfterOwner(v.actor, code)
}

// offAfterOwner puts an off spawn's ERR_RCL_NOT_ENOUGH where renewCreep and
// recycleCreep check it: after the target and owner checks, before range.
func offAfterOwner(spawn *Entity, code int) int {
	if spawn.Off && (code == OK || code == ErrNotInRange) {
		return ErrRCLNotEnough
	}
	return code
}

// applySpawn follows spawns/recycle-creep.js: the creep dies at once with drop rate 1.0, so
// its tombstone (or a container under it) gets its body energy scaled by the life left. It
// works on a busy spawn.
func (r RecycleCreepRequest) applySpawn(w *World, room *Room, spawn *Entity, userID string) {
	target, code := spawnTarget(room, spawn, r.TargetID, userID)
	if code != OK {
		return
	}
	spawnTombstone(w, room, target, 1.0)
	delete(room.Entities, target.ID)
}

// SetSpawnDirectionsRequest is Spawning.setDirections.
type SetSpawnDirectionsRequest struct {
	ActorID    string
	Directions []int
}

func (r SetSpawnDirectionsRequest) spawnKey() (string, spawnKind) {
	return r.ActorID, spawnSetDirections
}

func (r SetSpawnDirectionsRequest) clone() SpawnAction {
	r.Directions = slices.Clone(r.Directions)
	return r
}

func (r SetSpawnDirectionsRequest) validate(v actorContext) int {
	if len(r.Directions) == 0 {
		return ErrInvalidArgs
	}
	for _, d := range r.Directions {
		if d < Top || d > TopLeft {
			return ErrInvalidArgs
		}
	}
	return OK
}

func (r SetSpawnDirectionsRequest) applySpawn(w *World, room *Room, spawn *Entity, userID string) {
	if spawn.SpawningInfo == nil {
		return
	}
	spawn.SpawningInfo.Directions = UniqueDirections(r.Directions)
}

// UniqueDirections drops repeated directions, keeping the first of each.
func UniqueDirections(dirs []int) []int {
	out := make([]int, 0, len(dirs))
	for _, d := range dirs {
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// CancelSpawningRequest is Spawning.cancel.
type CancelSpawningRequest struct{ ActorID string }

func (r CancelSpawningRequest) spawnKey() (string, spawnKind) { return r.ActorID, spawnCancel }
func (r CancelSpawningRequest) clone() SpawnAction            { return r }
func (r CancelSpawningRequest) validate(actorContext) int     { return OK }

// applySpawn follows spawns/cancel-spawning.js: the unborn creep is removed and the energy is
// not refunded.
func (r CancelSpawningRequest) applySpawn(w *World, room *Room, spawn *Entity, userID string) {
	if spawn.SpawningInfo == nil {
		return
	}
	delete(room.Entities, spawn.SpawningInfo.CreepID)
	spawn.SpawningInfo = nil
}
