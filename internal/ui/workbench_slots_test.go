package ui

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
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

// slotsPane is a workbench with Hivemind and Ashford on the built-in starter set, and a
// directory used three days ago.
type slotsPane struct {
	w      *engine.World
	runner *lua.LocalRunner
	m      *workbenchModel
	tt     *gowakutest.Tester
	recent string
}

func newSlotsPane(t *testing.T) *slotsPane {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	runner := lua.NewLocalRunner(w, "W1N1")
	t.Cleanup(runner.Close)
	runner.SetEmbeddedScripts(idleScripts())
	for _, b := range [][2]string{{"Hivemind", "W1N1"}, {"Ashford", "W2N1"}} {
		if err := runner.PlaceBot(b[0], b[1], lua.BotScript{Embedded: "starter"}); err != nil {
			t.Fatal(err)
		}
	}
	runner.StepTick()
	p := &slotsPane{w: w, runner: runner, recent: scriptDir(t, "return function() end")}
	p.m = &workbenchModel{recent: recentDirs{filepath.Join(t.TempDir(), "recent.json")}}
	p.m.recent.use(p.recent, time.Now().Add(-3*24*time.Hour))
	p.rebuild(t)
	return p
}

func (p *slotsPane) rebuild(t *testing.T) {
	opts := gowakutest.Options{Width: 1200, Height: 700, Theme: viewerTheme(), Dark: true}
	p.tt = gowakutest.New(t, workbenchPane{model: p.m, runner: p.runner, page: profilerPage}, opts)
}

func (p *slotsPane) shows(label string) bool { _, ok := p.tt.Find(label); return ok }

// menu opens the first card's menu, and its Replace script submenu with replace.
func (p *slotsPane) menu(replace bool) {
	p.tt.Tap("Bot actions")
	if replace {
		p.tt.Tap("Replace script")
	}
}

func (p *slotsPane) settle() { p.tt.WaitUntil(func() bool { return p.m.slots.busy == "" }, 0) }

// hive is what Hivemind, the first card, runs.
func (p *slotsPane) hive() lua.BotScript {
	for _, vm := range p.runner.Bots() {
		if vm.Username == "Hivemind" {
			return vm.Script()
		}
	}
	return lua.BotScript{}
}

func (p *slotsPane) tick() string { return groupDigits(float64(p.w.GameTime)) }

// A bot card's menu offers the built-in sets and recent directories without picking the bot,
// and a pick replaces the script; the card says so.
func TestWorkbenchReplaceScript(t *testing.T) {
	p := newSlotsPane(t)
	p.menu(true)
	if p.m.bot != "" {
		t.Errorf("the menu button picked %q", p.m.bot)
	}
	for _, label := range []string{"Starter", "Raider", shortPath(p.recent) + "  ·  3 days ago", "Other directory…"} {
		if !p.shows(label) {
			t.Fatalf("no %q in the menu:\n%s", label, p.tt.Dump())
		}
	}
	p.tt.Tap("Raider")
	p.settle()
	if s := p.hive(); s.Embedded != "raider" {
		t.Fatalf("Hivemind runs %+v after picking Raider", s)
	}
	if !p.shows("Replaced with Raider at tick " + p.tick()) {
		t.Errorf("after replacing:\n%s", p.tt.Dump())
	}
}

// Other directory… checks for main.lua before anything changes, and a directory that is used
// joins the recent ones; a script that does not load shows in red and the old one runs on.
func TestWorkbenchReplaceFromDirectory(t *testing.T) {
	p := newSlotsPane(t)
	p.menu(true)
	p.tt.Tap("Other directory…")
	empty := t.TempDir()
	p.tt.Tap("Script directory")
	p.tt.Type(empty)
	p.tt.Tap("Replace")
	if !p.shows("No main.lua in "+empty+".") || p.hive().Embedded != "starter" {
		t.Fatalf("an empty directory:\n%s", p.tt.Dump())
	}
	typed := scriptDir(t, "return function() end")
	p.m.slots.dir = typed
	p.tt.Pump()
	p.tt.Tap("Replace")
	p.settle()
	if s := p.hive(); s.Dir != typed || p.m.slots.step != slotNone {
		t.Fatalf("Hivemind runs %+v, step %v", s, p.m.slots.step)
	}
	if got := p.m.recent.list(); len(got) != 2 || got[0].Path != typed {
		t.Errorf("recent directories: %+v", got)
	}

	broken := scriptDir(t, "return function( end")
	p.m.recent.use(broken, time.Now())
	p.rebuild(t)
	p.menu(true)
	p.tt.Tap(shortPath(broken) + "  ·  just now")
	p.settle()
	if !p.shows("Replacing with "+filepath.Base(broken)+" failed at tick "+p.tick()) || p.hive().Dir != typed {
		t.Errorf("after a broken script:\n%s", p.tt.Dump())
	}
}

// Remove asks first; Cancel keeps the bot, and Remove takes it and its hold on its room.
func TestWorkbenchRemoveBot(t *testing.T) {
	p := newSlotsPane(t)
	confirm := "Remove Hivemind? Its rooms become ruins."
	p.menu(false)
	p.tt.Tap("Remove bot…")
	if !p.shows(confirm) {
		t.Fatalf("no confirmation:\n%s", p.tt.Dump())
	}
	p.tt.Tap("Cancel")
	if p.shows(confirm) || len(p.runner.Bots()) != 2 {
		t.Fatalf("Cancel:\n%s", p.tt.Dump())
	}
	p.menu(false)
	p.tt.Tap("Remove bot…")
	p.tt.Tap("Remove")
	p.settle()
	if len(p.runner.Bots()) != 1 || p.shows("Hivemind") {
		t.Errorf("after removing:\n%s", p.tt.Dump())
	}
	if owner, _ := p.w.RoomOwner("W1N1"); owner != "" {
		t.Errorf("W1N1 still owned by %q", owner)
	}
}

func TestUsedAgo(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{
		10 * time.Second: "just now", 5 * time.Minute: "5 minutes ago", time.Hour: "1 hour ago",
		30 * time.Hour: "yesterday", 72 * time.Hour: "3 days ago",
	} {
		if got := usedAgo(now.Add(-d), now); got != want {
			t.Errorf("usedAgo(%v) = %q, want %q", d, got, want)
		}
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
