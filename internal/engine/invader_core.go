package engine

// StructureInvaderCore is a stronghold's core (user 2). Phase 1 models the structure, its
// effects, its controller actions and its energy transfers; the strongholds that place and
// drive it come with the stronghold AI.
const StructureInvaderCore = "invaderCore"

const (
	InvaderCoreHits                = 100000
	InvaderCoreControllerPower     = 2
	InvaderCoreControllerDowngrade = 5000
	StrongholdDecayTicks           = 75000
)

// InvaderCoreExpandTime is how often a core of each level spreads a level-0 core.
var InvaderCoreExpandTime = map[int]int64{1: 4000, 2: 3500, 3: 3000, 4: 2500, 5: 2000}

// InvaderCoreCreepSpawnTime is a core's spawn time per body part, by level.
var InvaderCoreCreepSpawnTime = map[int]int{0: 0, 1: 0, 2: 6, 3: 3, 4: 2, 5: 1}

// StrongholdRampartHits are the hits of a stronghold's ramparts, by level.
var StrongholdRampartHits = map[int]int{0: 0, 1: 100000, 2: 200000, 3: 500000, 4: 1000000, 5: 2000000}

// CorePopulationEntry is one slot of a core's persistent defender population (stronghold.js).
type CorePopulationEntry struct {
	Body     string `json:"body"`
	Behavior string `json:"behavior"`
}

// CoreInfo is what an invader core carries besides its level, hits and store.
type CoreInfo struct {
	TemplateName   string                `json:"templateName,omitempty"`
	Behavior       string                `json:"behavior,omitempty"` // strongholdBehavior
	DepositType    string                `json:"depositType,omitempty"`
	DeployTime     int64                 `json:"deployTime,omitempty"`
	NextExpandTime int64                 `json:"nextExpandTime,omitempty"`
	Population     []CorePopulationEntry `json:"population,omitempty"`
}

func cloneCoreInfo(c *CoreInfo) *CoreInfo {
	if c == nil {
		return nil
	}
	cc := *c
	if len(c.Population) > 0 {
		cc.Population = append([]CorePopulationEntry(nil), c.Population...)
	}
	return &cc
}

// resetCoreController follows invader-core/destroy.js and tick.js: the room's controller goes
// back to neutral when its core is destroyed or collapses.
func resetCoreController(ctrl *Entity) {
	if ctrl == nil {
		return
	}
	ctrl.User = ""
	ctrl.Level = 0
	ctrl.Progress = 0
	ctrl.ProgressTotal = 0
	ctrl.DowngradeTime = 0
	ctrl.SafeMode = 0
	ctrl.SafeModeAvailable = 0
	ctrl.SafeModeCooldown = 0
	ctrl.Effects = nil
}

// destroyInvaderCore is invader-core/destroy.js, run before the core's ruin is made: the
// controller resets and the core's loot goes into its store, for the ruin to take.
func destroyInvaderCore(w *World, room *Room, core *Entity) {
	resetCoreController(room.FindController())
	if loot := coreLoot(w, core); loot != nil {
		core.Store = loot
	}
}

// tickInvaderCore is invader-core/tick.js: a core whose collapse timer has run out resets the
// controller (processor.js then removes the core).
func tickInvaderCore(e *Entity, w *World, room *Room) {
	if e.collapsed(w.GameTime - 1) {
		resetCoreController(room.FindController())
	}
}

// CoreAction is an invader core's intent (invader-core/intents.js). The stronghold AI queues
// these through NPCView.CoreDo; the processor checks them again when it applies them.
type CoreAction interface {
	coreKey() coreActionKey
	applyCore(w *World, room *Room, core *Entity)
}

type coreActionKind uint8

// The order of invader-core/intents.js.
const (
	coreTransfer coreActionKind = iota
	coreCreateCreep
	coreReserveController
	coreAttackController
	coreUpgradeController
	numCoreActionKinds
)

type coreActionKey struct {
	coreID string
	kind   coreActionKind
}

// CoreDo queues a core action for one of the controller's cores in this room.
func (v *NPCView) CoreDo(a CoreAction) int {
	core := v.room.Entities[a.coreKey().coreID]
	if core == nil || core.Type != StructureInvaderCore {
		return ErrInvalidTarget
	}
	if core.User != v.user {
		return ErrNotOwner
	}
	v.w.pendingMu.Lock()
	defer v.w.pendingMu.Unlock()
	p := v.w.pendingForLocked(v.user)
	p.cores = append(p.cores, a)
	return OK
}

// processCoreActions applies each core's intents in intents.js order, a later intent of a kind
// replacing an earlier one as intents.set does.
func processCoreActions(w *World, intents []CoreAction) {
	type coreIntents struct {
		coreID string
		byKind [numCoreActionKinds]CoreAction
	}
	index := map[string]int{}
	var cores []coreIntents
	for _, in := range intents {
		k := in.coreKey()
		i, ok := index[k.coreID]
		if !ok {
			i = len(cores)
			index[k.coreID] = i
			cores = append(cores, coreIntents{coreID: k.coreID})
		}
		cores[i].byKind[k.kind] = in
	}
	for _, c := range cores {
		core := w.getEntityLocked(c.coreID)
		if core == nil || core.Type != StructureInvaderCore {
			continue
		}
		room := w.Rooms[core.Room]
		if room == nil {
			continue
		}
		for _, in := range c.byKind {
			if in != nil && room.Entities[core.ID] == core {
				in.applyCore(w, room, core)
			}
		}
	}
}

