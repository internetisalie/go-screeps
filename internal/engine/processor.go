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
	for _, in := range safeModeIntents {
		ctrl := w.getEntityLocked(in.ActorID)
		if ctrl == nil || ctrl.Type != STRUCTURE_CONTROLLER || ctrl.User != in.UserID || ctrl.Level <= 0 {
			continue
		}
		if ctrl.SafeMode > w.GameTime || ctrl.SafeModeCooldown > w.GameTime || ctrl.SafeModeAvailable <= 0 {
			continue
		}
		ctrl.SafeModeAvailable--
		ctrl.SafeMode = w.GameTime + SAFE_MODE_DURATION
		ctrl.SafeModeCooldown = w.GameTime + SAFE_MODE_COOLDOWN
		w.recordEventLocked(ctrl.Room, "rcl", fmt.Sprintf("%s activated Safe Mode!", w.userNameLocked(ctrl.User)))
	}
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
		if actor == nil || actor.Type != TYPE_CREEP || actor.Spawning || actor.Hits <= 0 {
			continue
		}
		room := w.Rooms[actor.Room]
		if room == nil {
			continue
		}

		switch in.Type {
		case IntentHarvest:
			harvest(w, room, actor, room.Entities[in.TargetID])

		case IntentPickup:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != TYPE_RESOURCE || target.Amount <= 0 {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			taken := actor.AddStore(target.ResourceType, target.Amount)
			target.Amount -= taken
			if target.Amount <= 0 {
				delete(room.Entities, target.ID)
			}

		case IntentDrop:
			res := in.ResourceType
			if res == "" {
				res = RESOURCE_ENERGY
			}
			amt := in.Amount
			if amt <= 0 {
				amt = actor.UsedCapacity(res)
			}
			dropped := actor.SubStore(res, amt)
			if dropped > 0 {
				dropResource(w, room, actor.X, actor.Y, res, dropped)
			}

		case IntentTransfer:
			res := in.ResourceType
			if res == "" {
				res = RESOURCE_ENERGY
			}
			target := room.Entities[in.TargetID]
			if target == nil || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			amt := in.Amount
			if amt <= 0 {
				amt = actor.UsedCapacity(res)
			}
			free := target.FreeCapacity(res)
			if amt > free {
				amt = free
			}
			taken := actor.SubStore(res, amt)
			if taken > 0 {
				target.AddStore(res, taken)
				actor.SetAction("transfer", target.X, target.Y)
				if target.Type == TYPE_CREEP {
					target.SetAction("receive", actor.X, actor.Y)
				}
			}

		case IntentWithdraw:
			res := in.ResourceType
			if res == "" {
				res = RESOURCE_ENERGY
			}
			target := room.Entities[in.TargetID]
			if target == nil || (!target.IsStructure() && target.Type != TYPE_TOMBSTONE) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			amt := in.Amount
			if amt <= 0 {
				amt = target.UsedCapacity(res)
			}
			free := actor.FreeCapacity(res)
			if amt > free {
				amt = free
			}
			taken := target.SubStore(res, amt)
			if taken > 0 {
				actor.AddStore(res, taken)
				actor.SetAction("withdraw", target.X, target.Y)
			}

		case IntentBuild:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != TYPE_CONSTRUCTION_SITE {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			work := actor.CountActiveParts(WORK)
			energy := actor.UsedCapacity(RESOURCE_ENERGY)
			rem := target.ProgressTotal - target.Progress
			if work == 0 || energy <= 0 || rem <= 0 {
				continue
			}
			amt := work * BUILD_POWER
			if amt > energy {
				amt = energy
			}
			if amt > rem {
				amt = rem
			}
			actor.SubStore(RESOURCE_ENERGY, amt)
			target.Progress += amt
			actor.SetAction("build", target.X, target.Y)
			if target.Progress >= target.ProgressTotal {
				completeConstructionSite(w, room, target)
			}

		case IntentRepair:
			target := room.Entities[in.TargetID]
			if target == nil || !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 || target.Hits >= target.HitsMax {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			work := actor.CountActiveParts(WORK)
			energy := actor.UsedCapacity(RESOURCE_ENERGY)
			if work == 0 || energy <= 0 {
				continue
			}
			maxHits := work * REPAIR_POWER
			needed := target.HitsMax - target.Hits
			if maxHits > needed {
				maxHits = needed
			}
			energyNeeded := int(math.Ceil(float64(maxHits) * REPAIR_COST))
			if energyNeeded > energy {
				energyNeeded = energy
				maxHits = int(float64(energyNeeded) / REPAIR_COST)
				if maxHits > needed {
					maxHits = needed
				}
			}
			if energyNeeded > 0 && maxHits > 0 {
				actor.SubStore(RESOURCE_ENERGY, energyNeeded)
				target.Hits += maxHits
				if target.Hits > target.HitsMax {
					target.Hits = target.HitsMax
				}
				actor.SetAction("repair", target.X, target.Y)
			}

		case IntentUpgradeController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != STRUCTURE_CONTROLLER || target.User != actor.User || target.UpgradeBlocked > w.GameTime {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			work := actor.CountActiveParts(WORK)
			energy := actor.UsedCapacity(RESOURCE_ENERGY)
			if work == 0 || energy <= 0 {
				continue
			}
			amt := work * UPGRADE_CONTROLLER_POWER
			if amt > energy {
				amt = energy
			}
			actor.SubStore(RESOURCE_ENERGY, amt)
			target.Progress += amt
			if w.UserGCL == nil {
				w.UserGCL = make(map[string]int)
			}
			w.UserGCL[actor.User] += amt
			if dg, ok := CONTROLLER_DOWNGRADE[target.Level]; ok {
				target.DowngradeTime = w.GameTime + int64(dg)
			}
			actor.SetAction("upgradeController", target.X, target.Y)
			checkControllerUpgrade(w, room, target)

		case IntentClaimController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != STRUCTURE_CONTROLLER || target.User != "" {
				continue
			}
			if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || actor.CountActiveParts(CLAIM) == 0 {
				continue
			}
			gclLevel, _, _ := w.UserGCLInfoLocked(actor.User)
			if w.OwnedRoomCountLocked(actor.User) >= gclLevel {
				continue
			}
			target.User = actor.User
			target.Level = 1
			target.Progress = 0
			target.ProgressTotal = CONTROLLER_LEVELS[1]
			target.DowngradeTime = w.GameTime + int64(CONTROLLER_DOWNGRADE[1])
			target.SafeModeAvailable = 1
			target.ReservationUser = ""
			target.ReservationEndTime = 0
			syncRoomSourceCapacities(room, true)
			w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s claimed %s!", w.userNameLocked(actor.User), room.Name))
			actor.SetAction("claimController", target.X, target.Y)

		case IntentReserveController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != STRUCTURE_CONTROLLER || target.User != "" {
				continue
			}
			if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
				continue
			}
			parts := actor.CountActiveParts(CLAIM)
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
				continue
			}
			if target.ReservationUser != actor.User || target.ReservationEndTime < w.GameTime {
				target.ReservationUser = actor.User
				target.ReservationEndTime = w.GameTime
			}
			target.ReservationEndTime += int64(parts * CONTROLLER_RESERVE)
			maxEnd := w.GameTime + CONTROLLER_RESERVE_MAX
			if target.ReservationEndTime > maxEnd {
				target.ReservationEndTime = maxEnd
			}
			syncRoomSourceCapacities(room, true)
			actor.SetAction("reserveController", target.X, target.Y)

		case IntentAttackController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != STRUCTURE_CONTROLLER {
				continue
			}
			parts := actor.CountActiveParts(CLAIM)
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
				continue
			}
			if target.UpgradeBlocked > w.GameTime || (target.SafeMode > w.GameTime && target.User != actor.User) {
				continue
			}
			if target.User != "" {
				target.DowngradeTime -= int64(parts * CONTROLLER_CLAIM_DOWNGRADE)
				target.UpgradeBlocked = w.GameTime + CONTROLLER_ATTACK_BLOCKED_UPGRADE
			} else if target.ReservationUser != "" && target.ReservationEndTime > w.GameTime {
				target.ReservationEndTime -= int64(parts * CONTROLLER_RESERVE)
				if target.ReservationEndTime <= w.GameTime {
					target.ReservationUser = ""
					target.ReservationEndTime = 0
					syncRoomSourceCapacities(room, false)
				}
			}
			actor.SetAction("attackController", target.X, target.Y)

		case IntentDismantle:
			target := room.Entities[in.TargetID]
			if target == nil || !target.IsStructure() || target.HitsMax <= 0 || target.Hits <= 0 {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			work := actor.CountActiveParts(WORK)
			if work == 0 {
				continue
			}
			effective := resolveCombatTarget(w, room, actor.User, target)
			if effective == nil {
				continue
			}
			dmg := work * DISMANTLE_POWER
			if dmg > effective.Hits {
				dmg = effective.Hits
			}
			deltas.addDamage(effective, dmg)
			gained := int(float64(dmg) * DISMANTLE_COST)
			if gained > 0 {
				stored := actor.AddStore(RESOURCE_ENERGY, gained)
				if overflow := gained - stored; overflow > 0 {
					dropResource(w, room, actor.X, actor.Y, RESOURCE_ENERGY, overflow)
				}
			}
			actor.SetAction("dismantle", target.X, target.Y)

		case IntentAttack:
			target := room.Entities[in.TargetID]
			if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TYPE_CREEP && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			parts := actor.CountActiveParts(ATTACK)
			if parts == 0 {
				continue
			}
			if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
				deltas.addDamage(effective, parts*ATTACK_POWER)
			}
			actor.SetAction("attack", target.X, target.Y)

		case IntentRangedAttack:
			target := room.Entities[in.TargetID]
			if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TYPE_CREEP && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			parts := actor.CountActiveParts(RANGED_ATTACK)
			if parts == 0 {
				continue
			}
			if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
				deltas.addDamage(effective, parts*RANGED_ATTACK_POWER)
			}
			actor.SetAction("rangedAttack", target.X, target.Y)

		case IntentRangedMassAttack:
			parts := actor.CountActiveParts(RANGED_ATTACK)
			if parts == 0 {
				continue
			}
			for _, target := range room.Entities {
				if target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TYPE_CREEP && target.Spawning) {
					continue
				}
				if target.User == "" || target.User == actor.User {
					continue
				}
				dist := ChebyshevDist(actor.X, actor.Y, target.X, target.Y)
				if dist < 1 || dist > 3 {
					continue
				}
				dmg := parts * RangedMassAttackPower[dist]
				if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
					deltas.addDamage(effective, dmg)
				}
			}
			actor.SetAction("rangedMassAttack", actor.X, actor.Y)

		case IntentHeal:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != TYPE_CREEP || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			parts := actor.CountActiveParts(HEAL)
			if parts == 0 {
				continue
			}
			deltas.addHeal(target, parts*HEAL_POWER)
			actor.SetAction("heal", target.X, target.Y)

		case IntentRangedHeal:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != TYPE_CREEP || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			parts := actor.CountActiveParts(HEAL)
			if parts == 0 {
				continue
			}
			deltas.addHeal(target, parts*RANGED_HEAL_POWER)
			actor.SetAction("rangedHeal", target.X, target.Y)

		case IntentSay:
			actor.SayText = in.Message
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
			if e, ok := room.Entities[id]; ok && (e.Type == STRUCTURE_SPAWN || e.Type == STRUCTURE_EXTENSION) {
				userEnergy[e.User] += e.UsedCapacity(RESOURCE_ENERGY)
			}
		}

		for _, id := range ids {
			e, ok := room.Entities[id]
			if !ok {
				continue
			}

			switch e.Type {
			case STRUCTURE_SPAWN:
				if e.SpawningInfo == nil && userEnergy[e.User] < SPAWN_ENERGY_CAPACITY && e.UsedCapacity(RESOURCE_ENERGY) < SPAWN_ENERGY_CAPACITY {
					if added := e.AddStore(RESOURCE_ENERGY, 1); added > 0 {
						userEnergy[e.User] += added
					}
				}

			case TYPE_SOURCE:
				if e.NextRegenerationTime > 0 && w.GameTime >= e.NextRegenerationTime {
					e.Energy = e.EnergyCapacity
					e.NextRegenerationTime = 0
				}

			case STRUCTURE_CONTROLLER:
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
							e.ProgressTotal = CONTROLLER_LEVELS[e.Level]
							e.DowngradeTime = w.GameTime + int64(CONTROLLER_DOWNGRADE[e.Level])
						}
						updateExtensionCapacities(room, ownerID, e.Level)
					}
				}

			case STRUCTURE_ROAD:
				if e.NextDecayTime == 0 {
					e.NextDecayTime = w.GameTime + ROAD_DECAY_TIME
				} else if w.GameTime >= e.NextDecayTime {
					e.Hits -= ROAD_DECAY_AMOUNT
					e.NextDecayTime = w.GameTime + ROAD_DECAY_TIME
				}

			case STRUCTURE_CONTAINER:
				period := int64(CONTAINER_DECAY_TIME)
				if roomOwned {
					period = int64(CONTAINER_DECAY_TIME_OWN)
				}
				if e.NextDecayTime == 0 {
					e.NextDecayTime = w.GameTime + period
				} else if w.GameTime >= e.NextDecayTime {
					e.Hits -= CONTAINER_DECAY
					e.NextDecayTime = w.GameTime + period
				}

			case STRUCTURE_RAMPART:
				if e.NextDecayTime == 0 {
					e.NextDecayTime = w.GameTime + RAMPART_DECAY_TIME
				} else if w.GameTime >= e.NextDecayTime {
					e.Hits -= RAMPART_DECAY_AMOUNT
					e.NextDecayTime = w.GameTime + RAMPART_DECAY_TIME
				}

			case TYPE_RESOURCE:
				decay := int(math.Ceil(float64(e.Amount) / float64(ENERGY_DECAY)))
				if decay < 1 {
					decay = 1
				}
				e.Amount -= decay
				if e.Amount <= 0 {
					delete(room.Entities, id)
				}

			case TYPE_TOMBSTONE:
				if e.DecayTime > 0 && w.GameTime >= e.DecayTime {
					for res, amt := range e.Store {
						if amt > 0 {
							dropResource(w, room, e.X, e.Y, res, amt)
						}
					}
					delete(room.Entities, id)
				}

			case TYPE_CREEP:
				if !e.Spawning && (e.Hits <= 0 || (e.AgeTime > 0 && w.GameTime >= e.AgeTime)) {
					if e.Hits <= 0 {
						w.recordEventLocked(room.Name, "combat", fmt.Sprintf("%s %s killed", w.userNameLocked(e.User), e.Name))
					}
					spawnTombstone(w, room, e)
					delete(room.Entities, id)
				}
			}

			// Remove destroyed structures.
			if e.IsStructure() && e.HitsMax > 0 && e.Hits <= 0 {
				if e.Type == STRUCTURE_SPAWN && e.SpawningInfo != nil {
					// Remove orphaned in-progress spawning creep so its name is not permanently leaked.
					delete(room.Entities, e.SpawningInfo.CreepID)
					e.SpawningInfo = nil
				}
				if e.Type == STRUCTURE_SPAWN || e.Type == STRUCTURE_TOWER || e.Type == STRUCTURE_STORAGE || e.Type == STRUCTURE_EXTENSION {
					label := e.Type
					if e.Name != "" {
						label = e.Name
					}
					w.recordEventLocked(room.Name, "danger", fmt.Sprintf("%s %s destroyed", w.userNameLocked(e.User), label))
				}
				delete(room.Entities, id)
			}
		}
	}
}
