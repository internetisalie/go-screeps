package lua

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/internetisalie/golua/lib/base"
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

const (
	// consoleTimeLimit bounds one console evaluation. The console is a
	// developer tool outside tick accounting: what it spends is not charged
	// to the bot's bucket. The cap only keeps a runaway expression (an
	// endless loop, a walk over a huge table) from freezing the viewer.
	consoleTimeLimit = time.Second
	maxConsoleOutput = 16 * 1024
	// Tables render this deep, with this many entries per table.
	consoleTableDepth   = 2
	consoleTableEntries = 20
	// A table renders at most this many entries before sorting; the rest
	// are only counted, so a huge Memory table stays cheap to show.
	consoleTableScan = 200
)

var (
	// ErrNoSuchBot reports a console command for a bot the runner does not have.
	ErrNoSuchBot = errors.New("no such bot")
	// ErrConsoleCap reports a console command stopped at consoleTimeLimit.
	ErrConsoleCap = errors.New("console command stopped at its time cap")
)

// EvalConsole runs src in username's VM, like the Screeps console.
//
// It runs between ticks under the step lock, so no tick starts while it does,
// and it works the same whether the simulation is running or paused. Game is
// refreshed to the current world first. Actions queue intents for the next
// tick, and Memory changes persist into the bot's next turn, as in Screeps.
// An evaluation stopped at consoleTimeLimit loses its Memory changes, as an
// interrupted turn does.
//
// src may be an expression (its values are returned) or statements. The
// output is any print() lines followed by the returned values.
func (r *LocalRunner) EvalConsole(username, src string) (string, error) {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	if vm := r.botLocked(username); vm != nil {
		return vm.evalConsole(r.world, src)
	}
	return "", fmt.Errorf("%w: %q", ErrNoSuchBot, username)
}

// ReloadBot reloads a directory bot's scripts now, between ticks, whether or not a file
// changed, keeping Memory. It does nothing for an embedded bot.
func (r *LocalRunner) ReloadBot(username string) error {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return fmt.Errorf("%w: %q", ErrNoSuchBot, username)
	}
	if vm.R == nil {
		return fmt.Errorf("bot VM %q is closed", vm.Username)
	}
	r.world.RLock()
	vm.gameTime = r.world.GameTime
	r.world.RUnlock()
	vm.world = r.world
	if _, err := vm.reload(true); err != nil {
		msg := "reload error: " + luaErrorText(err)
		vm.logError(msg, msg)
		return err
	}
	return nil
}

func (vm *BotVM) evalConsole(world *engine.World, src string) (string, error) {
	if vm.R == nil {
		return "", fmt.Errorf("bot VM %q is closed", vm.Username)
	}
	env := vm.consoleEnv()
	clos, err := vm.compileConsole(src, env)
	if err != nil {
		return "", err
	}
	limit := consoleTimeLimit
	if vm.loadLimit > 0 {
		limit = vm.loadLimit
	}
	ms := uint64(limit / time.Millisecond)
	def := vm.contextDef(ms*cpuUnitsPerMs, ms)

	var out consoleOutput
	vm.console = &out
	defer func() { vm.console = nil }()
	vm.world = world
	snapshotted := false
	th := vm.R.MainThread()
	ctx, err := th.CallContext(def, func() (perr error) {
		defer recoverGoPanic(vm.Username, &perr, vm.releaseWorld)
		var cancel context.CancelFunc
		vm.tickContext, cancel = context.WithTimeout(context.Background(), limit)
		defer func() { cancel(); vm.tickContext = nil }()
		vm.mem.take(tblGet(vm.screepsMod, "Memory"))
		snapshotted = true
		vm.refreshGame(world)
		env.Set(rt.StringValue("Game"), tblGet(vm.screepsMod, "Game"))
		env.Set(rt.StringValue("Memory"), tblGet(vm.screepsMod, "Memory"))
		term := rt.NewTerminationWith(nil, 0, true)
		if callErr := rt.Call(th, rt.FunctionValue(clos), nil, term); callErr != nil {
			return callErr
		}
		for i, v := range term.Etc() {
			if i > 0 {
				out.WriteString("\t")
			}
			out.WriteString(renderConsoleValue(th, v, consoleTableDepth))
		}
		return nil
	})
	if err != nil {
		var termErr rt.ContextTerminationError
		if (ctx != nil && ctx.Status() == rt.StatusKilled) || errors.As(err, &termErr) {
			if snapshotted {
				tblSet(vm.screepsMod, "Memory", vm.mem.restore())
			}
			return out.String(), fmt.Errorf("%w (%v); Memory changes discarded", ErrConsoleCap, limit)
		}
		if errors.Is(err, ErrGoPanic) && snapshotted {
			tblSet(vm.screepsMod, "Memory", vm.mem.restore())
			return out.String(), fmt.Errorf("%w; Memory changes discarded", err)
		}
		return out.String(), err
	}
	return out.String(), nil
}

