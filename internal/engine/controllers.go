package engine

import (
	"fmt"
	"math"
)

const (
	UPGRADE_CONTROLLER_POWER          = 1
	SAFE_MODE_DURATION                = 20000
	SAFE_MODE_COOLDOWN                = 50000
	CONTROLLER_RESERVE                = 1
	CONTROLLER_RESERVE_MAX            = 5000
	CONTROLLER_CLAIM_DOWNGRADE        = 300
	CONTROLLER_ATTACK_BLOCKED_UPGRADE = 1000
	GCL_POW                           = 2.4
	GCL_MULTIPLY                      = 50000 // Local-sim GCL scale (GCL 2 at 50k upgrade energy)

)

// CONTROLLER_LEVELS maps current RCL (1..7) to the upgrade progress required for the next level.
var CONTROLLER_LEVELS = map[int]int{
	1: 200,
	2: 45000,
	3: 135000,
	4: 405000,
	5: 1215000,
	6: 3645000,
	7: 10935000,
}

// CONTROLLER_DOWNGRADE maps RCL (1..8) to downgrade timer ticks.
var CONTROLLER_DOWNGRADE = map[int]int{
	1: 20000,
	2: 10000,
	3: 20000,
	4: 40000,
	5: 80000,
	6: 120000,
	7: 150000,
	8: 200000,
}

// EXTENSION_ENERGY_CAPACITY maps RCL (0..8) to energy capacity per extension.
var EXTENSION_ENERGY_CAPACITY = map[int]int{
	0: 50,
	1: 50,
	2: 50,
	3: 50,
	4: 50,
	5: 50,
	6: 50,
	7: 100,
	8: 200,
}

func updateExtensionCapacities(room *Room, ownerID string, rcl int) {
	extCap := EXTENSION_ENERGY_CAPACITY[rcl]
	for _, e := range room.Entities {
		if e.Type == STRUCTURE_EXTENSION && e.User == ownerID {
			if e.StoreCapacityResource == nil {
				e.StoreCapacityResource = make(map[string]int)
			}
			e.StoreCapacityResource[RESOURCE_ENERGY] = extCap
		}
	}
}

func checkControllerUpgrade(w *World, room *Room, ctrl *Entity) {
	for ctrl.Level > 0 && ctrl.Level < 8 {
		needed := CONTROLLER_LEVELS[ctrl.Level]
		if needed <= 0 || ctrl.Progress < needed {
			break
		}
		ctrl.Progress -= needed
		ctrl.Level++
		ctrl.SafeModeAvailable++
		w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s reached RCL %d", w.userNameLocked(ctrl.User), ctrl.Level))
		ctrl.ProgressTotal = CONTROLLER_LEVELS[ctrl.Level]
		if dg, ok := CONTROLLER_DOWNGRADE[ctrl.Level]; ok {
			ctrl.DowngradeTime = w.GameTime + int64(dg)
		}
		// Update extension capacities if RCL changed capacity tier (7 or 8).
		extCap := EXTENSION_ENERGY_CAPACITY[ctrl.Level]
		for _, e := range room.Entities {
			if e.Type == STRUCTURE_EXTENSION && e.User == ctrl.User {
				if e.StoreCapacityResource == nil {
					e.StoreCapacityResource = make(map[string]int)
				}
				e.StoreCapacityResource[RESOURCE_ENERGY] = extCap
			}
		}
	}
	if ctrl.Level == 8 {
		ctrl.Progress = 0
		ctrl.ProgressTotal = 0
	}
}

// UserGCLInfoLocked computes (level, progressInLevel, progressTotalForNextLevel) for userID.
// Caller must hold w.mu.RLock() or w.mu.Lock().
func (w *World) UserGCLInfoLocked(userID string) (level, progress, progressTotal int) {
	total := 0
	if w.UserGCL != nil {
		total = w.UserGCL[userID]
	}
	if total < 0 {
		total = 0
	}
	level = int(math.Floor(math.Pow(float64(total)/float64(GCL_MULTIPLY), 1.0/GCL_POW))) + 1
	if level < 1 {
		level = 1
	}
	curThreshold := int(math.Floor(math.Pow(float64(level-1), GCL_POW) * float64(GCL_MULTIPLY)))
	nextThreshold := int(math.Floor(math.Pow(float64(level), GCL_POW) * float64(GCL_MULTIPLY)))
	progress = total - curThreshold
	if progress < 0 {
		progress = 0
	}
	progressTotal = nextThreshold - curThreshold
	if progressTotal <= 0 {
		progressTotal = GCL_MULTIPLY
	}
	return level, progress, progressTotal
}

// OwnedRoomCountLocked returns how many rooms currently have a controller owned by userID.
// Caller must hold w.mu.RLock() or w.mu.Lock().
func (w *World) OwnedRoomCountLocked(userID string) int {
	n := 0
	for _, r := range w.Rooms {
		if ctrl := r.FindController(); ctrl != nil && ctrl.User == userID && ctrl.Level > 0 {
			n++
		}
	}
	return n
}
