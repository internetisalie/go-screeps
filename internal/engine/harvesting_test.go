package engine

import (
	"testing"
)

func TestHarvestBuildUpgradeAndActions(t *testing.T) {
	w, room, user, spawn := setupTestRoom(t)

	// Find a source and controller.
	var src, ctrl *Entity
	for _, e := range room.Entities {
		if e.Type == TypeSource && src == nil {
			src = e
		}
		if e.Type == StructureController {
			ctrl = e
		}
	}

	// Place harvester adjacent to source.
	h := addTestCreep(w, room, user, "H1", src.X+1, src.Y, []string{PartWork, PartWork, PartCarry, PartMove})
	if code := w.QueueIntent(user, Intent{Type: IntentHarvest, ActorID: h.ID, TargetID: src.ID}); code != OK {
		t.Fatalf("harvest failed: %d", code)
	}
	w.Step()
	if h.UsedCapacity(ResourceEnergy) != 4 || src.Energy != SourceEnergyCapacity-4 {
		t.Fatalf("unexpected harvest result: creep=%d source=%d", h.UsedCapacity(ResourceEnergy), src.Energy)
	}
	if _, ok := h.ActionLog["harvest"]; !ok {
		t.Fatal("expected harvest in ActionLog")
	}

	// Test drop & pickup.
	checkResourceDropAndPickup(t, w, user, h, room)

	// Test transfer & withdraw with spawn.
	h.X, h.Y = spawn.X+1, spawn.Y
	spawn.SubStore(ResourceEnergy, 100)
	checkCreepStoreTransfers(t, w, user, h, spawn)

	// Test CreateConstructionSite + build completion (road costs 300).
	builder := checkRoadConstruction(t, w, user, room, spawn)

	// Test repair on the road.
	var road *Entity
	checkRoadRepair(t, room, spawn, road, builder, w, user)

	// Test upgradeController RCL 1 -> RCL 2 (requires 200 energy).
	upgrader := addTestCreep(w, room, user, "U1", ctrl.X+1, ctrl.Y, []string{
		PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork,
		PartCarry, PartCarry, PartCarry, PartCarry, PartMove,
	})
	upgrader.AddStore(ResourceEnergy, 200)
	for i := 0; i < 20; i++ {
		if c := w.QueueIntent(user, Intent{Type: IntentUpgradeController, ActorID: upgrader.ID, TargetID: ctrl.ID}); c != OK {
			t.Fatalf("upgrade tick %d failed: %d", i, c)
		}
		w.Step()
	}
	if ctrl.Level != 2 || ctrl.ProgressTotal != ControllerLevels[2] {
		t.Fatalf("expected controller RCL 2, got level=%d progressTotal=%d", ctrl.Level, ctrl.ProgressTotal)
	}

	// Now extension construction site is allowed at RCL 2!
	if _, extCode := w.CreateConstructionSite(user, room.Name, spawn.X+3, spawn.Y, StructureExtension); extCode != OK {
		t.Fatalf("expected OK for extension at RCL 2, got %d", extCode)
	}
}

func checkResourceDropAndPickup(t *testing.T, w *World, user string, h *Entity, room *Room) {
	if code := w.QueueIntent(user, Intent{Type: IntentDrop, ActorID: h.ID, ResourceType: ResourceEnergy, Amount: 4}); code != OK {
		t.Fatalf("drop failed: %d", code)
	}
	w.Step()
	var resEnt *Entity
	for _, e := range room.Entities {
		if e.Type == TypeResource {
			resEnt = e
			break
		}
	}
	if resEnt == nil || resEnt.Amount < 3 {
		t.Fatalf("expected dropped resource, got %+v", resEnt)
	}
	if code := w.QueueIntent(user, Intent{Type: IntentPickup, ActorID: h.ID, TargetID: resEnt.ID}); code != OK {
		t.Fatalf("pickup failed: %d", code)
	}
	w.Step()
	if h.UsedCapacity(ResourceEnergy) == 0 {
		t.Fatal("expected creep to pick up energy")
	}
}

func checkCreepStoreTransfers(t *testing.T, w *World, user string, h *Entity, spawn *Entity) {
	if code := w.QueueIntent(user, Intent{Type: IntentTransfer, ActorID: h.ID, TargetID: spawn.ID, ResourceType: ResourceEnergy}); code != OK {
		t.Fatalf("transfer failed: %d", code)
	}
	w.Step()
	if h.UsedCapacity(ResourceEnergy) != 0 {
		t.Fatal("expected creep energy transferred to spawn")
	}
	if code := w.QueueIntent(user, Intent{Type: IntentWithdraw, ActorID: h.ID, TargetID: spawn.ID, ResourceType: ResourceEnergy, Amount: 50}); code != OK {
		t.Fatalf("withdraw failed: %d", code)
	}
	w.Step()
	if h.UsedCapacity(ResourceEnergy) != 50 {
		t.Fatalf("expected 50 energy withdrawn, got %d", h.UsedCapacity(ResourceEnergy))
	}
}

func checkRoadConstruction(t *testing.T, w *World, user string, room *Room, spawn *Entity) *Entity {
	siteID, code := w.CreateConstructionSite(user, room.Name, spawn.X+2, spawn.Y, StructureRoad)
	if code != OK || siteID == "" {
		t.Fatalf("CreateConstructionSite failed: %d", code)
	}
	// Attempt to build an extension at RCL 1 should fail with ErrRCLNotEnough.
	if _, extCode := w.CreateConstructionSite(user, room.Name, spawn.X+3, spawn.Y, StructureExtension); extCode != ErrRCLNotEnough {
		t.Fatalf("expected ERR_RCL_NOT_ENOUGH for extension at RCL 1, got %d", extCode)
	}

	builder := addTestCreep(w, room, user, "B1", spawn.X+2, spawn.Y+1, []string{
		PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork, PartWork,
		PartCarry, PartCarry, PartCarry, PartCarry, PartCarry, PartCarry, PartMove,
	})
	builder.AddStore(ResourceEnergy, 300)
	for i := 0; i < 6; i++ {
		if c := w.QueueIntent(user, Intent{Type: IntentBuild, ActorID: builder.ID, TargetID: siteID}); c != OK {
			t.Fatalf("build tick %d failed: %d", i, c)
		}
		w.Step()
	}
	if _, stillSite := room.Entities[siteID]; stillSite {
		t.Fatal("expected construction site to complete and be removed")
	}
	if !room.HasRoad(spawn.X+2, spawn.Y) {
		t.Fatal("expected completed road at construction site tile")
	}
	return builder
}

func checkRoadRepair(t *testing.T, room *Room, spawn *Entity, road *Entity, builder *Entity, w *World, user string) {
	for _, e := range room.Entities {
		if e.Type == StructureRoad && e.X == spawn.X+2 && e.Y == spawn.Y {
			road = e
			break
		}
	}
	road.Hits = 4000
	builder.AddStore(ResourceEnergy, 50)
	if c := w.QueueIntent(user, Intent{Type: IntentRepair, ActorID: builder.ID, TargetID: road.ID}); c != OK {
		t.Fatalf("repair failed: %d", c)
	}
	w.Step()
	if road.Hits != 5000 {
		t.Fatalf("expected road repaired to 5000, got %d", road.Hits)
	}
}
