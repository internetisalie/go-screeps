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

	// Clear previous tick's action logs / say text and promote pending visuals.
	roomNames := make([]string, 0, len(w.Rooms))
	for name, room := range w.Rooms {
		roomNames = append(roomNames, name)
		room.Visuals = room.pendingVisuals
		room.pendingVisuals = nil
		for _, e := range room.Entities {
			e.ActionLog = nil
			e.SayText = ""
		}
	}
	sort.Strings(roomNames)

	// Drain queued intents.
	intents := w.intents
	w.intents = nil

	var spawnIntents []Intent
	var moveIntents []Intent
	var creepIntents []Intent
	var towerIntents []Intent
	var linkIntents []Intent
	var safeModeIntents []Intent
	var siteIntents []Intent

	for _, in := range intents {
		switch in.Type {
		case IntentSpawnCreep:
			spawnIntents = append(spawnIntents, in)
		case IntentMove:
			moveIntents = append(moveIntents, in)
		case IntentTowerAttack, IntentTowerHeal, IntentTowerRepair:
			towerIntents = append(towerIntents, in)
		case IntentLinkTransfer:
			linkIntents = append(linkIntents, in)
		case IntentActivateSafeMode:
			safeModeIntents = append(safeModeIntents, in)
		case IntentCreateConstructionSite:
			siteIntents = append(siteIntents, in)
		default:
			creepIntents = append(creepIntents, in)
		}
	}

	// 0. Safe Mode activations (take effect before combat on this tick) and queued construction sites.
	activateQueuedSafeModes(safeModeIntents, w)
	for _, in := range siteIntents {
		w.createConstructionSiteLocked(in.UserID, in.TargetRoom, in.TargetX, in.TargetY, in.StructureType)
	}

	// 1. Spawns: start new spawns and complete finished ones.
	processSpawns(w, roomNames, spawnIntents)

	// 2. Movement & fatigue.
	resolveMovement(w, moveIntents)

	// 3 & 4. Creep actions, Towers, and Links — buffer combat damage/heal deltas so duels are order-independent.
	deltas := newCombatDeltas()
	processCreepActions(w, creepIntents, deltas)
	processTowers(w, towerIntents, deltas)
	deltas.apply()
	processLinks(w, roomNames, linkIntents)

	// 5. Passive room ticks: source regen, controller levels/downgrade, decay, deaths.
	processRoomPassives(w, roomNames)
}

func activateQueuedSafeModes(safeModeIntents []Intent, w *World) {
	for _, in := range safeModeIntents {
		ctrl := w.getEntityLocked(in.ActorID)
		if ctrl == nil || ctrl.Type != StructureController || ctrl.User != in.UserID || ctrl.Level <= 0 {
			continue
		}
		if ctrl.SafeMode > w.GameTime || ctrl.SafeModeCooldown > w.GameTime || ctrl.SafeModeAvailable <= 0 {
			continue
		}
		ctrl.SafeModeAvailable--
		ctrl.SafeMode = w.GameTime + SafeModeDuration
		ctrl.SafeModeCooldown = w.GameTime + SafeModeCooldown
		w.recordEventLocked(ctrl.Room, "rcl", fmt.Sprintf("%s activated Safe Mode!", w.userNameLocked(ctrl.User)))
	}
}

func actionConflictGroup(t IntentType) string {
	switch t {
	case IntentHarvest, IntentBuild, IntentRepair, IntentUpgradeController, IntentDismantle, IntentClaimController, IntentReserveController, IntentAttackController:
		return "work"
	case IntentHeal, IntentRangedHeal:
		return "heal"
	case IntentAttack:
		return "attack"
	case IntentRangedAttack, IntentRangedMassAttack:
		return "ranged"
	default:
		return string(t)
	}
}

func processCreepActions(w *World, intents []Intent, deltas *combatDeltas) {
	// Keep one intent per (actorID, conflictGroup) — last intent wins.
	type key struct {
		actor string
		group string
	}
	dedup := make(map[key]Intent, len(intents))
	order := make([]key, 0, len(intents))
	for _, in := range intents {
		k := key{actor: in.ActorID, group: actionConflictGroup(in.Type)}
		if _, exists := dedup[k]; !exists {
			order = append(order, k)
		}
		dedup[k] = in
	}

	for _, k := range order {
		in := dedup[k]
		actor := w.getEntityLocked(in.ActorID)
		if actor == nil || actor.Type != TypeCreep || actor.Spawning || actor.Hits <= 0 {
			continue
		}
		room := w.Rooms[actor.Room]
		if room == nil {
			continue
		}

		if apply := actionHandlers[in.Type]; apply != nil {
			apply(creepAction{w, room, actor, in, deltas})
		}
	}
}

func processRoomPassives(w *World, roomNames []string) {
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		ids := make([]string, 0, len(room.Entities))
		for id := range room.Entities {
			ids = append(ids, id)
		}
		sort.Strings(ids)

		ctrl := room.FindController()
		roomOwned := ctrl != nil && ctrl.User != ""

		// Track total spawn+extension energy per user for Screeps passive spawn regen (< 300).
		userEnergy := make(map[string]int)
		for _, id := range ids {
			if e, ok := room.Entities[id]; ok && (e.Type == StructureSpawn || e.Type == StructureExtension) {
				userEnergy[e.User] += e.UsedCapacity(ResourceEnergy)
			}
		}

		for _, id := range ids {
			e, ok := room.Entities[id]
			if !ok {
				continue
			}

			tickRoomEntity(w, room, e, id, roomOwned, userEnergy)

			removeDestroyedStructure(w, room, e, id)
		}
	}
}

