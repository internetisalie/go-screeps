package ui

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/semantics"
)

// viewerTester runs the viewer on a fresh generated world, paused after five
// ticks; tick reads the tick shown and shows whether a label is on screen.
func viewerTester(t *testing.T) (tt *gowakutest.Tester, tick func() int, shows func(string) bool) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	local := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: 20 * time.Millisecond, seed: 1,
	}
	tt = gowakutest.New(t, viewerApp{room: "W9N7", launch: local, local: local}, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	tick = func() int {
		n, ok := tt.FindFunc(func(n *gowakutest.Node) bool { return strings.HasPrefix(n.Label, "Tick ") })
		if !ok {
			return -1
		}
		v, _ := strconv.Atoi(strings.TrimPrefix(n.Label, "Tick "))
		return v
	}
	shows = func(label string) bool { _, ok := tt.Find(label); return ok }
	tt.Settle()
	tt.Key(input.KeySpace, 0) // pause: the test takes the ticks itself
	tt.Settle()
	for range 5 {
		tt.Tap("Step +1 tick (.)")
		tt.Settle()
	}
	tt.WaitUntil(func() bool { return tick() >= 6 }, 10*time.Second)
	return tt, tick, shows
}

// cancelFocused is whether the Cancel button holds the keyboard.
func cancelFocused(tt *gowakutest.Tester) bool {
	n, ok := tt.Find("Cancel")
	return ok && n.State&semantics.Focused != 0
}

// Delete in the Snapshots dialog asks first, with Cancel focused.
func TestSnapshotDialogAsksFirst(t *testing.T) {
	tt, _, shows := viewerTester(t)
	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("Quicksave")
	tt.Settle()
	tt.Tap("Delete")
	tt.Settle()
	if !shows("Delete Quicksave? This can't be undone.") || !cancelFocused(tt) {
		t.Fatalf("Delete did not ask first:\n%s", tt.Dump())
	}
}

// New world… in the Snapshots dialog opens the New World dialog, Cancel
// focused, where Cancel keeps the world and Start world starts the chosen
// preset from the seed typed.
func TestNewWorldDialog(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	before := tick()
	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	if !shows("New World") || !shows(newWorldWarning) || shows("Simulation Snapshots") {
		t.Fatalf("New world… did not open the New World dialog:\n%s", tt.Dump())
	}
	if !cancelFocused(tt) {
		t.Errorf("Cancel is not focused:\n%s", tt.Dump())
	}
	tt.Tap("Cancel")
	tt.Settle()
	if shows("New World") || tick() != before {
		t.Fatalf("Cancel left the dialog or changed the world: tick %d, was %d", tick(), before)
	}

	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	tt.Tap("Sandbox Solo")
	tt.Settle()
	tt.Tap("Seed")
	tt.Key(input.KeyA, input.ModControl)
	tt.Type("x")
	tt.Settle()
	if !shows("The seed is a whole number.") {
		t.Errorf("no word on a bad seed:\n%s", tt.Dump())
	}
	tt.Key(input.KeyA, input.ModControl)
	tt.Type("4242")
	tt.Settle()
	if !shows("25 rooms · 1 bot · Invaders off · Strongholds off") {
		t.Errorf("no summary of Sandbox Solo:\n%s", tt.Dump())
	}
	tt.Tap("Start world")
	tt.WaitUntil(func() bool { t := tick(); return t >= 0 && t < before }, 10*time.Second)
	tt.Settle()
	if shows("New World") || !shows("Hivemind") || shows("RaiderBot") || shows("LuaBot") {
		t.Errorf("Sandbox Solo did not start one Hivemind, or the dialog stayed:\n%s", tt.Dump())
	}
}
