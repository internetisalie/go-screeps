package engine

import "testing"

// attackController.js defers _upgradeBlocked to the controller tick, so every attacker in the
// tick lowers the downgrade timer.
func TestAttackControllerAllAttackersInATickCount(t *testing.T) {
	w := NewWorld()
	room := blankMoveRoom(w)
	alice := w.EnsureUser("Alice")
	bob := w.EnsureUser("Bob")
	ctrl := claimTestController(room, alice, 4)
	ctrl.DowngradeTime = w.GameTime + 30000

	a := addTestCreep(w, room, bob, "a", 3, 2, []string{PartClaim, PartMove})
	b := addTestCreep(w, room, bob, "b", 3, 3, []string{PartClaim, PartMove})
	for _, c := range []*Entity{a, b} {
		if code := w.QueueCreepAction(bob, AttackControllerRequest{ActorID: c.ID, TargetID: ctrl.ID}); code != OK {
			t.Fatalf("attackController %s: %d", c.Name, code)
		}
	}
	before := ctrl.DowngradeTime
	w.Step()
	if got, want := before-ctrl.DowngradeTime, int64(2*ControllerClaimDowngrade); got != want {
		t.Fatalf("downgrade timer lowered by %d, want %d (both attackers)", got, want)
	}
	if ctrl.UpgradeBlocked <= w.GameTime {
		t.Fatalf("upgradeBlocked %d not set after the tick (now %d)", ctrl.UpgradeBlocked, w.GameTime)
	}
	if code := w.QueueCreepAction(bob, AttackControllerRequest{ActorID: a.ID, TargetID: ctrl.ID}); code != ErrTired {
		t.Fatalf("next tick: want ERR_TIRED, got %d", code)
	}
}

// game/structures.js activateSafeMode: NOT_OWNER, NOT_ENOUGH_RESOURCES, TIRED, BUSY in that
// order; the last call in a tick wins.
func TestActivateSafeModeChecks(t *testing.T) {
	w := NewWorld()
	w.GameTime = 1000
	alice := w.EnsureUser("Alice")
	room := blankMoveRoom(w)
	_, ctrl2 := blankSiteRoom(w, "W1N0")
	ctrl := claimTestController(room, alice, 4)
	ctrl2.User, ctrl2.Level, ctrl2.DowngradeTime = alice, 4, w.GameTime+40000
	ctrl.DowngradeTime = w.GameTime + 40000
	activate := func(c *Entity) int {
		return w.QueueActivateSafeMode(alice, ActivateSafeModeRequest{ActorID: c.ID})
	}

	// NOT_ENOUGH_RESOURCES is checked before TIRED.
	ctrl.UpgradeBlocked = w.GameTime + 10
	if code := activate(ctrl); code != ErrNotEnoughResources {
		t.Fatalf("no activations: want ERR_NOT_ENOUGH_RESOURCES, got %d", code)
	}
	ctrl.SafeModeAvailable, ctrl2.SafeModeAvailable = 1, 1

	if code := activate(ctrl); code != ErrTired {
		t.Fatalf("upgrade blocked: want ERR_TIRED, got %d", code)
	}
	ctrl.UpgradeBlocked = 0
	// CONTROLLER_DOWNGRADE[4]/2 - 5000 = 15000.
	ctrl.DowngradeTime = w.GameTime + 14999
	if code := activate(ctrl); code != ErrTired {
		t.Fatalf("downgrade timer low: want ERR_TIRED, got %d", code)
	}
	ctrl.DowngradeTime = w.GameTime + 15000

	ctrl2.SafeMode = w.GameTime + 100
	if code := activate(ctrl); code != ErrBusy {
		t.Fatalf("another room in safe mode: want ERR_BUSY, got %d", code)
	}
	ctrl2.SafeMode = 0

	if code := activate(ctrl); code != OK {
		t.Fatalf("activate room 1: %d", code)
	}
	if code := activate(ctrl2); code != OK {
		t.Fatalf("activate room 2: %d", code)
	}
	w.Step()
	if ctrl.SafeMode > w.GameTime || ctrl2.SafeMode <= w.GameTime {
		t.Fatalf("the last call should win: room 1 safe mode %d, room 2 %d (now %d)", ctrl.SafeMode, ctrl2.SafeMode, w.GameTime)
	}
}
