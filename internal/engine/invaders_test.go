package engine

import "testing"

func invaderCount(w *World, room string) (n int, first *Entity) {
	for _, e := range w.Rooms[room].Entities {
		if e.Type == TypeCreep && e.User == InvaderUserID {
			if first == nil {
				first = e
			}
			n++
		}
	}
	return n, first
}

// raidWorld is W5N1 with a source that has given up goal energy, next to W6N1 (owned) and
// W4N1, a tick before a raid check.
func raidWorld(t *testing.T, harvested int) (*World, *Room, *Entity) {
	t.Helper()
	w := NewWorld()
	room, err := w.AddFixtureRoom("W5N1", FixtureRoom{Sources: [][2]int{{25, 25}}})
	if err != nil {
		t.Fatal(err)
	}
	owned, err := w.AddFixtureRoom("W6N1", FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	claimTestController(owned, w.EnsureUser("Alice"), 3)
	var src *Entity
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			src = e
		}
	}
	src.InvaderHarvested = harvested
	w.SetInvaders(true)
	w.GameTime = InvaderRaidInterval - 1
	return w, room, src
}

func TestInvaderRaid(t *testing.T) {
	w, room, src := raidWorld(t, InvadersEnergyGoal)
	w.Step()
	n, inv := invaderCount(w, "W5N1")
	if n == 0 {
		t.Fatal("no raid once the goal was harvested")
	}
	onEdge := inv.X == 0 || inv.Y == 0 || inv.X == RoomSize-1 || inv.Y == RoomSize-1
	if !onEdge || inv.X == 0 {
		t.Errorf("invader entered at %d,%d: want an edge, not the one toward owned W6N1", inv.X, inv.Y)
	}
	if inv.AgeTime != w.GameTime+invaderLifeTime || inv.HitsMax != 1000 || len(inv.Body) != 10 {
		t.Errorf("invader %+v", inv)
	}
	if src.InvaderHarvested != 0 {
		t.Errorf("source harvested count %d after the raid, want 0", src.InvaderHarvested)
	}
	if g := room.InvaderGoal; g != 0 && (g < 70000 || g > 200000) {
		t.Errorf("next goal %d", g)
	}
	checkNoSecondRaid(t, w, src, n)
}

// checkNoSecondRaid: the room has its raid, so no second one comes while an invader is there.
func checkNoSecondRaid(t *testing.T, w *World, src *Entity, n int) {
	t.Helper()
	src.InvaderHarvested = InvadersEnergyGoal * 3
	w.GameTime += InvaderRaidInterval - 1
	w.Step()
	if m, _ := invaderCount(w, "W5N1"); m != n {
		t.Errorf("%d invaders after a second check, want %d", m, n)
	}
}

func TestNoRaid(t *testing.T) {
	for name, setup := range map[string]func(*World){
		"below goal":  func(w *World) { w.Rooms["W5N1"].InvaderGoal = InvadersEnergyGoal + 1 },
		"setting off": func(w *World) { w.SetInvaders(false) },
		"off tick":    func(w *World) { w.GameTime-- },
	} {
		w, _, _ := raidWorld(t, InvadersEnergyGoal)
		setup(w)
		w.Step()
		if n, _ := invaderCount(w, "W5N1"); n != 0 {
			t.Errorf("%s: %d invaders", name, n)
		}
	}
}

