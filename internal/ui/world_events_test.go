package ui

import (
	"slices"
	"testing"

	"go-screeps/internal/engine"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
)

// The World feed filters by kind, and an event with a tile opens on that tile, selected.
func TestWorldEventFeedFilterAndTile(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	if _, err := runner.EvalConsole("Alpha", `for _, s in pairs(Game.spawns) do s:spawnCreep({"move"}, "m") end`); err != nil {
		t.Fatal(err)
	}
	var spawned engine.WorldEvent
	for range 20 {
		runner.StepTick()
		for _, ev := range runner.World().RecentEvents(0) {
			if ev.Kind == "spawn" {
				spawned = ev
			}
		}
		if spawned.ID != 0 {
			break
		}
	}
	if spawned.ID == 0 || !spawned.HasTile {
		t.Fatalf("no spawn event with a tile: %+v", spawned)
	}
	sc.applySnapshot(runner.Snapshot())
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	row := "Show " + spawned.Message + " in " + spawned.Room
	if _, ok := tt.Find(row); !ok {
		t.Fatalf("feed lacks %q:\n%s", row, tt.Dump())
	}
	tt.Tap("Show Build events")
	if _, ok := tt.Find(row); ok || m.eventFilter != "build" {
		t.Fatalf("Build filter (%q) still shows the spawn event", m.eventFilter)
	}
	tt.Tap("Show Spawn events")
	tt.Tap(row)
	if sc.cam.SelectedX != spawned.X || sc.cam.SelectedY != spawned.Y || sc.snap.Room != spawned.Room {
		t.Errorf("after the tap: room %s selected (%d, %d); event at %s (%d, %d)", sc.snap.Room, sc.cam.SelectedX, sc.cam.SelectedY, spawned.Room, spawned.X, spawned.Y)
	}
}

// The View menu lists the display settings, each checked while it is on, and
// taking one flips that setting only, then runs after; the layers strip no
// longer has them.
func TestViewMenu(t *testing.T) {
	sc, _, _ := testScene(t)
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	if _, ok := tt.Find("Visuals"); ok {
		t.Error("the layers strip still has Visuals")
	}
	p := sc.painter
	flags := []struct {
		label string
		on    func() bool
	}{
		{"Visuals", func() bool { return p.ShowVisuals }},
		{"Blueprints", func() bool { return !p.HideBlueprints }},
		{"Speech", func() bool { return !p.HideSpeech }},
		{"Borders", func() bool { return !p.HideBorders }},
		{"Beams", func() bool { return !p.HideBeams }},
		{"HP Bars", func() bool { return !p.HideHPBars }},
		{"Grid", func() bool { return p.ShowGrid }},
	}
	state := func() []bool {
		var out []bool
		for _, f := range flags {
			out = append(out, f.on())
		}
		return out
	}
	afters := 0
	for i, f := range flags {
		items := sc.viewMenu(func() { afters++ })
		if len(items) != len(flags) || items[i].Action.Label != f.label || items[i].Action.Checked != f.on() {
			t.Fatalf("item %d: %+v", i, items[i].Action)
		}
		before := state()
		items[i].Action.OnInvoke()
		tt.Settle()
		after := state()
		for j := range flags {
			if (before[j] != after[j]) != (i == j) {
				t.Errorf("%s changed %s: %v → %v", f.label, flags[j].label, before[j], after[j])
			}
		}
	}
	if afters != len(flags) {
		t.Errorf("after ran %d times", afters)
	}
}

// The star bookmarks the room in view, shared with Colonies and saved. The room
// field's caret lists the bookmarks, and typing suggests them; taking one jumps
// to its room.
func TestWorldBookmarks(t *testing.T) {
	sc, _, _ := testScene(t)
	var m worldModel
	bookmarks, saves := []string{"W2N1"}, 0
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc, bookmarks: &bookmarks, saved: func() { saves++ }}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	tt.Tap("Bookmark W1N1")
	if !slices.Equal(bookmarks, []string{"W1N1", "W2N1"}) || saves != 1 {
		t.Fatalf("after the star: %v, %d saves", bookmarks, saves)
	}
	if _, ok := tt.Find("Unpin W1N1"); !ok {
		t.Fatalf("no Unpin star:\n%s", tt.Dump())
	}
	tt.Tap("Bookmarks")
	tt.Tap("W2N1")
	if sc.snap.Room != "W2N1" {
		t.Fatalf("the bookmark menu went to %s", sc.snap.Room)
	}
	tt.Tap("Room")
	tt.Type("w1")
	tt.Key(input.KeyDown, 0)
	tt.Key(input.KeyEnter, 0)
	if sc.snap.Room != "W1N1" {
		t.Errorf("the suggested bookmark went to %s", sc.snap.Room)
	}
}
