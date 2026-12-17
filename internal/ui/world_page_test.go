package ui

import (
	"testing"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
)

// worldHost stands in for the viewer: it owns the World page's model and
// redraws the page when the scene changes.
type worldHost struct {
	core.StatefulBase
	model       *worldModel
	scene       *worldScene
	openConsole func(bot string, path lua.MemoryPath)
	bookmarks   *[]string
	saved       func()
}

func (worldHost) CreateState() core.State { return &worldHostState{} }

type worldHostState struct{ core.StateOf[worldHost] }

func (h *worldHostState) InitState() {
	sc, update := h.Widget().scene, h.Widget().scene.update
	sc.update = func(fn func()) { update(func() {}); h.SetState(fn) }
}

func (h *worldHostState) Build(core.BuildContext) core.Widget {
	w := h.Widget()
	return worldPane{model: w.model, scene: w.scene, openConsole: w.openConsole, bookmarks: w.bookmarks, saved: w.saved}
}

// The World page's keys do what its tooltips say, and what the page keeps
// outlives a page switch.
func TestWorldPane(t *testing.T) {
	sc, updates, _ := testScene(t)
	runner := sc.session.localRunner
	var m worldModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }
	if !shows(tt, "Reset") {
		t.Fatalf("page:\n%s", tt.Dump())
	}

	checkWorldZenKeys(t, tt, &m)

	paused := runner.Paused()
	tt.Key(input.KeySpace, 0)
	if runner.Paused() == paused {
		t.Errorf("Space left paused at %v", paused)
	}
	runner.SetPaused(true)
	tick := sc.snap.GameTime
	tt.Key(input.KeyPeriod, 0)
	if sc.snap.GameTime != tick+1 {
		t.Errorf("period: tick %d -> %d", tick, sc.snap.GameTime)
	}
	runner.SetPaused(false)
	tt.Key(input.KeyPeriod, 0)
	if sc.snap.GameTime != tick+1 {
		t.Errorf("period while playing stepped: tick %d", sc.snap.GameTime)
	}

	// Two entities on the selected tile: Tab cycles them.
	sc.update(func() {
		sc.snap.Objects = []screeps.RoomObject{{ID: "a", Type: "road", X: 5, Y: 5}, {ID: "b", Type: "container", X: 5, Y: 5}}
		sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	})
	tt.Pump()
	tt.Key(input.KeyTab, 0)
	if m.selectedStackIdx != 1 {
		t.Errorf("Tab: entity %d\n%s", m.selectedStackIdx, tt.Dump())
	}
	tt.Key(input.KeyTab, 0)
	if m.selectedStackIdx != 0 {
		t.Errorf("Tab again: entity %d", m.selectedStackIdx)
	}

	// The minimap is pinned to the bottom of the sidebar, the feed taking
	// the height between, so collapsing the feed leaves the minimap in place.
	minimapTop := func() float32 {
		n, ok := tt.Find("▾ Minimap")
		if !ok {
			t.Fatalf("no minimap header:\n%s", tt.Dump())
		}
		return n.Rect.Y
	}
	pinned := minimapTop()
	if pinned < opts.Height/2 {
		t.Errorf("minimap header at y=%v, want it in the lower half of the sidebar", pinned)
	}

	checkShipmentsToggle(t, tt, sc, pinned)

	// Collapsing a section is the page's alone.
	before := *updates
	tt.Tap("▾ Events")
	if !m.collapseEvents || *updates != before {
		t.Errorf("collapse: %v, %d viewer redraws", m.collapseEvents, *updates-before)
	}
	if got := minimapTop(); got != pinned {
		t.Errorf("minimap header moved from y=%v to y=%v when the feed collapsed", pinned, got)
	}

	m.zenMode = true
	again := gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	if shows(again, "Reset") {
		t.Errorf("zen mode lost on a rebuild")
	}
}

// checkWorldZenKeys checks that H and the Zen mode button toggle zen mode,
// which hides the toolbar, and leaves zen mode off.
func checkWorldZenKeys(t *testing.T, tt *gowakutest.Tester, m *worldModel) {
	t.Helper()
	shows := func(label string) bool { _, ok := tt.Find(label); return ok }
	tt.Key(input.KeyH, 0)
	if !m.zenMode || shows("Reset") {
		t.Errorf("H: zen %v", m.zenMode)
	}
	tt.Key(input.KeyH, 0)
	if m.zenMode || !shows("Reset") {
		t.Errorf("H again: zen %v", m.zenMode)
	}
	tt.Tap("Zen mode")
	if !m.zenMode {
		t.Errorf("Zen mode button: zen %v", m.zenMode)
	}
	tt.Key(input.KeyH, 0)
}

// checkShipmentsToggle checks that the Shipments toggle sits in the Minimap header, the minimap
// being where shipments draw, and toggles the layer.
func checkShipmentsToggle(t *testing.T, tt *gowakutest.Tester, sc *worldScene, header float32) {
	t.Helper()
	if n, ok := tt.Find("Shipments"); !ok || n.Rect.Y < header-4 || n.Rect.Y > header+30 {
		t.Errorf("Shipments toggle not in the Minimap header (header at y=%v): %+v %v", header, n.Rect, ok)
	}
	shipments := sc.layers.shipments
	tt.Tap("Shipments")
	if sc.layers.shipments == shipments {
		t.Error("the Minimap header's Shipments button did not toggle the layer")
	}
}