// CoreTransferRequest is invader-core/transfer.js: the core gives energy, which it does not
// spend, to a tower or a creep, up to its free capacity.
type CoreTransferRequest struct {
	CoreID, TargetID string
	Amount           int
}

func (r CoreTransferRequest) coreKey() coreActionKey { return coreActionKey{r.CoreID, coreTransfer} }

func (r CoreTransferRequest) applyCore(_ *World, room *Room, core *Entity) {
	target := room.Entities[r.TargetID]
	if target == nil || (target.Type != StructureTower && target.Type != TypeCreep) {
		return
	}
	free := target.FreeCapacity(ResourceEnergy)
	if free <= 0 {
		return
	}
	amount := min(r.Amount, free)
	target.AddStore(ResourceEnergy, amount)
	core.SetAction("transferEnergy", target.X, target.Y)
	room.logTransfer(core, target, ResourceEnergy, amount)
}

// CoreReserveControllerRequest is invader-core/reserveController.js: the core reserves a
// neutral controller by INVADER_CORE_CONTROLLER_POWER a tick, and does nothing when that
// would pass CONTROLLER_RESERVE_MAX.
type CoreReserveControllerRequest struct{ CoreID, TargetID string }

func (r CoreReserveControllerRequest) coreKey() coreActionKey {
	return coreActionKey{r.CoreID, coreReserveController}
}

func (r CoreReserveControllerRequest) applyCore(w *World, room *Room, core *Entity) {
	now := w.GameTime - 1
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.User != "" {
		return
	}
	if target.ReservationUser != "" && target.ReservationUser != core.User {
		return
	}
	end := target.ReservationEndTime
	if target.ReservationUser == "" {
		end = now + 1
	}
	effect := int64(InvaderCoreControllerPower * ControllerReserve)
	if end+effect > now+ControllerReserveMax {
		return
	}
	target.ReservationUser, target.ReservationEndTime = core.User, end+effect
	core.SetAction("reserveController", target.X, target.Y)
	room.logEvent(EventReserveController, core.ID, map[string]any{"amount": int(effect)})
}

// CoreAttackControllerRequest is invader-core/attackController.js. As there, the core logs
// the action as reserveController.
type CoreAttackControllerRequest struct{ CoreID, TargetID string }

func (r CoreAttackControllerRequest) coreKey() coreActionKey {
	return coreActionKey{r.CoreID, coreAttackController}
}

func (r CoreAttackControllerRequest) applyCore(w *World, room *Room, core *Entity) {
	if core.SpawningInfo != nil {
		return
	}
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || (target.User == "" && target.ReservationUser == "") {
		return
	}
	if ctrl := room.FindController(); ctrl != nil && ((ctrl.User != core.User && ctrl.SafeMode > w.GameTime) || ctrl.UpgradeBlocked > w.GameTime) {
		return
	}
	if target.ReservationUser != "" {
		target.ReservationEndTime -= int64(InvaderCoreControllerPower * ControllerReserve)
	}
	if target.User != "" {
		target.DowngradeTime -= int64(InvaderCoreControllerPower * ControllerClaimDowngrade)
		target.UpgradeBlocked = w.GameTime + ControllerAttackBlockedUpgrade
	}
	core.SetAction("reserveController", target.X, target.Y)
	room.logEvent(EventAttackController, core.ID, nil)
}

// CoreUpgradeControllerRequest is invader-core/upgradeController.js: the core keeps its own
// controller from downgrading and invulnerable for INVADER_CORE_CONTROLLER_DOWNGRADE ticks.
type CoreUpgradeControllerRequest struct{ CoreID, TargetID string }

func (r CoreUpgradeControllerRequest) coreKey() coreActionKey {
	return coreActionKey{r.CoreID, coreUpgradeController}
}

func (r CoreUpgradeControllerRequest) applyCore(w *World, room *Room, core *Entity) {
	now := w.GameTime - 1
	target := room.Entities[r.TargetID]
	if target == nil || target.Type != StructureController || target.Level == 0 || target.User != core.User {
		return
	}
	if target.UpgradeBlocked > w.GameTime {
		return
	}
	end := now + InvaderCoreControllerDowngrade
	if target.EffectEnd(EffectInvulnerability) != 0 {
		for i := range target.Effects {
			if target.Effects[i].Effect == EffectInvulnerability {
				target.Effects[i].EndTime = end
			}
		}
	} else {
		target.Effects = []Effect{{Effect: EffectInvulnerability, EndTime: end, Duration: InvaderCoreControllerDowngrade}}
	}
	target.DowngradeTime = end
	target.upgraded++
	core.SetAction("upgradeController", target.X, target.Y)
	room.logEvent(EventUpgradeController, core.ID, map[string]any{"amount": 1, "energySpent": 0})
}
