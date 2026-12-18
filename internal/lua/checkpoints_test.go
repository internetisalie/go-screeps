package lua

import (
	"errors"
	"fmt"
	"testing"

	"go-screeps/internal/engine"
)

// The player's own checkpoints and the automatic ones each keep their newest MaxCheckpoints.
func TestCheckpointLimits(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	id := NewUntitled("", 0).HistoryID()
	add := func(what string, auto bool) {
		t.Helper()
		d, err := r.CaptureSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		info, err := s.AddCheckpoint(id, d, what, auto)
		if err != nil {
			t.Fatal(err)
		}
		r.SetLineage(info.Lineage())
	}
	add("mine", false)
	for i := range MaxCheckpoints + 2 {
		r.StepTick()
		add(fmt.Sprintf("auto %d", i), true)
	}
	c, err := s.Checkpoints(id)
	if err != nil {
		t.Fatal(err)
	}
	all, err := c.List()
	if err != nil || len(all) != MaxCheckpoints+1 || s.CountCheckpoints(id) != len(all) {
		t.Fatalf("%d checkpoints, %v", len(all), err)
	}
	if all[0].Name != "auto 11" || all[len(all)-1].Name != "mine" || all[len(all)-2].Name != "auto 2" {
		t.Fatalf("kept the wrong ones: %+v", all)
	}
	if worlds, err := s.List(); err != nil || len(worlds) != 0 {
		t.Fatalf("checkpoints list as saved worlds: %+v, %v", worlds, err)
	}
}

// An automatic checkpoint is not made of a world unchanged since the one it came from, also once
// that is restored; an edit within the tick, or asking for one, makes one.
func TestCheckpointUnchanged(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	id := newSnapshotID()
	add := func(auto bool) SnapshotInfo {
		t.Helper()
		d, err := r.CaptureSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		info, err := s.AddCheckpoint(id, d, "x", auto)
		if err != nil {
			t.Fatal(err)
		}
		r.SetLineage(info.Lineage())
		return info
	}
	r.StepTick()
	first := add(false)
	c, err := s.Checkpoints(id)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := c.Load(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r, err = r.PrepareRestore(sf, "W1N1"); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got := add(true); got.ID != first.ID || s.CountCheckpoints(id) != 1 {
		t.Fatalf("an unchanged world made checkpoint %+v", got)
	}
	if err := r.RemoveBot("Alice"); err != nil {
		t.Fatal(err)
	}
	if got := add(true); got.ID == first.ID || got.Ancestors[0] != first.ID {
		t.Fatalf("an edit while paused made no checkpoint: %+v", got)
	}
	if add(false); s.CountCheckpoints(id) != 3 {
		t.Fatalf("%d checkpoints, want the player's own made of an unchanged world too", s.CountCheckpoints(id))
	}
}

// Moving a history replaces the one at its new name; dropping one leaves the others.
func TestCheckpointsMoveAndDrop(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	d, err := r.CaptureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	a, b, none := newSnapshotID(), newSnapshotID(), newSnapshotID()
	for _, id := range []string{a, a, b} {
		if _, err := s.AddCheckpoint(id, d, "x", false); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MoveCheckpoints(a, b); err != nil || s.CountCheckpoints(a) != 0 || s.CountCheckpoints(b) != 2 {
		t.Fatalf("move: %d and %d, %v", s.CountCheckpoints(a), s.CountCheckpoints(b), err)
	}
	if err := s.MoveCheckpoints(none, b); err != nil || s.CountCheckpoints(b) != 0 {
		t.Fatalf("moving an empty history left %d, %v", s.CountCheckpoints(b), err)
	}
	if _, err := s.AddCheckpoint(a, d, "x", false); err != nil {
		t.Fatal(err)
	}
	if err := s.DropCheckpoints(a); err != nil || s.CountCheckpoints(a) != 0 {
		t.Fatalf("drop: %v", err)
	}
	if _, err := s.Checkpoints("../x"); err == nil {
		t.Fatal("a path was accepted as a history")
	}
}

// Each edit hard to undo is kept as the world was before it; a failed one is not, and a tick's
// sandbox edits are kept once. The world before the first bot was added restores without it.
func TestBeforeEdit(t *testing.T) {
	r, _, files := snapshotFixture(t)
	var kept []string
	drafts := map[string]SnapshotDraft{}
	r.SetBeforeEdit(func(d SnapshotDraft, what string) { kept = append(kept, what); drafts[what] = d })
	sandbox := func(err error) {
		t.Helper()
		if got := r.SandboxDo(func(w *engine.World) error { return err }); !errors.Is(got, err) {
			t.Fatal(got)
		}
	}
	sandbox(fmt.Errorf("refused"))
	sandbox(nil)
	sandbox(nil)
	r.StepTick()
	sandbox(nil)
	script := BotScript{FS: files}
	if err := r.ReplaceBotScript("Alice", script); err != nil {
		t.Fatal(err)
	}
	if err := r.PlaceBot("Alice", "W1N1", script); err == nil {
		t.Fatal("placed a second Alice")
	}
	if err := r.RemoveBot("Alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.PlaceBot("Bob", "W1N1", script); err != nil {
		t.Fatal(err)
	}
	want := []string{"Before sandbox edits", "Before sandbox edits", "Before changing Alice's script", "Before removing Alice", "Before adding Bob"}
	if fmt.Sprint(kept) != fmt.Sprint(want) {
		t.Fatalf("kept %q, want %q", kept, want)
	}
	for what, bots := range map[string]int{"Before removing Alice": 1, "Before adding Bob": 0} {
		next, err := r.PrepareRestore(&SaveFile{World: drafts[what].state.World, Memories: drafts[what].state.Memories, Bots: drafts[what].state.Bots}, "W1N1")
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := len(next.Bots()); got != bots {
			t.Errorf("%s: restored %d bots, want %d", what, got, bots)
		}
		next.Close()
	}
}
