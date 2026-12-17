package engine

import (
	"fmt"
	"math"
	"sort"
)

// Step advances the simulation by 1 tick, deterministically resolving all queued intents,
// spawns, movement, creep actions, towers, links, regeneration, controller levels, decay, and deaths.
func (w *World) Step() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.GameTime++
	w.flows = w.flows[:0]
	if w.actorRooms == nil {
		w.actorRooms = map[string]string{}
	} else {
		clear(w.actorRooms)
	}

	// Clear previous tick's action logs / say text and promote pending visuals, and find the
	// rooms at rest (rest.go): the per-room phases skip them.
	roomNames := w.sortedRoomNamesLocked()
	atRest := make([]bool, len(roomNames))
	for i, name := range roomNames {
		room := w.Rooms[name]
		room.Visuals = room.pendingVisuals
		room.pendingVisuals = nil
		room.events = nil
		for _, e := range room.Entities {
			if e.User != "" {
				w.actorRooms[e.ID] = name
			}
			if len(e.ActionLog) > 0 {
				e.recentActions, e.recentTick = e.ActionLog, w.GameTime-1
				e.recentX, e.recentY = e.X, e.Y
			}
			e.ActionLog = nil
			e.SayText = ""
			e.ObserveRoom = "" // processor.js: an observer sees its room for one turn
		}
		atRest[i] = roomAtRest(room)
	}
	active := activeRooms(roomNames, atRest)

	// NPC controllers queue their intents alongside the bots' (processor.js runs the invader
	// and keeper preticks before any intent).
	w.runNPCsLocked(active)
	w.runStrongholdsLocked(active)
	pending := w.takePendingLocked()

	// Spawns and extensions beyond the controller's allowance go off before any intent runs
	// (processor.js calls _calc_spawns ahead of the intents), against the level at tick start.
	for _, name := range active {
		updateOffFlags(w.Rooms[name])
	}

	// 0. Safe Mode activations (take effect before combat on this tick) and queued construction sites.
	activateQueuedSafeModes(pending.safeModes, w)
	for _, in := range pending.sites {
		w.createConstructionSiteLocked(in.userID, in.request)
	}
	applyRoomRequests(w, pending.roomOps)
	applySetPublic(w, pending.publics)
	applyFlagRequests(w, pending.flags)

	// The reference order (processor.js): every object's intents run first, against the
	// positions creeps held at the start of the tick; movement.check and the per-object tick
	// handlers run after, and creeps/tick.js moves each creep before applying its damage.
	// So a creep that harvests, transfers or attacks and also moves acts from where it stood.

	// 1. Intents: new spawns, creep and link actions, towers. Combat damage and healing are
	//    buffered so duels are order-independent.
	w.pulls.reset()
	processSpawnIntents(w, pending.spawns)
	deltas := newCombatDeltas(w)
	processCreepActions(w, pending.creeps, deltas)
	processTowers(w, pending.towers, deltas)
	processLabs(w, pending.labs)
	processProduces(w, pending.produces)
	processPowerSpawns(w, pending.processPowers)
	applyObserves(w, pending.observes)
	processCoreActions(w, pending.cores)
	tickLinks(w, active)
	stageTerminalSends(w, pending.sends)

	// 2. Movement & fatigue.
	resolveMovement(w, pending.moves, active)

	// 3. Damage and healing land after the move, as in creeps/tick.js.
	deltas.apply(w)

	// A room at rest may have woken since the tick began: a creep walked in, or a site or a
	// nuke was placed.
	active = wokenRooms(w, roomNames, active, atRest)

	// 4. Spawns finish onto the post-move tiles.
	completeSpawns(w, active)
	completeCoreSpawns(w, active)

	// 5. Passive room ticks: source regen, controller levels/downgrade, decay, deaths.
	processRoomPassives(w, active)

	// The global phase (processor/global.js, global-intents/market.js), after every room:
	// terminal sends, then the market's intents, deals and order upkeep.
	byRoom, senders := terminalsByRoom(w, active)
	processTerminalSends(w, byRoom, senders)
	processPowerCreepIntents(w, pending.powerCreeps)
	processMarket(w, byRoom, pending.market)

	// 6. Invader raids (cronjobs.js genInvaders) enter for the next tick, and strongholds
	//    appear (genStrongholds) and expand (expandStrongholds).
	w.genInvadersLocked(roomNames)
	w.genStrongholdsLocked()
	w.expandStrongholdsLocked()
	w.genDepositsLocked(roomNames)
	w.genPowerBanksLocked(roomNames)
}

