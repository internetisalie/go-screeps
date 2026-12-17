package engine

// Powers a power creep uses (power-creeps/usePower.js, enableRoom.js). GENERATE_OPS and
// OPERATE_FACTORY are built; usePower refuses the others with ERR_INVALID_ARGS.

// ResourceOps is RESOURCE_OPS, which GENERATE_OPS makes and the other powers spend.
const ResourceOps = "ops"

// powersBuilt are the powers usePower carries out.
var powersBuilt = map[int]bool{PwrGenerateOps: true, PwrOperateFactory: true}

// powerCreepOnly reports the actions only a power creep has.
func powerCreepOnly(kind actionKind) bool {
	return kind == kindRenew || kind == kindUsePower || kind == kindEnableRoom
}

// powerRoomCode is usePower's room checks: a room with a controller needs powers enabled there,
// and not another player's safe mode.
func powerRoomCode(w *World, room *Room, user string) int {
	ctrl := room.FindController()
	if ctrl == nil {
		return OK
	}
	if !ctrl.IsPowerEnabled || ctrl.User != user && ctrl.SafeMode > w.GameTime {
		return ErrInvalidArgs
	}
	return OK
}

// UsePowerRequest is PowerCreep.usePower(power, target); TargetID matters to powers with a range.
type UsePowerRequest struct {
	ActorID  string
	Power    int
	TargetID string
}

func (r UsePowerRequest) key() creepActionKey { return creepActionKey{r.ActorID, kindUsePower} }

// usable is the checks game/power-creeps.js and usePower.js share, at time (Game.time in the API,
// the processor's gameTime when it runs): the power's level, and its target when it has a range.
func (r UsePowerRequest) usable(w *World, room *Room, actor *Entity, time int64) (*PowerCreepPower, PowerInfo, *Entity, int) {
	pc := w.PowerCreeps[actor.ID]
	info, ok := PowerInfoTable[r.Power]
	if pc == nil || !ok || pc.Powers[r.Power] == nil || pc.Powers[r.Power].Level == 0 {
		return nil, info, nil, ErrNoBodyPart
	}
	pw := pc.Powers[r.Power]
	if pw.CooldownTime > time {
		return nil, info, nil, ErrTired
	}
	if actor.Store[ResourceOps] < perLevel(info.Ops, pw.Level) {
		return nil, info, nil, ErrNotEnoughResources
	}
	var target *Entity
	if info.Range > 0 {
		target = room.Entities[r.TargetID]
		if target == nil {
			return nil, info, nil, ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > info.Range {
			return nil, info, nil, ErrNotInRange
		}
		if eff := target.powerEffect(r.Power); eff != nil && eff.Level > pw.Level && eff.EndTime > time {
			return nil, info, nil, ErrFull
		}
	}
	return pw, info, target, OK
}

func (r UsePowerRequest) validate(v actorContext) int {
	if code := powerRoomCode(v.w, v.room, v.actor.User); code != OK {
		return code
	}
	if _, _, _, code := r.usable(v.w, v.room, v.actor, v.w.GameTime); code != OK {
		return code
	}
	if !powersBuilt[r.Power] {
		return ErrInvalidArgs
	}
	return OK
}

func (r UsePowerRequest) apply(a creepContext) {
	w, room, actor := a.w, a.room, a.actor
	now := w.GameTime - 1
	if powerRoomCode(w, room, actor.User) != OK {
		return
	}
	pw, info, target, code := r.usable(w, room, actor, now)
	if code != OK {
		return
	}
	switch r.Power {
	case PwrGenerateOps:
		if actor.Store == nil { // a creep saved with an empty store loads with none
			actor.Store = map[string]int{}
		}
		actor.Store[ResourceOps] += int(info.Effect[pw.Level-1])
		if over := actor.UsedCapacity("") - actor.StoreCapacity; over > 0 {
			dropped := actor.SubStore(ResourceOps, over)
			dropResource(w, room, actor.X, actor.Y, ResourceOps, dropped)
		}
	case PwrOperateFactory:
		if target.Type != StructureFactory {
			return
		}
		if target.Level == 0 {
			target.Level = pw.Level // the factory takes its level from the first operate, for good
		} else if target.Level != pw.Level {
			return
		}
		applyPowerEffect(target, r.Power, pw.Level, now+int64(perLevel(info.Duration, pw.Level)))
	default:
		return
	}
	pw.CooldownTime = now + int64(info.Cooldown)
	actor.SubStore(ResourceOps, perLevel(info.Ops, pw.Level))
	data := map[string]any{"power": r.Power}
	x, y := actor.X, actor.Y
	if target != nil {
		data["targetId"] = target.ID
		x, y = target.X, target.Y
	}
	room.logEvent(EventPower, actor.ID, data)
	actor.SetAction("power", x, y)
}

// applyPowerEffect replaces target's effect from power with one of level ending at endTime.
func applyPowerEffect(target *Entity, power, level int, endTime int64) {
	target.SetEffect(power, endTime, 0)
	f := &target.Effects[len(target.Effects)-1] // SetEffect appends it
	f.Power, f.Level = power, level
}

// EnableRoomRequest is PowerCreep.enableRoom(controller): powers work in that room from then on.
type EnableRoomRequest struct{ ActorID, TargetID string }

func (r EnableRoomRequest) key() creepActionKey { return creepActionKey{r.ActorID, kindEnableRoom} }

func (r EnableRoomRequest) validate(v actorContext) int {
	target := v.room.Entities[r.TargetID]
	if target == nil || !target.IsStructure() {
		return ErrInvalidTarget
	}
	if ChebyshevDist(v.actor.X, v.actor.Y, target.X, target.Y) > 1 {
		return ErrNotInRange
	}
	if target.Type != StructureController || target.User != v.actor.User && target.SafeMode > v.w.GameTime {
		return ErrInvalidTarget
	}
	return OK
}

func (r EnableRoomRequest) apply(a creepContext) {
	target := a.room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.User != a.actor.User && target.SafeMode > a.w.GameTime ||
		ChebyshevDist(a.actor.X, a.actor.Y, target.X, target.Y) > 1 {
		return
	}
	target.IsPowerEnabled = true
	a.actor.SetAction("attack", target.X, target.Y)
}
