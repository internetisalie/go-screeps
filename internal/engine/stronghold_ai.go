package engine

import (
	"fmt"
	"math"
	"sort"
)

// The stronghold AI: invader-core/pretick.js and stronghold/*.js. The engine runs it for
// every invader core, after the NPC controllers; it is not an NPCController and no script
// replaces it.

// towerRefillChance is the chance, by core level, that a core tops up a tower this tick.
var towerRefillChance = [6]float64{0, 0.01, 0.1, 0.3, 1, 1}

// coreCreep is one entry of a core's population: a body and the behaviour that drives it.
type coreCreep struct {
	body     []string
	behavior func(ctx *strongholdContext, creep Entity)
}

var (
	weakDefenderBody = repeatParts(PartAttack, 15, PartMove, 15)
	fullDefenderBody = repeatParts(PartAttack, 25, PartMove, 25)
)

// strongholdPopulations are the defenders bunker2 and bunker3 keep alive.
var strongholdPopulations = map[string][]coreCreep{
	"bunker2": {{weakDefenderBody, simpleMelee}},
	"bunker3": {{fullDefenderBody, simpleMelee}, {fullDefenderBody, simpleMelee}},
}

// strongholdBehaviors are stronghold.js behaviors (levels 1-5).
var strongholdBehaviors = map[string]func(ctx *strongholdContext){
	"default": func(ctx *strongholdContext) {
		ctx.handleController()
		ctx.refillTowers()
		ctx.focusClosest()
	},
	"bunker1": func(ctx *strongholdContext) {
		ctx.handleController()
		_ = ctx.refillTowers() || ctx.refillCreeps()
		ctx.focusClosest()
	},
	"bunker2": func(ctx *strongholdContext) {
		ctx.handleController()
		_ = ctx.refillTowers() || ctx.refillCreeps()
		ctx.maintainPopulation(strongholdPopulations["bunker2"])
		ctx.focusClosest()
	},
	"bunker3": func(ctx *strongholdContext) {
		ctx.handleController()
		ctx.refillTowers()
		ctx.maintainPopulation(strongholdPopulations["bunker3"])
		ctx.focusClosest()
	},
	"bunker4": runBunker4,
	"bunker5": runBunker5,
}

// strongholdContext is pretick.js's context for one core.
type strongholdContext struct {
	v                *NPCView
	core             *Entity // live
	rnd              *strongholdRandom
	now              int64 // the reference's gameTime
	defenders        []Entity
	damagedDefenders []Entity
	hostiles         []Entity
	towers           []Entity
	ramparts         []Entity
	damagedRoads     []Entity
	spots            map[int]string
	controller       *Entity // a copy
	spawning         bool    // core._spawning: a creep was ordered this tick
	intents          strongholdIntents
}

// strongholdIntents is pretick.js's intents.set: one intent of each name per object, a
// later one replacing the earlier.
type strongholdIntents struct {
	list  []func()
	index map[[2]string]int
}

func (s *strongholdIntents) set(id, name string, issue func()) {
	k := [2]string{id, name}
	if i, ok := s.index[k]; ok {
		s.list[i] = issue
		return
	}
	if s.index == nil {
		s.index = map[[2]string]int{}
	}
	s.index[k] = len(s.list)
	s.list = append(s.list, issue)
}

// runStrongholdsLocked runs each invader core's pretick. w.mu is held for writing.
func (w *World) runStrongholdsLocked(roomNames []string) {
	for _, name := range roomNames {
		room := w.Rooms[name]
		var cores []string
		for id, e := range room.Entities {
			if e.Type == StructureInvaderCore {
				cores = append(cores, id)
			}
		}
		sort.Strings(cores)
		for _, id := range cores {
			core := room.Entities[id]
			switch {
			case core == nil:
			case w.corePretick != nil:
				w.corePretick(&NPCView{w: w, room: room, user: core.User}, core)
			default:
				w.strongholdPretick(room, core)
			}
		}
	}
}

func (w *World) strongholdPretick(room *Room, core *Entity) {
	v := &NPCView{w: w, room: room, user: core.User}
	ctx := &strongholdContext{v: v, core: core, now: w.GameTime - 1, rnd: &strongholdRandom{key: core.ID, tick: w.GameTime}}
	if core.Core != nil && core.Core.DeployTime != 0 {
		ctx.handleController()
		ctx.deploy()
		ctx.issue()
		return
	}
	behavior := "default"
	if core.Core != nil && core.Core.Behavior != "" {
		behavior = core.Core.Behavior
	}
	run := strongholdBehaviors[behavior]
	if run == nil {
		return
	}
	ctx.collectObjects()
	run(ctx)
	ctx.issue()
}

