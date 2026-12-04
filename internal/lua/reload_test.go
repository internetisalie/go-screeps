package lua

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Reload reruns a directory bot's main.lua with no file changed, and records how it went: the
// tick, the file count and, when main.lua fails, the error. An embedded bot has no reload.
func TestReloadBot(t *testing.T) {
	r, w, write := reloadFixture(t)
	vm := r.Bots()[0]
	r.StepTick()
	if err := r.ReloadBot("Dir"); err != nil {
		t.Fatal(err)
	}
	_, last := vm.Reloads()
	if last == nil || !last.Forced || last.Files != 1 || last.Err != "" || last.Tick != w.GameTime {
		t.Fatalf("after Reload: %+v at tick %d", last, w.GameTime)
	}
	if !logHas(r, "Dir", "Reloaded scripts (1 files)") {
		t.Error("the reload is not in the bot's log")
	}

	write("return function( end")
	if err := r.ReloadBot("Dir"); err == nil {
		t.Fatal("a broken main.lua reloaded")
	}
	if _, last = vm.Reloads(); last == nil || last.Err == "" {
		t.Fatalf("a failed reload: %+v", last)
	}
	if !logHas(r, "Dir", "reload error") {
		t.Error("the failure is not in the bot's log")
	}
	if err := r.ReloadBot("Nobody"); err == nil {
		t.Error("reloaded a bot the runner does not have")
	}
}

// reloadFixture is a runner with a directory bot "Dir" and an embedded one, checking that
// neither has reloaded and only Dir can.
func reloadFixture(t *testing.T) (*LocalRunner, *engine.World, func(string)) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	dir := t.TempDir()
	write := func(src string) {
		if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("return function() end")
	r := NewLocalRunner(w, "W1N1")
	t.Cleanup(r.Close)
	if err := r.AddDirBot("Dir", "W1N1", dir); err != nil {
		t.Fatal(err)
	}
	if err := r.AddEmbeddedBot("Emb", "W2N1", fstest.MapFS{"main.lua": {Data: []byte("return function() end")}}, ""); err != nil {
		t.Fatal(err)
	}
	if isDir, last := r.Bots()[0].Reloads(); !isDir || last != nil {
		t.Fatalf("before a reload: dir %v, last %+v", isDir, last)
	}
	if isDir, _ := r.Bots()[1].Reloads(); isDir {
		t.Error("an embedded bot reports a directory")
	}
	return r, w, write
}

func logHas(r *LocalRunner, bot, s string) bool {
	for _, e := range r.BotLogs(bot) {
		if strings.Contains(e.Message, s) {
			return true
		}
	}
	return false
}
