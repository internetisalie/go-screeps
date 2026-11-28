package ui

import (
	"slices"
	"testing"
	"time"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// The selection card reads a creep's Memory only while its section is open,
// lists the entry's top level with role first, and hands the path to the
// Console.
func TestCreepMemorySection(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	if _, err := runner.EvalConsole("Alpha", `Memory.creeps = {x = {zz = "last", role = "miner", aim = {x = 1, y = 2}, path = {4, 5, 6}}}`); err != nil {
		t.Fatal(err)
	}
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
	tt := gowakutest.New(t, host, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	if _, ok := tt.Find("▸ Memory"); !ok {
		t.Fatalf("no closed Memory section:\n%s", tt.Dump())
	}
	if m.creepMemory.reading || m.creepMemory.read {
		t.Errorf("read Memory while the section was closed: %+v", m.creepMemory)
	}

	tt.Tap("▸ Memory")
	tt.WaitUntil(func() bool { return m.creepMemory.read }, 5*time.Second)
	tt.Pump()
	var ys []float32
	for _, label := range []string{"role", "miner", "aim", "{2 fields}", "path", "[3]", "zz", "last", "4 fields"} {
		n, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q in the open section:\n%s", label, tt.Dump())
		}
		ys = append(ys, n.Rect.Y)
	}
	if ys[0] >= ys[2] {
		t.Errorf("role at y=%v, after aim at y=%v", ys[0], ys[2])
	}

	// Another creep selected: the open section was the first creep's, so
	// nothing is read until this one's is opened.
	m.creepMemory.last = time.Time{}
	sc.update(func() {
		sc.snap.Objects = append(sc.snap.Objects, screeps.RoomObject{ID: "c2", Type: "creep", Name: "y", User: alpha, X: 7, Y: 7, Hits: 100, HitsMax: 100})
		sc.cam.SelectedX, sc.cam.SelectedY = 7, 7
	})
	tt.Pump()
	if m.creepMemory.reading || m.creepMemory.id != "c1" {
		t.Errorf("read for another creep: %+v", m.creepMemory)
	}
	sc.update(func() { sc.cam.SelectedX, sc.cam.SelectedY = 5, 5 })
	tt.Pump()

	tt.Tap("Open in Console")
	if !slices.Equal(opened, []string{"Alpha", "Memory.creeps.x"}) {
		t.Errorf("Open in Console: %q", opened)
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

	tt := gowakutest.New(t, consolePane{model: c, runner: runner, bot: "Alpha"}, gowakutest.Options{Width: 1100, Height: 500, Theme: viewerTheme(), Dark: true})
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
