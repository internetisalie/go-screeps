package ui

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/semantics"
)

func idleScripts() map[string]fs.FS {
	idle := []byte("return function() end")
	return map[string]fs.FS{
		"starter": fstest.MapFS{"starter/main.lua": {Data: idle}},
		"raider":  fstest.MapFS{"raider/main.lua": {Data: idle}},
	}
}

func scriptDir(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// botsRail is a workbench with Hivemind and Ashford on the built-in starter set, and W3N1 free.
type botsRail struct {
	t      *testing.T
	w      *engine.World
	runner *lua.LocalRunner
	m      *workbenchModel
	tt     *gowakutest.Tester
}

func newBotsRail(t *testing.T) *botsRail {
	t.Helper()
	w := engine.NewWorld()
	for i, name := range []string{"W1N1", "W2N1", "W3N1"} {
		w.GenerateRoom(name, int64(i+1))
	}
	runner := lua.NewLocalRunner(w, "W1N1")
	t.Cleanup(runner.Close)
	runner.SetEmbeddedScripts(lua.ScriptMap(idleScripts()))
	for _, b := range [][2]string{{"Hivemind", "W1N1"}, {"Ashford", "W2N1"}} {
		if err := runner.PlaceBot(b[0], b[1], lua.BotScript{Embedded: "starter"}); err != nil {
			t.Fatal(err)
		}
	}
	runner.StepTick()
	r := &botsRail{t: t, w: w, runner: runner, m: &workbenchModel{recent: recentDirs{filepath.Join(t.TempDir(), "recent.json")}}}
	opts := gowakutest.Options{Fonts: testFonts, Width: 1200, Height: 700, Theme: viewerTheme(), Dark: true}
	r.tt = gowakutest.New(t, workbenchPane{model: r.m, runner: runner, page: profilerPage}, opts)
	return r
}

func (r *botsRail) disabled(label string) bool {
	n, ok := r.tt.Find(label)
	return ok && n.State&semantics.Disabled != 0
}

func (r *botsRail) shows(label string) bool { _, ok := r.tt.Find(label); return ok }

// wait waits for done, then lets a closing dialog finish closing.
func (r *botsRail) wait(done func() bool) {
	r.tt.WaitUntil(done, 5*time.Second)
	r.tt.Settle()
}

// closed fails unless the dialog titled title has gone.
func (r *botsRail) closed(title string) {
	r.t.Helper()
	if r.shows(title) {
		r.t.Errorf("%s still open:\n%s", title, r.tt.Dump())
	}
}

// hive is what Hivemind, the first card, runs.
func (r *botsRail) hive() lua.BotScript {
	for _, vm := range r.runner.Bots() {
		if vm.Username == "Hivemind" {
			return vm.Script()
		}
	}
	return lua.BotScript{}
}

// The pencil opens Change Script for its bot, without picking it; Apply swaps the script and
// closes, and the card says the script changed.
func TestChangeScriptDialog(t *testing.T) {
	r := newBotsRail(t)
	r.tt.Tap("Change script")
	if r.m.bot != "" || !r.shows("Change Script") || !r.shows("· home room W1N1") {
		t.Fatalf("dialog:\n%s", r.tt.Dump())
	}
	if !r.disabled("Apply") {
		t.Error("Apply is enabled with the running script picked")
	}
	r.tt.Tap("Raider")
	r.tt.Tap("Apply")
	r.wait(func() bool { return r.m.bot == "Hivemind" })
	if r.hive().Embedded != "raider" {
		t.Errorf("Hivemind runs %+v", r.hive())
	}
	r.closed("Change Script")
}

// A folder comes from the system chooser; one without main.lua, or whose script does not load,
// is refused in the dialog and the old script runs on. A folder that is used joins the list.
func TestChangeScriptFolder(t *testing.T) {
	r := newBotsRail(t)
	r.tt.Tap("Change script")
	r.tt.Tap("Choose folder")
	empty := t.TempDir()
	r.tt.FileDialog().Choose(empty)
	r.tt.Tap("Apply")
	if !r.shows("No main.lua in "+empty+".") || r.hive().Embedded != "starter" {
		t.Fatalf("an empty folder:\n%s", r.tt.Dump())
	}

	r.tt.Tap("Choose folder")
	r.tt.FileDialog().Choose(scriptDir(t, "return function( end"))
	r.tt.Tap("Apply")
	r.wait(func() bool {
		_, ok := r.tt.FindFunc(func(n *gowakutest.Node) bool { return strings.HasPrefix(n.Label, "Compile main.lua:") })
		return ok
	})
	if !r.shows("Change Script") || r.hive().Embedded != "starter" {
		t.Fatalf("a broken script:\n%s", r.tt.Dump())
	}

	good := scriptDir(t, "return function() end")
	r.tt.Tap("Choose folder")
	r.tt.FileDialog().Choose(good)
	r.tt.Tap("Apply")
	r.wait(func() bool { return r.m.bot == "Hivemind" })
	if r.hive().Dir != good {
		t.Errorf("Hivemind runs %+v", r.hive())
	}
	r.closed("Change Script")
	if got := r.m.recent.list(); len(got) != 1 || got[0].Path != good {
		t.Errorf("recent folders: %+v", got)
	}
	if !r.shows("Script changed at tick " + groupDigits(float64(r.w.GameTime))) {
		t.Errorf("card after the change:\n%s", r.tt.Dump())
	}
}

// The trash can asks first; Cancel keeps the bot, and Remove takes it and its hold on its room.
func TestRemoveBotConfirm(t *testing.T) {
	r := newBotsRail(t)
	r.tt.Tap("Remove bot")
	if !r.shows("Remove Hivemind?") {
		t.Fatalf("no confirmation:\n%s", r.tt.Dump())
	}
	r.tt.Tap("Cancel")
	if r.shows("Remove Hivemind?") || len(r.runner.Bots()) != 2 {
		t.Fatalf("Cancel:\n%s", r.tt.Dump())
	}
	r.tt.Tap("Remove bot")
	r.tt.Tap("Remove")
	r.wait(func() bool { return r.m.removing == "" && len(r.runner.Bots()) == 1 })
	r.closed("Hivemind")
	if owner, _ := r.w.RoomOwner("W1N1"); owner != "" {
		t.Errorf("W1N1 still owned by %q", owner)
	}
}

// The confirmation opens with Cancel holding the keyboard: Enter or Space right away keeps the bot.
func TestRemoveBotConfirmFocus(t *testing.T) {
	r := newBotsRail(t)
	for _, k := range []input.KeyCode{input.KeyEnter, input.KeySpace} {
		r.tt.Tap("Remove bot")
		r.tt.Settle()
		cancel, _ := r.tt.Find("Cancel")
		remove, _ := r.tt.Find("Remove")
		if cancel.State&semantics.Focused == 0 || remove.State&semantics.Focused != 0 {
			t.Fatalf("focus not on Cancel:\n%s", r.tt.Dump())
		}
		r.tt.Key(k, 0)
		r.tt.Settle()
		r.closed("Remove Hivemind?")
		if len(r.runner.Bots()) != 2 || r.m.removing != "" {
			t.Fatalf("%v removed the bot", k)
		}
	}
}

// + adds a bot under a free player name of its own, in a free room.
func TestAddBotDialog(t *testing.T) {
	r := newBotsRail(t)
	r.tt.Tap("Add bot")
	n, ok := r.tt.Find("Name")
	if !r.shows("Add Bot") || !ok || n.Value != "Kestrel" {
		t.Fatalf("dialog (name %+v):\n%s", n, r.tt.Dump())
	}
	if !r.disabled("Add") {
		t.Error("Add is enabled with no script picked")
	}
	r.tt.Tap("Raider")

	// The start room is typed with suggestions: a room that is not free is refused, and Enter
	// takes a suggestion without adding the bot.
	r.tt.Tap("Start room (unowned)")
	r.tt.Key(input.KeyA, input.ModControl)
	r.tt.Type("w9n9")
	if !r.shows("W9N9 is not a free room.") || !r.disabled("Add") {
		t.Fatalf("a room that is not free:\n%s", r.tt.Dump())
	}
	r.tt.Key(input.KeyA, input.ModControl)
	r.tt.Type("w3")
	r.tt.Key(input.KeyDown, 0)
	r.tt.Key(input.KeyEnter, 0)
	if n, _ := r.tt.Find("Start room (unowned)"); n == nil || n.Value != "W3N1" || len(r.runner.Bots()) != 2 || r.disabled("Add") {
		t.Fatalf("after taking a suggestion (field %+v):\n%s", n, r.tt.Dump())
	}
	r.tt.Tap("Add")
	r.wait(func() bool { return r.m.bot == "Kestrel" })
	r.closed("Add Bot")
	if _, owner := r.w.RoomOwner("W3N1"); owner != "Kestrel" {
		t.Errorf("W3N1 owner %q", owner)
	}
}

func TestFreeBotName(t *testing.T) {
	taken := map[string]bool{botNames[0]: true, botNames[1]: true}
	if got := freeBotName(func(n string) bool { return taken[n] }); got != botNames[2] {
		t.Errorf("freeBotName = %q", got)
	}
	if got := freeBotName(func(n string) bool { return n != "Player 3" }); got != "Player 3" {
		t.Errorf("with every name taken: %q", got)
	}
}

func TestRecentDirs(t *testing.T) {
	r := recentDirs{filepath.Join(t.TempDir(), "sub", "recent.json")}
	now := time.Now()
	for i := range recentDirsKept + 2 {
		r.use(filepath.Join("/bots", string(rune('a'+i))), now.Add(time.Duration(i)*time.Minute))
	}
	r.use("/bots/c", now.Add(time.Hour))
	got := r.list()
	if len(got) != recentDirsKept || got[0].Path != "/bots/c" || got[1].Path != "/bots/g" {
		t.Errorf("recent: %+v", got)
	}
	if (recentDirs{}).list() != nil {
		t.Error("a store with no file listed directories")
	}
}
