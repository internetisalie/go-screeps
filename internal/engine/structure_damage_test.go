package engine

import "testing"

// _damage.js changes a structure's hits inside the intent: a rampart broken by one attacker
// no longer shields its creep from the next, the second dismantler gains energy only from
// the hits left, and a transfer into a structure destroyed earlier in the tick fails.
func TestStructureDamageIsImmediate(t *testing.T) {
	w := NewWorld()
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	place := func(user, name string, x, y int, body ...string) *Entity {
		c, err := w.PlaceCreep(user, "W1N1", name, x, y, body)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a1 := place("Alice", "A1", 10, 9, PartAttack, PartMove)
	a2 := place("Alice", "A2", 10, 11, PartAttack, PartMove)
	victim := place("Bob", "V", 10, 10, PartMove, PartMove)
	rampart := &Entity{ID: "ramp", Type: StructureRampart, Room: "W1N1", X: 10, Y: 10, User: victim.User, Hits: 20, HitsMax: 300000}
	room.Entities[rampart.ID] = rampart

	dismantler := make([]string, 0, 22)
	for range 20 {
		dismantler = append(dismantler, PartWork)
	}
	dismantler = append(dismantler, PartCarry, PartMove)
	d1 := place("Alice", "D1", 20, 9, dismantler...)
	d2 := place("Alice", "D2", 20, 11, dismantler...)
	filler := place("Alice", "F", 21, 10, PartCarry, PartMove)
	filler.Store = map[string]int{ResourceEnergy: 10}
	wall := &Entity{
		ID: "wall", Type: StructureContainer, Room: "W1N1", X: 20, Y: 10, Hits: 1400, HitsMax: 250000,
		StoreCapacity: 2000,
	}
	room.Entities[wall.ID] = wall

	for _, r := range []CreepAction{
		AttackRequest{ActorID: a1.ID, TargetID: victim.ID},
		AttackRequest{ActorID: a2.ID, TargetID: victim.ID},
		DismantleRequest{ActorID: d1.ID, TargetID: wall.ID},
		DismantleRequest{ActorID: d2.ID, TargetID: wall.ID},
		TransferRequest{ActorID: filler.ID, TargetID: wall.ID, ResourceType: ResourceEnergy},
	} {
		if code := w.QueueCreepAction(a1.User, r); code != OK {
			t.Fatalf("%T: %d", r, code)
		}
	}
	w.Step()

	if room.Entities[rampart.ID] != nil {
		t.Fatal("rampart survived")
	}
	if victim.Hits != victim.HitsMax-AttackPower {
		t.Errorf("victim hits %d, want %d: the second attack should pass the broken rampart", victim.Hits, victim.HitsMax-AttackPower)
	}
	if room.Entities[wall.ID] != nil {
		t.Fatal("container survived two dismantlers")
	}
	got := d1.UsedCapacity(ResourceEnergy) + d2.UsedCapacity(ResourceEnergy)
	// 1000 hits for 5 energy, then the 400 left for 2; dismantling against the start-of-tick
	// hits would pay 5 twice.
	if got != 7 {
		t.Errorf("dismantlers gained %d energy, want 7 from the 1400 hits there were", got)
	}
	if filler.UsedCapacity(ResourceEnergy) != 10 {
		t.Error("transfer into a destroyed container went through")
	}
}
