package engine

import (
	"slices"
	"sort"
)

// Step drains these queues together, then resolves each phase in simulation order.
type pendingRequests struct {
	moves         []MoveRequest
	creeps        []CreepAction
	towers        []TowerAction
	cores         []CoreAction
	labs          []LabAction
	produces      []ProduceRequest
	processPowers []string
	observes      []ObserveRoomRequest
	powerCreeps   []authorized[PowerCreepIntent]
	sends         []TerminalSendRequest
	market        []authorized[MarketIntent]
	spawns        []authorized[SpawnAction]
	safeModes     []authorized[ActivateSafeModeRequest]
	sites         []authorized[CreateConstructionSiteRequest]
	flags         []authorized[FlagRequest]
	roomOps       []authorized[RoomRequest]
	publics       []authorized[SetPublicRequest]
	// claims counts this tick's accepted claimController calls (creeps.js
	// controllersClaimedInTick); Step does not read it.
	claims int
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
func (w *World) queueActor(user, id string, requiresCreep bool, validate func(actorContext) int, enqueue func(*pendingRequests)) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.queueActorLocked(user, id, requiresCreep, validate, enqueue)
}

// queueActorLocked is queueActor for a caller holding w.mu.
func (w *World) queueActorLocked(user, id string, requiresCreep bool, validate func(actorContext) int, enqueue func(*pendingRequests)) int {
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
		if !actor.IsCreepLike() {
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
	enqueue(w.pendingForLocked(user))
	return OK
}

// pendingForLocked returns user's intent queue for this tick, creating it. pendingMu is held.
func (w *World) pendingForLocked(user string) *pendingRequests {
	p := w.pending[user]
	if p == nil {
		if w.pending == nil {
			w.pending = make(map[string]*pendingRequests)
		}
		p = &pendingRequests{}
		w.pending[user] = p
	}
	return p
}

// takePendingLocked drains every user's queue into one, user by user. The reference processes
// a room's intents one user at a time (processor.js: _.forEach(intents.users)), in the order
// the users' intents were saved, which follows when each player's code finished. Bots here run
// in parallel, so that order would vary from run to run; instead the users are sorted by ID
// and the first one rotates each tick, which is reproducible and gives no player a standing
// head start on contested piles, containers and sources. Each user's intents keep the order
// the bot issued them. w.mu is held for writing.
func (w *World) takePendingLocked() pendingRequests {
	users := make([]string, 0, len(w.pending))
	for u := range w.pending {
		users = append(users, u)
	}
	sort.Strings(users)
	var out pendingRequests
	for i := range users {
		p := w.pending[users[(i+int(w.GameTime%int64(len(users))))%len(users)]]
		out.moves = append(out.moves, p.moves...)
		out.creeps = append(out.creeps, p.creeps...)
		out.towers = append(out.towers, p.towers...)
		out.cores = append(out.cores, p.cores...)
		out.labs = append(out.labs, p.labs...)
		out.produces = append(out.produces, p.produces...)
		out.processPowers = append(out.processPowers, p.processPowers...)
		out.observes = append(out.observes, p.observes...)
		out.powerCreeps = append(out.powerCreeps, p.powerCreeps...)
		out.sends = append(out.sends, p.sends...)
		out.market = append(out.market, p.market...)
		out.spawns = append(out.spawns, p.spawns...)
		out.safeModes = append(out.safeModes, p.safeModes...)
		out.sites = append(out.sites, p.sites...)
		out.flags = append(out.flags, p.flags...)
		out.roomOps = append(out.roomOps, p.roomOps...)
		out.publics = append(out.publics, p.publics...)
	}
	w.pending = nil
	return out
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
	kindSuicide
	kindClaimController
	kindUpgradeController
	kindReserveController
	kindAttackController
	kindPull
	kindRenew      // a power creep's renew (powercreeps.go)
	kindUsePower   // a power creep's usePower (powers.go)
	kindEnableRoom // a power creep's enableRoom (powers.go)
	// kindLinkTransfer is a link's transferEnergy, which the reference runs in the same
	// per-object loop as creep intents.
	kindLinkTransfer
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
	kind := action.key().kind
	validate := func(v actorContext) int {
		// A power creep has only its own actions, and renew is only a power creep's.
		if v.actor.Type == TypePowerCreep && !slices.Contains(powerCreepKinds, kind) || v.actor.Type == TypeCreep && powerCreepOnly(kind) {
			return ErrInvalidTarget
		}
		return action.validate(v)
	}
	return w.queueActor(user, action.key().actorID, true, validate, func(p *pendingRequests) { p.creeps = append(p.creeps, action) })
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
	return w.queueActor(user, action.endpoints().actorID, false, action.validate, func(p *pendingRequests) { p.towers = append(p.towers, action) })
}

// creepActionNames maps the intent names Creep.cancelOrder takes to action kinds.
var creepActionNames = map[string]actionKind{
	"drop": kindDrop, "transfer": kindTransfer, "withdraw": kindWithdraw, "pickup": kindPickup,
	"heal": kindHeal, "rangedHeal": kindRangedHeal, "dismantle": kindDismantle, "attack": kindAttack,
	"harvest": kindHarvest, "repair": kindRepair, "build": kindBuild, "rangedMassAttack": kindRangedMassAttack,
	"rangedAttack": kindRangedAttack, "say": kindSay, "suicide": kindSuicide, "claimController": kindClaimController,
	"upgradeController": kindUpgradeController, "reserveController": kindReserveController,
	"attackController": kindAttackController, "pull": kindPull, "renew": kindRenew,
	"usePower": kindUsePower, "enableRoom": kindEnableRoom,
}

// CancelCreepOrder is Creep.cancelOrder: it removes the intent of that name (an action, or
// "move") the creep queued this tick, reporting whether there was one.
func (w *World) CancelCreepOrder(user, creepID, name string) bool {
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	p := w.pending[user]
	if p == nil {
		return false
	}
	if name == "move" {
		n := len(p.moves)
		p.moves = slices.DeleteFunc(p.moves, func(m MoveRequest) bool { return m.ActorID == creepID })
		return len(p.moves) < n
	}
	kind, ok := creepActionNames[name]
	if !ok {
		return false
	}
	want := creepActionKey{creepID, kind}
	n := len(p.creeps)
	p.creeps = slices.DeleteFunc(p.creeps, func(a CreepAction) bool { return a.key() == want })
	return len(p.creeps) < n
}
