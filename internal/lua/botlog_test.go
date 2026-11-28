package lua

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
)

func logRunner(t *testing.T, files map[string]string) (*LocalRunner, *BotVM) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	runner := NewLocalRunner(w, "W3N3")
	t.Cleanup(runner.Close)
	fsys := fstest.MapFS{}
	for name, src := range files {
		fsys["bot/"+name] = &fstest.MapFile{Data: []byte(src)}
	}
	if err := runner.AddEmbeddedBot("Con", "W3N3", fsys, "bot"); err != nil {
		t.Fatal(err)
	}
	return runner, runner.Bots()[0]
}

func lastEntry(t *testing.T, vm *BotVM, keep func(LogEntry) bool) LogEntry {
	t.Helper()
	entries := vm.LogEntries()
	for i := len(entries) - 1; i >= 0; i-- {
		if keep(entries[i]) {
			return entries[i]
		}
	}
	t.Fatalf("no matching log entry in %v", entries)
	return LogEntry{}
}

func notSystem(e LogEntry) bool { return !e.System }

// print() lines carry the tick, the room they name, and a level from a
// leading WARN/ERROR tag, which is stripped from the message.
func TestBotLogPrintEntries(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
return function(game, memory)
    print("tower low in W3N3", 120)
    print("WARN: storage nearly full")
    print("[error] lost W4N3")
end
`})
	runner.StepTick()
	entries := vm.LogEntries()
	var prints []LogEntry
	for _, e := range entries {
		if !e.System {
			prints = append(prints, e)
		}
	}
	if len(prints) != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	runner.world.RLock()
	tick := runner.world.GameTime - 1
	runner.world.RUnlock()
	want := []LogEntry{
		{Tick: tick, Level: LogInfo, Bot: "Con", Room: "W3N3", Message: "tower low in W3N3\t120"},
		{Tick: tick, Level: LogWarn, Bot: "Con", Message: "storage nearly full"},
		{Tick: tick, Level: LogError, Bot: "Con", Room: "W4N3", Message: "lost W4N3"},
	}
	for i, w := range want {
		g := prints[i]
		if g.Tick != w.Tick || g.Level != w.Level || g.Bot != w.Bot || g.Room != w.Room || g.Message != w.Message || g.System {
			t.Errorf("entry %d = %+v, want %+v", i, g, w)
		}
	}
	if got := vm.Logs()[len(vm.Logs())-1]; got != "[Con] error: lost W4N3" {
		t.Errorf("plain-text line = %q", got)
	}
}

// An uncaught error is logged with the Lua stack where it was raised; an
// error the bot catches with pcall leaves no trace behind.
func TestBotLogErrorTraceback(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{
		"combat.lua": `
local M = {}
local function evaluateTargets(n)
    if n > 2 then
        error("no target in W3N3")
    end
    return n
end
function M.runCombat(memory)
    local n = evaluateTargets(memory.n) -- not a tail call, which Lua drops
    return n
end
return M
`,
		"main.lua": `
local combat = require("combat")
return function(game, memory)
    memory.n = (memory.n or 0) + 1
    pcall(error, "caught")
    combat.runCombat(memory)
end
`,
	})
	runner.StepTick()
	runner.StepTick()
	if vm.trace != nil {
		t.Fatalf("a caught error left a trace: %q", vm.trace)
	}
	for _, e := range vm.LogEntries() {
		if e.Level == LogError {
			t.Fatalf("a caught error was logged: %+v", e)
		}
	}
	runner.StepTick()
	e := lastEntry(t, vm, notSystem)
	if e.Level != LogError || e.Room != "W3N3" || !strings.Contains(e.Message, "no target in W3N3") || strings.HasPrefix(e.Message, "error:") {
		t.Fatalf("error entry = %+v", e)
	}
	trace := strings.Join(e.Trace, "\n")
	for _, frame := range []string{"combat.lua:5: in function 'evaluateTargets'", "combat.lua:10: in function", "main.lua:6: in function <anonymous>"} {
		if !strings.Contains(trace, frame) {
			t.Errorf("trace lacks %q:\n%s", frame, trace)
		}
	}
	if !strings.Contains(e.Trace[0], "evaluateTargets") && !strings.Contains(e.Trace[1], "evaluateTargets") {
		t.Errorf("trace is not innermost first:\n%s", trace)
	}
}

// A trace holds the failing turn's own frames, however many turns failed
// before it: each turn is called from a fresh root, not from where the last
// failed turn stopped.
func TestBotLogTraceIsOneTurn(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
local function deeper(memory)
    if memory.spin then
        while true do end
    end
    local spawn = nil
    return spawn.name
end
local function plan(memory)
    local name = deeper(memory) -- not a tail call, which Lua drops
    return name
end
return function(game, memory)
    plan(memory)
end
`})
	vm.CPU = CPUConfig{Limit: 5, TickLimitMax: 5, BucketMax: 0}
	vm.Bucket = 0
	vm.turnWall = 10 * time.Second
	want := []string{"main.lua:7: in function 'deeper'", "main.lua:10: in function 'plan'", "main.lua:14: in function <anonymous>"}
	for turn := 1; turn <= 3; turn++ {
		runner.StepTick()
		if e := lastEntry(t, vm, notSystem); !slices.Equal(e.Trace, want) {
			t.Fatalf("turn %d trace:\n%s\nwant:\n%s", turn, strings.Join(e.Trace, "\n"), strings.Join(want, "\n"))
		}
	}
	// A CPU interrupt reads the trace from where the thread stopped, which
	// must not lead back into the turns that failed before it.
	if err := vm.DoString("require('screeps').Memory.spin = true"); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	if e := lastEntry(t, vm, notSystem); !strings.Contains(e.Message, "CPU limit") || len(e.Trace) != len(want) ||
		!strings.HasSuffix(e.Trace[0], "in function 'deeper'") || !slices.Equal(e.Trace[1:], want[1:]) {
		t.Fatalf("CPU interrupt %q trace:\n%s\nwant:\n%s", e.Message, strings.Join(e.Trace, "\n"), strings.Join(want, "\n"))
	}
}

