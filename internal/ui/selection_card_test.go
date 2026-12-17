package ui

import (
	"slices"
	"strings"
	"testing"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// A creep's card has a Console button beside Follow, which hands the creep's
// Memory path to the Console, and no Memory section of its own.
func TestSelectionCardConsole(t *testing.T) {
	sc, _, _ := testScene(t)
	alpha := ""
	for id, name := range sc.snap.Users {
		if name == "Alpha" {
			alpha = id
		}
	}
	if alpha == "" {
		t.Fatalf("no Alpha among %v", sc.snap.Users)
	}
	sc.snap.Objects = append(sc.snap.Objects, screeps.RoomObject{ID: "c1", Type: "creep", Name: "x", User: alpha, X: 5, Y: 5, Hits: 100, HitsMax: 100})
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5

	var m worldModel
	var opened []string
	host := worldHost{model: &m, scene: sc, openConsole: func(bot string, path lua.MemoryPath) { opened = append(opened, bot, path.Lua()) }}
	tt := gowakutest.New(t, host, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	console, ok := tt.Find("Open Memory.creeps.x in the Console")
	if !ok {
		t.Fatalf("no Console button:\n%s", tt.Dump())
	}
	follow, ok := tt.Find("Follow creep")
	if !ok || follow.Rect.X <= console.Rect.X {
		t.Errorf("Follow at %+v, want it right of Console at %+v", follow.Rect, console.Rect)
	}
	if _, ok := tt.Find("▸ Memory"); ok {
		t.Errorf("the card still has a Memory section")
	}
	tt.Tap("Open Memory.creeps.x in the Console")
	if !slices.Equal(opened, []string{"Alpha", "Memory.creeps.x"}) {
		t.Errorf("Console button opened %q", opened)
	}
}

// showMemory points the Console's tree at a bot and a path; the pane keeps
// both when it mounts, and the reads that follow select the path.
func TestConsoleShowMemory(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	if _, err := runner.EvalConsole("Alpha", `Memory.creeps = {x = {role = "miner"}}`); err != nil {
		t.Fatal(err)
	}
	c := &consoleModel{}
	c.memory.reset("Other")
	path := lua.MemoryPath{{Name: "creeps"}, {Name: "x"}}
	c.showMemory("Alpha", path)

	tt := gowakutest.New(t, consolePane{model: c, runner: runner, bot: "Alpha"}, gowakutest.Options{Fonts: testFonts, Width: 1100, Height: 500, Theme: viewerTheme(), Dark: true})
	if n, ok := tt.Find("Go to a Memory path"); !ok || n.Value != "Memory.creeps.x" {
		t.Errorf("search box: %v %+v", ok, n)
	}
	m := &c.memory
	if m.bot != "Alpha" || !m.seeking {
		t.Fatalf("tree after mounting: bot %q, seeking %v", m.bot, m.seeking)
	}
	for i := 0; m.seeking && i < 5; i++ { // what readMemory does off the UI thread
		paths := m.openPaths()
		view, err := runner.ReadMemory("Alpha", paths)
		if err != nil {
			t.Fatal(err)
		}
		m.apply(paths, view)
		if m.seekStep() {
			m.seeking = false
		}
	}
	if got, ok := m.selectedMemory(); !ok || got.Lua() != "Memory.creeps.x" {
		t.Errorf("selected %v %q", ok, got.Lua())
	}
}

// A terminal's card lists every resource it holds and its cooldown from cooldownTime.
func TestSelectionCardTerminal(t *testing.T) {
	sc, _, _ := testScene(t)
	sc.snap.Objects = append(sc.snap.Objects, screeps.RoomObject{
		ID: "t1", Type: "terminal", X: 5, Y: 5, Hits: 3000, HitsMax: 3000,
		Store: map[string]any{"energy": 15404.0, "O": 1000.0, "H": 250.0},
		Raw:   map[string]any{"cooldownTime": float64(sc.snap.GameTime + 4)},
	})
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"15,404", "1,000", "250", "Cooldown", "4 ticks"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
}

// A lab's card shows its mineral against 3,000 and energy against 2,000, its cooldown, the
// reaction its neighbours feed it, and what its compound boosts; an input lab shows no
// reaction.
func TestSelectionCardLab(t *testing.T) {
	sc, _, _ := testScene(t)
	lab := func(id string, x, y int, store map[string]any, raw map[string]any) screeps.RoomObject {
		return screeps.RoomObject{ID: id, Type: "lab", X: x, Y: y, Hits: 500, HitsMax: 500, Store: store, Raw: raw}
	}
	sc.snap.Objects = append(sc.snap.Objects,
		lab("out", 5, 5, map[string]any{"KH": 415.0}, map[string]any{"cooldownTime": float64(sc.snap.GameTime + 6)}),
		lab("far", 9, 9, map[string]any{"H": 100.0}, nil), // out of range 2: feeds nothing
		lab("in1", 6, 6, map[string]any{"K": 100.0, "energy": 40.0}, nil),
		lab("in2", 6, 7, map[string]any{"H": 100.0}, nil),
		lab("half", 20, 20, map[string]any{"OH": 50.0}, nil), // only one reagent lab beside it
		lab("lone", 21, 21, map[string]any{"O": 50.0}, nil),
	)
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"KH 415 / 3000", "0 / 2000", "6 ticks", "Reaction", "(6, 6)", "(6, 7)", "carry capacity ×2", "30 KH + 20 energy per part"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	if n := strings.Count(dump, "415 / 3000"); n < 2 {
		t.Errorf("the product dial does not show the amount: %d of 2 \"415 / 3000\"", n)
	}
	if strings.Contains(dump, "Store") {
		t.Errorf("a lab's card has a Store row besides its mineral and energy:\n%s", dump)
	}

	sc.cam.SelectedX, sc.cam.SelectedY = 20, 20
	tt = gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	if dump = tt.Dump(); strings.Contains(dump, "Reaction") {
		t.Errorf("a lab fed by one reagent lab shows a reaction:\n%s", dump)
	}

	sc.cam.SelectedX, sc.cam.SelectedY = 6, 6
	tt = gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	dump = tt.Dump()
	for _, want := range []string{"K 100 / 3000", "40 / 2000"} {
		if !strings.Contains(dump, want) {
			t.Errorf("input lab: no %q:\n%s", want, dump)
		}
	}
	for _, unwanted := range []string{"Reaction", "Boosts with"} {
		if strings.Contains(dump, unwanted) {
			t.Errorf("input lab shows %q", unwanted)
		}
	}
}
