package lua

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

func consoleRunner(t *testing.T, src string) (*LocalRunner, *BotVM) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	runner := NewLocalRunner(w, "W3N3")
	t.Cleanup(runner.Close)
	if err := runner.AddEmbeddedBot("Con", "W3N3", cpuTestFS(src), "bot"); err != nil {
		t.Fatal(err)
	}
	return runner, runner.Bots()[0]
}

// The console sees the current world, prints and returns values, and its
// Memory writes reach the bot's next turn.
func TestConsoleEvaluatesBetweenTicks(t *testing.T) {
	runner, vm := consoleRunner(t, `
return function(game, memory)
    memory.seen = memory.note
end
`)
	for range 3 {
		runner.StepTick()
	}
	runner.world.RLock()
	now := runner.world.GameTime
	runner.world.RUnlock()

	out, err := runner.EvalConsole("Con", "Game.time")
	if err != nil || out != strconv.FormatInt(now, 10) {
		t.Fatalf("Game.time = %q, %v; want the current tick %d", out, err, now)
	}
	out, err = runner.EvalConsole("Con", `print("hi", 2) Memory.note = "set" return 1, "a"`)
	if err != nil || out != "hi\t2\n1\t\"a\"" {
		t.Fatalf("statements = %q, %v", out, err)
	}
	if logs := vm.Logs(); len(logs) != 0 {
		t.Fatalf("console print reached the bot log: %q", logs)
	}
	runner.StepTick()
	if out, _ := runner.EvalConsole("Con", "Memory.seen"); out != `"set"` {
		t.Fatalf("Memory.seen = %s; the console's Memory write must reach the next turn", out)
	}
	if _, err := runner.EvalConsole("Nobody", "1"); !errors.Is(err, ErrNoSuchBot) {
		t.Fatalf("unknown bot: %v", err)
	}
	if _, err := runner.EvalConsole("Con", "1 +"); err == nil {
		t.Fatal("a syntax error must be reported")
	}
}

// A runaway command stops at the cap and discards its Memory writes; it costs
// the bot nothing: no bucket change, no metered turn.
func TestConsoleCapDiscardsMemoryAndSparesBucket(t *testing.T) {
	runner, vm := consoleRunner(t, `return function() end`)
	runner.StepTick()
	vm.loadCPU = 50
	bucket, seq := vm.Bucket, vm.Turn().Seq

	_, err := runner.EvalConsole("Con", `Memory.lost = 1 while true do end`)
	if !errors.Is(err, ErrConsoleCap) || !strings.Contains(err.Error(), "Memory changes discarded") {
		t.Fatalf("runaway command: %v", err)
	}
	if out, _ := runner.EvalConsole("Con", "Memory.lost"); out != "nil" {
		t.Fatalf("Memory.lost = %s after an interrupted command", out)
	}
	if vm.Bucket != bucket || vm.Turn().Seq != seq {
		t.Fatalf("bucket %v -> %v, turn %d -> %d; the console must not be metered as a turn", bucket, vm.Bucket, seq, vm.Turn().Seq)
	}
	runner.StepTick()
	if vm.LastError != "" {
		t.Fatalf("bot turn after an interrupted command: %s", vm.LastError)
	}
}

// The console holds the step lock while it runs, so it waits for a tick in progress and no tick
// starts meanwhile; it lets the lock go when it is done.
func TestConsoleHoldsTheStepLock(t *testing.T) {
	runner, vm := consoleRunner(t, `return function() end`)
	free := func() bool {
		if !runner.stepMu.TryLock() {
			return false
		}
		runner.stepMu.Unlock()
		return true
	}
	vm.R.GlobalEnv().Set(rt.StringValue("stepLockFree"), rt.FunctionValue(vm.newGoFunc("stepLockFree",
		func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
			return c.PushingNext1(th.Runtime, rt.BoolValue(free())), nil
		}, 0, false)))
	if out, err := runner.EvalConsole("Con", "stepLockFree()"); err != nil || out != "false" {
		t.Fatalf("step lock free while the console runs: %s, %v; want false", out, err)
	}
	if !free() {
		t.Fatal("the console kept the step lock")
	}
}