func (ctx *strongholdContext) collectObjects() {
	for _, o := range ctx.v.Objects() {
		switch {
		case o.IsCreepLike(): // invader-core/pretick.js: power creeps are hostiles too
			if o.Spawning {
				continue
			}
			if o.User == ctx.core.User {
				ctx.defenders = append(ctx.defenders, o)
				if o.Hits < o.HitsMax {
					ctx.damagedDefenders = append(ctx.damagedDefenders, o)
				}
			} else if o.User != KeeperUserID {
				ctx.hostiles = append(ctx.hostiles, o)
			}
		case o.Type == StructureTower && o.User == ctx.core.User:
			ctx.towers = append(ctx.towers, o)
		case o.Type == StructureRampart && o.User == ctx.core.User:
			ctx.ramparts = append(ctx.ramparts, o)
		case o.Type == StructureRoad && o.Hits < o.HitsMax:
			ctx.damagedRoads = append(ctx.damagedRoads, o)
		case o.Type == StructureController:
			c := o
			ctx.controller = &c
		}
	}
}

func (ctx *strongholdContext) issue() {
	for _, f := range ctx.intents.list {
		f()
	}
}

func (ctx *strongholdContext) coreDo(name string, a CoreAction) {
	ctx.intents.set(ctx.core.ID, name, func() { ctx.v.CoreDo(a) })
}

func (ctx *strongholdContext) creepDo(id, name string, a CreepAction) {
	ctx.intents.set(id, name, func() { ctx.v.Do(a) })
}

func (ctx *strongholdContext) creepMove(id string, dir int) {
	ctx.intents.set(id, "move", func() { ctx.v.Move(id, dir) })
}

// towerDo queues a tower's intent as the processor takes it. The API would refuse a
// stronghold's towers in a room without a controller as inactive; the processor does not ask.
func (ctx *strongholdContext) towerDo(id, name string, a TowerAction) {
	ctx.intents.set(id, name, func() {
		w := ctx.v.w
		w.pendingMu.Lock()
		defer w.pendingMu.Unlock()
		p := w.pendingForLocked(ctx.v.user)
		p.towers = append(p.towers, a)
	})
}

// handleController reserves a neutral controller, attacks another's reservation, and keeps
// the core's own controller from downgrading.
func (ctx *strongholdContext) handleController() {
	c := ctx.controller
	if c == nil {
		ctrl := ctx.v.room.FindController()
		if ctrl == nil {
			return
		}
		cc := *ctrl
		c = &cc
	}
	core := ctx.core
	switch {
	case c.User == core.User:
		if c.DowngradeTime-ctx.now < InvaderCoreControllerDowngrade-25 {
			ctx.coreDo("upgradeController", CoreUpgradeControllerRequest{CoreID: core.ID, TargetID: c.ID})
		}
	case c.ReservationUser == "" || c.ReservationUser == core.User:
		ctx.coreDo("reserveController", CoreReserveControllerRequest{CoreID: core.ID, TargetID: c.ID})
	default:
		ctx.coreDo("attackController", CoreAttackControllerRequest{CoreID: core.ID, TargetID: c.ID})
	}
}

func (ctx *strongholdContext) rampartAt(x, y int) bool {
	for _, r := range ctx.ramparts {
		if r.X == x && r.Y == y {
			return true
		}
	}
	return false
}

// refillTowers sometimes fills the emptiest nearly empty tower that stands on a rampart.
func (ctx *strongholdContext) refillTowers() bool {
	if towerRefillChance[min(ctx.core.Level, 5)] < ctx.rnd.next() {
		return false
	}
	var pick *Entity
	for i := range ctx.towers {
		t := &ctx.towers[i]
		e := t.UsedCapacity(ResourceEnergy)
		if e <= 2*TowerEnergyCost && ctx.rampartAt(t.X, t.Y) && (pick == nil || e < pick.UsedCapacity(ResourceEnergy)) {
			pick = t
		}
	}
	if pick == nil {
		return false
	}
	amount := pick.Capacity(ResourceEnergy) - pick.UsedCapacity(ResourceEnergy)
	ctx.coreDo("transfer", CoreTransferRequest{CoreID: ctx.core.ID, TargetID: pick.ID, Amount: amount})
	return true
}