func activateQueuedSafeModes(safeModeIntents []authorized[ActivateSafeModeRequest], w *World) {
	for _, in := range safeModeIntents {
		ctrl := w.getEntityLocked(in.request.ActorID)
		if ctrl == nil || ctrl.Type != StructureController || ctrl.User != in.userID || ctrl.Level <= 0 {
			continue
		}
		// The bot saw the world at GameTime-1, so check the timing against that tick.
		if ctrl.SafeMode > w.GameTime || ctrl.SafeModeAvailable <= 0 || !safeModeReady(ctrl, w.GameTime-1) {
			continue
		}
		ctrl.SafeModeAvailable--
		ctrl.SafeMode = w.GameTime + SafeModeDuration
		ctrl.SafeModeCooldown = w.GameTime + SafeModeCooldown
		w.recordEventLocked(ctrl.Room, "rcl", fmt.Sprintf("%s activated Safe Mode!", w.userNameLocked(ctrl.User)), ctrl)
	}
}

// processCreepActions follows processor.js's object loop with creeps/intents.js and
// links/intents.js. Creeps and links are taken in the order their first intent arrived; a
// link runs its transferEnergy, and each creep its actions in actionKind order, an action
// whose priority list (actionPriorities) names another intent the creep has this tick being
// dropped. A later intent of the same kind replaces an earlier one.
func processCreepActions(w *World, intents []CreepAction, deltas *combatDeltas) {
	for _, o := range groupObjectIntents(intents) {
		actor := w.getEntityLocked(o.actorID)
		if actor == nil {
			continue
		}
		room := w.Rooms[actor.Room]
		if room == nil {
			continue
		}
		ctx := creepContext{w, room, actor, deltas}
		switch {
		case actor.Type == StructureLink:
			if in := o.byKind[kindLinkTransfer]; in != nil {
				in.apply(ctx)
			}
		case actor.Type == TypeCreep && !actor.Spawning && actor.Hits > 0:
			o.applyCreep(ctx)
		case actor.Type == TypePowerCreep:
			o.applyPowerCreep(ctx)
		}
	}
}

// objectIntents is one object's intents this tick, at most one of each kind.
type objectIntents struct {
	actorID string
	byKind  [numActionKinds]CreepAction
}

// groupObjectIntents groups intents by object, in the order each object's first intent
// arrived; a later intent of a kind replaces the earlier one.
func groupObjectIntents(intents []CreepAction) []objectIntents {
	index := make(map[string]int, len(intents))
	var objects []objectIntents
	for _, in := range intents {
		k := in.key()
		i, ok := index[k.actorID]
		if !ok {
			i = len(objects)
			index[k.actorID] = i
			objects = append(objects, objectIntents{actorID: k.actorID})
		}
		objects[i].byKind[k.kind] = in
	}
	return objects
}

// applyCreep runs a creep's actions in actionKind order, dropping one whose priority list
// names another intent the creep has, and stopping if the creep is gone (suicide).
func (o *objectIntents) applyCreep(ctx creepContext) {
kinds:
	for kind, in := range o.byKind {
		if in == nil {
			continue
		}
		for _, blocker := range actionPriorities[kind] {
			if o.byKind[blocker] != nil {
				continue kinds
			}
		}
		in.apply(ctx)
		if ctx.room.Entities[ctx.actor.ID] == nil {
			return
		}
	}
}

func processRoomPassives(w *World, roomNames []string) {
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		ids := room.sortedPassiveIDs()

		ctrl := room.FindController()

		// processor.js snapshots the room's spawn and extension energy, every user's, once
		// after the intents, leaving out structures past the RCL allowance (!i.off);
		// spawns/tick.js regenerates against that total.
		energyAvailable := 0
		for _, e := range room.Entities {
			if (e.Type == StructureSpawn || e.Type == StructureExtension) && !e.Off {
				energyAvailable += e.UsedCapacity(ResourceEnergy)
			}
		}
		regen := regenSpawns(room, ctrl)

		for _, id := range ids {
			e, ok := room.Entities[id]
			if !ok {
				continue
			}

			tickRoomEntity(w, room, e, id, ctrl, energyAvailable, regen)
			// processor.js: an object whose collapse timer has run out goes, leaving nothing.
			if e.collapsed(w.GameTime-1) && room.Entities[id] == e {
				delete(room.Entities, id)
				continue
			}

			removeDestroyedStructure(w, room, e, id)
		}
	}
}

