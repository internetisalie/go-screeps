package lua_test

import (
	"cmp"
	"fmt"
	"io/fs"
	"slices"
	"testing"
	"time"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

// The hot-path benchmarks start from a committed late-game save: seed 1's starter colony 50,000
// ticks in (cmd/sim-bench/testdata/lines), with its bots and their Memory. Each run starts from
// the same state, so runs on one machine compare. `make bench` runs them.
const (
	benchSave  = "../../cmd/sim-bench/testdata/lines/seed1/tick-50000.json"
	benchSeed  = 1
	benchTicks = 100 // ticks per op in BenchmarkTicks and BenchmarkEngineSteps
)

// benchWorld loads the save into a new world, bounded as sim-bench bounds it.
func benchWorld(b *testing.B) (*engine.World, *lua.SaveFile) {
	b.Helper()
	sf, err := lua.LoadSaveFile(benchSave)
	if err != nil {
		b.Fatal(err)
	}
	w := engine.NewWorld()
	if err := w.ImportState(sf.World); err != nil {
		b.Fatal(err)
	}
	presets.BoundWorld(w, benchSeed)
	return w, sf
}

// benchRunner is a runner on the save with its bots attached and their Memory restored.
func benchRunner(b *testing.B) (*lua.LocalRunner, *engine.World) {
	b.Helper()
	w, sf := benchWorld(b)
	r := lua.NewLocalRunner(w, benchHome(b, w))
	r.SetEmbeddedScripts(func(name string) fs.FS {
		f, sub, err := bots.Composition(name)
		if err != nil || sub != name {
			return nil
		}
		return f
	})
	for _, bot := range sf.Bots {
		if err := r.AttachBot(bot.Name, lua.BotScript{Dir: bot.Dir, Embedded: bot.Embedded}); err != nil {
			b.Fatal(err)
		}
	}
	r.ApplySavedBots(sf)
	return r, w
}

// benchHome is the lowest-named room the starter owns.
func benchHome(b *testing.B, w *engine.World) string {
	b.Helper()
	names := w.RoomNames()
	slices.Sort(names)
	for _, name := range names {
		if _, owner := w.RoomOwner(name); owner == "Hivemind" {
			return name
		}
	}
	b.Fatal("the save has no room owned by Hivemind")
	return ""
}

// BenchmarkTicks is benchTicks whole local ticks (bots, engine, monitoring, summaries) from the
// save, with the phases' mean time per tick as extra metrics.
func BenchmarkTicks(b *testing.B) {
	var phases [4]time.Duration
	for b.Loop() {
		b.StopTimer()
		r, _ := benchRunner(b)
		b.StartTimer()
		for range benchTicks {
			r.StepTick()
		}
		b.StopTimer()
		for _, t := range r.Metrics(benchTicks).Ticks {
			phases[0] += t.Bots
			phases[1] += t.World
			phases[2] += t.Monitor
			phases[3] += t.Summaries
		}
		r.Close()
		b.StartTimer()
	}
	ticks := float64(b.N * benchTicks)
	for i, unit := range []string{"bots-ns/tick", "engine-ns/tick", "monitor-ns/tick", "summaries-ns/tick"} {
		b.ReportMetric(float64(phases[i])/ticks, unit)
	}
}

// BenchmarkEngineSteps is benchTicks engine steps from the save with no bots: creeps stand,
// spawns idle, and the rooms' passive upkeep, NPCs and decay run.
func BenchmarkEngineSteps(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		w, _ := benchWorld(b)
		b.StartTimer()
		for range benchTicks {
			w.Step()
		}
	}
}

// BenchmarkRefreshGame is the Game table each starter turn begins by building: every owned and
// visible object wrapped for Lua.
func BenchmarkRefreshGame(b *testing.B) {
	r, w := benchRunner(b)
	defer r.Close()
	var vm *lua.BotVM
	for _, v := range r.Bots() {
		if v.Username == "Hivemind" {
			vm = v
		}
	}
	if vm == nil {
		b.Fatal("no Hivemind bot")
	}
	for b.Loop() {
		vm.RefreshGame(w)
	}
}

// BenchmarkSearchPath is the starter home room's paths moveTo asks for most: from the first
// spawn to the controller and to each source, around the room's creeps.
func BenchmarkSearchPath(b *testing.B) {
	w, _ := benchWorld(b)
	room := w.GetRoom(benchHome(b, w))
	spawn := firstOfType(room, engine.StructureSpawn)
	ctrl := firstOfType(room, engine.StructureController)
	if spawn == nil || ctrl == nil {
		b.Fatal("home room has no spawn or controller")
	}
	targets := []*engine.Entity{ctrl}
	for _, e := range sortedEntities(room) {
		if e.Type == engine.TypeSource {
			targets = append(targets, e)
		}
	}
	opts := engine.PathOpts{MoverUser: ctrl.User, GameTime: w.GameTime}
	for i, t := range targets {
		name := "controller"
		if i > 0 {
			name = fmt.Sprint("source", i)
		}
		b.Run(name, func(b *testing.B) {
			goals := []engine.Goal{{X: t.X, Y: t.Y, Range: 1}}
			if res := engine.SearchPath(room, spawn.X, spawn.Y, goals, opts); res.Incomplete {
				b.Fatalf("no path from the spawn to the %s at %d,%d", t.Type, t.X, t.Y)
			}
			for b.Loop() {
				engine.SearchPath(room, spawn.X, spawn.Y, goals, opts)
			}
		})
	}
}

func sortedEntities(room *engine.Room) []*engine.Entity {
	out := make([]*engine.Entity, 0, len(room.Entities))
	for _, e := range room.Entities {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, c *engine.Entity) int { return cmp.Compare(a.ID, c.ID) })
	return out
}

func firstOfType(room *engine.Room, typ string) *engine.Entity {
	for _, e := range sortedEntities(room) {
		if e.Type == typ {
			return e
		}
	}
	return nil
}

// findCalls is how many room:find calls one BenchmarkRoomFind op makes. The console builds the
// Game table and compiles the chunk first, about 0.5 ms; at this count that is a few percent of
// the op.
const findCalls = 5000

// BenchmarkRoomFind is the starter home room's room:find for the kinds bots ask for most, called
// from Lua through the console. ns/find is the op's time over findCalls, console overhead
// included.
func BenchmarkRoomFind(b *testing.B) {
	r, w := benchRunner(b)
	defer r.Close()
	home := benchHome(b, w)
	for _, kind := range []string{"STRUCTURES", "MY_CREEPS", "SOURCES_ACTIVE", "DROPPED_RESOURCES", "HOSTILE_CREEPS"} {
		b.Run(kind, func(b *testing.B) {
			src := fmt.Sprintf(`local room, kind, n = Game.rooms[%q], require("screeps").FIND.%s, 0
for _ = 1, %d do n = n + #room:find(kind) end
return n`, home, kind, findCalls)
			if _, err := r.EvalConsole("Hivemind", src); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := r.EvalConsole("Hivemind", src); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*findCalls), "ns/find")
		})
	}
}
