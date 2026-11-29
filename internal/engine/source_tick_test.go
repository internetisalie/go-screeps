package engine

import "testing"

func firstSource(t *testing.T, room *Room) *Entity {
	t.Helper()
	for _, id := range room.sortedPassiveIDs() {
		if e := room.Entities[id]; e.Type == TypeSource {
			return e
		}
	}
	t.Fatal("room has no source")
	return nil
}

// sources/tick.js: capacity follows the controller every tick.
func TestSourceCapacityFollowsTheController(t *testing.T) {
	w := NewWorld()
	room := w.GenerateRoom("W2N2", 7)
	src := firstSource(t, room)
	ctrl := room.FindController()
	w.Step()
	if src.EnergyCapacity != SourceEnergyNeutralCapacity || src.Energy != SourceEnergyNeutralCapacity {
		t.Fatalf("neutral source: energy %d/%d, want %d/%d", src.Energy, src.EnergyCapacity, SourceEnergyNeutralCapacity, SourceEnergyNeutralCapacity)
	}
	ctrl.ReservationUser, ctrl.ReservationEndTime = "someone", w.GameTime+1000
	w.Step()
	if src.EnergyCapacity != SourceEnergyCapacity {
		t.Fatalf("reserved source capacity %d, want %d", src.EnergyCapacity, SourceEnergyCapacity)
	}
	// Now below capacity: as in the reference, the timer starts on the next tick's check.
	w.Step()
	if src.NextRegenerationTime == 0 {
		t.Fatal("reserved source below capacity did not start regenerating")
	}
	delete(room.Entities, ctrl.ID)
	room.passiveIDs = nil
	w.Step()
	if src.EnergyCapacity != SourceEnergyKeeperCapacity {
		t.Fatalf("controller-less source capacity %d, want %d", src.EnergyCapacity, SourceEnergyKeeperCapacity)
	}
}

// Harvest on Game.time T: ticksToRegeneration reads 299 at T+1 and the source is full at T+300.
func TestSourceRegeneratesOnTheReferenceTick(t *testing.T) {
	w, room, user, _ := setupTestRoom(t)
	src := firstSource(t, room)
	miner := addTestCreep(w, room, user, "M1", src.X+1, src.Y, []string{PartWork, PartCarry, PartMove})
	harvestedAt := w.GameTime // the Game.time the bot saw when it queued the harvest
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}); code != OK {
		t.Fatalf("harvest: %d", code)
	}
	w.Step()
	if got := src.NextRegenerationTime - w.GameTime; got != SourceEnergyRegen-1 {
		t.Fatalf("ticksToRegeneration at T+1 = %d, want %d", got, SourceEnergyRegen-1)
	}
	for w.GameTime < harvestedAt+SourceEnergyRegen-1 {
		w.Step()
		if src.Energy == src.EnergyCapacity {
			t.Fatalf("refilled early, at Game.time %d", w.GameTime)
		}
	}
	w.Step()
	if w.GameTime != harvestedAt+SourceEnergyRegen || src.Energy != src.EnergyCapacity {
		t.Fatalf("at Game.time %d energy %d/%d, want full at %d", w.GameTime, src.Energy, src.EnergyCapacity, harvestedAt+SourceEnergyRegen)
	}
}
