package engine

import (
	"fmt"
	"math"
)

const (
	UpgradeControllerPower = 1
	SafeModeDuration       = 20000
	SafeModeCooldown       = 50000
	// ControllerDowngradeSafemodeThreshold: safe mode needs the downgrade timer at least half
	// full less this many ticks.
	ControllerDowngradeSafemodeThreshold = 5000
	ControllerReserve                    = 1
	ControllerReserveMax                 = 5000
	ControllerClaimDowngrade             = 300
	ControllerAttackBlockedUpgrade       = 1000
	ControllerDowngradeRestore           = 100
	ControllerMaxUpgradePerTick          = 15
	GCLPow                               = 2.4
	GCLMultiply                          = 50000 // Local-sim GCL scale (GCL 2 at 50k upgrade energy)

)

// ControllerLevels maps current RCL (1..7) to the upgrade progress required for the next level.
var ControllerLevels = map[int]int{
	1: 200,
	2: 45000,
	3: 135000,
	4: 405000,
	5: 1215000,
	6: 3645000,
	7: 10935000,
}

// ControllerDowngrade maps RCL (1..8) to downgrade timer ticks.
var ControllerDowngrade = map[int]int{
	1: 20000,
	2: 10000,
	3: 20000,
	4: 40000,
	5: 80000,
	6: 120000,
	7: 150000,
	8: 200000,
}

// ExtensionEnergyCapacity maps RCL (0..8) to energy capacity per extension.
var ExtensionEnergyCapacity = map[int]int{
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
	extCap := ExtensionEnergyCapacity[rcl]
	for _, e := range room.Entities {
		if e.Type == StructureExtension && e.User == ownerID {
			if e.StoreCapacityResource == nil {
				e.StoreCapacityResource = make(map[string]int)
			}
			e.StoreCapacityResource[ResourceEnergy] = extCap
		}
	}
}

// upgradeController follows creeps/upgradeController.js. A controller below RCL 8 levels up
// only when the upgrade completes the level and its downgrade timer is within
// CONTROLLER_DOWNGRADE_RESTORE of full; it then rises one level with the timer at half.
// Otherwise the progress accumulates, past the level's total if need be. RCL 8 takes at
// most CONTROLLER_MAX_UPGRADE_PER_TICK a tick. Returns the energy spent.
func upgradeController(w *World, room *Room, ctrl *Entity, effect int) int {
	now := w.GameTime - 1 // the reference's gameTime for this turn
	if ctrl.Level == 8 {
		if ctrl.upgraded >= ControllerMaxUpgradePerTick {
			return 0
		}
		effect = min(effect, ControllerMaxUpgradePerTick-ctrl.upgraded)
	}
	if ctrl.Level < 8 {
		next := ControllerLevels[ctrl.Level]
		if ctrl.Progress+effect >= next && ctrl.DowngradeTime+ControllerDowngradeRestore >= now+int64(ControllerDowngrade[ctrl.Level]) {
			ctrl.Progress += effect - next
			ctrl.Level++
			ctrl.DowngradeTime = now + int64(ControllerDowngrade[ctrl.Level]/2)
			ctrl.SafeModeAvailable++
			ctrl.ProgressTotal = ControllerLevels[ctrl.Level]
			if ctrl.Level == 8 {
				ctrl.Progress = 0
			}
			w.recordEventLocked(room.Name, "rcl", fmt.Sprintf("%s reached RCL %d", w.userNameLocked(ctrl.User), ctrl.Level), ctrl)
			updateExtensionCapacities(room, ctrl.User, ctrl.Level)
		} else {
			ctrl.Progress += effect
		}
	}
	ctrl.upgraded += effect
	return effect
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
	level = max(int(math.Floor(math.Pow(float64(total)/float64(GCLMultiply), 1.0/GCLPow)))+1, 1)
	curThreshold := int(math.Floor(math.Pow(float64(level-1), GCLPow) * float64(GCLMultiply)))
	nextThreshold := int(math.Floor(math.Pow(float64(level), GCLPow) * float64(GCLMultiply)))
	progress = max(total-curThreshold, 0)
	progressTotal = nextThreshold - curThreshold
	if progressTotal <= 0 {
		progressTotal = GCLMultiply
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
