package ui

import (
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"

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
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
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

// Place offers sites by the game's rules for the room's owner, greying those
// refused, and places sites, full structures and energy at once.
func TestPlaceMenu(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	s := &worldPaneState{worldScene: sc}
	x, y := openTile(t, sc)
	items := s.placeMenu(x, y)
	if len(items) != 11 || items[0].Action.Label != "Construction site" {
		t.Fatalf("menu %+v", items)
	}
	enabled := map[string]bool{}
	for _, it := range items[0].Items {
		enabled[it.Action.Label] = it.Action.Enabled()
	}
	if !enabled["Road"] || enabled["Tower"] {
		t.Errorf("at RCL 1: %v", enabled)
	}
	items[1].Action.OnInvoke()  // the full container
	items[10].Action.OnInvoke() // the energy pile
	on := tileTypes(runner.Snapshot(), x, y)
	if on["container"] != engine.ContainerCapacity || on["resource"] == 0 {
		t.Errorf("on the tile: %v", on)
	}
	if again := s.placeMenu(x, y); again[1].Action.Enabled() || again[2].Action.Enabled() {
		t.Error("a built structure is offered on the container's tile")
	}
	if s.placeMenu(0, 0) != nil {
		t.Error("Place offered on a wall")
	}
}

// Place's Stockpile is greyed until the room has a store, but for Credits; its Market
// places an NPC order.
func TestPlaceMenuIndustry(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	s := &worldPaneState{worldScene: sc}
	x, y := openTile(t, sc)
	items := s.placeMenu(x, y)
	if items[7].Action.Label != "Stockpile" || items[8].Action.Label != "Market" {
		t.Fatalf("menu %+v", items)
	}
	if items[7].Items[0].Action.Enabled() || !items[7].Items[3].Action.Enabled() {
		t.Error("Stockpile offered without a store, or Credits not offered")
	}
	orders := len(runner.World().MarketOrders(""))
	items[8].Items[0].Action.OnInvoke() // an NPC buy order
	if len(runner.World().MarketOrders("")) != orders+1 {
		t.Error("Market placed no NPC order")
	}
}

// An owned controller's Sandbox button sets its RCL.
func TestControllerSandbox(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(true)
	for _, o := range sc.snap.Objects {
		if o.Type == "controller" {
			sc.cam.SelectedX, sc.cam.SelectedY = o.X, o.Y
		}
	}
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	for _, it := range []string{"Sandbox", "Set RCL", "RCL 5"} {
		if _, ok := tt.Find(it); !ok {
			t.Fatalf("no %q:\n%s", it, tt.Dump())
		}
		tt.Tap(it)
	}
	for _, o := range runner.Snapshot().Objects {
		if o.Type == "controller" && o.Level != 5 {
			t.Errorf("controller at RCL %d", o.Level)
		}
	}
}

// openTile is a plain tile of the room in view with nothing on it.
func openTile(t *testing.T, sc *worldScene) (int, int) {
	t.Helper()
	used := map[[2]int]bool{}
	for _, o := range sc.snap.Objects {
		used[[2]int{o.X, o.Y}] = true
	}
	for y := 10; y < 40; y++ {
		for x := 10; x < 40; x++ {
			if terrainAt(&sc.snap, x, y) == "plain" && !used[[2]int{x, y}] {
				return x, y
			}
		}
	}
	t.Fatal("no open tile")
	return 0, 0
}

// tileTypes are the types of the objects on (x, y), each with its stored
// energy, or 1 for one that stores none.
func tileTypes(snap screeps.RoomSnapshot, x, y int) map[string]int {
	on := map[string]int{}
	for _, o := range snap.Objects {
		if o.X == x && o.Y == y {
			n, _ := intField(o.Store, "energy")
			on[o.Type] = max(n, 1)
		}
	}
	return on
}
