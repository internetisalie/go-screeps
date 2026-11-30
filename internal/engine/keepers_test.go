package engine

import "testing"

// lairWorld is W5N4 with a lair at 10,10 on rock and a source at 14,10.
func lairWorld(t *testing.T) (*World, *Room, *Entity, *Entity) {
	t.Helper()
	w := NewWorld()
	room, err := w.AddFixtureRoom("W5N4", FixtureRoom{Sources: [][2]int{{14, 10}}})
	if err != nil {
		t.Fatal(err)
	}
	room.Terrain[10*RoomSize+10] = TerrainMaskWall
	lair := &Entity{ID: "lair1", Type: StructureKeeperLair, Room: "W5N4", X: 10, Y: 10}
	room.Entities[lair.ID] = lair
	var src *Entity
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			src = e
		}
	}
	return w, room, lair, src
}

// A lair with no keeper counts down ENERGY_REGEN_TIME, then a keeper steps out and walks to
// the source.
func TestKeeperLairSpawns(t *testing.T) {
	w, room, lair, src := lairWorld(t)
	first := w.GameTime + 1
	w.Step()
	if lair.NextSpawnTime != first-1+SourceEnergyRegen {
		t.Fatalf("next spawn %d, want %d", lair.NextSpawnTime, first-1+SourceEnergyRegen)
	}
	for w.GameTime < first+SourceEnergyRegen-2 {
		w.Step()
	}
	if lairKeeper(room, lair) != nil {
		t.Fatalf("keeper out early, at %d", w.GameTime)
	}
	w.Step()
	k := lairKeeper(room, lair)
	if k == nil {
		t.Fatalf("no keeper at %d", w.GameTime)
	}
	if k.X != 10 || k.Y != 10 || k.HitsMax != keeperHits || len(k.Body) != 50 || k.AgeTime != w.GameTime+CreepLifeTime || lair.NextSpawnTime != 0 {
		t.Errorf("keeper %+v, lair next spawn %d", k, lair.NextSpawnTime)
	}
	for range 20 { // 13 MOVE for 37 other parts: a step every three ticks or so
		w.Step()
	}
	if ChebyshevDist(k.X, k.Y, src.X, src.Y) != 1 || k.NPC == nil || k.NPC.SourceID != src.ID {
		t.Errorf("keeper at %d,%d guarding %+v, want beside source %s", k.X, k.Y, k.NPC, src.ID)
	}
}

// A hurt keeper is replaced by a fresh one ENERGY_REGEN_TIME later.
func TestKeeperLairReplacesHurtKeeper(t *testing.T) {
	w, room, lair, _ := lairWorld(t)
	lair.NextSpawnTime = w.GameTime + 1 // due on the next tick
	w.Step()
	old := lairKeeper(room, lair)
	if old == nil {
		t.Fatal("no keeper")
	}
	w.Step()
	if lair.NextSpawnTime != 0 {
		t.Fatal("countdown with a healthy keeper")
	}
	old.Hits = keeperHits - 1
	for range SourceEnergyRegen + 1 {
		w.Step()
	}
	k := lairKeeper(room, lair)
	if k == nil || k == old || room.Entities[old.ID] != nil || k.Hits != keeperHits {
		t.Errorf("hurt keeper not replaced: %+v", k)
	}
}

// keeperFight is a keeper beside its source with players' creeps around it.
func keeperFight(t *testing.T, at ...[2]int) (*World, []*Entity) {
	t.Helper()
	w, room, _, src := lairWorld(t)
	k := placeNPC(t, w, KeeperUserID, "W5N4", "K", 15, 10, PartAttack, PartRangedAttack, PartMove)
	k.NPC = &NPCMemory{SourceID: src.ID}
	var creeps []*Entity
	for i, p := range at {
		c, err := w.PlaceCreep("Bob", "W5N4", "B"+string(rune('0'+i)), p[0], p[1], []string{PartMove, PartMove})
		if err != nil {
			t.Fatal(err)
		}
		creeps = append(creeps, c)
	}
	_ = room
	return w, creeps
}

