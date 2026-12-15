package lua

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

var (
	noScript  = fstest.MapFS{}
	idleBotFS = fstest.MapFS{"main.lua": {Data: []byte("return function() end")}}
)

// roomState is what registering a bot may change in W9N7: its controller, sources, spawns and
// the bots running.
func roomState(r *LocalRunner) string {
	w := r.World()
	w.RLock()
	defer w.RUnlock()
	rm := w.Rooms["W9N7"]
	s := ""
	if c := rm.FindController(); c != nil {
		s += fmt.Sprintf("ctrl %s L%d p%d safe%d; ", c.User, c.Level, c.Progress, c.SafeMode)
	}
	spawns, energy := 0, 0
	for _, e := range rm.Entities {
		switch e.Type {
		case engine.StructureSpawn:
			spawns++
		case engine.TypeSource:
			energy += e.Energy
		}
	}
	s += fmt.Sprintf("spawns %d, source energy %d, bots", spawns, energy)
	for _, vm := range r.Bots() {
		s += " " + vm.Username
	}
	return s
}

func lifecycleFixture(t *testing.T) *LocalRunner {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W9N7", 42)
	r := NewLocalRunner(w, "W9N7")
	t.Cleanup(r.Close)
	return r
}

// A bot whose script does not load places nothing, from a built-in set or a directory, on a new
// room or a fallback from attaching; a retry then makes one spawn and one bot.
func TestAddBotRefusedLeavesTheRoom(t *testing.T) {
	r := lifecycleFixture(t)
	r.World().Rooms["W9N7"].Entities["src-drained"] = &engine.Entity{ID: "src-drained", Type: engine.TypeSource, Room: "W9N7", X: 2, Y: 2, Energy: 100}
	before := roomState(r)
	missing := filepath.Join(t.TempDir(), "gone")
	for name, add := range map[string]func() error{
		"AddEmbeddedBot":    func() error { return r.AddEmbeddedBot("A", "W9N7", noScript, "") },
		"AddDirBot":         func() error { return r.AddDirBot("A", "W9N7", missing) },
		"AttachEmbeddedBot": func() error { return r.AttachEmbeddedBot("A", "W9N7", noScript, "") },
		"AttachDirBot":      func() error { return r.AttachDirBot("A", "W9N7", missing) },
		"PlaceBot":          func() error { return r.PlaceBot("A", "W9N7", BotScript{FS: noScript}) },
		"no such room":      func() error { return r.AddEmbeddedBot("A", "W1N1", idleBotFS, "") },
	} {
		if err := add(); err == nil {
			t.Fatalf("%s: no error", name)
		}
		if got := roomState(r); got != before {
			t.Fatalf("%s changed the room:\n got %s\nwant %s", name, got, before)
		}
	}
	if err := r.AddEmbeddedBot("A", "W9N7", idleBotFS, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.AddEmbeddedBot("A", "W9N7", idleBotFS, ""); !errors.Is(err, ErrBotExists) {
		t.Fatalf("second registration: %v, want ErrBotExists", err)
	}
	if got := roomState(r); !strings.Contains(got, "spawns 1,") || !strings.HasSuffix(got, "bots A") {
		t.Fatalf("after retry: %s", got)
	}
}

// Another player's room is refused, by attaching or adding, and its colony kept; its own player
// attaches to it without placing anything.
func TestAttachBotRefusesAnotherPlayersRoom(t *testing.T) {
	r := lifecycleFixture(t)
	if err := r.AddEmbeddedBot("A", "W9N7", idleBotFS, ""); err != nil {
		t.Fatal(err)
	}
	ctrl := r.World().Rooms["W9N7"].FindController()
	ctrl.Level, ctrl.Progress = 4, 1234
	before := roomState(r)
	if err := r.AttachEmbeddedBot("B", "W9N7", idleBotFS, ""); err == nil {
		t.Fatal("B attached in A's room")
	}
	if err := r.AddDirBot("B", "W9N7", t.TempDir()); err == nil {
		t.Fatal("B added in A's room")
	}
	if got := roomState(r); got != before {
		t.Fatalf("refusal changed the room:\n got %s\nwant %s", got, before)
	}

	r2 := NewLocalRunner(r.World(), "W9N7")
	t.Cleanup(r2.Close)
	if err := r2.AttachEmbeddedBot("A", "W9N7", idleBotFS, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := roomState(r2), before[:len(before)-len("A")]+"A"; got != want {
		t.Fatalf("attaching its own player changed the room:\n got %s\nwant %s", got, want)
	}
}

// A room with no clear tile for a spawn is refused before its controller or sources change.
func TestSpawnBotBlockedRoomUnchanged(t *testing.T) {
	r := lifecycleFixture(t)
	rm := r.World().Rooms["W9N7"]
	for i := range rm.Terrain {
		rm.Terrain[i] = 1
	}
	before := roomState(r)
	if err := r.AddEmbeddedBot("A", "W9N7", idleBotFS, ""); err == nil {
		t.Fatal("placed in a room of wall")
	}
	if got := roomState(r); got != before {
		t.Fatalf("blocked room changed:\n got %s\nwant %s", got, before)
	}
}

// savedWorld is a save of two bots, A and B, each with Memory and a bucket, B's script in dir.
func savedWorld(t *testing.T, dir string) (*engine.World, *SaveFile) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W9N7", 42)
	w.GenerateRoom("W8N7", 43)
	r := NewLocalRunner(w, "W9N7")
	defer r.Close()
	writeMain(t, dir)
	if err := r.AddDirBot("A", "W9N7", dir); err != nil {
		t.Fatal(err)
	}
	if err := r.AddEmbeddedBot("B", "W8N7", idleBotFS, ""); err != nil {
		t.Fatal(err)
	}
	for i, vm := range r.Bots() {
		vm.ImportMemory(map[string]any{"foo": int64(i + 1)})
		vm.Bucket = float64(100 * (i + 1))
	}
	r.stepMu.Lock()
	sf := r.captureStateLocked()
	r.stepMu.Unlock()
	return w, &sf
}

func writeMain(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("return function() end"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// restart opens sf on a new runner as the viewer does: each saved bot attached, then their
// saved state applied, autosaving every tick to path.
func restart(t *testing.T, w *engine.World, sf *SaveFile, path string) *LocalRunner {
	t.Helper()
	r := NewLocalRunner(w, "W9N7")
	r.SetEmbeddedScripts(ScriptMap(map[string]fs.FS{"": idleBotFS}))
	for _, b := range sf.Bots {
		_ = r.AttachBot(b.Name, BotScript{Dir: b.Dir, Embedded: b.Embedded})
	}
	r.ApplySavedBots(sf)
	r.SetStatePath(path, 1)
	return r
}

func savedSummary(t *testing.T, path string) string {
	t.Helper()
	sf, err := LoadSaveFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := ""
	for _, b := range sf.Bots {
		s += fmt.Sprintf("%s(%s) mem %v; ", b.Name, b.Dir+b.Embedded, sf.Memories[b.Name]["foo"])
	}
	if b, ok := sf.Buckets["A"]; !ok || b != 100 {
		s += fmt.Sprintf("A's bucket %v (saved %v)", b, ok)
	}
	return s
}

// A saved bot whose script is missing when the save is opened keeps its place, script, Memory and
// bucket through autosaves and closing, whether it is the only bot that fails or one of several,
// and picks them up when its script is back.
func TestMissingSavedBotKeepsItsState(t *testing.T) {
	for _, alone := range []bool{true, false} {
		t.Run(fmt.Sprintf("alone=%v", alone), func(t *testing.T) {
			dir := t.TempDir()
			w, sf := savedWorld(t, dir)
			if alone {
				sf.Bots = sf.Bots[:1]
				delete(sf.Memories, "B")
				delete(sf.Buckets, "B")
			}
			path := filepath.Join(t.TempDir(), "state.json")
			if err := os.Remove(filepath.Join(dir, "main.lua")); err != nil {
				t.Fatal(err)
			}
			r := restart(t, w, sf, path)
			if got := r.HeldBots(); len(got) != 1 || got[0] != "A" {
				t.Fatalf("held %v, want [A]", got)
			}
			r.StepTick()
			afterTick := savedSummary(t, path)
			r.Close()
			afterClose := savedSummary(t, path)
			before := fmt.Sprintf("A(%s) mem 1; ", dir)
			if !alone {
				before += "B() mem 2; "
			}
			if afterTick != before || afterClose != before {
				t.Fatalf("saved state lost:\n after a tick %s\n after close  %s\n want         %s", afterTick, afterClose, before)
			}

			writeMain(t, dir)
			saved, err := LoadSaveFile(path)
			if err != nil {
				t.Fatal(err)
			}
			r = restart(t, w, saved, filepath.Join(t.TempDir(), "state.json"))
			defer r.Close()
			if got := r.HeldBots(); len(got) != 0 {
				t.Fatalf("still held %v after the script is back", got)
			}
			if got := memNum(r, "A", "foo"); got != 1 {
				t.Fatalf("A's Memory foo = %v after recovery, want 1", got)
			}
			if b := r.Bots()[0]; b.Username != "A" || b.Bucket != 100 {
				t.Fatalf("first bot %s bucket %v, want A with 100", b.Username, b.Bucket)
			}
		})
	}
}

// A bot registered under a held name takes up its held Memory and bucket.
func TestRegisteringAHeldBotTakesItsState(t *testing.T) {
	dir := t.TempDir()
	w, sf := savedWorld(t, dir)
	if err := os.Remove(filepath.Join(dir, "main.lua")); err != nil {
		t.Fatal(err)
	}
	r := restart(t, w, sf, filepath.Join(t.TempDir(), "state.json"))
	defer r.Close()
	if err := r.AttachBot("A", BotScript{FS: idleBotFS}); err != nil {
		t.Fatal(err)
	}
	if got := r.HeldBots(); len(got) != 0 {
		t.Fatalf("still held %v", got)
	}
	if got := memNum(r, "A", "foo"); got != 1 {
		t.Fatalf("A's Memory foo = %v, want 1", got)
	}
}

// A save from before bots could change lists no bots; the Memory of one that does not start is
// kept all the same.
func TestOldSaveKeepsMemoryOfABotThatDidNotStart(t *testing.T) {
	w, sf := savedWorld(t, t.TempDir())
	sf.Bots = nil
	path := filepath.Join(t.TempDir(), "state.json")
	r := restart(t, w, sf, path)
	r.Close()
	saved, err := LoadSaveFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Memories["A"]["foo"]; fmt.Sprint(got) != "1" {
		t.Fatalf("A's Memory foo = %v after closing, want 1", got)
	}
	if len(saved.Bots) != 0 {
		t.Fatalf("bots %v written for a save that listed none", saved.Bots)
	}
}