// refillCreeps fills the emptiest defender whose store is at most half full.
func (ctx *strongholdContext) refillCreeps() bool {
	var pick *Entity
	for i := range ctx.defenders {
		d := &ctx.defenders[i]
		e := d.UsedCapacity(ResourceEnergy)
		if d.StoreCapacity > 0 && 2*e <= d.StoreCapacity && (pick == nil || e < pick.UsedCapacity(ResourceEnergy)) {
			pick = d
		}
	}
	if pick == nil {
		return false
	}
	amount := pick.StoreCapacity - pick.UsedCapacity(ResourceEnergy)
	ctx.coreDo("transfer", CoreTransferRequest{CoreID: ctx.core.ID, TargetID: pick.ID, Amount: amount})
	return true
}

// focusClosest turns every tower and every defender in reach on the hostile nearest the core.
func (ctx *strongholdContext) focusClosest() {
	if len(ctx.hostiles) == 0 {
		return
	}
	target := ctx.hostiles[0]
	for _, h := range ctx.hostiles[1:] {
		if ChebyshevDist(h.X, h.Y, ctx.core.X, ctx.core.Y) < ChebyshevDist(target.X, target.Y, ctx.core.X, ctx.core.Y) {
			target = h
		}
	}
	for _, t := range ctx.towers {
		ctx.towerDo(t.ID, "attack", TowerAttackRequest{ActorID: t.ID, TargetID: target.ID})
	}
	for _, d := range ctx.defenders {
		if ChebyshevDist(d.X, d.Y, target.X, target.Y) == 1 && hasPart(&d, PartAttack) {
			ctx.creepDo(d.ID, "attack", AttackRequest{ActorID: d.ID, TargetID: target.ID})
		}
	}
	for _, d := range ctx.defenders {
		r := ChebyshevDist(d.X, d.Y, target.X, target.Y)
		if r > 3 || !hasPart(&d, PartRangedAttack) {
			continue
		}
		if r == 1 {
			ctx.creepDo(d.ID, "rangedMassAttack", RangedMassAttackRequest{ActorID: d.ID})
		} else {
			ctx.creepDo(d.ID, "rangedAttack", RangedAttackRequest{ActorID: d.ID, TargetID: target.ID})
		}
	}
}

// maintainPopulation runs each living defender's behaviour and orders the first missing one.
func (ctx *strongholdContext) maintainPopulation(pop []coreCreep) {
	for i, p := range pop {
		name := fmt.Sprintf("defender%d", i)
		found := false
		for _, d := range ctx.defenders {
			if d.Name == name {
				p.behavior(ctx, d)
				found = true
				break
			}
		}
		if !found && ctx.core.SpawningInfo == nil && !ctx.spawning {
			ctx.coreDo("createCreep", CoreCreateCreepRequest{CoreID: ctx.core.ID, Name: name, Body: p.body})
			ctx.spawning = true
		}
	}
}

// safeMatrix is defence.createSafeMatrixCallback: only the core's ramparts are open.
func (ctx *strongholdContext) safeMatrix(cm *CostMatrix) {
	for i := range cm.Bits {
		cm.Bits[i] = 255
	}
	for _, r := range ctx.ramparts {
		cm.Set(r.X, r.Y, 1)
	}
	for _, o := range ctx.v.Objects() {
		if !o.IsCreepLike() && IsObstacleType(o.Type) && InBounds(o.X, o.Y) {
			cm.Set(o.X, o.Y, 255)
		}
	}
}

// simpleMelee walks a defender along its ramparts to the nearest hostile and hits it.
func simpleMelee(ctx *strongholdContext, creep Entity) {
	if len(ctx.hostiles) == 0 {
		return
	}
	opts := NPCPathOpts{CostCallback: ctx.safeMatrix}
	target, ok := ctx.v.FindClosestByPath(creep.X, creep.Y, ctx.hostiles, opts)
	if !ok {
		return
	}
	if ChebyshevDist(creep.X, creep.Y, target.X, target.Y) <= 1 {
		ctx.creepDo(creep.ID, "attack", AttackRequest{ActorID: creep.ID, TargetID: target.ID})
		return
	}
	ctx.walkTo(creep, target.X, target.Y, opts)
}

// walkTo is fake-runtime walkTo: moveTo, and a creep of the same user standing in the way that
// has not moved since the tick before steps back into this one's place.
func (ctx *strongholdContext) walkTo(creep Entity, x, y int, opts NPCPathOpts) {
	ctx.walkToRange(creep, x, y, 0, opts)
}

