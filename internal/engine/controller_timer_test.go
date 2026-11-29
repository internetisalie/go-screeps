package engine

import "testing"

// upgraderFixture puts a WORK creep with energy in range of the test room's controller.
func upgraderFixture(t *testing.T, work int) (*World, *Room, string, *Entity, *Entity) {
	t.Helper()
	w, room, user, _ := setupTestRoom(t)
	ctrl := room.FindController()
	x, y := openRow(t, room, user, 1)
	ctrl.X, ctrl.Y = x+2, y // a controller need not sit on a walkable tile
	body := []string{PartCarry, PartCarry, PartMove}
	for i := 0; i < work; i++ {
		body = append(body, PartWork)
	}
	up := addTestCreep(w, room, user, "U1", x, y, body)
	up.AddStore(ResourceEnergy, 100)
	return w, room, user, ctrl, up
}

func upgradeOnce(t *testing.T, w *World, user string, up, ctrl *Entity) {
	t.Helper()
	mustQueue(t, w.QueueCreepAction(user, UpgradeControllerRequest{ActorID: up.ID, TargetID: ctrl.ID}), "upgrade")
	w.Step()
}

// controllers/tick.js: an upgraded tick adds CONTROLLER_DOWNGRADE_RESTORE+1, capped at full.
func TestUpgradeRestoresTheTimerGradually(t *testing.T) {
	w, _, user, ctrl, up := upgraderFixture(t, 1)
	ctrl.Level, ctrl.ProgressTotal = 3, ControllerLevels[3]
	ctrl.DowngradeTime = w.GameTime + 1000
	before := ctrl.DowngradeTime
	upgradeOnce(t, w, user, up, ctrl)
	if got := ctrl.DowngradeTime - before; got != ControllerDowngradeRestore+1 {
		t.Fatalf("timer gained %d, want %d", got, ControllerDowngradeRestore+1)
	}
	ctrl.DowngradeTime = w.GameTime + int64(ControllerDowngrade[3]) - 10
	upgradeOnce(t, w, user, up, ctrl)
	if got, want := ctrl.DowngradeTime-w.GameTime, int64(ControllerDowngrade[3]); got != want {
		t.Fatalf("ticksToDowngrade %d, want the full %d", got, want)
	}
}

// creeps/upgradeController.js: no level-up on a low timer; on level-up the timer is half.
func TestLevelUpNeedsANearFullTimer(t *testing.T) {
	w, _, user, ctrl, up := upgraderFixture(t, 5)
	ctrl.Level, ctrl.ProgressTotal = 2, ControllerLevels[2]
	ctrl.Progress = ControllerLevels[2] - 1
	ctrl.DowngradeTime = w.GameTime + 2000
	upgradeOnce(t, w, user, up, ctrl)
	if ctrl.Level != 2 || ctrl.Progress != ControllerLevels[2]+4 {
		t.Fatalf("low timer: level %d progress %d, want level 2 progress %d", ctrl.Level, ctrl.Progress, ControllerLevels[2]+4)
	}
	ctrl.DowngradeTime = w.GameTime + int64(ControllerDowngrade[2])
	safeModes := ctrl.SafeModeAvailable
	upgradeOnce(t, w, user, up, ctrl)
	if ctrl.Level != 3 || ctrl.Progress != 9 || ctrl.SafeModeAvailable != safeModes+1 {
		t.Fatalf("level-up: level %d progress %d safeModes %d", ctrl.Level, ctrl.Progress, ctrl.SafeModeAvailable)
	}
	// Half of RCL3's timer, then the upgraded tick's restore: seen as 10000+100 at Game.time.
	if got, want := ctrl.DowngradeTime-w.GameTime, int64(ControllerDowngrade[3]/2+ControllerDowngradeRestore); got != want {
		t.Fatalf("ticksToDowngrade after level-up %d, want %d", got, want)
	}
}

// controllers/tick.js: a downgrade keeps 90% of the lower level's progress and half its timer.
func TestDowngradeKeepsProgressAndHalfTimer(t *testing.T) {
	w, _, _, ctrl, _ := upgraderFixture(t, 1)
	ctrl.Level, ctrl.Progress, ctrl.ProgressTotal = 3, 1000, ControllerLevels[3]
	ctrl.SafeModeAvailable = 2
	ctrl.DowngradeTime = w.GameTime + 1 // expires on the next Step
	w.Step()
	if ctrl.Level != 2 || ctrl.Progress != 1000+40500 || ctrl.SafeModeAvailable != 0 {
		t.Fatalf("downgrade: level %d progress %d safeModes %d", ctrl.Level, ctrl.Progress, ctrl.SafeModeAvailable)
	}
	// The timer had just expired, so it now reads DOWNGRADE[2]/2 + 1.
	if got, want := ctrl.DowngradeTime-w.GameTime, int64(ControllerDowngrade[2]/2+1); got != want {
		t.Fatalf("ticksToDowngrade after downgrade %d, want %d", got, want)
	}
	if ctrl.SafeModeCooldown <= w.GameTime {
		t.Fatal("downgrade did not start a safe-mode cooldown")
	}
}

func TestRCL8UpgradeIsCappedPerTick(t *testing.T) {
	w, _, user, ctrl, up := upgraderFixture(t, 20)
	ctrl.Level, ctrl.Progress, ctrl.ProgressTotal = 8, 0, 0
	ctrl.DowngradeTime = w.GameTime + 1000
	upgradeOnce(t, w, user, up, ctrl)
	if got := up.UsedCapacity(ResourceEnergy); got != 100-ControllerMaxUpgradePerTick {
		t.Fatalf("RCL8 upgrade spent %d energy, want %d", 100-got, ControllerMaxUpgradePerTick)
	}
}
