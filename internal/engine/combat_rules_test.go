package engine

import "testing"

func combatFixture(t *testing.T) (*World, *Room, string, string, int, int) {
	t.Helper()
	w, room, alice, _ := setupTestRoom(t)
	room.FindController().SafeMode = 0
	bob := w.EnsureUser("Bob")
	x, y := openRow(t, room, alice, 6)
	return w, room, alice, bob, x, y
}

// _damage.js: a creep struck in melee hits back with its ATTACK parts, unless the attacker
// stands on a rampart.
func TestMeleeHitBack(t *testing.T) {
	w, room, alice, bob, x, y := combatFixture(t)
	attacker := addTestCreep(w, room, alice, "A1", x, y, []string{PartAttack, PartMove, PartMove})
	defender := addTestCreep(w, room, bob, "D1", x+1, y, []string{PartAttack, PartAttack, PartMove})
	mustQueue(t, w.QueueCreepAction(alice, AttackRequest{ActorID: attacker.ID, TargetID: defender.ID}), "attack")
	w.Step()
	if defender.Hits != defender.HitsMax-AttackPower || attacker.Hits != attacker.HitsMax-2*AttackPower {
		t.Fatalf("melee: defender %d/%d, attacker %d/%d; want -30 and -60", defender.Hits, defender.HitsMax, attacker.Hits, attacker.HitsMax)
	}
	room.Entities["rmp_a"] = &Entity{ID: "rmp_a", Type: StructureRampart, Room: room.Name, X: x, Y: y, User: alice, Hits: 10000, HitsMax: RampartHitsMax[2]}
	before := attacker.Hits
	mustQueue(t, w.QueueCreepAction(alice, AttackRequest{ActorID: attacker.ID, TargetID: defender.ID}), "attack")
	w.Step()
	if attacker.Hits != before {
		t.Fatalf("attacker on a rampart took %d hit-back", before-attacker.Hits)
	}
}

// creeps/tick.js: damage and healing net out before death, so healing saves a creep from a
// hit larger than its remaining hits.
func TestHealingOffsetsLethalDamage(t *testing.T) {
	w, room, alice, bob, x, y := combatFixture(t)
	attacker := addTestCreep(w, room, alice, "A1", x, y, []string{PartAttack, PartMove})
	victim := addTestCreep(w, room, bob, "V1", x+1, y, []string{PartMove, PartMove})
	healer := addTestCreep(w, room, bob, "H1", x+2, y, []string{PartHeal, PartHeal, PartMove})
	victim.Hits = 20
	victim.recalcBody()
	mustQueue(t, w.QueueCreepAction(alice, AttackRequest{ActorID: attacker.ID, TargetID: victim.ID}), "attack")
	mustQueue(t, w.QueueCreepAction(bob, HealRequest{ActorID: healer.ID, TargetID: victim.ID}), "heal")
	w.Step()
	if room.Entities[victim.ID] == nil || victim.Hits != 20-AttackPower+2*HealPower {
		t.Fatalf("victim hits %d (alive %v), want %d", victim.Hits, room.Entities[victim.ID] != nil, 20-AttackPower+2*HealPower)
	}
}

// attack.js and towers/attack.js: any rampart on the tile takes the hit, whoever owns it.
func TestAnyRampartCoversItsTile(t *testing.T) {
	w, room, alice, bob, x, y := combatFixture(t)
	attacker := addTestCreep(w, room, alice, "A1", x, y, []string{PartAttack, PartMove})
	container := &Entity{ID: "cont_r", Type: StructureContainer, Room: room.Name, X: x + 1, Y: y, Hits: 5000, HitsMax: 250000, StoreCapacity: ContainerCapacity, Store: map[string]int{}}
	rampart := &Entity{ID: "rmp_b", Type: StructureRampart, Room: room.Name, X: x + 1, Y: y, User: bob, Hits: 10000, HitsMax: RampartHitsMax[2]}
	room.Entities[container.ID], room.Entities[rampart.ID] = container, rampart
	mustQueue(t, w.QueueCreepAction(alice, AttackRequest{ActorID: attacker.ID, TargetID: container.ID}), "attack")
	w.Step()
	if container.Hits != 5000 || rampart.Hits != 10000-AttackPower {
		t.Fatalf("container %d, rampart %d; want the rampart to take the hit", container.Hits, rampart.Hits)
	}
}