func TestConsoleRendersTables(t *testing.T) {
	runner, _ := consoleRunner(t, `return function() end`)
	out, err := runner.EvalConsole("Con", `{b = 2, a = {x = true, y = {deep = 1}}, [3] = "c"}`)
	if want := `{[3] = "c", a = {x = true, y = {…}}, b = 2}`; err != nil || out != want {
		t.Fatalf("table = %s, %v; want %s", out, err, want)
	}
	out, _ = runner.EvalConsole("Con", `(function() local t = {} for i = 1, 500 do t["k" .. i] = i end return t end)()`)
	if !strings.HasSuffix(out, ", … 480 more}") {
		t.Fatalf("large table = %s", out)
	}
}

// Console actions queue intents that the next world step applies, as in
// Screeps, and the bot's own turn sees them: a spawn the console queued keeps
// the bot from queuing the same name.
func TestConsoleActionsApplyNextTick(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory)
    if memory.try then
        memory.botResult = game.spawns.Spawn1:spawnCreep({"move"}, memory.try)
        memory.try = nil
    end
end
`)
	runner.StepTick()
	eval := func(src string) string {
		t.Helper()
		out, err := runner.EvalConsole("Con", src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		return out
	}
	if got := eval(`Game.spawns.Spawn1:spawnCreep({"move"}, "c1")`); got != "0" {
		t.Fatalf("console spawnCreep = %s, want OK", got)
	}
	if got := eval(`Game.creeps.c1 == nil`); got != "true" {
		t.Fatal("the console's spawn applied before the next tick")
	}
	runner.StepTick()
	if got := eval(`Game.creeps.c1 ~= nil`); got != "true" {
		t.Fatal("the console's spawn did not apply on the next tick")
	}

	// Wait out c1's spawning so the spawn is free, then queue c2 from the
	// console and have the bot try the same name in its turn.
	for range 10 {
		runner.StepTick()
	}
	if got := eval(`Game.spawns.Spawn1:spawnCreep({"move"}, "c2")`); got != "0" {
		t.Fatalf("second console spawnCreep = %s, want OK", got)
	}
	eval(`Memory.try = "c2"`)
	runner.StepTick()
	if got := eval(`Memory.botResult`); got == "0" || got == "nil" {
		t.Fatalf("bot spawnCreep of the console's queued name = %s, want an error", got)
	}
	if got := eval(`Game.creeps.c2 ~= nil`); got != "true" {
		t.Fatal("the console's queued c2 did not spawn")
	}
}

// The console runs against the live background loop, running and paused:
// Game.time never goes back, a paused simulation holds still between
// commands, and the race detector sees the step lock order every access.
func TestConsoleAgainstBackgroundLoop(t *testing.T) {
	runner, _ := consoleRunner(t, `return function(game, memory) memory.n = (memory.n or 0) + 1 end`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticked := make(chan struct{}, 1)
	runner.Start(ctx, time.Millisecond, func() {
		select {
		case ticked <- struct{}{}:
		default:
		}
	})

	first, last := int64(-1), int64(-1)
	for i := range 40 {
		paused := i%10 >= 5
		if i%5 == 0 {
			runner.SetPaused(paused)
		}
		out, err := runner.EvalConsole("Con", `Game.time .. " " .. (Memory.n or 0)`)
		if err != nil {
			t.Fatalf("command %d: %v", i, err)
		}
		var now, n int64
		if _, err := fmt.Sscanf(strings.Trim(out, `"`), "%d %d", &now, &n); err != nil {
			t.Fatalf("command %d output %q: %v", i, out, err)
		}
		if now < last {
			t.Fatalf("Game.time went back from %d to %d", last, now)
		}
		if paused && i%5 != 0 && now != last {
			t.Fatalf("Game.time moved from %d to %d while paused", last, now)
		}
		if first < 0 {
			first = now
		}
		last = now
		if !paused {
			<-ticked // the loop runs between commands
		}
	}
	if last <= first {
		t.Fatalf("Game.time stayed at %d: the loop never ran between commands", first)
	}
}

