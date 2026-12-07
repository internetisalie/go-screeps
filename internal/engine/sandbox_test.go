package engine

import (
	"errors"
	"testing"
)

// Fill tops a creep's energy up to its CARRY capacity and Empty takes it all.
func TestSandboxEnergy(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	c := addTestCreep(w, room, user, "H1", 10, 10, []string{PartCarry, PartCarry, PartMove})
	if err := w.SandboxEnergy(c.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := c.UsedCapacity(ResourceEnergy); got != 2*CarryCapacity {
		t.Fatalf("filled: %d energy, want %d", got, 2*CarryCapacity)
	}
	if err := w.SandboxEnergy(c.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := c.UsedCapacity(ResourceEnergy); got != 0 {
		t.Fatalf("emptied: %d energy", got)
	}
}

// Setting hits takes them off the front parts first, and cargo past the CARRY
// capacity left drops on the creep's tile; a creep is never set below 1 hit.
func TestSandboxHits(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	c := addTestCreep(w, room, user, "H1", 10, 10, []string{PartCarry, PartCarry, PartMove, PartMove})
	c.Store = map[string]int{ResourceEnergy: 2 * CarryCapacity}
	if err := w.SandboxHits(c.ID, 25); err != nil {
		t.Fatal(err)
	}
	if c.Hits != 100 || c.Body[0].Hits != 0 || c.Body[1].Hits != 0 || c.Body[3].Hits != 100 {
		t.Fatalf("25%%: %d hits, body %+v", c.Hits, c.Body)
	}
	if c.UsedCapacity(ResourceEnergy) != 0 || groundEnergyAt(room, 10, 10) != 2*CarryCapacity {
		t.Errorf("cargo kept %d, dropped %d", c.UsedCapacity(ResourceEnergy), groundEnergyAt(room, 10, 10))
	}
	if err := w.SandboxHits(c.ID, 0); err != nil || c.Hits != 1 {
		t.Errorf("0%%: %d hits, %v", c.Hits, err)
	}
	if err := w.SandboxHits(c.ID, 100); err != nil || c.Hits != c.HitsMax || c.Body[0].Hits != 100 {
		t.Errorf("healed: %d hits, body %+v, %v", c.Hits, c.Body, err)
	}
}

// Killing a creep leaves a tombstone where it stood and records the death.
func TestSandboxKill(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	c := addTestCreep(w, room, user, "H1", 10, 10, []string{PartCarry, PartMove})
	if err := w.SandboxKill(c.ID); err != nil {
		t.Fatal(err)
	}
	if room.Entities[c.ID] != nil {
		t.Fatal("creep still there")
	}
	var tomb bool
	for _, e := range room.Entities {
		tomb = tomb || (e.Type == TypeTombstone && e.X == 10 && e.Y == 10)
	}
	if !tomb {
		t.Error("no tombstone")
	}
	if ev := w.RecentEvents(1); len(ev) != 1 || ev[0].Kind != "combat" {
		t.Errorf("events %+v", ev)
	}
	if err := w.SandboxKill(c.ID); !errors.Is(err, ErrNoSuchCreep) {
		t.Errorf("killing it again: %v", err)
	}
}