// rangedMassAttack.js: a creep under a rampart is skipped and the rampart is hit once; the
// creep's own tile (distance 0) counts.
func TestRangedMassAttackAndRamparts(t *testing.T) {
	w, room, alice, bob, x, y := combatFixture(t)
	shooter := addTestCreep(w, room, alice, "S1", x, y, []string{PartRangedAttack, PartMove})
	covered := addTestCreep(w, room, bob, "C1", x+1, y, []string{PartMove, PartMove})
	rampart := &Entity{ID: "rmp_c", Type: StructureRampart, Room: room.Name, X: x + 1, Y: y, User: bob, Hits: 10000, HitsMax: RampartHitsMax[2]}
	room.Entities[rampart.ID] = rampart
	open := addTestCreep(w, room, bob, "O1", x+2, y, []string{PartMove, PartMove})
	mustQueue(t, w.QueueCreepAction(alice, RangedMassAttackRequest{ActorID: shooter.ID}), "rma")
	w.Step()
	if covered.Hits != covered.HitsMax || rampart.Hits != 10000-RangedMassAttackPower[1] || open.Hits != open.HitsMax-RangedMassAttackPower[2] {
		t.Fatalf("covered %d, rampart %d, open %d", covered.Hits, rampart.Hits, open.Hits)
	}
}

// creeps.js heal and heal.js: under another player's safe mode the API returns
// ERR_NO_BODYPART, and a heal queued before safe mode began does nothing.
func TestSafeModeBlocksForeignHealing(t *testing.T) {
	w, room, _, bob, x, y := combatFixture(t)
	healer := addTestCreep(w, room, bob, "H1", x, y, []string{PartHeal, PartMove})
	hurt := addTestCreep(w, room, bob, "P1", x+1, y, []string{PartMove, PartMove})
	hurt.Hits = 100
	hurt.recalcBody()
	mustQueue(t, w.QueueCreepAction(bob, HealRequest{ActorID: healer.ID, TargetID: hurt.ID}), "heal")
	room.FindController().SafeMode = w.GameTime + 100
	if code := w.QueueCreepAction(bob, RangedHealRequest{ActorID: healer.ID, TargetID: hurt.ID}); code != ErrNoBodyPart {
		t.Fatalf("rangedHeal under safe mode: %d, want ERR_NO_BODYPART", code)
	}
	w.Step()
	if hurt.Hits != 100 {
		t.Fatalf("healed to %d under foreign safe mode", hurt.Hits)
	}
}

// creeps/tick.js with _recalc-body.js: losing a CARRY part drops the cargo it held.
func TestLostCarryPartDropsCargo(t *testing.T) {
	w, room, alice, bob, x, y := combatFixture(t)
	hauler := addTestCreep(w, room, bob, "C1", x+1, y, []string{PartCarry, PartCarry, PartMove, PartMove})
	hauler.AddStore(ResourceEnergy, 2*CarryCapacity)
	shooter := addTestCreep(w, room, alice, "S1", x, y, []string{PartRangedAttack, PartMove})
	hauler.Hits = 310 // the first CARRY part has 10 hits left
	hauler.recalcBody()
	mustQueue(t, w.QueueCreepAction(alice, RangedAttackRequest{ActorID: shooter.ID, TargetID: hauler.ID}), "rangedAttack")
	w.Step()
	if hauler.StoreCapacity != CarryCapacity || hauler.UsedCapacity(ResourceEnergy) != CarryCapacity {
		t.Fatalf("capacity %d, carrying %d; want %d of each", hauler.StoreCapacity, hauler.UsedCapacity(ResourceEnergy), CarryCapacity)
	}
	if got := groundEnergyAt(room, hauler.X, hauler.Y); got != CarryCapacity-1 {
		t.Fatalf("dropped %d (after a tick's decay), want %d", got, CarryCapacity-1)
	}
}
