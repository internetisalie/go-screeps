package engine

import (
	"strings"

	"go-screeps/internal/screeps"
)

// IntentType identifies a queued player action to be resolved during Step().
type IntentType string

const (
	IntentMove                   IntentType = "move"
	IntentHarvest                IntentType = "harvest"
	IntentPickup                 IntentType = "pickup"
	IntentDrop                   IntentType = "drop"
	IntentTransfer               IntentType = "transfer"
	IntentWithdraw               IntentType = "withdraw"
	IntentBuild                  IntentType = "build"
	IntentRepair                 IntentType = "repair"
	IntentUpgradeController      IntentType = "upgradeController"
	IntentClaimController        IntentType = "claimController"
	IntentReserveController      IntentType = "reserveController"
	IntentAttackController       IntentType = "attackController"
	IntentAttack                 IntentType = "attack"
	IntentRangedAttack           IntentType = "rangedAttack"
	IntentRangedMassAttack       IntentType = "rangedMassAttack"
	IntentHeal                   IntentType = "heal"
	IntentRangedHeal             IntentType = "rangedHeal"
	IntentDismantle              IntentType = "dismantle"
	IntentSay                    IntentType = "say"
	IntentSpawnCreep             IntentType = "spawnCreep"
	IntentTowerAttack            IntentType = "towerAttack"
	IntentTowerHeal              IntentType = "towerHeal"
	IntentTowerRepair            IntentType = "towerRepair"
	IntentLinkTransfer           IntentType = "linkTransfer"
	IntentActivateSafeMode       IntentType = "activateSafeMode"
	IntentCreateConstructionSite IntentType = "createConstructionSite"
)

// Intent represents a validated player command queued for execution on the next Step().
type Intent struct {
	Type          IntentType
	UserID        string
	ActorID       string
	TargetID      string
	Direction     int
	ResourceType  string
	Amount        int
	Message       string
	Body          []string
	CreepName     string
	Directions    []int
	TargetRoom    string
	TargetX       int
	TargetY       int
	StructureType string
}

