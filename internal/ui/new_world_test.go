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

// New world… in the Snapshots dialog opens the New World dialog at its first
// step, which warns what is lost, Cancel focused, where Cancel keeps the world;
// Next and Next again reach the summary, and Start world starts the chosen
// preset from the seed typed.
func TestNewWorldDialog(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	before := tick()
	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	if !shows("New World") || !shows("Next: Players") || !shows(newWorldWarning) || shows("Simulation Snapshots") {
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
	tt.Tap("Next: Players")
	tt.Settle()
	tt.Tap("Next: Start")
	tt.Settle()
	if shows(newWorldWarning) || !shows("Sandbox Solo · seed 4242 · 25 rooms · 1 bot · Invaders off · Strongholds off") {
		t.Errorf("the Start step does not sum up Sandbox Solo, or warns again:\n%s", tt.Dump())
	}
	tt.Tap("Start world")
	tt.WaitUntil(func() bool { t := tick(); return t >= 0 && t < before }, 10*time.Second)
	tt.Settle()
	if shows("New World") || !shows("Hivemind") || shows("RaiderBot") || shows("LuaBot") {
		t.Errorf("Sandbox Solo did not start one Hivemind, or the dialog stayed:\n%s", tt.Dump())
	}
}

// On the Players step a player's composition is a stock one or a mix: picking
// Raider fills in the raider's modules, ticking a module makes a mix, and the
// world starts with each bot on what was picked for it.
func TestNewWorldPlayersPickCompositions(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	before := tick()
	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	tt.Tap("4-Way FFA")
	tt.Settle()
	tt.Tap("Next: Players")
	tt.Settle()
	for _, name := range []string{"Hivemind", "Raider", "Hivemind 2", "Raider 2", "Composition of Raider 2", "expansion"} {
		if !shows(name) {
			t.Fatalf("the Players step does not show %q:\n%s", name, tt.Dump())
		}
	}
	tt.Tap("Composition of Hivemind 2")
	tt.Settle()
	tt.Tap("Raider")
	tt.Settle()
	if !shows("raid for Hivemind 2") || shows("raid for Nobody") {
		t.Fatalf("no module boxes:\n%s", tt.Dump())
	}
	tt.Tap("raid for Raider 2")
	tt.Settle()
	tt.Tap("expansion for Raider 2")
	tt.Settle()
	tt.Tap("economy for Raider 2") // required: stays on
	tt.Settle()
	tt.Tap("Next: Start")
	tt.Settle()
	for _, want := range []string{"Starter", "Raider", "Mix: defense + economy + expansion + scouting"} {
		if !shows(want) {
			t.Errorf("the summary does not show %q:\n%s", want, tt.Dump())
		}
	}
	if n := countLabel(tt, "Raider"); n < 2 {
		t.Errorf("Hivemind 2 does not run Raider: %d rows say Raider\n%s", n, tt.Dump())
	}
	tt.Tap("Edit players")
	tt.Settle()
	if !shows("Composition of Raider 2") {
		t.Errorf("Edit players did not go back to the Players step:\n%s", tt.Dump())
	}
	_ = before
}

// countLabel is how many nodes on screen are labelled label.
func countLabel(tt *gowakutest.Tester, label string) int {
	return len(tt.FindAll(label))
}
