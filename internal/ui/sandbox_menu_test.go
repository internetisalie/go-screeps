package ui

import (
	"testing"

	"go-screeps/internal/engine"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// A creep's Sandbox button opens a menu whose items change the creep at once,
// paused: fill its energy, set its hits, and kill it, leaving a tombstone.
func TestSandboxMenu(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	w := runner.World()
	c, err := w.PlaceCreep("Alpha", "W1N1", "h1", 25, 25, []string{engine.PartCarry, engine.PartMove, engine.PartMove, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	sc.applySnapshot(runner.Snapshot())
	sc.cam.SelectedX, sc.cam.SelectedY = 25, 25

	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	pick := func(items ...string) {
		t.Helper()
		tt.Tap("Sandbox")
		for _, it := range items {
			if _, ok := tt.Find(it); !ok {
				t.Fatalf("no %q in the menu:\n%s", it, tt.Dump())
			}
			tt.Tap(it)
		}
	}
	pick("Fill energy")
	w.RLock()
	energy := c.Store[engine.ResourceEnergy]
	w.RUnlock()
	if energy != engine.CarryCapacity {
		t.Errorf("filled to %d", energy)
	}
	pick("Set HP", "25%")
	w.RLock()
	hits := c.Hits
	w.RUnlock()
	if hits != 100 {
		t.Errorf("25%%: %d hits", hits)
	}
	pick("Kill (leaves a tombstone)")
	snap := runner.Snapshot()
	var creep, tomb bool
	for _, o := range snap.Objects {
		creep = creep || o.ID == c.ID
		tomb = tomb || (o.Type == "tombstone" && o.X == 25 && o.Y == 25)
	}
	if creep || !tomb {
		t.Errorf("after Kill: creep %v, tombstone %v", creep, tomb)
	}
}

// Send test raid names the edge nearest the tile, and each squad sends its
// invaders in there at once, paused.
func TestRaidMenu(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	s := &worldPaneState{worldScene: sc}
	items := s.raidMenu(25, 46)
	if len(items) != 1+len(testRaids) || items[0].Action.Label != "From the south edge" || items[0].Action.Enabled() {
		t.Fatalf("menu %+v", items)
	}
	items[2].Action.OnInvoke()
	invaders := 0
	for _, o := range runner.Snapshot().Objects {
		if o.Type == "creep" && o.Y == 49 && sc.snap.Users[o.User] == "Invader" {
			invaders++
		}
	}
	if invaders != 3 {
		t.Errorf("%d invaders on the south edge, want 3", invaders)
	}
}