func (r *Room) sortedPassiveIDs() []string {
	if len(r.passiveIDs) == len(r.Entities) {
		valid := true
		for _, id := range r.passiveIDs {
			if r.Entities[id] == nil {
				valid = false
				break
			}
		}
		if valid {
			return r.passiveIDs
		}
	}
	r.passiveIDs = r.passiveIDs[:0]
	for id := range r.Entities {
		r.passiveIDs = append(r.passiveIDs, id)
	}
	sort.Strings(r.passiveIDs)
	return r.passiveIDs
}

// tickSpawn follows spawns/tick.js: a spawn the room's controller allows gains 1 energy a
// tick, spawning or not, while the room's snapshot total is under SPAWN_ENERGY_CAPACITY.
func tickSpawn(e *Entity, energyAvailable int, regen map[*Entity]bool) {
	if regen[e] && energyAvailable < SpawnEnergyCapacity && e.UsedCapacity(ResourceEnergy) < SpawnEnergyCapacity {
		e.AddStore(ResourceEnergy, 1)
	}
}

// regenSpawns lists the spawns spawns/tick.js lets regenerate: the controller's owner's, at
// level 1 or more, and when the room holds more spawns than the level allows, only the ones
// nearest the controller (counting every user's spawns).
func regenSpawns(room *Room, ctrl *Entity) map[*Entity]bool {
	if ctrl == nil || ctrl.Level < 1 || ctrl.User == "" {
		return nil
	}
	var spawns []*Entity
	for _, e := range room.Entities {
		if e.Type == StructureSpawn {
			spawns = append(spawns, e)
		}
	}
	sort.Slice(spawns, func(i, j int) bool {
		di := ChebyshevDist(spawns[i].X, spawns[i].Y, ctrl.X, ctrl.Y)
		dj := ChebyshevDist(spawns[j].X, spawns[j].Y, ctrl.X, ctrl.Y)
		if di != dj {
			return di < dj
		}
		return spawns[i].ID < spawns[j].ID
	})
	allowed := ControllerStructures[StructureSpawn][ctrl.Level]
	out := make(map[*Entity]bool)
	for i, e := range spawns {
		if i < allowed && e.User == ctrl.User {
			out[e] = true
		}
	}
	return out
}

// tickSource follows sources/tick.js. The regeneration timer starts whenever the source is
// below capacity, and holds the same absolute tick as the reference: Go processes a turn at
// GameTime+1, so the reference's "next-1" comparison becomes ">= next" here. Capacity is
// re-read from the controller every tick: 1500 neutral, 3000 owned or reserved, 4000 with no
// controller.
func tickSource(e *Entity, w *World, ctrl *Entity) {
	if e.Energy < e.EnergyCapacity {
		if e.NextRegenerationTime == 0 {
			e.NextRegenerationTime = w.GameTime - 1 + SourceEnergyRegen
		}
		if w.GameTime >= e.NextRegenerationTime {
			e.Energy = e.EnergyCapacity
			e.NextRegenerationTime = 0
		}
	}
	switch {
	case ctrl == nil:
		e.EnergyCapacity = SourceEnergyKeeperCapacity
	case ctrl.User == "" && ctrl.ReservationUser == "":
		e.EnergyCapacity = SourceEnergyNeutralCapacity
		e.Energy = min(e.Energy, SourceEnergyNeutralCapacity)
	default:
		e.EnergyCapacity = SourceEnergyCapacity
	}
}

