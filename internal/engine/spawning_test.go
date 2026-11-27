package engine

import (
	"testing"
)

func TestSpawningWithExtensions(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)

	// Add 2 extensions with 50 energy each (total available = 300 + 100 = 400).
	ext1 := &Entity{
		ID: "ext_1", Type: STRUCTURE_EXTENSION, Room: room.Name, X: spawn.X + 2, Y: spawn.Y,
		User: user, Hits: 1000, HitsMax: 1000, Energy: 50,
		Store:                 map[string]int{RESOURCE_ENERGY: 50},
		StoreCapacityResource: map[string]int{RESOURCE_ENERGY: 50},
	}
	ext2 := &Entity{
		ID: "ext_2", Type: STRUCTURE_EXTENSION, Room: room.Name, X: spawn.X + 3, Y: spawn.Y,
		User: user, Hits: 1000, HitsMax: 1000, Energy: 50,
		Store:                 map[string]int{RESOURCE_ENERGY: 50},
		StoreCapacityResource: map[string]int{RESOURCE_ENERGY: 50},
	}
	room.Entities[ext1.ID] = ext1
	room.Entities[ext2.ID] = ext2

	// Body costing 350 energy: 2xWORK (200) + 2xCARRY (100) + 1xMOVE (50) = 350.
	body := []string{WORK, WORK, CARRY, CARRY, MOVE}
	if code := w.QueueIntent(user, Intent{Type: IntentSpawnCreep, ActorID: spawn.ID, CreepName: "Harvester1", Body: body}); code != OK {
		t.Fatalf("spawnCreep failed: %d", code)
	}
	// Duplicate / busy checks.
	if code := w.QueueIntent(user, Intent{Type: IntentSpawnCreep, ActorID: spawn.ID, CreepName: "Harvester2", Body: []string{MOVE}}); code != ERR_BUSY {
		t.Fatalf("expected ERR_BUSY, got %d", code)
	}

	w.Step() // Starts spawning; deducts 300 from spawn + 50 from ext1.
	if spawn.SpawningInfo == nil {
		t.Fatal("expected spawn.SpawningInfo to be set")
	}
	if spawn.UsedCapacity(RESOURCE_ENERGY) != 0 || ext1.UsedCapacity(RESOURCE_ENERGY) != 0 || ext2.UsedCapacity(RESOURCE_ENERGY) != 50 {
		t.Fatalf("unexpected energy after spawn deduction: spawn=%d ext1=%d ext2=%d",
			spawn.UsedCapacity(RESOURCE_ENERGY), ext1.UsedCapacity(RESOURCE_ENERGY), ext2.UsedCapacity(RESOURCE_ENERGY))
	}

	// Verify spawning creep has Raw["spawning"] == true and spawn has Spawning map in Snapshot.
	snap := w.Snapshot(room.Name)
	foundSpawnMap, foundSpawningCreep := false, false
	for _, obj := range snap.Objects {
		if obj.ID == spawn.ID && len(obj.Spawning) > 0 {
			if _, ok := obj.Spawning["needTime"].(float64); ok {
				foundSpawnMap = true
			}
		}
		if obj.Type == TYPE_CREEP && obj.Name == "Harvester1" {
			if b, ok := obj.Raw["spawning"].(bool); ok && b {
				foundSpawningCreep = true
			}
		}
	}
	if !foundSpawnMap || !foundSpawningCreep {
		t.Fatalf("snapshot spawning metadata missing: spawnMap=%v spawningCreep=%v", foundSpawnMap, foundSpawningCreep)
	}

	// Advance 5*3 = 15 ticks for spawn completion.
	for i := 0; i < len(body)*CREEP_SPAWN_TIME; i++ {
		w.Step()
	}
	if spawn.SpawningInfo != nil {
		t.Fatal("expected spawn to finish")
	}

	var creep *Entity
	for _, e := range room.Entities {
		if e.Type == TYPE_CREEP && e.Name == "Harvester1" {
			creep = e
			break
		}
	}
	if creep == nil || creep.Spawning {
		t.Fatalf("expected live creep Harvester1, got %+v", creep)
	}
	if ChebyshevDist(spawn.X, spawn.Y, creep.X, creep.Y) != 1 {
		t.Fatalf("expected creep adjacent to spawn, got (%d,%d) vs (%d,%d)", creep.X, creep.Y, spawn.X, spawn.Y)
	}
	if creep.AgeTime != w.GameTime+CREEP_LIFE_TIME {
		t.Fatalf("expected AgeTime %d, got %d", w.GameTime+CREEP_LIFE_TIME, creep.AgeTime)
	}
}
