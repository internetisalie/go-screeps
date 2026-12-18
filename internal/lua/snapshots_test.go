package lua

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

func snapshotFixture(t *testing.T) (*LocalRunner, SnapshotStore, fstest.MapFS) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 42)
	r := NewLocalRunner(w, "W1N1")
	t.Cleanup(r.Close)
	files := fstest.MapFS{"main.lua": {Data: []byte(`return {loop=function(game,memory) memory.count=(memory.count or 0)+1 end}`)}}
	if err := r.AddEmbeddedBot("Alice", "W1N1", files, ""); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	return r, SnapshotStore{Dir: t.TempDir()}, files
}

func TestSnapshotRoundTrip(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	view := ViewerState{Room: "W1N1", Bookmarks: []string{"W1N1", "W2N1"}, Zoom: 2, PanX: 17, SpeedIdx: 4, Paused: true, Document: &WorldDocument{Slot: quickSlot, Name: "Quicksave", SavedTick: 3}}
	r.SetViewerState(view)
	info, err := s.Save(r, quickSlot, "Quicksave")
	if err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	sf, err := s.Load(quickSlot)
	if err != nil {
		t.Fatal(err)
	}
	next, err := r.PrepareRestore(sf, "W1N1")
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.world.GameTime != info.Tick || r.world.GameTime != info.Tick+1 || !reflect.DeepEqual(sf.Viewer, &view) {
		t.Fatal("wrong checkpoint or active runner changed")
	}
	if err := next.bots[0].DoString(`assert(require('screeps').Memory.count==1)`); err != nil {
		t.Fatal(err)
	}
	next.SetStatePath(filepath.Join(t.TempDir(), "autosave.json"), 1)
	next.StepTick()
	again, err := s.Load(quickSlot)
	if err != nil || again.World.GameTime != info.Tick {
		t.Fatalf("autosave changed quick slot: %v", err)
	}
}

func TestSnapshotFailurePreservesSessionAndSlot(t *testing.T) {
	r, s, files := snapshotFixture(t)
	a, err := s.Save(r, "", "../../display name")
	if err != nil {
		t.Fatal(err)
	}
	r.SetViewerState(ViewerState{Zoom: float32(math.NaN())})
	if _, err := s.Save(r, a.ID, "replacement"); err == nil {
		t.Fatal("invalid camera persisted")
	}
	sf, err := s.Load(a.ID)
	if err != nil || sf.Snapshot.Name != a.Name {
		t.Fatalf("original snapshot lost: %v", err)
	}
	delete(files, "main.lua")
	if _, err := r.PrepareRestore(sf, "W1N1"); err == nil {
		t.Fatal("restored with missing bot script")
	}
	r.StepTick()
	if r.world.GameTime != a.Tick+1 {
		t.Fatal("active runner stopped")
	}
}

func TestSnapshotListingAndDeletion(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	for _, name := range []string{"one", "two"} {
		if _, err := s.Save(r, "", name); err != nil {
			t.Fatal(err)
		}
	}
	items, err := s.List()
	if err != nil || len(items) != 2 || items[0].Size == 0 || items[0].Rooms != 1 {
		t.Fatalf("preview: %+v, %v", items, err)
	}
	if err := s.Delete(items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(items[0].ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted slot: %v", err)
	}
	if _, err := s.Load(items[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("../world_state"); err == nil {
		t.Fatal("display path accepted as slot ID")
	}
}

// Rename keeps the world and when it was made, and refuses an empty name.
func TestSnapshotRename(t *testing.T) {
	r, s, _ := snapshotFixture(t)
	info, err := s.Save(r, "", "before")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := s.Rename(info.ID, "  after ")
	if err != nil || renamed.Name != "after" || renamed.Tick != info.Tick || !renamed.Created.Equal(info.Created) {
		t.Fatalf("renamed %+v from %+v: %v", renamed, info, err)
	}
	items, err := s.List()
	if err != nil || len(items) != 1 || items[0].Name != "after" || items[0].ID != info.ID {
		t.Fatalf("listing after rename: %+v, %v", items, err)
	}
	if _, err := s.Rename(info.ID, " "); err == nil {
		t.Fatal("empty name accepted")
	}
	if sf, err := s.Load(info.ID); err != nil || sf.World.GameTime != info.Tick {
		t.Fatalf("world after rename: %v", err)
	}
}
