package ui

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

func TestGroupDigits(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 9985.4: "9,985", 1234567: "1,234,567", -2500: "-2,500"} {
		if got := groupDigits(v); got != want {
			t.Errorf("groupDigits(%v) = %q, want %q", v, got, want)
		}
	}
}

// A card names only what is wrong, failures over interrupts over a low bucket; a bot with
// nothing wrong, or no turns yet, says nothing.
func TestBotProblem(t *testing.T) {
	sty := defaultViewerStyle
	for _, tc := range []struct {
		st   lua.TurnStats
		want string
	}{
		{lua.TurnStats{}, ""},
		{lua.TurnStats{Turns: 5, Failed: 1, Interrupted: 2, Bucket: 100}, "1 failed turn"},
		{lua.TurnStats{Turns: 5, Failed: 3}, "3 failed turns"},
		{lua.TurnStats{Turns: 5, Interrupted: 2, Bucket: 100}, "2 interrupted"},
		{lua.TurnStats{Turns: 5, Bucket: bucketLow - 1}, "bucket low"},
		{lua.TurnStats{Turns: 5, Bucket: bucketLow}, ""},
	} {
		if _, got := botProblem(sty, tc.st, false); got != tc.want {
			t.Errorf("botProblem(%+v) = %q, want %q", tc.st, got, tc.want)
		}
	}
	if _, got := botProblem(sty, lua.TurnStats{Turns: 5}, true); got != "" {
		t.Errorf("an NPC script with no bucket is %q, want nothing", got)
	}
}

// The workbench runs on its own, as a user drives it: the bot picked in the
// rail and the Profiler's window live in the model the viewer keeps, so the
// Logs page shows the same bot and a rebuild keeps both.
func TestWorkbenchPane(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	runner := lua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	idle := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte("return function() end")}}
	for _, b := range [][2]string{{"Alpha", "W1N1"}, {"Beta", "W2N1"}} {
		if err := runner.AddEmbeddedBot(b[0], b[1], idle, "bot"); err != nil {
			t.Fatal(err)
		}
	}
	var m workbenchModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1200, Height: 700, Theme: viewerTheme(), Dark: true}
	pane := func(page viewerPage) workbenchPane {
		return workbenchPane{model: &m, runner: runner, page: page}
	}
	tt := gowakutest.New(t, pane(profilerPage), opts)
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }
	if !shows(tt, "CPU & Bucket Profiler (Alpha)") {
		t.Fatalf("first bot:\n%s", tt.Dump())
	}
	tt.Tap("Beta")
	tt.Tap("1,000")
	if m.bot != "Beta" || m.span != 1000 || !shows(tt, "CPU & Bucket Profiler (Beta)") || !shows(tt, "all bots · last 1,000 ticks") {
		t.Errorf("bot %q, span %d:\n%s", m.bot, m.span, tt.Dump())
	}
	logs := gowakutest.New(t, pane(logsPage), opts)
	if !shows(logs, "Logs · Beta") {
		t.Errorf("Logs page:\n%s", logs.Dump())
	}
	again := gowakutest.New(t, pane(profilerPage), opts)
	if !shows(again, "CPU & Bucket Profiler (Beta)") || !shows(again, "all bots · last 1,000 ticks") {
		t.Errorf("after a rebuild:\n%s", again.Dump())
	}
}