func TestKeeperFights(t *testing.T) {
	// One creep adjacent and one at range 3 are worth 10+1 to a mass attack, under 13: melee
	// and a ranged attack, both on the weakest.
	w, cs := keeperFight(t, [2]int{16, 10}, [2]int{18, 10})
	cs[0].Hits = 150
	w.Step()
	if cs[0].Hits != 150-AttackPower-RangedAttackPower || cs[1].Hits != cs[1].HitsMax {
		t.Errorf("hits %d %d: want melee and ranged on the weakest only", cs[0].Hits, cs[1].Hits)
	}

	// Two creeps adjacent make a mass attack worth more than 13.
	w, cs = keeperFight(t, [2]int{16, 10}, [2]int{16, 11})
	w.Step()
	if cs[0].Hits != cs[0].HitsMax-AttackPower-10 || cs[1].Hits != cs[1].HitsMax-10 {
		t.Errorf("hits %d %d: want the mass attack's 10 on each and the melee on the first", cs[0].Hits, cs[1].Hits)
	}
}

func countType(r *Room, typ string) (n int) {
	for _, e := range r.Entities {
		if e.Type == typ {
			n++
		}
	}
	return n
}

func TestKeeperRoomGeneration(t *testing.T) {
	w := NewWorld()
	room := w.GenerateRoom("W5N4", 3)
	count := countType
	if count(room, TypeSource) != 3 || count(room, TypeMineral) != 1 || count(room, StructureController) != 0 || count(room, StructureKeeperLair) != 3 {
		t.Errorf("keeper room: %d sources, %d minerals, %d controllers, %d lairs", count(room, TypeSource), count(room, TypeMineral), count(room, StructureController), count(room, StructureKeeperLair))
	}
	for _, e := range room.Entities {
		switch e.Type {
		case TypeSource:
			if e.EnergyCapacity != SourceEnergyKeeperCapacity {
				t.Errorf("source capacity %d", e.EnergyCapacity)
			}
		case StructureKeeperLair:
			if room.TerrainAt(e.X, e.Y) != TerrainMaskWall {
				t.Errorf("lair at %d,%d is not in rock", e.X, e.Y)
			}
		}
	}
}

// The sector's centre has sources but no keepers, a world from before keeper rooms makes none,
// and the setting survives a save.
func TestKeeperRoomKinds(t *testing.T) {
	w := NewWorld()
	center := w.GenerateRoom("W5N5", 3)
	count := countType
	if count(center, TypeSource) != 3 || count(center, StructureKeeperLair) != 0 || count(center, StructureController) != 0 {
		t.Error("sector centre should have three sources and no lairs or controller")
	}

	old := NewWorld()
	old.KeeperRooms = false
	if r := old.GenerateRoom("W5N4", 3); count(r, StructureController) != 1 || count(r, StructureKeeperLair) != 0 {
		t.Error("a world without keeper rooms made one")
	}

	st := w.ExportState()
	back := NewWorld()
	back.KeeperRooms = false
	if err := back.ImportState(st); err != nil {
		t.Fatal(err)
	}
	if !back.KeeperRooms {
		t.Error("KeeperRooms lost in a save")
	}
}

// Keepers live out a generated room: each walks from its lair to a source.
func TestKeepersGuardGeneratedRoom(t *testing.T) {
	w := NewWorld()
	room := w.GenerateRoom("W5N4", 3)
	for range SourceEnergyRegen + 60 {
		w.Step()
	}
	guards := 0
	for _, e := range room.Entities {
		if e.Type != TypeCreep || e.User != KeeperUserID {
			continue
		}
		for _, s := range room.Entities {
			if (s.Type == TypeSource || s.Type == TypeMineral) && ChebyshevDist(e.X, e.Y, s.X, s.Y) <= 1 {
				guards++
				break
			}
		}
	}
	if guards != 3 {
		t.Errorf("%d keepers at a resource, want 3", guards)
	}

	st := entityToState(room.Entities[func() string {
		for id, e := range room.Entities {
			if e.Type == StructureKeeperLair {
				e.NextSpawnTime = 1234
				return id
			}
		}
		return ""
	}()])
	if stateToEntity(st).NextSpawnTime != 1234 {
		t.Error("lair NextSpawnTime lost in a save")
	}
}
