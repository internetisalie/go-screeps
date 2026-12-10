package engine

import (
	"encoding/json"
	"testing"
)

// The event feed is saved with the world: a save's events come back whole, and the
// next event is numbered after the newest of them.
func TestWorldEventsPersist(t *testing.T) {
	w := NewWorld()
	w.mu.Lock()
	for range maxWorldEvents + 5 {
		w.recordEventLocked("W1N1", "build", "built", nil)
	}
	w.recordEventLocked("W1N1", "combat", "a creep fell", &Entity{Type: TypeCreep, Name: "c1", X: 3, Y: 0, User: "u1"})
	w.mu.Unlock()
	raw, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	var st WorldState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	w2 := NewWorld()
	if err := w2.ImportState(st); err != nil {
		t.Fatal(err)
	}
	got, want := w2.RecentEvents(0), w.RecentEvents(0)
	if len(got) != maxWorldEvents || got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
		t.Fatalf("restored %d events, newest %+v; want %d, newest %+v", len(got), got[0], len(want), want[0])
	}
	w2.mu.Lock()
	w2.recordEventLocked("W1N1", "rcl", "level 2", nil)
	w2.mu.Unlock()
	if next := w2.RecentEvents(1)[0].ID; next != want[0].ID+1 {
		t.Errorf("next event %d, want %d", next, want[0].ID+1)
	}
}
