package engine

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"go-screeps/internal/screeps"
)

func queueTestWorld(t *testing.T, users int) (*World, []string, [][]string) {
	t.Helper()
	w := NewWorld()
	w.GenerateRoom("W1N1", 1)
	room := w.Rooms["W1N1"]
	ids := make([]string, users)
	creeps := make([][]string, users)
	for u := range users {
		ids[u] = w.EnsureUser(fmt.Sprintf("user%d", u))
		for c := range 20 {
			id := fmt.Sprintf("u%dc%d", u, c)
			room.Entities[id] = &Entity{
				ID: id, Type: TypeCreep, Room: "W1N1", X: 5 + c, Y: 5 + 2*u, User: ids[u],
				Body: []BodyPart{{Type: PartMove, Hits: 100}, {Type: PartCarry, Hits: 100}}, Store: map[string]int{},
			}
			creeps[u] = append(creeps[u], id)
		}
	}
	return w, ids, creeps
}

// A bot queuing an intent must not wait for another bot that is reading the
// world: queuers share the read lock and serialize only on the queue.
func TestQueueIntentWhileWorldIsRead(t *testing.T) {
	w, ids, creeps := queueTestWorld(t, 1)
	w.RLock() // another bot mid-turn
	defer w.RUnlock()

	done := make(chan int, 1)
	go func() { done <- w.QueueMove(ids[0], MoveRequest{ActorID: creeps[0][0], Direction: Right}) }()
	select {
	case code := <-done:
		if code != OK {
			t.Fatalf("QueueMove = %d, want OK", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("QueueMove blocked behind a reader of the world")
	}
}

// Concurrent bots queue every kind of intent at once; run with -race. Every
// accepted intent reaches the queue, and per-user checks against the queue
// (duplicate spawn names) still hold.
func TestConcurrentIntentQueueing(t *testing.T) {
	const users = 4
	w, ids, creeps := queueTestWorld(t, users)
	var wg sync.WaitGroup
	accepted := make([]int, users)
	for u := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, id := range creeps[u] {
				w.RLock() // what a bot turn does between intents
				_ = len(w.Rooms["W1N1"].Entities)
				w.RUnlock()
				if w.QueueMove(ids[u], MoveRequest{ActorID: id, Direction: Bottom}) == OK {
					accepted[u]++
				}
				if w.QueueCreepAction(ids[u], SayRequest{ActorID: id, Message: "hi"}) == OK {
					accepted[u]++
				}
				w.AddVisual("W1N1", screeps.VisualOp{})
			}
		}()
	}
	wg.Wait()

	w.pendingMu.Lock()
	moves, creepActs := 0, 0
	for _, p := range w.pending {
		moves += len(p.moves)
		creepActs += len(p.creeps)
	}
	w.pendingMu.Unlock()
	total := 0
	for _, n := range accepted {
		total += n
	}
	if moves+creepActs != total || moves != users*20 {
		t.Fatalf("queued %d moves and %d actions, accepted %d", moves, creepActs, total)
	}
	if n := len(w.Rooms["W1N1"].pendingVisuals); n != users*20 {
		t.Fatalf("pending visuals = %d, want %d", n, users*20)
	}
}

// Step takes the users' intents one user at a time, users sorted by ID with the first one
// rotating each tick, and each user's intents in the order they were issued, whatever order
// the bots queued them in.
func TestTakePendingOrdersByUserAndRotates(t *testing.T) {
	w := NewWorld()
	queue := func() {
		for _, q := range []struct{ user, actor string }{
			{"u2", "c"}, {"u1", "b"}, {"u3", "e"}, {"u2", "d"}, {"u1", "a"},
		} {
			p := w.pendingForLocked(q.user)
			p.moves = append(p.moves, MoveRequest{ActorID: q.actor})
		}
	}
	for tick, want := range []string{"bacde", "cdeba", "ebacd", "bacde"} {
		w.GameTime = int64(tick)
		queue()
		got := ""
		for _, m := range w.takePendingLocked().moves {
			got += m.ActorID
		}
		if got != want {
			t.Errorf("tick %d: moves %q, want %q", tick, got, want)
		}
		if w.pending != nil {
			t.Fatalf("tick %d: queue not drained", tick)
		}
	}
}
