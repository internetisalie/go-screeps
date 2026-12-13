package presets

import (
	"testing"

	"go-screeps/internal/engine"
)

// developed is a world of seed around home with the industry colonies developed.
func developed(t *testing.T, home string, seed int64) (*engine.World, []Colony) {
	t.Helper()
	w := engine.NewWorld()
	EnsureNeighborhood(w, home, seed, 2)
	colonies := IndustryColonies(w, home)
	for _, c := range colonies {
		if _, err := w.SpawnBot(c.Name, c.Room); err != nil {
			t.Fatal(err)
		}
	}
	if err := Develop(w, colonies, Industry); err != nil {
		t.Fatal(err)
	}
	return w, colonies
}

// The industry colonies are at RCL 7 and GCL 5 with every extension, tower, link, the storage,
// terminal and factory RCL 7 allows, their energy structures full and their storage stocked with energy and
// the room's mineral.
func TestDevelopIndustry(t *testing.T) {
	for _, seed := range []int64{1, 7, 42} {
		w, colonies := developed(t, "W8N3", seed)
		if len(colonies) != 2 {
			t.Fatalf("seed %d: colonies %v", seed, colonies)
		}
		for _, c := range colonies {
			checkColony(t, w, c, seed)
		}
		if w.GameTime >= int64(Industry.MaxTicks) {
			t.Errorf("seed %d: development ran to its cap of %d ticks without settling", seed, Industry.MaxTicks)
		}
	}
}

func checkColony(t *testing.T, w *engine.World, c Colony, seed int64) {
	t.Helper()
	user := w.UserByName[c.Name]
	counts, storage, mineral := surveyColony(t, w, c, seed)
	for _, st := range []string{engine.StructureExtension, engine.StructureTower, engine.StructureStorage, engine.StructureLink, engine.StructureTerminal, engine.StructureFactory} {
		if want := engine.ControllerStructures[st][Industry.RCL]; counts[st] != want {
			t.Errorf("seed %d %s: %d %s, want %d", seed, c.Room, counts[st], st, want)
		}
	}
	if counts[engine.StructureExtractor] != 1 || counts[engine.StructureRoad] == 0 {
		t.Errorf("seed %d %s: %v", seed, c.Room, counts)
	}
	if storage == nil || storage.Store[engine.ResourceEnergy] != Industry.StorageEnergy || storage.Store[mineral] != Industry.StorageMineral {
		t.Errorf("seed %d %s: storage %v, want %d energy and %d %s", seed, c.Room, storage, Industry.StorageEnergy, Industry.StorageMineral, mineral)
	}
	if level, _, _ := w.UserGCLInfoLocked(user); level != Industry.GCL {
		t.Errorf("seed %d %s: GCL %d, want %d", seed, c.Name, level, Industry.GCL)
	}
}

// A new world lays out its minerals by the launch seed, and its 5×5 rooms have all seven.
func TestNeighborhoodMapSeed(t *testing.T) {
	w := engine.NewWorld()
	EnsureNeighborhood(w, "W5N5", 4242, 2)
	if w.MapSeed != 4242 {
		t.Errorf("MapSeed %d, want 4242", w.MapSeed)
	}
	found := map[string]bool{}
	for _, name := range w.RoomNames() {
		for _, e := range w.GetRoom(name).Entities {
			if e.Type == engine.TypeMineral {
				found[e.MineralType] = true
			}
		}
	}
	if len(found) != len(engine.BaseMinerals) {
		t.Errorf("%d minerals: %v", len(found), found)
	}
	EnsureNeighborhood(w, "W8N5", 99, 1)
	if w.MapSeed != 4242 {
		t.Error("growing a world changed its map seed")
	}
}

// surveyColony counts c's room by type, checks its controller and full energy structures, and
// returns its storage and mineral.
func surveyColony(t *testing.T, w *engine.World, c Colony, seed int64) (counts map[string]int, storage *engine.Entity, mineral string) {
	t.Helper()
	user := w.UserByName[c.Name]
	counts = map[string]int{}
	for _, e := range w.GetRoom(c.Room).Entities {
		counts[e.Type]++
		switch {
		case e.Type == engine.StructureStorage:
			storage = e
		case e.Type == engine.TypeMineral:
			mineral = e.MineralType
		case e.Type == engine.StructureController && (e.User != user || e.Level != Industry.RCL):
			t.Errorf("seed %d %s: controller of %q at RCL %d", seed, c.Room, e.User, e.Level)
		case (e.Type == engine.StructureExtension || e.Type == engine.StructureSpawn || e.Type == engine.StructureTower) &&
			e.Store[engine.ResourceEnergy] != e.StoreCapacityResource[engine.ResourceEnergy]:
			t.Errorf("seed %d %s: %s %s holds %d energy", seed, c.Room, e.Type, e.ID, e.Store[engine.ResourceEnergy])
		}
	}
	return counts, storage, mineral
}