func tickSpawn(e *Entity, userEnergy map[string]int) {
	if e.SpawningInfo == nil && userEnergy[e.User] < SpawnEnergyCapacity && e.UsedCapacity(ResourceEnergy) < SpawnEnergyCapacity {
		if added := e.AddStore(ResourceEnergy, 1); added > 0 {
			userEnergy[e.User] += added
		}
	}
}

func tickSource(e *Entity, w *World) {
	if e.NextRegenerationTime > 0 && w.GameTime >= e.NextRegenerationTime {
		e.Energy = e.EnergyCapacity
		e.NextRegenerationTime = 0
	}
}

func tickController(e *Entity, w *World, room *Room) {
	if e.User == "" && e.ReservationUser != "" && w.GameTime >= e.ReservationEndTime {
		e.ReservationUser = ""
		e.ReservationEndTime = 0
		syncRoomSourceCapacities(room, false)
	}
	if e.User != "" && e.Level > 0 {
		checkControllerUpgrade(w, room, e)
		if e.DowngradeTime > 0 && w.GameTime >= e.DowngradeTime {
			ownerID := e.User
			ownerName := w.userNameLocked(ownerID)
			e.Level--
			if e.Level <= 0 {
				w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s lost controller (RCL 0)", ownerName))
				e.Level = 0
				e.User = ""
				e.Progress = 0
				e.ProgressTotal = 0
				e.DowngradeTime = 0
				syncRoomSourceCapacities(room, false)
			} else {
				w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s controller downgraded to RCL %d", ownerName, e.Level))
				e.Progress = 0
				e.ProgressTotal = ControllerLevels[e.Level]
				e.DowngradeTime = w.GameTime + int64(ControllerDowngrade[e.Level])
			}
			updateExtensionCapacities(room, ownerID, e.Level)
		}
	}
}

func tickRoad(e *Entity, w *World) {
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + RoadDecayTime
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= RoadDecayAmount
		e.NextDecayTime = w.GameTime + RoadDecayTime
	}
}

func tickContainer(e *Entity, w *World, roomOwned bool) {
	period := int64(ContainerDecayTime)
	if roomOwned {
		period = int64(ContainerDecayTimeOwn)
	}
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + period
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= ContainerDecay
		e.NextDecayTime = w.GameTime + period
	}
}

func tickRampart(e *Entity, w *World) {
	if e.NextDecayTime == 0 {
		e.NextDecayTime = w.GameTime + RampartDecayTime
	} else if w.GameTime >= e.NextDecayTime {
		e.Hits -= RampartDecayAmount
		e.NextDecayTime = w.GameTime + RampartDecayTime
	}
}

func tickResource(e *Entity, id string, room *Room) {
	decay := int(math.Ceil(float64(e.Amount) / float64(EnergyDecay)))
	if decay < 1 {
		decay = 1
	}
	e.Amount -= decay
	if e.Amount <= 0 {
		delete(room.Entities, id)
	}
}

func tickTombstone(e *Entity, w *World, id string, room *Room) {
	if e.DecayTime > 0 && w.GameTime >= e.DecayTime {
		for res, amt := range e.Store {
			if amt > 0 {
				dropResource(w, room, e.X, e.Y, res, amt)
			}
		}
		delete(room.Entities, id)
	}
}

func tickCreep(e *Entity, w *World, id string, room *Room) {
	if !e.Spawning && (e.Hits <= 0 || (e.AgeTime > 0 && w.GameTime >= e.AgeTime)) {
		if e.Hits <= 0 {
			w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed", w.userNameLocked(e.User), e.Name))
		}
		spawnTombstone(w, room, e)
		delete(room.Entities, id)
	}
}

func tickRoomEntity(w *World, room *Room, e *Entity, id string, roomOwned bool, userEnergy map[string]int) {
	switch e.Type {
	case StructureSpawn:
		tickSpawn(e, userEnergy)
	case TypeSource:
		tickSource(e, w)
	case StructureController:
		tickController(e, w, room)
	case StructureRoad:
		tickRoad(e, w)
	case StructureContainer:
		tickContainer(e, w, roomOwned)
	case StructureRampart:
		tickRampart(e, w)
	case TypeResource:
		tickResource(e, id, room)
	case TypeTombstone:
		tickTombstone(e, w, id, room)
	case TypeCreep:
		tickCreep(e, w, id, room)
	}
}

func removeDestroyedStructure(w *World, room *Room, e *Entity, id string) {
	// Remove destroyed structures.
	if e.IsStructure() && e.HitsMax > 0 && e.Hits <= 0 {
		if e.Type == StructureSpawn && e.SpawningInfo != nil {
			// Remove orphaned in-progress spawning creep so its name is not permanently leaked.
			delete(room.Entities, e.SpawningInfo.CreepID)
			e.SpawningInfo = nil
		}
		if e.Type == StructureSpawn || e.Type == StructureTower || e.Type == StructureStorage || e.Type == StructureExtension {
			label := e.Type
			if e.Name != "" {
				label = e.Name
			}
			w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s %s destroyed", w.userNameLocked(e.User), label))
		}
		delete(room.Entities, id)
	}
}
