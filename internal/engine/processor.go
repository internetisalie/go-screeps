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
		if actor == nil || actor.Type != TypeCreep || actor.Spawning || actor.Hits <= 0 {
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
			if target == nil || target.Type != TypeResource || target.Amount <= 0 {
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
				res = ResourceEnergy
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
				res = ResourceEnergy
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
				if target.Type == TypeCreep {
					target.SetAction("receive", actor.X, actor.Y)
				}
			}

		case IntentWithdraw:
			res := in.ResourceType
			if res == "" {
				res = ResourceEnergy
			}
			target := room.Entities[in.TargetID]
			if target == nil || (!target.IsStructure() && target.Type != TypeTombstone) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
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
			if target == nil || target.Type != TypeConstructionSite {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			work := actor.CountActiveParts(PartWork)
			energy := actor.UsedCapacity(ResourceEnergy)
			rem := target.ProgressTotal - target.Progress
			if work == 0 || energy <= 0 || rem <= 0 {
				continue
			}
			amt := work * BuildPower
			if amt > energy {
				amt = energy
			}
			if amt > rem {
				amt = rem
			}
			actor.SubStore(ResourceEnergy, amt)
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
			work := actor.CountActiveParts(PartWork)
			energy := actor.UsedCapacity(ResourceEnergy)
			if work == 0 || energy <= 0 {
				continue
			}
			maxHits := work * RepairPower
			needed := target.HitsMax - target.Hits
			if maxHits > needed {
				maxHits = needed
			}
			energyNeeded := int(math.Ceil(float64(maxHits) * RepairCost))
			if energyNeeded > energy {
				energyNeeded = energy
				maxHits = int(float64(energyNeeded) / RepairCost)
				if maxHits > needed {
					maxHits = needed
				}
			}
			if energyNeeded > 0 && maxHits > 0 {
				actor.SubStore(ResourceEnergy, energyNeeded)
				target.Hits += maxHits
				if target.Hits > target.HitsMax {
					target.Hits = target.HitsMax
				}
				actor.SetAction("repair", target.X, target.Y)
			}

		case IntentUpgradeController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != StructureController || target.User != actor.User || target.UpgradeBlocked > w.GameTime {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			work := actor.CountActiveParts(PartWork)
			energy := actor.UsedCapacity(ResourceEnergy)
			if work == 0 || energy <= 0 {
				continue
			}
			amt := work * UpgradeControllerPower
			if amt > energy {
				amt = energy
			}
			actor.SubStore(ResourceEnergy, amt)
			target.Progress += amt
			if w.UserGCL == nil {
				w.UserGCL = make(map[string]int)
			}
			w.UserGCL[actor.User] += amt
			if dg, ok := ControllerDowngrade[target.Level]; ok {
				target.DowngradeTime = w.GameTime + int64(dg)
			}
			actor.SetAction("upgradeController", target.X, target.Y)
			checkControllerUpgrade(w, room, target)

		case IntentClaimController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != StructureController || target.User != "" {
				continue
			}
			if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
				continue
			}
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || actor.CountActiveParts(PartClaim) == 0 {
				continue
			}
			gclLevel, _, _ := w.UserGCLInfoLocked(actor.User)
			if w.OwnedRoomCountLocked(actor.User) >= gclLevel {
				continue
			}
			target.User = actor.User
			target.Level = 1
			target.Progress = 0
			target.ProgressTotal = ControllerLevels[1]
			target.DowngradeTime = w.GameTime + int64(ControllerDowngrade[1])
			target.SafeModeAvailable = 1
			target.ReservationUser = ""
			target.ReservationEndTime = 0
			syncRoomSourceCapacities(room, true)
			w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s claimed %s!", w.userNameLocked(actor.User), room.Name))
			actor.SetAction("claimController", target.X, target.Y)

		case IntentReserveController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != StructureController || target.User != "" {
				continue
			}
			if target.ReservationUser != "" && target.ReservationUser != actor.User && target.ReservationEndTime > w.GameTime {
				continue
			}
			parts := actor.CountActiveParts(PartClaim)
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
				continue
			}
			if target.ReservationUser != actor.User || target.ReservationEndTime < w.GameTime {
				target.ReservationUser = actor.User
				target.ReservationEndTime = w.GameTime
			}
			target.ReservationEndTime += int64(parts * ControllerReserve)
			maxEnd := w.GameTime + ControllerReserveMax
			if target.ReservationEndTime > maxEnd {
				target.ReservationEndTime = maxEnd
			}
			syncRoomSourceCapacities(room, true)
			actor.SetAction("reserveController", target.X, target.Y)

		case IntentAttackController:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != StructureController {
				continue
			}
			parts := actor.CountActiveParts(PartClaim)
			if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 || parts == 0 {
				continue
			}
			if target.UpgradeBlocked > w.GameTime || (target.SafeMode > w.GameTime && target.User != actor.User) {
				continue
			}
			if target.User != "" {
				target.DowngradeTime -= int64(parts * ControllerClaimDowngrade)
				target.UpgradeBlocked = w.GameTime + ControllerAttackBlockedUpgrade
			} else if target.ReservationUser != "" && target.ReservationEndTime > w.GameTime {
				target.ReservationEndTime -= int64(parts * ControllerReserve)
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
			work := actor.CountActiveParts(PartWork)
			if work == 0 {
				continue
			}
			effective := resolveCombatTarget(w, room, actor.User, target)
			if effective == nil {
				continue
			}
			dmg := work * DismantlePower
			if dmg > effective.Hits {
				dmg = effective.Hits
			}
			deltas.addDamage(effective, dmg)
			gained := int(float64(dmg) * DismantleCost)
			if gained > 0 {
				stored := actor.AddStore(ResourceEnergy, gained)
				if overflow := gained - stored; overflow > 0 {
					dropResource(w, room, actor.X, actor.Y, ResourceEnergy, overflow)
				}
			}
			actor.SetAction("dismantle", target.X, target.Y)

		case IntentAttack:
			target := room.Entities[in.TargetID]
			if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			parts := actor.CountActiveParts(PartAttack)
			if parts == 0 {
				continue
			}
			if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
				deltas.addDamage(effective, parts*AttackPower)
			}
			actor.SetAction("attack", target.X, target.Y)

		case IntentRangedAttack:
			target := room.Entities[in.TargetID]
			if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			parts := actor.CountActiveParts(PartRangedAttack)
			if parts == 0 {
				continue
			}
			if effective := resolveCombatTarget(w, room, actor.User, target); effective != nil {
				deltas.addDamage(effective, parts*RangedAttackPower)
			}
			actor.SetAction("rangedAttack", target.X, target.Y)

		case IntentRangedMassAttack:
			parts := actor.CountActiveParts(PartRangedAttack)
			if parts == 0 {
				continue
			}
			for _, target := range room.Entities {
				if target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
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
			if target == nil || target.Type != TypeCreep || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
				continue
			}
			parts := actor.CountActiveParts(PartHeal)
			if parts == 0 {
				continue
			}
			deltas.addHeal(target, parts*HealPower)
			actor.SetAction("heal", target.X, target.Y)

		case IntentRangedHeal:
			target := room.Entities[in.TargetID]
			if target == nil || target.Type != TypeCreep || target.Spawning || target.Hits <= 0 || ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
				continue
			}
			parts := actor.CountActiveParts(PartHeal)
			if parts == 0 {
				continue
			}
			deltas.addHeal(target, parts*RangedHealPower)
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
			if e, ok := room.Entities[id]; ok && (e.Type == StructureSpawn || e.Type == StructureExtension) {
				userEnergy[e.User] += e.UsedCapacity(ResourceEnergy)
			}
		}

		for _, id := range ids {
			e, ok := room.Entities[id]
			if !ok {
				continue
			}

			switch e.Type {
			case StructureSpawn:
				if e.SpawningInfo == nil && userEnergy[e.User] < SpawnEnergyCapacity && e.UsedCapacity(ResourceEnergy) < SpawnEnergyCapacity {
					if added := e.AddStore(ResourceEnergy, 1); added > 0 {
						userEnergy[e.User] += added
					}
				}

			case TypeSource:
				if e.NextRegenerationTime > 0 && w.GameTime >= e.NextRegenerationTime {
					e.Energy = e.EnergyCapacity
					e.NextRegenerationTime = 0
				}

			case StructureController:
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

			case StructureRoad:
				if e.NextDecayTime == 0 {
					e.NextDecayTime = w.GameTime + RoadDecayTime
				} else if w.GameTime >= e.NextDecayTime {
					e.Hits -= RoadDecayAmount
					e.NextDecayTime = w.GameTime + RoadDecayTime
				}

			case StructureContainer:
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

			case StructureRampart:
				if e.NextDecayTime == 0 {
					e.NextDecayTime = w.GameTime + RampartDecayTime
				} else if w.GameTime >= e.NextDecayTime {
					e.Hits -= RampartDecayAmount
					e.NextDecayTime = w.GameTime + RampartDecayTime
				}

			case TypeResource:
				decay := int(math.Ceil(float64(e.Amount) / float64(EnergyDecay)))
				if decay < 1 {
					decay = 1
				}
				e.Amount -= decay
				if e.Amount <= 0 {
					delete(room.Entities, id)
				}

			case TypeTombstone:
				if e.DecayTime > 0 && w.GameTime >= e.DecayTime {
					for res, amt := range e.Store {
						if amt > 0 {
							dropResource(w, room, e.X, e.Y, res, amt)
						}
					}
					delete(room.Entities, id)
				}

			case TypeCreep:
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
	}
}
