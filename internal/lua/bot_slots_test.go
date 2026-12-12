package lua

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// counting is a built-in script set whose bot counts its turns in Memory[key].
func counting(key string) fs.FS {
	src := `local s = require("screeps") return function() s.Memory.` + key + ` = (s.Memory.` + key + ` or 0) + 1 end`
	return fstest.MapFS{key + "/main.lua": {Data: []byte(src)}}
}

func slotsFixture(t *testing.T) (*LocalRunner, *engine.World) {
	t.Helper()
	w := engine.NewWorld()
	for i, name := range []string{"W1N1", "W2N1", "W3N1"} {
		w.GenerateRoom(name, int64(i+1))
	}
	r := NewLocalRunner(w, "W1N1")
	t.Cleanup(r.Close)
	r.SetEmbeddedScripts(ScriptMap(map[string]fs.FS{"a": counting("a"), "b": counting("b")}))
	if err := r.PlaceBot("Hive", "W1N1", BotScript{Embedded: "a"}); err != nil {
		t.Fatal(err)
	}
	return r, w
}

func memNum(r *LocalRunner, bot, key string) float64 {
	for _, vm := range r.Bots() {
		if vm.Username == bot {
			switch v := vm.ExportMemory()[key].(type) {
			case int64:
				return float64(v)
			case float64:
				return v
			}
		}
	}
	return 0
}

// Replacing a script keeps the bot's Memory and runs the new script from the next turn, and is
// recorded.
func TestReplaceBotScript(t *testing.T) {
	r, _ := slotsFixture(t)
	r.StepTick()
	if err := r.ReplaceBotScript("Hive", BotScript{Embedded: "b"}); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	if a, b := memNum(r, "Hive", "a"), memNum(r, "Hive", "b"); a != 1 || b != 1 {
		t.Fatalf("Memory a=%v b=%v; want 1 and 1 (old count kept, new script ran once)", a, b)
	}
	vm := r.Bots()[0]
	if _, st := vm.Reloads(); st == nil || st.Script != "B" || st.Err != "" {
		t.Fatalf("status after replacing: %+v", st)
	}
	if !logHas(r, "Hive", "Script replaced with B") {
		t.Error("the replacement is not in the bot's log")
	}
	if err := r.ReplaceBotScript("Nobody", BotScript{Embedded: "a"}); err == nil {
		t.Error("replaced the script of a bot the runner does not have")
	}
}

// A script that does not load leaves the old one running and its last reload as it was, and the
// failure is logged.
func TestReplaceBotScriptFails(t *testing.T) {
	r, _ := slotsFixture(t)
	if err := r.ReplaceBotScript("Hive", BotScript{Embedded: "b"}); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	vm := r.Bots()[0]
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("return function( end"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.ReplaceBotScript("Hive", BotScript{Dir: dir}); err == nil {
		t.Fatal("a broken script replaced the bot's")
	}
	if _, st := vm.Reloads(); st == nil || st.Err != "" || st.Script != "B" {
		t.Fatalf("a failed replace changed the last reload: %+v", st)
	}
	if !logHas(r, "Hive", "replace script error") {
		t.Error("the failure is not in the bot's log")
	}
	r.StepTick()
	if b := memNum(r, "Hive", "b"); b != 2 {
		t.Errorf("after a failed replace Memory.b = %v; want 2 (the old script still runs)", b)
	}
	if s := vm.Script(); s.Embedded != "b" || s.Dir != "" {
		t.Errorf("script after a failed replace: %+v", s)
	}
}

// Placing needs a free name, an unowned room with a controller and a script that loads; a
// failure places nothing. Removing a bot ends its VM and its player's hold on the world.
func TestPlaceAndRemoveBot(t *testing.T) {
	r, w := slotsFixture(t)
	for _, tc := range []struct {
		name, room string
		script     BotScript
	}{
		{"Hive", "W2N1", BotScript{Embedded: "a"}},   // name taken
		{"Other", "W1N1", BotScript{Embedded: "a"}},  // room owned
		{"Other", "W9N9", BotScript{Embedded: "a"}},  // no such room
		{"Other", "W2N1", BotScript{Embedded: "zz"}}, // no such script
		{" ", "W2N1", BotScript{Embedded: "a"}},      // no name
	} {
		if err := r.PlaceBot(tc.name, tc.room, tc.script); err == nil {
			t.Errorf("placed %q in %s with %+v", tc.name, tc.room, tc.script)
		}
	}
	if owner, _ := w.RoomOwner("W2N1"); owner != "" || len(r.Bots()) != 1 {
		t.Fatalf("a failed placement left owner %q and %d bots", owner, len(r.Bots()))
	}

	if err := r.PlaceBot("Ashford", "W2N1", BotScript{Embedded: "b"}); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	if _, owner := w.RoomOwner("W2N1"); owner != "Ashford" || memNum(r, "Ashford", "b") != 1 {
		t.Fatalf("placed bot: owner %q, Memory.b %v", owner, memNum(r, "Ashford", "b"))
	}

	if err := r.RemoveBot("Ashford"); err != nil {
		t.Fatal(err)
	}
	if owner, _ := w.RoomOwner("W2N1"); owner != "" || len(r.Bots()) != 1 {
		t.Errorf("after removing: owner %q, %d bots", owner, len(r.Bots()))
	}
	r.StepTick()
	if err := r.RemoveBot("Ashford"); err == nil {
		t.Error("removed a bot twice")
	}
}

// A save lists its bots and their scripts, and restoring a snapshot brings back the bots it was
// taken with, not the ones running now.
func TestSnapshotRestoresItsBots(t *testing.T) {
	r, _ := slotsFixture(t)
	if err := r.PlaceBot("Ashford", "W2N1", BotScript{Embedded: "b"}); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	draft, err := r.CaptureSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	sf := draft.state
	if len(sf.Bots) != 2 || sf.Bots[1] != (SavedBot{Name: "Ashford", Embedded: "b"}) {
		t.Fatalf("saved bots: %+v", sf.Bots)
	}
	if err := r.RemoveBot("Ashford"); err != nil {
		t.Fatal(err)
	}
	if err := r.ReplaceBotScript("Hive", BotScript{Embedded: "b"}); err != nil {
		t.Fatal(err)
	}

	next, err := r.PrepareRestore(&sf, "W1N1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	got := map[string]string{}
	for _, vm := range next.Bots() {
		got[vm.Username] = vm.Script().Embedded
	}
	if len(got) != 2 || got["Hive"] != "a" || got["Ashford"] != "b" {
		t.Errorf("restored bots: %v; want Hive on a and Ashford on b", got)
	}
}
