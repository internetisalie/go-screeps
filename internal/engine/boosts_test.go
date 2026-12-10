package engine

import "testing"

func TestBoostedCombatAndTough(t *testing.T) {
	w := NewWorld()
	room, err := w.AddFixtureRoom("W5N5", FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := w.PlaceCreep("Alice", "W5N5", "atk", 20, 20, []string{PartAttack, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	attacker.Body[0].Boost = "XUH2O" // 4x attack => 120 dmg

	defender, err := w.PlaceCreep("Bob", "W5N5", "def", 21, 20, []string{PartTough, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	defender.Body[0].Boost = "XGHO2" // 0.3 damage ratio => 120 * 0.3 = 36 dmg

	if code := w.QueueCreepAction(attacker.User, AttackRequest{ActorID: attacker.ID, TargetID: defender.ID}); code != OK {
		t.Fatalf("QueueCreepAction: %d", code)
	}
	w.Step()
	if got, want := defender.Hits, 200-36; got != want {
		t.Fatalf("defender hits = %d, want %d (XGHO2 on 120 boosted melee)", got, want)
	}

	// Spillover test: 500 raw damage against 1 XGHO2 tough part (absorbs 100/0.3 = 333.33 raw for 100 hits)
	// plus remaining 166.67 raw at ratio 1.0 => 267 total hits taken.
	if got := applyToughDamage([]BodyPart{{Type: PartTough, Hits: 100, Boost: "XGHO2"}, {Type: PartMove, Hits: 100}}, 500); got != 267 {
		t.Errorf("applyToughDamage spillover = %d, want 267", got)
	}
	_ = room
}

func TestBoostedRangedAndHeal(t *testing.T) {
	w := NewWorld()
	if _, err := w.AddFixtureRoom("W5N5", FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	ranger, _ := w.PlaceCreep("Alice", "W5N5", "rng", 20, 20, []string{PartRangedAttack, PartMove})
	ranger.Body[0].Boost = "XKHO2" // 4x ranged => 40 dmg
	healer, _ := w.PlaceCreep("Bob", "W5N5", "hlr", 22, 20, []string{PartHeal, PartMove})
	healer.Body[0].Boost = "XLHO2" // 4x heal => 48 heal (melee) / 16 rangedHeal
	healer.Hits = 150
	healer.recalcBody()

	w.QueueCreepAction(ranger.User, RangedAttackRequest{ActorID: ranger.ID, TargetID: healer.ID})
	w.QueueCreepAction(healer.User, HealRequest{ActorID: healer.ID, TargetID: healer.ID})
	w.Step()
	// 150 - 40 + 48 = 158
	if healer.Hits != 158 {
		t.Fatalf("healer hits = %d, want 158", healer.Hits)
	}
}

func TestBoostedRepairFatigueCarry(t *testing.T) {
	w := NewWorld()
	room, err := w.AddFixtureRoom("W5N5", FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := w.PlaceCreep("Alice", "W5N5", "worker", 20, 20, []string{PartWork, PartCarry, PartMove})
	c.Body[0].Boost = "XLH2O" // 2x repair => 200 hits for 1 energy
	c.Body[1].Boost = "XKH2O" // 4x carry => 200 capacity
	c.Body[2].Boost = "XZHO2" // 4x move fatigue decay => 8/tick
	c.recalcBody()
	if c.StoreCapacity != 200 {
		t.Fatalf("boosted carry capacity = %d, want 200", c.StoreCapacity)
	}
	c.AddStore(ResourceEnergy, 10)
	c.Fatigue = 10

	ramp := &Entity{ID: "r1", Type: StructureRampart, Room: room.Name, X: 21, Y: 20, User: c.User, Hits: 1000, HitsMax: 10000}
	room.Entities[ramp.ID] = ramp

	w.QueueCreepAction(c.User, RepairRequest{ActorID: c.ID, TargetID: ramp.ID})
	w.Step()
	if ramp.Hits != 1200 {
		t.Errorf("boosted repair hits = %d, want 1200", ramp.Hits)
	}
	if c.UsedCapacity(ResourceEnergy) != 9 {
		t.Errorf("boosted repair energy left = %d, want 9 (1 spent)", c.UsedCapacity(ResourceEnergy))
	}
	if c.Fatigue != 2 {
		t.Errorf("boosted fatigue = %d, want 2 (10 - 8)", c.Fatigue)
	}
}

func TestCoreCreateCreepWithBoosts(t *testing.T) {
	w, room := coreFixtureRoom(t)
	core := addCore(room)
	core.Level = 4
	var queued bool
	w.corePretick = func(v *NPCView, c *Entity) {
		if queued {
			return
		}
		queued = true
		v.CoreDo(CoreCreateCreepRequest{
			CoreID: c.ID,
			Name:   "boosted0",
			Body:   []string{PartAttack, PartCarry, PartMove},
			Boosts: []string{"XUH2O", "INVALID_BOOST", "XZHO2"},
		})
	}
	w.Step()
	if core.SpawningInfo == nil {
		t.Fatal("core did not start spawning")
	}
	cr := room.Entities[core.SpawningInfo.CreepID]
	if cr == nil || len(cr.Body) != 3 {
		t.Fatalf("creep %+v", cr)
	}
	if cr.Body[0].Boost != "XUH2O" || cr.Body[1].Boost != "" || cr.Body[2].Boost != "XZHO2" {
		t.Errorf("boosts = %+v, want [XUH2O, '', XZHO2]", cr.Body)
	}
}

// A KH-boosted hauler's load weighs on as few CARRY parts as hold it, filled from the back, as
// movement.js calcResourcesWeight: 200 energy in two KH parts (100 each) is 2 parts, not 4.
func TestBoostedHaulerFatigue(t *testing.T) {
	w := NewWorld()
	if _, err := w.AddFixtureRoom("W5N5", FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	c, _ := w.PlaceCreep("Alice", "W5N5", "hauler", 20, 20, []string{PartCarry, PartCarry, PartCarry, PartCarry, PartMove})
	c.Body[2].Boost, c.Body[3].Boost = "KH", "KH"
	c.recalcBody()
	c.AddStore(ResourceEnergy, 200)
	if got := creepHeavyParts(c); got != 2 {
		t.Fatalf("weight %d, want 2", got)
	}
	w.QueueMove(c.User, MoveRequest{ActorID: c.ID, Direction: Right})
	w.Step()
	if c.X != 21 || c.Fatigue != 2 {
		t.Errorf("at (%d, %d) fatigue %d, want (21, 20) and 2 (2 parts × 2 on plain, less 2 for its MOVE)", c.X, c.Y, c.Fatigue)
	}
}

// Dead parts other than CARRY still weigh; a dead CARRY part holds nothing, so the load moves
// to the living ones.
func TestDeadPartsWeight(t *testing.T) {
	w := NewWorld()
	if _, err := w.AddFixtureRoom("W5N5", FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	c, _ := w.PlaceCreep("Alice", "W5N5", "hurt", 20, 20, []string{PartWork, PartCarry, PartCarry, PartMove})
	c.Hits = 200 // the WORK and the first CARRY are dead
	c.recalcBody()
	c.Store[ResourceEnergy] = 100
	if got := creepHeavyParts(c); got != 2 {
		t.Errorf("weight %d, want 2: the dead WORK and the one living CARRY", got)
	}
}