// An NPC script is in the rail after the bots: its profiler has no bucket, its
// Logs page shows its errors, and it has no console.
func TestWorkbenchNPCScript(t *testing.T) {
	w := engine.NewWorld()
	if _, err := w.AddFixtureRoom("W1N1", engine.FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	k, err := w.PlaceCreep("x", "W1N1", "K", 10, 10, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	k.User = engine.KeeperUserID
	runner := lua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	if err := runner.SetNPCScript(engine.KeeperUserID, "test", fstest.MapFS{"main.lua": {Data: []byte(`return function() error("keeper trouble") end`)}}); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	var m workbenchModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1200, Height: 700, Theme: viewerTheme(), Dark: true}
	pane := func(page viewerPage) workbenchPane { return workbenchPane{model: &m, runner: runner, page: page} }
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }

	tt := gowakutest.New(t, pane(profilerPage), opts)
	if !shows(tt, "CPU Profiler (Source Keeper, NPC script)") || !shows(tt, "NPC script · no bucket") || !shows(tt, "1 room, limit 50 each") || shows(tt, "Bucket") || !shows(tt, "1 failed turn") {
		t.Errorf("profiler:\n%s", tt.Dump())
	}
	if logs := gowakutest.New(t, pane(logsPage), opts); !shows(logs, "Logs · Source Keeper") || !shows(logs, "main.lua:1: keeper trouble") {
		t.Errorf("Logs page:\n%s", logs.Dump())
	}
	if console := gowakutest.New(t, pane(consolePage), opts); !shows(console, "NPC scripts have no console.") {
		t.Errorf("Console page:\n%s", console.Dump())
	}
}

// A directory bot's card has a reload row: what the last reload did, and a button that
// reloads now without picking the bot. An embedded bot has none.
func TestWorkbenchReloadRow(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("return function() end"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := lua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Emb", "W2N1", fstest.MapFS{"main.lua": {Data: []byte("return function() end")}}, ""); err != nil {
		t.Fatal(err)
	}
	if err := runner.AddDirBot("Dir", "W1N1", dir); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	var m workbenchModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1200, Height: 700, Theme: viewerTheme(), Dark: true}
	pane := workbenchPane{model: &m, runner: runner, page: profilerPage}
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }

	tt := gowakutest.New(t, pane, opts)
	if !shows(tt, "Reloads when a file changes") || shows(tt, "Reload Emb's scripts from disk now, keeping Memory") {
		t.Fatalf("before a reload:\n%s", tt.Dump())
	}
	tt.Tap("Reload scripts")
	if m.reloading != "Dir" || m.bot != "" {
		t.Errorf("after the button: reloading %q, picked %q", m.reloading, m.bot)
	}
	m.reloading = "" // gowaku.Post does not run in tests

	if err := runner.ReloadBot("Dir"); err != nil {
		t.Fatal(err)
	}
	if tt = gowakutest.New(t, pane, opts); !shows(tt, "Reloaded at tick "+groupDigits(float64(w.GameTime))) {
		t.Errorf("after a reload:\n%s", tt.Dump())
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("return function( end"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runner.ReloadBot("Dir") == nil {
		t.Fatal("a broken main.lua reloaded")
	}
	if tt = gowakutest.New(t, pane, opts); !shows(tt, "Reload failed at tick "+groupDigits(float64(w.GameTime))) {
		t.Errorf("after a failed reload:\n%s", tt.Dump())
	}
}

// The Profiler gives a bot's Memory size as saved and charts what its turns allocate.
func TestProfilerMemory(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	runner := lua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	src := `return function(game, memory) memory.big = string.rep("x", 3000) end`
	if err := runner.AddEmbeddedBot("Alpha", "W1N1", fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	runner.StepTick()
	var m workbenchModel
	tt := gowakutest.New(t, workbenchPane{model: &m, runner: runner, page: profilerPage}, gowakutest.Options{Fonts: testFonts, Width: 1200, Height: 800, Theme: viewerTheme(), Dark: true})
	st := lua.SummarizeTurns(runner.Metrics(lua.MetricsCapacity).Bots[0].Turns)
	for _, label := range []string{
		"Memory", formatBytes(float64(st.Memory)), "Allocated per turn",
		"avg " + formatBytes(st.AllocMean) + " · peak " + formatBytes(st.AllocPeak) + " · turn limit 64.0 MiB",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("no %q:\n%s", label, tt.Dump())
		}
	}
	if st.Memory < 3000 || st.Memory > 3100 || st.AllocPeak < 3000 {
		t.Errorf("stats %+v; want about 3000 bytes of Memory and at least as much allocated", st)
	}
}

func TestFormatBytes(t *testing.T) {
	for v, want := range map[float64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 64 << 20: "64.0 MiB"} {
		if got := formatBytes(v); got != want {
			t.Errorf("formatBytes(%v) = %q, want %q", v, got, want)
		}
	}
}
