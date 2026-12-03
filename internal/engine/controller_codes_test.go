package engine

import "testing"

// codeRooms is two rooms: W0N0 whose controller alice owns, and W1N0 with a controller at
// (25,25) that the test sets up.
func codeRooms(t *testing.T) (w *World, alice, bob string, ctrl *Entity) {
	t.Helper()
	w = NewWorld()
	alice, bob = w.EnsureUser("Alice"), w.EnsureUser("Bob")
	home := &Room{Name: "W0N0", Entities: map[string]*Entity{}}
	home.Entities["c0"] = &Entity{ID: "c0", Type: StructureController, Room: home.Name, X: 10, Y: 10, User: alice, Level: 1}
	away := &Room{Name: "W1N0", Entities: map[string]*Entity{}}
	ctrl = &Entity{ID: "c1", Type: StructureController, Room: away.Name, X: 25, Y: 25}
	away.Entities[ctrl.ID] = ctrl
	w.Rooms[home.Name], w.Rooms[away.Name] = home, away
	return w, alice, bob, ctrl
}

func wantCode(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: %d, want %d", what, got, want)
	}
}

// creeps.js claimController: GCL first, counting claims made this tick, then the target,
// NO_BODYPART, NOT_IN_RANGE and the controller.
func TestClaimControllerCodes(t *testing.T) {
	w, alice, _, ctrl := codeRooms(t)
	away := w.Rooms["W1N0"]
	far := addTestCreep(w, away, alice, "far", 40, 40, []string{PartMove})
	claim := func(c *Entity, target string) int {
		return w.QueueCreepAction(alice, ClaimControllerRequest{ActorID: c.ID, TargetID: target})
	}
	wantCode(t, "GCL 1 with a room owned", claim(far, ctrl.ID), ErrGCLNotEnough)
	w.UserGCL = map[string]int{alice: GCLMultiply}
	wantCode(t, "a creep is no structure", claim(far, far.ID), ErrInvalidTarget)
	wantCode(t, "no CLAIM part, out of range", claim(far, ctrl.ID), ErrNoBodyPart)
	farClaimer := addTestCreep(w, away, alice, "farc", 40, 40, []string{PartClaim, PartMove})
	wantCode(t, "out of range", claim(farClaimer, ctrl.ID), ErrNotInRange)
	wantCode(t, "a structure in range but not a controller", claim(farClaimer, "c0"), ErrNotInRange)
	near := addTestCreep(w, away, alice, "near", 24, 25, []string{PartClaim, PartMove})
	near2 := addTestCreep(w, away, alice, "near2", 26, 25, []string{PartClaim, PartMove})
	wantCode(t, "claim", claim(near, ctrl.ID), OK)
	wantCode(t, "a second claim this tick needs GCL 3", claim(near2, ctrl.ID), ErrGCLNotEnough)
}

// creeps.js reserveController: NOT_IN_RANGE and the controller come before NO_BODYPART.
func TestReserveControllerCodes(t *testing.T) {
	w, alice, bob, ctrl := codeRooms(t)
	away := w.Rooms["W1N0"]
	reserve := func(c *Entity) int {
		return w.QueueCreepAction(alice, ReserveControllerRequest{ActorID: c.ID, TargetID: ctrl.ID})
	}
	far := addTestCreep(w, away, alice, "far", 40, 40, []string{PartMove})
	wantCode(t, "no CLAIM part, out of range", reserve(far), ErrNotInRange)
	near := addTestCreep(w, away, alice, "near", 24, 25, []string{PartMove})
	wantCode(t, "no CLAIM part, in range", reserve(near), ErrNoBodyPart)
	ctrl.User = bob
	wantCode(t, "owned controller, no CLAIM part", reserve(near), ErrInvalidTarget)
}

// creeps.js attackController: NO_BODYPART, NOT_IN_RANGE, TIRED while upgrades are blocked,
// then NO_BODYPART under another player's safe mode.
func TestAttackControllerCodes(t *testing.T) {
	w, alice, bob, ctrl := codeRooms(t)
	away := w.Rooms["W1N0"]
	ctrl.User, ctrl.Level = bob, 2
	attack := func(c *Entity) int {
		return w.QueueCreepAction(alice, AttackControllerRequest{ActorID: c.ID, TargetID: ctrl.ID})
	}
	far := addTestCreep(w, away, alice, "far", 40, 40, []string{PartMove})
	wantCode(t, "no CLAIM part, out of range", attack(far), ErrNoBodyPart)
	farClaimer := addTestCreep(w, away, alice, "farc", 40, 40, []string{PartClaim, PartMove})
	ctrl.SafeMode = w.GameTime + 100
	wantCode(t, "out of range under safe mode", attack(farClaimer), ErrNotInRange)
	near := addTestCreep(w, away, alice, "near", 24, 25, []string{PartClaim, PartMove})
	wantCode(t, "safe mode", attack(near), ErrNoBodyPart)
	ctrl.UpgradeBlocked = w.GameTime + 10
	wantCode(t, "upgrades blocked", attack(near), ErrTired)
}

// creeps.js attack, rangedAttack and rangedMassAttack: ERR_NO_BODYPART under another
// player's safe mode, after the body check.
func TestCombatCodesUnderSafeMode(t *testing.T) {
	w, alice, bob, ctrl := codeRooms(t)
	away := w.Rooms["W1N0"]
	ctrl.User, ctrl.Level, ctrl.SafeMode = bob, 2, w.GameTime+100
	fighter := addTestCreep(w, away, alice, "f", 30, 30, []string{PartAttack, PartRangedAttack, PartMove})
	victim := addTestCreep(w, away, bob, "v", 31, 30, []string{PartMove})
	wantCode(t, "attack", w.QueueCreepAction(alice, AttackRequest{ActorID: fighter.ID, TargetID: victim.ID}), ErrNoBodyPart)
	wantCode(t, "rangedAttack", w.QueueCreepAction(alice, RangedAttackRequest{ActorID: fighter.ID, TargetID: victim.ID}), ErrNoBodyPart)
	wantCode(t, "rangedMassAttack", w.QueueCreepAction(alice, RangedMassAttackRequest{ActorID: fighter.ID}), ErrNoBodyPart)
	ctrl.SafeMode = 0
	wantCode(t, "attack without safe mode", w.QueueCreepAction(alice, AttackRequest{ActorID: fighter.ID, TargetID: victim.ID}), OK)
}