// A hot reload that fails is traced from its own load, not from the turn that
// failed before it.
func TestBotLogReloadTraceIsOneLoad(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.lua")
	write := func(src string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(mainPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(mainPath, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(`
local function plan(memory)
    local spawn = nil
    local name = spawn.name
    return name
end
return { loop = function(game, memory) plan(memory) end }
`, time.Now())
	vm, w := newCPUTestBot(t, `return { loop = function() end }`)
	if err := vm.LoadDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err == nil {
		t.Fatal("the turn did not fail")
	}

	write(`
local function setup()
    error("bad config")
end
setup()
return { loop = function() end }
`, time.Now().Add(2*time.Second))
	if err := vm.RunTick(w); err == nil {
		t.Fatal("the reload did not fail")
	}
	e := lastEntry(t, vm, notSystem)
	trace := strings.Join(e.Trace, "\n")
	if !strings.Contains(e.Message, "reload error") || !strings.Contains(trace, "in function 'setup'") || strings.Contains(trace, "plan") {
		t.Fatalf("reload error %q trace:\n%s", e.Message, trace)
	}
}

// A turn stopped at the CPU limit is logged as an error that says so.
func TestBotLogCPULimit(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
local function spin()
    local x = 0
    while true do x = x + 1 end
end
return function(game, memory)
    spin()
end
`})
	vm.CPU = CPUConfig{Limit: 5, TickLimitMax: 5, BucketMax: 0}
	vm.Bucket = 0
	vm.turnWall = 10 * time.Second
	// A failed console command must not leave its stack for the next turn.
	if _, err := runner.EvalConsole("Con", `error("console slip")`); err == nil {
		t.Fatal("console error not reported")
	}
	runner.StepTick()
	e := lastEntry(t, vm, notSystem)
	if e.Level != LogError || !strings.Contains(e.Message, "CPU limit exceeded") {
		t.Fatalf("CPU-limit entry = %+v", e)
	}
	if trace := strings.Join(e.Trace, "\n"); !strings.Contains(trace, "in function 'spin'") || !strings.Contains(trace, "main.lua:7:") {
		t.Fatalf("CPU-limit trace does not show where the turn was spinning:\n%s", trace)
	}
}

// Engine events reach the log of the bot they concern, as system lines, and
// only once.
func TestBotLogWorldEvents(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
return function(game, memory)
    if not memory.done then
        memory.done = game.spawns.Spawn1:spawnCreep({"move"}, "c1") == 0
    end
end
`})
	for range 10 {
		runner.StepTick()
	}
	if e := worldEventEntry("Con", engine.WorldEvent{Actor: "Con", Message: "Con c1 entered W4N3"}); e.Message != "c1 entered W4N3" {
		t.Errorf("event message = %q; the bot's own log drops its name", e.Message)
	}
	var spawned []LogEntry
	for _, e := range vm.LogEntries() {
		if e.System && strings.Contains(e.Message, "c1") {
			spawned = append(spawned, e)
		}
	}
	if len(spawned) != 1 || spawned[0].Room != "W3N3" || spawned[0].Level != LogInfo || spawned[0].Tick == 0 {
		t.Fatalf("spawn events in the log = %+v", spawned)
	}
}

// isRun reports whether f is no run ("none"), a run that started with the
// latest turn ("new"), or prev's run, ended or carried on by it ("same").
func isRun(run string, f, prev TurnFailure) bool {
	switch run {
	case "none":
		return f.ID == 0
	case "new":
		return f.ID != 0 && f.ID != prev.ID && f.FirstTick == f.Entry.Tick && f.Entry.Trace != nil
	case "same":
		return f.ID == prev.ID && f.FirstTick == prev.FirstTick && (!f.Ongoing || f.Entry.Seq > prev.Entry.Seq)
	}
	return false
}

// A run of failures is the same failure on consecutive turns. A different
// failure, or one after a turn that succeeds, starts a new run. CPU
// interrupts are one run although their message names a limit that moves
// with the bucket.
func TestTurnFailureRuns(t *testing.T) {
	vm, w := newCPUTestBot(t, `
local plan, calls = { "ok", "a", "a", "ok", "a", "b", "cpu", "cpu" }, 0
return function(game, memory)
    calls = calls + 1
    local step = plan[calls]
    if step == "a" then error("boom a")
    elseif step == "b" then error("boom b")
    elseif step == "cpu" then while true do end
    end
end
`)
	vm.CPU.Limit = 5
	// Each turn leaves no run, a new run or the previous one.
	steps := []struct {
		step, run string
		bucket    float64
		count     int
		ongoing   bool
	}{
		{"ok", "none", 0, 0, false},
		{"a", "new", 0, 1, true},
		{"a", "same", 0, 2, true},
		{"ok", "same", 0, 2, false}, // the run ends but is kept
		{"a", "new", 0, 1, true},    // after a clean turn
		{"b", "new", 0, 1, true},
		{"cpu", "new", 0, 1, true},
		{"cpu", "same", 3, 2, true}, // a higher bucket, so another limit in the message
	}
	var prev, cpu TurnFailure
	for i, st := range steps {
		vm.Bucket = st.bucket
		_ = vm.RunTick(w)
		w.Step()
		f := vm.Failure()
		if !isRun(st.run, f, prev) || f.Count != st.count || f.Ongoing != st.ongoing {
			t.Fatalf("turn %d (%s) = %+v after %+v, want %s run, count %d, ongoing %v", i, st.step, f, prev, st.run, st.count, st.ongoing)
		}
		if st.step == "cpu" && st.run == "same" && f.Entry.Message == cpu.Entry.Message {
			t.Fatalf("both CPU interrupts say %q; the test needs two limits", f.Entry.Message)
		}
		if st.step == "cpu" {
			cpu = f
		}
		prev = f
	}

	r := NewLocalRunner(w, "W3N3")
	r.bots = []*BotVM{vm}
	r.RefreshSummaries()
	if got := r.BotSummaries(); len(got) != 1 || got[0].Failure.ID != prev.ID {
		t.Fatalf("BotSummaries failure = %+v, want run %d", got, prev.ID)
	}
}