// tickController follows controllers/tick.js. Stored times hold the reference's absolute
// ticks; Go processes the turn at GameTime+1, so the reference's gameTime is GameTime-1 and
// its "gameTime >= t-1" tests become "GameTime >= t".
func tickController(e *Entity, w *World, room *Room) {
	now := w.GameTime - 1
	upgraded := e.upgraded
	e.upgraded = 0
	if e.ReservationUser != "" && (w.GameTime >= e.ReservationEndTime || e.User != "") {
		e.ReservationUser = ""
		e.ReservationEndTime = 0
	}
	// controllers/tick.js: a stronghold's controller (user 2) neither downgrades nor ages.
	if e.User == "" || e.Level <= 0 || e.User == InvaderUserID {
		e.upgradeBlockedNext = 0
		return
	}
	if e.upgradeBlockedNext != 0 {
		e.UpgradeBlocked = e.upgradeBlockedNext
		e.upgradeBlockedNext = 0
	}
	if e.DowngradeTime == 0 {
		e.DowngradeTime = now + int64(ControllerDowngrade[e.Level]) + 1
		return
	}
	// An upgraded controller gains CONTROLLER_DOWNGRADE_RESTORE+1 ticks, up to full.
	if upgraded > 0 && e.UpgradeBlocked <= w.GameTime {
		e.DowngradeTime = min(e.DowngradeTime+ControllerDowngradeRestore+1, now+int64(ControllerDowngrade[e.Level])+1)
		return
	}
	ownerID, startLevel := e.User, e.Level
	for w.GameTime >= e.DowngradeTime && e.Level > 0 {
		e.Level--
		ownerName := w.userNameLocked(ownerID)
		if e.Level == 0 {
			w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s lost controller (RCL 0)", ownerName), e)
			e.User = ""
			e.Progress = 0
			e.ProgressTotal = 0
			e.DowngradeTime = 0
			e.UpgradeBlocked = 0
			e.SafeMode = 0
			e.SafeModeAvailable = 0
		} else {
			w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s controller downgraded to RCL %d", ownerName, e.Level), e)
			// The lost level is not lost progress: the controller keeps 90% of the level below.
			e.DowngradeTime += int64(ControllerDowngrade[e.Level]/2) + 1
			e.Progress += int(math.Round(float64(ControllerLevels[e.Level]) * 0.9))
			e.ProgressTotal = ControllerLevels[e.Level]
			e.SafeModeAvailable = 0
		}
		e.SafeModeCooldown = w.GameTime + SafeModeCooldown
	}
	if e.Level != startLevel {
		updateExtensionCapacities(room, ownerID, e.Level)
	}
}

// tickRoad follows roads/tick.js: swamp roads lose 5x, tunnels 150x, in step with their hits.
func tickRoad(e *Entity, w *World, room *Room) {
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + RoadDecayTime
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= RoadDecayAmount * roadTerrainRatio(room, e.X, e.Y)
		e.NextDecayTime = w.GameTime + RoadDecayTime
	}
}

func tickContainer(e *Entity, w *World, room *Room, roomOwned bool) {
	period := int64(ContainerDecayTime)
	if roomOwned {
		period = int64(ContainerDecayTimeOwn)
	}
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + period
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= ContainerDecay
		e.NextDecayTime = w.GameTime + period
		// containers/tick.js: a container that decays away spills its store on the tile.
		if e.Hits <= 0 {
			for _, res := range sortedStoreKeys(e.Store) {
				dropResource(w, room, e.X, e.Y, res, e.Store[res])
			}
			e.Store = nil
		}
	}
}

func tickRampart(e *Entity, w *World, ctrl *Entity) {
	if e.User != InvaderUserID { // ramparts/tick.js leaves a stronghold's hitsMax alone
		e.HitsMax = rampartHitsMax(e, ctrl)
	}
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + RampartDecayTime
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= RampartDecayAmount
		e.NextDecayTime = w.GameTime + RampartDecayTime
	}
}

func tickResource(e *Entity, id string, room *Room) {
	decay := max(int(math.Ceil(float64(e.Amount)/float64(EnergyDecay))), 1)
	e.Amount -= decay
	if e.Amount <= 0 {
		delete(room.Entities, id)
	}
}

func tickTombstone(e *Entity, w *World, id string, room *Room) {
	if e.DecayTime > 0 && w.GameTime >= e.DecayTime {
		// Sorted, so the new piles get the same IDs on every run.
		for _, res := range sortedStoreKeys(e.Store) {
			dropResource(w, room, e.X, e.Y, res, e.Store[res])
		}
		delete(room.Entities, id)
	}
}

