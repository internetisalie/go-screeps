package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A power spawn can be placed at RCL 8 only, one per room, for 100,000 energy. Built, it has
// 5,000 hits and holds 5,000 energy and 100 power, and blocks creeps and NPC paths.
func TestPowerSpawnStructure(t *testing.T) {
	w, room, owner := terminalRoom(t, 7)
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructurePowerSpawn); code != ErrRCLNotEnough {
		t.Errorf("power spawn site at RCL 7: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	room.FindController().Level = 8
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructurePowerSpawn); code != OK {
		t.Errorf("power spawn site at RCL 8: %d, want OK", code)
	}
	if _, code := w.CreateConstructionSite(owner, "W1N1", 22, 20, StructurePowerSpawn); code != ErrRCLNotEnough {
		t.Errorf("second power spawn site: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	if ConstructionCost[StructurePowerSpawn] != 100000 {
		t.Errorf("cost %d, want 100000", ConstructionCost[StructurePowerSpawn])
	}
	s := newBuiltStructure(w, room, owner, StructurePowerSpawn, 25, 25)
	room.Entities[s.ID] = s
	if s.Hits != PowerSpawnHits || s.HitsMax != PowerSpawnHits || !s.IsStructure() || s.User != owner {
		t.Fatalf("built power spawn: hits %d/%d, owner %q", s.Hits, s.HitsMax, s.User)
	}
	if s.Capacity(ResourceEnergy) != 5000 || s.Capacity(ResourcePower) != 100 || s.Capacity(ResourceUtrium) != 0 {
		t.Errorf("capacity energy %d, power %d, U %d", s.Capacity(ResourceEnergy), s.Capacity(ResourcePower), s.Capacity(ResourceUtrium))
	}
	if !s.IsObstacle(owner) || npcCostMatrix(room, "", NPCPathOpts{}).Get(25, 25) != 255 {
		t.Error("the power spawn does not block")
	}
}

// powerSpawnRoom is terminalRoom at RCL 8 with a power spawn at 20,20 holding store.
func powerSpawnRoom(t *testing.T, store map[string]int) (*World, *Room, string, *Entity) {
	t.Helper()
	w, room, owner := terminalRoom(t, 8)
	s := newBuiltStructure(w, room, owner, StructurePowerSpawn, 20, 20)
	room.Entities[s.ID] = s
	for res, n := range store {
		s.Store[res] = n
	}
	return w, room, owner, s
}

// process-power.js: processPower takes 1 power and 50 energy and adds 1 to the owner's power
// total; game/structures.js refuses another player's spawn, one past the RCL's allowance, and
// one short of either resource.
func TestProcessPower(t *testing.T) {
	w, room, owner, s := powerSpawnRoom(t, map[string]int{ResourceEnergy: 120, ResourcePower: 2})
	w.TrackOutput()
	if code := w.QueueProcessPower(w.EnsureUser("Other"), ProcessPowerRequest{SpawnID: s.ID}); code != ErrNotOwner {
		t.Errorf("another player's processPower: %d, want ERR_NOT_OWNER", code)
	}
	mustQueue(t, w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}), "processPower")
	mustQueue(t, w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}), "processPower again")
	w.Step()
	if s.Store[ResourcePower] != 1 || s.Store[ResourceEnergy] != 70 || w.UserPower[owner] != 1 {
		t.Fatalf("after one tick: power %d, energy %d, total %d; want 1, 70, 1 (one intent a tick)",
			s.Store[ResourcePower], s.Store[ResourceEnergy], w.UserPower[owner])
	}
	mustQueue(t, w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}), "processPower")
	w.Step()
	if code := w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}); code != ErrNotEnoughResources {
		t.Errorf("with 20 energy and no power: %d, want ERR_NOT_ENOUGH_RESOURCES", code)
	}
	s.Store[ResourcePower], s.Store[ResourceEnergy] = 5, 49
	if code := w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}); code != ErrNotEnoughResources {
		t.Errorf("with 49 energy: %d, want ERR_NOT_ENOUGH_RESOURCES", code)
	}
	s.Store[ResourceEnergy] = 50
	room.FindController().Level = 7
	if code := w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}); code != ErrRCLNotEnough {
		t.Errorf("at RCL 7: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	if w.UserPower[owner] != 2 || w.ColonyOutput(owner).PowerProcessed != 2 {
		t.Errorf("power total %d, PowerProcessed %d; want 2", w.UserPower[owner], w.ColonyOutput(owner).PowerProcessed)
	}
}

// A processPower whose spawn has been emptied by the time intents run does nothing.
func TestProcessPowerRechecksStore(t *testing.T) {
	w, _, owner, s := powerSpawnRoom(t, map[string]int{ResourceEnergy: 50, ResourcePower: 1})
	mustQueue(t, w.QueueProcessPower(owner, ProcessPowerRequest{SpawnID: s.ID}), "processPower")
	s.Store[ResourceEnergy] = 10
	w.Step()
	if w.UserPower[owner] != 0 || s.Store[ResourcePower] != 1 {
		t.Errorf("total %d, power %d; want 0 and 1", w.UserPower[owner], s.Store[ResourcePower])
	}
}

// game.js Game.gpl: level floor(sqrt(power/1000)), progress past 1000×level², and the power
// from that level to the next.
func TestGPLInfo(t *testing.T) {
	for _, c := range []struct{ power, level, progress, total int }{
		{0, 0, 0, 1000},
		{999, 0, 999, 1000},
		{1000, 1, 0, 3000},
		{3999, 1, 2999, 3000},
		{4000, 2, 0, 5000},
		{10000, 3, 1000, 7000},
		{-5, 0, 0, 1000},
	} {
		l, p, tot := GPLInfo(c.power)
		if l != c.level || p != c.progress || tot != c.total {
			t.Errorf("GPLInfo(%d) = %d, %d, %d; want %d, %d, %d", c.power, l, p, tot, c.level, c.progress, c.total)
		}
	}
}

// A db.json power spawn imports with its store and capacities, a user's power total with them,
// and all survive a save and load.
func TestPowerSpawnImportRoundTrip(t *testing.T) {
	db := `{"collections": [
		{"name": "users", "data": [{"_id": "u1", "username": "Ada", "power": 4321}]},
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + strings.Repeat("0", RoomSize*RoomSize) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 8, "user": "u1"},
			{"_id": "ps1", "room": "W9N7", "type": "powerSpawn", "x": 20, "y": 20, "user": "u1",
			 "store": {"energy": 3000, "power": 40}}
		]}
	]}`
	path := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(path, []byte(db), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorld()
	if err := w.ImportFullDBJSON(path); err != nil {
		t.Fatal(err)
	}
	check := func(stage string, w *World) {
		t.Helper()
		s := w.GetRoom("W9N7").Entities["ps1"]
		if s == nil || s.Type != StructurePowerSpawn || s.HitsMax != PowerSpawnHits || s.Store[ResourcePower] != 40 ||
			s.Store[ResourceEnergy] != 3000 || s.Capacity(ResourcePower) != 100 || s.Capacity(ResourceEnergy) != 5000 {
			t.Fatalf("%s: power spawn %+v", stage, s)
		}
		if level, _, _ := w.UserGPLInfoLocked("u1"); w.UserPower["u1"] != 4321 || level != 2 {
			t.Errorf("%s: power %d, GPL %d; want 4321, 2", stage, w.UserPower["u1"], level)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}