func TestHarvestCountsTowardRaids(t *testing.T) {
	w, _, src := raidWorld(t, 0)
	c, err := w.PlaceCreep("Alice", "W5N1", "H", 25, 24, []string{PartWork, PartWork, PartCarry, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	if code := w.QueueCreepAction(c.User, HarvestRequest{ActorID: c.ID, TargetID: src.ID}); code != OK {
		t.Fatal(code)
	}
	w.GameTime = 10
	w.Step()
	if src.InvaderHarvested != 2*HarvestPower {
		t.Errorf("harvested count %d, want %d", src.InvaderHarvested, 2*HarvestPower)
	}
}

func TestIsSectorCenter(t *testing.T) {
	for name, want := range map[string]bool{"W5N5": true, "E4S6": true, "W4N5": true, "W3N5": false, "E5S7": false, "W15N14": true} {
		wx, wy, _ := ParseRoomCoords(name)
		if isSectorCenter(wx, wy) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

// invaderArena is W1N1 with an unowned controller and one invader.
func invaderArena(t *testing.T, x, y int, body ...string) (*World, *Room, *Entity) {
	t.Helper()
	w := NewWorld()
	ctrl := [2]int{1, 1}
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{Controller: &ctrl})
	if err != nil {
		t.Fatal(err)
	}
	return w, room, placeNPC(t, w, InvaderUserID, "W1N1", "inv", x, y, body...)
}

func TestInvaderMeleeHunts(t *testing.T) {
	w, _, inv := invaderArena(t, 10, 10, PartAttack, PartMove)
	bob, err := w.PlaceCreep("Bob", "W1N1", "B", 10, 15, []string{PartMove, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		w.Step()
	}
	if ChebyshevDist(inv.X, inv.Y, bob.X, bob.Y) != 1 {
		t.Fatalf("invader at %d,%d did not close on Bob at %d,%d", inv.X, inv.Y, bob.X, bob.Y)
	}
	if bob.Hits >= bob.HitsMax {
		t.Error("invader next to Bob did not attack")
	}
}

func TestInvaderRangedKites(t *testing.T) {
	w, _, inv := invaderArena(t, 25, 25, PartRangedAttack, PartMove)
	bob, err := w.PlaceCreep("Bob", "W1N1", "B", 25, 27, []string{PartAttack, PartMove})
	if err != nil {
		t.Fatal(err)
	}
	w.Step()
	if ChebyshevDist(inv.X, inv.Y, bob.X, bob.Y) != 3 {
		t.Errorf("ranged invader at %d,%d, want it to back off to range 3 of Bob", inv.X, inv.Y)
	}
	if bob.Hits != bob.HitsMax-RangedAttackPower {
		t.Errorf("Bob hits %d, want a ranged attack", bob.Hits)
	}
}

func TestInvaderHealerHeals(t *testing.T) {
	w, room, healer := invaderArena(t, 20, 20, PartHeal, PartMove)
	hurt := placeNPC(t, w, InvaderUserID, "W1N1", "hurt", 22, 20, PartAttack, PartMove, PartMove)
	hurt.Hits = 200
	hurt.Body[0].Hits = 0
	w.Step()
	if hurt.Hits != 200+RangedHealPower {
		t.Errorf("hurt invader hits %d, want a ranged heal", hurt.Hits)
	}
	if ChebyshevDist(healer.X, healer.Y, hurt.X, hurt.Y) != 1 {
		t.Errorf("healer at %d,%d did not close on its patient", healer.X, healer.Y)
	}
	// Alone and with nobody to heal or follow, a healer gives up.
	delete(room.Entities, hurt.ID)
	w.Step()
	if room.Entities[healer.ID] != nil {
		t.Error("lone healer did not suicide")
	}
}

// With nothing to fight in an owned room whose spawns it can reach, an invader suicides.
func TestInvaderLeavesWhenDone(t *testing.T) {
	w, room, inv := invaderArena(t, 10, 10, PartAttack, PartMove)
	w.Step()
	if room.Entities[inv.ID] == nil {
		t.Fatal("invader suicided in an unowned room")
	}
	for _, e := range room.Entities {
		if e.Type == StructureController {
			claimTestController(room, w.EnsureUser("Alice"), 2)
		}
	}
	room.Entities["sp"] = &Entity{ID: "sp", Type: StructureSpawn, Room: "W1N1", X: 30, Y: 30, User: w.UserByName["Alice"], Hits: 5000, HitsMax: 5000}
	w.Step()
	if room.Entities[inv.ID] != nil {
		t.Error("invader stayed in an owned room with nothing to fight")
	}
}

// A creep behind ramparts: the invader paths through the fortifications and hits the one in
// its way, once the first tile of its cached path is that rampart (findAttack.js reads
// memory_move.path[0], so that waits for the path to be found again, up to reusePath ticks).
func TestInvaderBreaksThrough(t *testing.T) {
	w, room, inv := invaderArena(t, 25, 21, PartAttack, PartMove)
	bob, err := w.PlaceCreep("Bob", "W1N1", "B", 25, 25, []string{PartMove})
	if err != nil {
		t.Fatal(err)
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			id := "r" + string(rune('a'+(dx+1)*3+dy+1))
			room.Entities[id] = &Entity{ID: id, Type: StructureRampart, Room: "W1N1", X: 25 + dx, Y: 25 + dy, User: bob.User, Hits: 1000, HitsMax: 1000}
		}
	}
	for range 9 {
		w.Step()
	}
	damaged := 0
	for _, e := range room.Entities {
		if e.Type == StructureRampart && e.Hits < 1000 {
			damaged++
		}
	}
	if damaged == 0 {
		t.Errorf("invader at %d,%d has not attacked the ramparts", inv.X, inv.Y)
	}
}

// Raids don't enter from the side of a neighbour someone owns.
func TestRaidExitsSkipClaimedNeighbours(t *testing.T) {
	w, room, _ := raidWorld(t, 0)
	exits, squares := w.raidExits(room)
	got := map[int]bool{}
	for _, e := range exits {
		got[e] = true
		if len(squares[e]) == 0 {
			t.Errorf("exit %d has no tiles", e)
		}
	}
	if got[Left] || !got[Top] || !got[Right] || !got[Bottom] {
		t.Errorf("exits %v, want top, right and bottom, not left toward owned W6N1", exits)
	}
}

// An invader that enters on an edge stays in its room (creeps/tick.js).
func TestNPCsStayInTheirRoom(t *testing.T) {
	w, _ := npcWorld(t)
	inv := placeNPC(t, w, InvaderUserID, "W1N1", "inv", 0, 20, PartMove)
	w.Step()
	if inv.Room != "W1N1" || w.Rooms["W1N1"].Entities[inv.ID] == nil {
		t.Errorf("invader on the edge went to %s", inv.Room)
	}
}