// consoleEnv is the console's global environment: Game and Memory are
// globals, as in the Screeps console, and other names fall through to the
// bot's globals. It persists, so console-defined globals carry between
// commands without touching the bot's own environment.
func (vm *BotVM) consoleEnv() *rt.Table {
	if vm.consoleGlobals == nil {
		mt := rt.NewTable()
		mt.Set(rt.StringValue("__index"), rt.TableValue(vm.R.GlobalEnv()))
		vm.consoleGlobals = rt.NewTable()
		vm.consoleGlobals.SetMetatable(mt)
	}
	return vm.consoleGlobals
}

// compileConsole reads src as an expression when it is one, so `Game.time`
// prints its value, and as statements otherwise.
func (vm *BotVM) compileConsole(src string, env *rt.Table) (*rt.Closure, error) {
	if clos, err := vm.R.CompileAndLoadLuaChunk("console", []byte("return "+src), rt.TableValue(env)); err == nil {
		return clos, nil
	}
	return vm.R.CompileAndLoadLuaChunk("console", []byte(src), rt.TableValue(env))
}

// consoleOutput collects a console evaluation's print() lines and values,
// up to maxConsoleOutput bytes.
type consoleOutput struct {
	strings.Builder
	cut bool
}

func (o *consoleOutput) add(s string) {
	if o.cut {
		return
	}
	if rem := maxConsoleOutput - o.Len(); len(s) > rem {
		o.Builder.WriteString(s[:max(rem, 0)])
		o.Builder.WriteString("\n… output truncated")
		o.cut = true
		return
	}
	o.Builder.WriteString(s)
}

func (o *consoleOutput) WriteString(s string) { o.add(s) }

// printLine records a print() during a console evaluation.
func (o *consoleOutput) printLine(s string) {
	o.add(s)
	o.add("\n")
}

// renderConsoleValue shows tables as {key = value, ...} down to depth, keys
// sorted; other values (and tables with __tostring) as tostring would.
func renderConsoleValue(t *rt.Thread, v rt.Value, depth int) string {
	tbl, ok := v.TryTable()
	if !ok || hasToString(tbl) {
		if s, ok := v.TryString(); ok {
			return fmt.Sprintf("%q", s)
		}
		s, err := base.ToString(t, v)
		if err != nil {
			return v.TypeName()
		}
		return s
	}
	if depth <= 0 {
		return "{…}"
	}
	type entry struct{ key, val string }
	var entries []entry
	total := 0
	for k, val, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, val, ok = tbl.Next(k) {
		total++
		if len(entries) == consoleTableScan {
			continue
		}
		key, isName := k.TryString()
		if !isName {
			key = "[" + renderConsoleValue(t, k, 0) + "]"
		}
		entries = append(entries, entry{key: key, val: renderConsoleValue(t, val, depth-1)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	var b strings.Builder
	b.WriteString("{")
	for i, e := range entries {
		if i == consoleTableEntries {
			break
		}
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(e.key + " = " + e.val)
	}
	if shown := min(len(entries), consoleTableEntries); total > shown {
		fmt.Fprintf(&b, ", … %d more", total-shown)
	}
	b.WriteString("}")
	return b.String()
}

func hasToString(tbl *rt.Table) bool {
	mt := tbl.Metatable()
	return mt != nil && !mt.Get(rt.StringValue("__tostring")).IsNil()
}
