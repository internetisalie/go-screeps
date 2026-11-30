package engine

import "testing"

// BenchmarkQueueIntent measures the Go-side cost of queueing one intent
// (lookup, validation, append), which internal/lua charges as chargeIntent.
func BenchmarkQueueIntent(b *testing.B) {
	w, room, user, _ := setupTestRoom(b)
	src := firstSource(&testing.T{}, room)
	miner := addTestCreep(w, room, user, "M1", src.X+1, src.Y, []string{PartWork, PartCarry, PartMove})
	b.Run("harvest", func(b *testing.B) {
		for i := range b.N {
			if i%1024 == 0 {
				w.mu.Lock()
				w.takePendingLocked()
				w.mu.Unlock()
			}
			if code := w.QueueCreepAction(user, HarvestRequest{ActorID: miner.ID, TargetID: src.ID}); code != OK {
				b.Fatalf("harvest: %d", code)
			}
		}
	})
	b.Run("move", func(b *testing.B) {
		for i := range b.N {
			if i%1024 == 0 {
				w.mu.Lock()
				w.takePendingLocked()
				w.mu.Unlock()
			}
			if code := w.QueueMove(user, MoveRequest{ActorID: miner.ID, Direction: 3}); code != OK {
				b.Fatalf("move: %d", code)
			}
		}
	})
}
