package engine

import (
	"slices"
	"testing"
)

// dropFixture returns a room with a creep standing on a container next to a source.
func dropFixture(t *testing.T, containerEnergy int) (*World, *Room, string, *Entity, *Entity, *Entity) {
	t.Helper()
	w, room, user, _ := setupTestRoom(t)
	var src *Entity
	for _, e := range room.Entities {
		if e.Type == TypeSource {
			src = e
			break
		}
	}
	miner := addTestCreep(w, room, user, "M1", src.X+1, src.Y, []string{PartWork, PartWork, PartMove})
	container := &Entity{
		ID: "cont_drop", Type: StructureContainer, Room: room.Name, X: miner.X, Y: miner.Y,
		Hits: 250000, HitsMax: 250000, StoreCapacity: ContainerCapacity,
		Store: map[string]int{ResourceEnergy: containerEnergy}, NextDecayTime: w.GameTime + 1000,
	}
	room.Entities[container.ID] = container
	return w, room, user, src, miner, container
}

func groundEnergyAt(room *Room, x, y int) int {
	total := 0
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == x && e.Y == y && e.ResourceType == ResourceEnergy {
			total += e.Amount
		}
	}
	return total
}

func TestHarvestOverflowFillsContainerUnderCreep(t *testing.T) {
	w, room, user, src, miner, container := dropFixture(t, 0)
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}); code != OK {
		t.Fatalf("harvest: %d", code)
	}
	w.Step()
	if got := container.UsedCapacity(ResourceEnergy); got != 4 {
		t.Fatalf("container energy = %d, want 4", got)
	}
	if got := groundEnergyAt(room, miner.X, miner.Y); got != 0 {
		t.Fatalf("ground energy = %d, want 0", got)
	}
}

func TestHarvestOverflowSpillsWhatTheContainerCannotHold(t *testing.T) {
	w, room, user, src, miner, container := dropFixture(t, ContainerCapacity-1)
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}); code != OK {
		t.Fatalf("harvest: %d", code)
	}
	w.Step()
	if got := container.UsedCapacity(ResourceEnergy); got != ContainerCapacity {
		t.Fatalf("container energy = %d, want %d", got, ContainerCapacity)
	}
	// 3 spills; the pile decays by ceil(3/1000) = 1 in the same tick.
	if got := groundEnergyAt(room, miner.X, miner.Y); got != 2 {
		t.Fatalf("ground energy = %d, want 2", got)
	}
}

func TestDropOnContainerGoesIntoIt(t *testing.T) {
	w, room, user, _, _, container := dropFixture(t, 0)
	hauler := addTestCreep(w, room, user, "H1", container.X, container.Y, []string{PartCarry, PartMove})
	hauler.AddStore(ResourceEnergy, 50)
	if code := w.QueueCreepAction(user, DropRequest{ActorID: hauler.ID, ResourceType: ResourceEnergy, Amount: 50}); code != OK {
		t.Fatalf("drop: %d", code)
	}
	w.Step()
	if got := container.UsedCapacity(ResourceEnergy); got != 50 {
		t.Fatalf("container energy = %d, want 50", got)
	}
	if got := groundEnergyAt(room, container.X, container.Y); got != 0 {
		t.Fatalf("ground energy = %d, want 0", got)
	}
}

func TestPickupIsRecordedAsAnAction(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	hauler := addTestCreep(w, room, user, "H1", 25, 25, []string{PartCarry, PartMove})
	dropResource(w, room, 26, 25, ResourceEnergy, 30)
	var pile *Entity
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == 26 && e.Y == 25 {
			pile = e
		}
	}
	if pile == nil {
		t.Fatal("no pile dropped at (26,25)")
	}
	if code := w.QueueCreepAction(user, PickupRequest{ActorID: hauler.ID, TargetID: pile.ID}); code != OK {
		t.Fatalf("pickup: %d", code)
	}
	w.Step()
	at, ok := hauler.ActionLog["pickup"]
	if !ok || at.X != 26 || at.Y != 25 {
		t.Fatalf("ActionLog = %v, want pickup at (26,25)", hauler.ActionLog)
	}
}

// A decaying tombstone drops its resources energy first, then by name, so the new piles get
// the same IDs on every run (Go map order is random per iteration).
func TestTombstoneDropOrderIsStable(t *testing.T) {
	for range 20 {
		w, room, _, spawn := setupTestRoom(t)
		x, y := spawn.X+3, spawn.Y+3
		room.Entities["tomb"] = &Entity{
			ID: "tomb", Type: TypeTombstone, Room: room.Name, X: x, Y: y, DecayTime: w.GameTime,
			Store: map[string]int{ResourceUtrium: 5, ResourceEnergy: 10, ResourceHydrogen: 7, "O": 3},
		}
		w.Step()
		byID := map[string]string{}
		var ids []string
		for id, e := range room.Entities {
			if e.Type == TypeResource && e.X == x && e.Y == y {
				byID[id] = e.ResourceType
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		var got []string
		for _, id := range ids {
			got = append(got, byID[id])
		}
		if want := []string{ResourceEnergy, ResourceHydrogen, "O", ResourceUtrium}; !slices.Equal(got, want) {
			t.Fatalf("piles in ID order %v, want %v", got, want)
		}
	}
}
