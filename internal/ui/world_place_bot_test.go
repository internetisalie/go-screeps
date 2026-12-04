package ui

import (
	"path/filepath"
	"testing"

	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// An unowned room's selection card places a bot under a name of its own, not its script's;
// an owned room's card has no Place bot.
func TestPlaceBotForm(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetEmbeddedScripts(idleScripts())
	opts := gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true}
	m := worldModel{recent: recentDirs{filepath.Join(t.TempDir(), "recent.json")}}
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }

	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	if shows(tt, "Place bot…") {
		t.Fatalf("Alpha's room offers Place bot:\n%s", tt.Dump())
	}

	sc.switchRoom("W2N1")
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	tt = gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	tt.Tap("Place bot…")
	if m.place.name != botNames[0] || !shows(tt, "Starter ▾") {
		t.Fatalf("form: %+v\n%s", m.place, tt.Dump())
	}
	tt.Tap("Starter ▾")
	tt.Tap("Raider")
	tt.Tap("Raider ▾")
	tt.Tap("Other directory…")
	empty := t.TempDir()
	tt.Tap("Script directory")
	tt.Type(empty)
	tt.Tap("Place")
	if !shows(tt, "No main.lua in "+empty+".") || len(runner.Bots()) != 1 {
		t.Fatalf("an empty directory:\n%s", tt.Dump())
	}
	dir := scriptDir(t, "return function() end")
	m.place.dir = dir
	m.place.name = "Alpha"
	tt.Pump()
	tt.Tap("Place")
	tt.WaitUntil(func() bool { return !m.place.busy }, 0)
	if !shows(tt, "A bot has that name: \"Alpha\".") {
		t.Fatalf("a taken name:\n%s", tt.Dump())
	}
	m.place.name = "Kestrel"
	tt.Pump()
	tt.Tap("Place")
	tt.WaitUntil(func() bool { return !m.place.busy }, 0)
	if _, owner := runner.World().RoomOwner("W2N1"); owner != "Kestrel" || m.place.room != "" {
		t.Fatalf("after placing: owner %q, form %+v", owner, m.place)
	}
	var placed lua.BotScript
	for _, vm := range runner.Bots() {
		if vm.Username == "Kestrel" {
			placed = vm.Script()
		}
	}
	if placed.Dir != dir {
		t.Errorf("Kestrel runs %+v", placed)
	}
	if got := m.recent.list(); len(got) != 1 || got[0].Path != dir {
		t.Errorf("recent directories: %+v", got)
	}
	if shows(tt, "Place bot…") {
		t.Errorf("the owned room still offers Place bot:\n%s", tt.Dump())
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