func (ctx *strongholdContext) walkToRange(creep Entity, x, y, rng int, opts NPCPathOpts) {
	dir := ctx.v.MoveTo(creep.ID, x, y, NPCMoveOpts{NPCPathOpts: opts, Range: rng})
	if dir == 0 {
		return
	}
	ax, ay := creep.X+DirDX[dir], creep.Y+DirDY[dir]
	now := ctx.v.w.GameTime // MoveTo's clock
	for _, o := range ctx.v.Objects() {
		if o.Type != TypeCreep || o.User != creep.User || o.X != ax || o.Y != ay {
			continue
		}
		ahead := ctx.v.room.Entities[o.ID]
		if ahead == nil {
			break
		}
		var mv *NPCMoveMemory
		if ahead.NPC != nil {
			mv = ahead.NPC.Move
		}
		if mv == nil || (mv.LastMove != 0 && mv.LastMove+1 < now) {
			ctx.creepMove(ahead.ID, DirectionTo(ahead.X, ahead.Y, creep.X, creep.Y))
			if ahead.NPC == nil {
				ahead.NPC = &NPCMemory{}
			}
			ahead.NPC.Move = &NPCMoveMemory{LastMove: now}
		}
		break
	}
	ctx.creepMove(creep.ID, dir)
}

// deploy is deployStronghold: when the stronghold's time comes, the core starts its collapse
// timer, the temporary ramparts go, whatever is not the stronghold's on its tiles is killed,
// removed or destroyed, and the template's structures are built, to collapse with the core.
func (ctx *strongholdContext) deploy() {
	w, room, core := ctx.v.w, ctx.v.room, ctx.core
	if core.Core.DeployTime > w.GameTime {
		return
	}
	duration := int64(math.Floor(StrongholdDecayTicks*(0.9+ctx.rnd.next()*0.2) + 0.5))
	decayTime := ctx.now + duration
	collapse := Effect{Effect: EffectCollapseTimer, EndTime: decayTime, Duration: duration}
	core.Effects = append(core.Effects, collapse)
	core.Core.DeployTime = 0
	core.DecayTime = decayTime
	core.Hits, core.HitsMax = InvaderCoreHits, InvaderCoreHits

	for _, id := range sortedEntityIDs(room) {
		if e := room.Entities[id]; e.Type == StructureRampart && e.User == core.User {
			delete(room.Entities, id)
		}
	}
	t, ok := strongholdTemplates[core.Core.TemplateName]
	if !ok {
		return
	}
	for _, s := range t.Structures {
		x, y := core.X+s.DX, core.Y+s.DY
		clearStrongholdTile(w, room, x, y)
		if s.Type == StructureInvaderCore {
			continue
		}
		id := w.nextEntityID(s.Type)
		e := &Entity{
			ID: id, Type: s.Type, Room: room.Name, X: x, Y: y, StrongholdID: core.StrongholdID,
			DecayTime: decayTime, Effects: []Effect{collapse},
		}
		switch s.Type {
		case StructureRampart:
			hits := StrongholdRampartHits[t.RewardLevel]
			e.User, e.Hits, e.HitsMax, e.HitsTarget, e.NextDecayTime = core.User, hits, RampartHitsMax[8], hits, decayTime
		case StructureTower:
			e.User, e.Hits, e.HitsMax = core.User, StructureHitsMax[StructureTower], StructureHitsMax[StructureTower]
			e.Store = map[string]int{ResourceEnergy: TowerCapacity}
			e.StoreCapacityResource = map[string]int{ResourceEnergy: TowerCapacity}
		case StructureContainer:
			e.Hits, e.HitsMax, e.NextDecayTime = StructureHitsMax[StructureContainer], StructureHitsMax[StructureContainer], decayTime
			e.Store = calcReward(ctx.rnd, containerRewards, containerAmounts[t.RewardLevel], 3)
		case StructureRoad:
			e.Hits, e.HitsMax, e.NextDecayTime = StructureHitsMax[StructureRoad], StructureHitsMax[StructureRoad], decayTime
		}
		room.Entities[id] = e
	}
}

