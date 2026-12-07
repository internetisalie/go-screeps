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

// Delete and New world in the Snapshots dialog ask the same way first, with
// Cancel focused; New world then starts the simulation afresh.
func TestSnapshotDialogAsksFirst(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	local := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: 20 * time.Millisecond, seed: 1,
	}
	tt := gowakutest.New(t, viewerApp{room: "W9N7", launch: local, local: local}, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	tick := func() int {
		n, ok := tt.FindFunc(func(n *gowakutest.Node) bool { return strings.HasPrefix(n.Label, "Tick ") })
		if !ok {
			return -1
		}
		v, _ := strconv.Atoi(strings.TrimPrefix(n.Label, "Tick "))
		return v
	}
	shows := func(label string) bool { _, ok := tt.Find(label); return ok }
	tt.Settle()
	tt.Key(input.KeySpace, 0) // pause: the test takes the ticks itself
	tt.Settle()
	for range 5 {
		tt.Tap("Step +1 tick (.)")
		tt.Settle()
	}
	tt.WaitUntil(func() bool { return tick() >= 6 }, 10*time.Second)
	before := tick()

	cancelFocused := func() bool { n, ok := tt.Find("Cancel"); return ok && n.State&semantics.Focused != 0 }

	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("Quicksave")
	tt.Settle()
	tt.Tap("Delete")
	tt.Settle()
	if !shows("Delete Quicksave? This can't be undone.") || !cancelFocused() {
		t.Fatalf("Delete did not ask like New world:\n%s", tt.Dump())
	}
	tt.Tap("Cancel")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	if !shows(newWorldWarning) {
		t.Fatalf("no warning:\n%s", tt.Dump())
	}
	if !cancelFocused() {
		t.Errorf("Cancel is not focused:\n%s", tt.Dump())
	}
	tt.Tap("Cancel")
	tt.Settle()
	if shows(newWorldWarning) {
		t.Fatal("the warning stayed after Cancel")
	}
	tt.Tap("Close Simulation Snapshots")
	tt.Settle()
	if got := tick(); got != before {
		t.Fatalf("Cancel changed the world: tick %d, was %d", got, before)
	}

	tt.Tap("Snapshots")
	tt.Settle()
	tt.Tap("New world…")
	tt.Settle()
	tt.Tap("New world")
	tt.WaitUntil(func() bool { t := tick(); return t >= 0 && t < before }, 10*time.Second)
	tt.Settle()
	if shows(newWorldWarning) || shows("Simulation Snapshots") {
		t.Errorf("the dialog stayed open:\n%s", tt.Dump())
	}
}