// QueueIntent validates an intent against current world state and queues it for Step().
// Returns OK (0) or a Screeps ERR_* code.
func (w *World) QueueIntent(userID string, intent Intent) int {
	w.mu.Lock()
	defer w.mu.Unlock()

	intent.UserID = userID
	actor := w.getEntityLocked(intent.ActorID)
	if actor == nil {
		return ErrInvalidTarget
	}
	if actor.User != userID {
		return ErrNotOwner
	}
	room := w.Rooms[actor.Room]
	if room == nil {
		return ErrInvalidTarget
	}

	switch intent.Type {
	case IntentSpawnCreep:
		if code := w.validateSpawnCreepLocked(userID, actor, room, intent.Body, intent.CreepName, intent.Directions); code != OK {
			return code
		}
		// Copy slice to avoid external mutation.
		bodyCopy := make([]string, len(intent.Body))
		copy(bodyCopy, intent.Body)
		intent.Body = bodyCopy
		if len(intent.Directions) > 0 {
			dirCopy := make([]int, len(intent.Directions))
			copy(dirCopy, intent.Directions)
			intent.Directions = dirCopy
		}
		w.intents = append(w.intents, intent)
		return OK

	case IntentTowerAttack, IntentTowerHeal, IntentTowerRepair:
		if actor.Type != StructureTower {
			return ErrInvalidTarget
		}
		if actor.UsedCapacity(ResourceEnergy) < TowerEnergyCost {
			return ErrNotEnoughEnergy
		}
		target := room.Entities[intent.TargetID]
		if target == nil {
			return ErrInvalidTarget
		}
		switch intent.Type {
		case IntentTowerAttack:
			if target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
				return ErrInvalidTarget
			}
		case IntentTowerHeal:
			if target.Type != TypeCreep || target.Spawning {
				return ErrInvalidTarget
			}
		case IntentTowerRepair:
			if !target.IsStructure() || target.HitsMax <= 0 {
				return ErrInvalidTarget
			}
		}
		w.intents = append(w.intents, intent)
		return OK

	case IntentLinkTransfer:
		if actor.Type != StructureLink {
			return ErrInvalidTarget
		}
		if actor.Cooldown > 0 {
			return ErrTired
		}
		if actor.UsedCapacity(ResourceEnergy) <= 0 {
			return ErrNotEnoughResources
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != StructureLink || target.ID == actor.ID {
			return ErrInvalidTarget
		}
		if target.User != userID {
			return ErrNotOwner
		}
		if target.FreeCapacity(ResourceEnergy) <= 0 {
			return ErrFull
		}
		w.intents = append(w.intents, intent)
		return OK

	case IntentActivateSafeMode:
		if actor.Type != StructureController || actor.User != userID || actor.Level <= 0 {
			return ErrNotOwner
		}
		if actor.SafeMode > w.GameTime {
			return ErrBusy
		}
		if actor.SafeModeCooldown > w.GameTime {
			return ErrTired
		}
		if actor.SafeModeAvailable <= 0 {
			return ErrNotEnoughResources
		}
		w.intents = append(w.intents, intent)
		return OK
	}

	// Remaining intents require a live, non-spawning creep.
	if actor.Type != TypeCreep {
		return ErrInvalidTarget
	}
	if actor.Spawning {
		return ErrBusy
	}

	switch intent.Type {
	case IntentMove:
		if intent.Direction < Top || intent.Direction > TopLeft {
			return ErrInvalidArgs
		}
		if actor.CountActiveParts(PartMove) == 0 {
			return ErrNoBodyPart
		}
		if actor.Fatigue > 0 {
			return ErrTired
		}

	case IntentHarvest:
		if actor.CountActiveParts(PartWork) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || (target.Type != TypeSource && target.Type != TypeMineral) {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		if target.Type == TypeSource && target.Energy <= 0 {
			return ErrNotEnoughResources
		}
		if target.Type == TypeMineral && target.MineralAmount <= 0 {
			return ErrNotEnoughResources
		}

	case IntentPickup:
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != TypeResource {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		if actor.FreeCapacity(target.ResourceType) <= 0 {
			return ErrFull
		}

	case IntentDrop:
		res := intent.ResourceType
		if res == "" {
			res = ResourceEnergy
			intent.ResourceType = res
		}
		if actor.UsedCapacity(res) <= 0 {
			return ErrNotEnoughResources
		}

	case IntentTransfer:
		res := intent.ResourceType
		if res == "" {
			res = ResourceEnergy
			intent.ResourceType = res
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.ID == actor.ID {
			return ErrInvalidTarget
		}
		if target.Capacity(res) <= 0 {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		if actor.UsedCapacity(res) <= 0 {
			return ErrNotEnoughResources
		}
		if target.FreeCapacity(res) <= 0 {
			return ErrFull
		}

	case IntentWithdraw:
		res := intent.ResourceType
		if res == "" {
			res = ResourceEnergy
			intent.ResourceType = res
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.ID == actor.ID || (!target.IsStructure() && target.Type != TypeTombstone) {
			return ErrInvalidTarget
		}
		if target.User != "" && target.User != userID && target.Type != TypeTombstone && target.Type != StructureContainer {
			return ErrNotOwner
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		if target.UsedCapacity(res) <= 0 {
			return ErrNotEnoughResources
		}
		if actor.FreeCapacity(res) <= 0 {
			return ErrFull
		}

	case IntentBuild:
		if actor.CountActiveParts(PartWork) == 0 {
			return ErrNoBodyPart
		}
		if actor.UsedCapacity(ResourceEnergy) <= 0 {
			return ErrNotEnoughResources
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != TypeConstructionSite {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
			return ErrNotInRange
		}

	case IntentRepair:
		if actor.CountActiveParts(PartWork) == 0 {
			return ErrNoBodyPart
		}
		if actor.UsedCapacity(ResourceEnergy) <= 0 {
			return ErrNotEnoughResources
		}
		target := room.Entities[intent.TargetID]
		if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
			return ErrNotInRange
		}

	case IntentUpgradeController:
		if actor.CountActiveParts(PartWork) == 0 {
			return ErrNoBodyPart
		}
		if actor.UsedCapacity(ResourceEnergy) <= 0 {
			return ErrNotEnoughResources
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != StructureController {
			return ErrInvalidTarget
		}
		if target.User != userID {
			return ErrNotOwner
		}
		if target.UpgradeBlocked > w.GameTime {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
			return ErrNotInRange
		}

	case IntentClaimController:
		if actor.CountActiveParts(PartClaim) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != StructureController {
			return ErrInvalidTarget
		}
		if target.User != "" {
			return ErrInvalidTarget
		}
		if target.ReservationUser != "" && target.ReservationUser != userID && target.ReservationEndTime > w.GameTime {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}
		gclLevel, _, _ := w.UserGCLInfoLocked(userID)
		if w.OwnedRoomCountLocked(userID) >= gclLevel {
			return ErrGCLNotEnough
		}

	case IntentReserveController:
		if actor.CountActiveParts(PartClaim) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != StructureController {
			return ErrInvalidTarget
		}
		if target.User != "" {
			return ErrInvalidTarget
		}
		if target.ReservationUser != "" && target.ReservationUser != userID && target.ReservationEndTime > w.GameTime {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}

	case IntentAttackController:
		if actor.CountActiveParts(PartClaim) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != StructureController {
			return ErrInvalidTarget
		}
		hasOwner := target.User != ""
		hasRes := target.ReservationUser != "" && target.ReservationEndTime > w.GameTime
		if !hasOwner && !hasRes {
			return ErrInvalidTarget
		}
		if target.UpgradeBlocked > w.GameTime || (target.SafeMode > w.GameTime && target.User != userID) {
			return ErrTired
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}

	case IntentRangedMassAttack:
		if actor.CountActiveParts(PartRangedAttack) == 0 {
			return ErrNoBodyPart
		}

	case IntentAttack:
		if actor.CountActiveParts(PartAttack) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}

	case IntentRangedAttack:
		if actor.CountActiveParts(PartRangedAttack) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.ID == actor.ID || target.HitsMax <= 0 || (target.Type == TypeCreep && target.Spawning) {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
			return ErrNotInRange
		}

	case IntentHeal:
		if actor.CountActiveParts(PartHeal) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != TypeCreep || target.Spawning {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}

	case IntentRangedHeal:
		if actor.CountActiveParts(PartHeal) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || target.Type != TypeCreep || target.Spawning {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 3 {
			return ErrNotInRange
		}

	case IntentDismantle:
		if actor.CountActiveParts(PartWork) == 0 {
			return ErrNoBodyPart
		}
		target := room.Entities[intent.TargetID]
		if target == nil || !target.IsStructure() || target.HitsMax <= 0 {
			return ErrInvalidTarget
		}
		if ChebyshevDist(actor.X, actor.Y, target.X, target.Y) > 1 {
			return ErrNotInRange
		}

	case IntentSay:
		// Always valid for an owned non-spawning creep.

	default:
		return ErrInvalidArgs
	}

	w.intents = append(w.intents, intent)
	return OK
}

// ValidateSpawnCreep validates a spawnCreep call without queuing an intent (used for dryRun).
func (w *World) ValidateSpawnCreep(userID, spawnID string, body []string, creepName string, directions []int) int {
	w.mu.RLock()
	defer w.mu.RUnlock()

	actor := w.getEntityLocked(spawnID)
	if actor == nil {
		return ErrInvalidTarget
	}
	if actor.User != userID {
		return ErrNotOwner
	}
	room := w.Rooms[actor.Room]
	if room == nil {
		return ErrInvalidTarget
	}
	return w.validateSpawnCreepLocked(userID, actor, room, body, creepName, directions)
}

func (w *World) validateSpawnCreepLocked(userID string, actor *Entity, room *Room, body []string, creepName string, directions []int) int {
	if actor.Type != StructureSpawn {
		return ErrInvalidTarget
	}
	if actor.SpawningInfo != nil {
		return ErrBusy
	}
	if strings.TrimSpace(creepName) == "" {
		return ErrInvalidArgs
	}
	cost := BodyCost(body)
	if cost <= 0 {
		return ErrInvalidArgs
	}
	for _, d := range directions {
		if d < Top || d > TopLeft {
			return ErrInvalidArgs
		}
	}
	// Check duplicate creep name across world.
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type == TypeCreep && e.User == userID && e.Name == creepName {
				return ErrNameExists
			}
		}
	}
	// Also check pending spawn intents this tick.
	for _, pending := range w.intents {
		if pending.Type == IntentSpawnCreep && pending.UserID == userID {
			if pending.ActorID == actor.ID {
				return ErrBusy
			}
			if pending.CreepName == creepName {
				return ErrNameExists
			}
		}
	}
	if room.EnergyAvailable(userID) < cost {
		return ErrNotEnoughEnergy
	}
	return OK
}

// QueueCreateConstructionSite validates and queues a construction site to be materialized on Step().
func (w *World) QueueCreateConstructionSite(userID, roomName string, x, y int, structureType string) int {
	w.mu.Lock()
	defer w.mu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	if _, _, code := w.validateConstructionSiteLocked(userID, roomName, x, y, structureType, true); code != OK {
		return code
	}
	w.intents = append(w.intents, Intent{
		Type:          IntentCreateConstructionSite,
		UserID:        userID,
		TargetRoom:    roomName,
		TargetX:       x,
		TargetY:       y,
		StructureType: structureType,
	})
	return OK
}

// CreateConstructionSite validates and immediately places a new construction site in roomName.
// Returns (siteID, OK) or ("", ERR_*).
func (w *World) CreateConstructionSite(userID, roomName string, x, y int, structureType string) (string, int) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.createConstructionSiteLocked(userID, roomName, x, y, structureType)
}

func (w *World) createConstructionSiteLocked(userID, roomName string, x, y int, structureType string) (string, int) {
	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	room, cost, code := w.validateConstructionSiteLocked(userID, roomName, x, y, structureType, false)
	if code != OK {
		return "", code
	}
	id := w.nextEntityID("site")
	room.Entities[id] = &Entity{
		ID:            id,
		Type:          TypeConstructionSite,
		Room:          roomName,
		X:             x,
		Y:             y,
		User:          userID,
		StructureType: structureType,
		Progress:      0,
		ProgressTotal: cost,
	}
	return id, OK
}

func (w *World) validateConstructionSiteLocked(userID, roomName string, x, y int, structureType string, checkPending bool) (*Room, int, int) {
	room, ok := w.Rooms[roomName]
	if !ok {
		return nil, 0, ErrInvalidArgs
	}
	if x <= 0 || x >= RoomSize-1 || y <= 0 || y >= RoomSize-1 {
		return nil, 0, ErrInvalidTarget
	}
	cost, validType := ConstructionCost[structureType]
	if !validType {
		return nil, 0, ErrInvalidArgs
	}
	if room.TerrainAt(x, y) == TerrainMaskWall {
		return nil, 0, ErrInvalidTarget
	}

	// Check RCL structure limit.
	rcl := 0
	if ctrl := room.FindController(); ctrl != nil && ctrl.User == userID {
		rcl = ctrl.Level
	}
	maxAllowed := 0
	if limits, ok := ControllerStructures[structureType]; ok {
		maxAllowed = limits[rcl]
	}
	existingCount := 0
	totalSites := 0
	for _, e := range room.Entities {
		switch e.Type {
		case TypeConstructionSite:
			totalSites++
			if e.User == userID && e.StructureType == structureType {
				existingCount++
			}
		case structureType:
			if e.User == userID || structureType == StructureRoad || structureType == StructureContainer {
				existingCount++
			}
		}
	}
	if checkPending {
		for _, pending := range w.intents {
			if pending.Type != IntentCreateConstructionSite || pending.TargetRoom != roomName {
				continue
			}
			totalSites++
			if pending.UserID == userID && pending.StructureType == structureType {
				existingCount++
			}
			if pending.TargetX == x && pending.TargetY == y {
				return nil, 0, ErrInvalidTarget
			}
		}
	}
	if totalSites >= ConstructionSiteMaxNum {
		return nil, 0, ErrFull
	}
	if existingCount >= maxAllowed {
		return nil, 0, ErrRCLNotEnough
	}

	// Check conflicting objects on the same tile.
	hasMineral := false
	for _, e := range room.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		if e.Type == TypeMineral {
			hasMineral = true
		}
		if e.Type == TypeConstructionSite {
			return nil, 0, ErrInvalidTarget
		}
		if e.Type == structureType {
			return nil, 0, ErrInvalidTarget
		}
		if structureType == StructureRampart {
			// Ramparts can be built over friendly/neutral structures except walls/sources/controllers/minerals.
			if e.Type == StructureWall || e.Type == TypeSource || e.Type == TypeMineral || e.Type == StructureController {
				return nil, 0, ErrInvalidTarget
			}
			if e.IsStructure() && e.User != "" && e.User != userID {
				return nil, 0, ErrInvalidTarget
			}
			continue
		}
		if structureType == StructureRoad {
			// Roads can be built under ramparts or creeps, not under blocking structures.
			if e.Type != TypeCreep && e.Type != StructureRampart && e.Type != TypeResource && e.Type != TypeTombstone {
				return nil, 0, ErrInvalidTarget
			}
			continue
		}
		if structureType == StructureExtractor {
			if e.Type == TypeMineral {
				continue
			}
		}
		if e.Type != TypeCreep && e.Type != StructureRampart && e.Type != TypeResource && e.Type != TypeTombstone {
			return nil, 0, ErrInvalidTarget
		}
	}
	if structureType == StructureExtractor && !hasMineral {
		return nil, 0, ErrInvalidTarget
	}
	return room, cost, OK
}

// AddVisual appends a RoomVisual command to be exposed on the room's next Snapshot().
func (w *World) AddVisual(roomName string, op screeps.VisualOp) {
	w.mu.Lock()
	defer w.mu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	room, ok := w.Rooms[roomName]
	if !ok {
		return
	}
	room.pendingVisuals = append(room.pendingVisuals, op)
}