func tickCreep(e *Entity, w *World, id string, room *Room) {
	if !e.Spawning && (e.Hits <= 0 || (e.AgeTime > 0 && w.GameTime >= e.AgeTime)) {
		if e.Hits <= 0 {
			w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed", w.userNameLocked(e.User), e.Name), e)
		}
		spawnTombstone(w, room, e, CreepCorpseRate)
		delete(room.Entities, id)
		room.logDestroyed(e, "creep")
	}
}

// tickNatural ticks what the world puts in a room rather than a player: sources, minerals,
// deposits, power banks and keeper lairs.
func tickNatural(e *Entity, w *World, id string, room *Room, ctrl *Entity) {
	switch e.Type {
	case TypeSource:
		tickSource(e, w, ctrl)
	case TypeMineral:
		tickMineral(e, w)
	case TypeDeposit:
		tickDeposit(e, w, id, room)
	case StructurePowerBank:
		tickPowerBank(e, w, id, room)
	case StructureKeeperLair:
		tickKeeperLair(e, w, room)
	}
}

func tickRoomEntity(w *World, room *Room, e *Entity, id string, ctrl *Entity, energyAvailable int, regen map[*Entity]bool) {
	roomOwned := ctrl != nil && ctrl.User != ""
	switch e.Type {
	case StructureSpawn:
		tickSpawn(e, energyAvailable, regen)
	case TypeSource, TypeMineral, TypeDeposit, StructurePowerBank, StructureKeeperLair:
		tickNatural(e, w, id, room, ctrl)
	case StructureExtractor:
		tickExtractor(e)
	case StructureController:
		tickController(e, w, room)
	case StructureRoad:
		tickRoad(e, w, room)
	case StructureContainer:
		tickContainer(e, w, room, roomOwned)
	case StructureStorage, StructureTerminal, StructureFactory:
		tickBulkStore(e, ctrl)
	case StructureRampart:
		tickRampart(e, w, ctrl)
	case StructureInvaderCore:
		tickInvaderCore(e, w, room)
	case TypeResource, TypeTombstone, TypeRuin:
		tickLeftover(e, w, id, room)
	case TypeCreep:
		tickCreep(e, w, id, room)
	}
}

// bulkStoreCapacity is a storage's and a terminal's capacity while it is usable.
var bulkStoreCapacity = map[string]int{StructureStorage: StorageCapacity, StructureTerminal: TerminalCapacity, StructureFactory: FactoryCapacity}

// tickBulkStore sets a storage's or terminal's capacity as storages/tick.js and
// terminal/tick.js do: full while its owner controls the room at a level that
// allows one, else 0, so one in a room lost or downgraded keeps what it holds
// but takes nothing more. A room without a controller leaves it alone.
func tickBulkStore(e *Entity, ctrl *Entity) {
	if ctrl == nil {
		return
	}
	capacity := 0
	if ctrl.Level > 0 && ctrl.User == e.User && ControllerStructures[e.Type][ctrl.Level] > 0 {
		capacity = bulkStoreCapacity[e.Type]
	}
	e.StoreCapacity = capacity
}

// tickLeftover ticks what is left lying about: dropped resources, tombstones and ruins.
func tickLeftover(e *Entity, w *World, id string, room *Room) {
	switch e.Type {
	case TypeResource:
		tickResource(e, id, room)
	case TypeTombstone:
		tickTombstone(e, w, id, room)
	case TypeRuin:
		tickRuin(e, w, id, room)
	}
}

func removeDestroyedStructure(w *World, room *Room, e *Entity, id string) {
	// Remove destroyed structures.
	if e.IsStructure() && e.HasHits() && e.Hits <= 0 {
		room.logDestroyed(e, e.Type)
		if e.Type == StructureSpawn && e.SpawningInfo != nil {
			// Remove orphaned in-progress spawning creep so its name is not permanently leaked.
			delete(room.Entities, e.SpawningInfo.CreepID)
			e.SpawningInfo = nil
		}
		if e.Type == StructureSpawn || e.Type == StructureTower || e.Type == StructureStorage || e.Type == StructureExtension || e.Type == StructureTerminal || e.Type == StructureFactory {
			label := e.Type
			if e.Name != "" {
				label = e.Name
			}
			w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s %s destroyed", w.userNameLocked(e.User), label), e)
		}
		delete(room.Entities, id)
	}
}
