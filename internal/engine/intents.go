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

	if !isStructureIntent(intent.Type) {
		if actor.Type != TypeCreep {
			return ErrInvalidTarget
		}
		if actor.Spawning {
			return ErrBusy
		}
	}
	validate := intentValidators[intent.Type]
	if validate == nil {
		return ErrInvalidArgs
	}
	if code := validate(intentValidation{w, userID, actor, room, &intent}); code != OK {
		return code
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
	if code := w.spawnConflict(userID, actor.ID, creepName); code != OK {
		return code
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
	maxAllowed := structureAllowance(room, userID, structureType)
	counts := existingSites(room, userID, structureType)
	if checkPending {
		if code := counts.includePending(w.intents, userID, roomName, structureType, x, y); code != OK {
			return nil, 0, code
		}
	}
	if counts.sites >= ConstructionSiteMaxNum {
		return nil, 0, ErrFull
	}
	if counts.structures >= maxAllowed {
		return nil, 0, ErrRCLNotEnough
	}

	// Check conflicting objects on the same tile.
	if !validSiteOccupants(room, userID, structureType, x, y) {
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