// StructureSpawn.Spawning carries the spawn (not enumerable), its directions, and the
// setDirections and cancel methods; renewCreep and recycleCreep are spawn methods.
func TestSpawningObjectMethods(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory) end
`)
	runner.StepTick()
	eval := func(src string) string {
		t.Helper()
		out, err := runner.EvalConsole("Con", src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		return out
	}
	if got := eval(`type(Game.spawns.Spawn1.renewCreep) == "function" and type(Game.spawns.Spawn1.recycleCreep) == "function"`); got != "true" {
		t.Fatal("renewCreep/recycleCreep missing")
	}
	if got := eval(`Game.spawns.Spawn1:spawnCreep({"move","move"}, "c1", {directions = {3}})`); got != "0" {
		t.Fatalf("spawnCreep = %s", got)
	}
	runner.StepTick()
	if got := eval(`local s = Game.spawns.Spawn1.spawning; return s.spawn.id == Game.spawns.Spawn1.id and s.directions[1] == 3 and rawget(s, "spawn") == nil`); got != "true" {
		t.Fatalf("spawning.spawn/directions = %s", got)
	}
	if got := eval(`Game.spawns.Spawn1.spawning:setDirections({})`); got != "-10" {
		t.Fatalf("setDirections({}) = %s, want ERR_INVALID_ARGS", got)
	}
	if got := eval(`Game.spawns.Spawn1.spawning:setDirections({7, 7})`); got != "0" {
		t.Fatalf("setDirections = %s", got)
	}
	runner.StepTick()
	if got := eval(`#Game.spawns.Spawn1.spawning.directions == 1 and Game.spawns.Spawn1.spawning.directions[1] == 7`); got != "true" {
		t.Fatal("setDirections did not apply")
	}
	if got := eval(`Game.spawns.Spawn1.spawning:cancel()`); got != "0" {
		t.Fatalf("cancel = %s", got)
	}
	runner.StepTick()
	if got := eval(`Game.spawns.Spawn1.spawning == nil and Game.creeps.c1 == nil`); got != "true" {
		t.Fatal("cancel did not remove the unborn creep")
	}
}

// moveTo and PathFinder.search reach a room next door, as rooms.js routes across rooms.
func TestMoveToAnotherRoom(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory) end
`)
	runner.world.GenerateRoom("W3N4", 4)
	runner.StepTick()
	eval := func(src string) string {
		t.Helper()
		out, err := runner.EvalConsole("Con", src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		return out
	}
	if got := eval(`Game.spawns.Spawn1:spawnCreep({"move"}, "walker")`); got != "0" {
		t.Fatalf("spawnCreep = %s", got)
	}
	for range 10 {
		runner.StepTick()
	}
	if got := eval(`Game.creeps.walker ~= nil and not Game.creeps.walker.spawning`); got != "true" {
		t.Fatalf("walker not spawned: %s", got)
	}
	res := eval(`local s = require("screeps")
local c = Game.creeps.walker
local r = s.PathFinder.search(c.pos, {pos = s.RoomPosition(25, 25, "W3N4"), range = 1}, {maxOps = 20000})
local last = r.path[#r.path]
return tostring(r.incomplete) .. " " .. last.roomName`)
	if res != `"false W3N4"` {
		t.Fatalf("PathFinder.search to W3N4 = %q, want a complete path ending in W3N4", res)
	}
	for i := range 200 {
		code := eval(`local s = require("screeps")
local c = Game.creeps.walker
if c.room.name == "W3N4" then return "arrived" end
return c:moveTo(s.RoomPosition(25, 25, "W3N4"))`)
		if code == `"arrived"` {
			return
		}
		if code != "0" && code != "-11" {
			t.Fatalf("tick %d: moveTo = %s", i, code)
		}
		runner.StepTick()
	}
	t.Fatal("walker never reached W3N4")
}