func sortedEntityIDs(room *Room) []string {
	ids := make([]string, 0, len(room.Entities))
	for id := range room.Entities {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// clearStrongholdTile makes way for a stronghold structure: creeps die, construction sites go
// (leaving half their progress as energy) and structures are destroyed. The stronghold's own
// objects stay.
func clearStrongholdTile(w *World, room *Room, x, y int) {
	for _, id := range sortedEntityIDs(room) {
		o := room.Entities[id]
		if o.StrongholdID != "" || o.X != x || o.Y != y {
			continue
		}
		switch {
		case o.Type == TypePowerCreep:
			// stronghold.js runs creeps/_die on it, which leaves its record spawned for good;
			// it dies as a power creep does instead.
			w.killPowerCreep(o, w.GameTime-1)
		case o.Type == TypeCreep:
			w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed", w.userNameLocked(o.User), o.Name), o)
			spawnTombstone(w, room, o, CreepCorpseRate)
			delete(room.Entities, id)
			room.logDestroyed(o, "creep")
		case o.Type == TypeConstructionSite:
			delete(room.Entities, id)
			if o.Progress > 1 {
				dropResource(w, room, o.X, o.Y, ResourceEnergy, o.Progress/2)
			}
		case ConstructionCost[o.Type] > 0:
			o.Hits = 0 // structures/_destroy.js, whatever its hits
			destroyStructure(w, room, o)
		}
	}
}

// Stronghold loot (common/lib/strongholds.js).
var (
	coreRewards = map[string][]string{
		ResourceSilicon: {ResourceWire, ResourceSwitch, ResourceTransistor, ResourceMicrochip, ResourceCircuit, ResourceDevice},
		ResourceMetal:   {ResourceAlloy, ResourceTube, ResourceFixtures, ResourceFrame, ResourceHydraulics, ResourceMachine},
		ResourceBiomass: {ResourceCell, ResourcePhlegm, ResourceTissue, ResourceMuscle, ResourceOrganoid, ResourceOrganism},
		ResourceMist:    {ResourceCondensate, ResourceConcentrate, ResourceExtract, ResourceSpirit, ResourceEmanation, ResourceEssence},
	}
	coreAmounts   = []int{0, 1000, 16000, 60000, 400000, 3000000}
	coreDensities = []int{10, 220, 1400, 5100, 14000, 31500}

	// containerRewards keep the reference's key order, which calcReward depends on.
	containerRewards = []rewardDensity{
		{ResourceUtriumBar, 5},
		{ResourceLemergiumBar, 5},
		{ResourceZynthiumBar, 5},
		{ResourceKeaniumBar, 5},
		{ResourceOxidant, 5},
		{ResourceReductant, 5},
		{ResourcePurifier, 5},
		{ResourceGhodiumMelt, 20},
		{ResourceBattery, 10},
		{ResourceComposite, 10},
		{ResourceCrystal, 15},
		{ResourceLiquid, 30},
	}
	containerAmounts = []int{0, 500, 4000, 10000, 50000, 360000}
)

type rewardDensity struct {
	resource string
	density  int
}

// calcReward is utils.calcReward: up to limit of the resources (0 for all), in random order,
// each a random share of what is left of target density, and the last the rest. As in the
// reference, the last share is divided by the density at its position in the list rather than
// its own.
func calcReward(rnd *strongholdRandom, rewards []rewardDensity, target, limit int) map[string]int {
	// lodash 3 _.shuffle of _.range(len).
	order := make([]int, len(rewards))
	for i := range order {
		r := int(rnd.next() * float64(i+1))
		if r != i {
			order[i] = order[r]
		}
		order[r] = i
	}
	if limit > 0 && len(order) > limit {
		order = order[:limit]
	}
	if len(order) == 0 {
		return map[string]int{}
	}
	jsRound := func(f float64) int { return int(math.Floor(f + 0.5)) }
	result := make([]int, len(order))
	current := 0
	for i := 0; i < len(order)-1; i++ {
		d := rewards[order[i]].density
		result[i] = max(0, jsRound(rnd.next()*float64(target-current)/float64(d)))
		current += result[i] * d
	}
	last := len(order) - 1
	result[last] = max(0, jsRound(float64(target-current)/float64(rewards[last].density)))
	store := map[string]int{}
	for i, o := range order {
		if result[i] > 0 {
			store[rewards[o].resource] = result[i]
		}
	}
	return store
}

// coreLoot is invader-core/destroy.js's reward: the first 1+rewardLevel commodities of the
// core's deposit chain.
func coreLoot(w *World, core *Entity) map[string]int {
	if core.Core == nil {
		return nil
	}
	chain := coreRewards[core.Core.DepositType]
	t, ok := strongholdTemplates[core.Core.TemplateName]
	if len(chain) == 0 || !ok {
		return nil
	}
	n := min(1+t.RewardLevel, len(chain))
	rewards := make([]rewardDensity, n)
	for i := range n {
		rewards[i] = rewardDensity{chain[i], coreDensities[i]}
	}
	return calcReward(&strongholdRandom{key: core.ID + ":loot", tick: w.GameTime}, rewards, coreAmounts[t.RewardLevel], 0)
}
