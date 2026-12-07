package lua

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"sync"
	"time"

	"go-screeps/internal/engine"

	"github.com/internetisalie/golua/lib/base"
	rt "github.com/internetisalie/golua/runtime"
)

// NPCScript is an engine.NPCController whose AI is a Lua script: main.lua returns a function
// (or a table with a tick function) that the engine calls once a tick for each room holding
// the NPC user's spawned creeps that no stronghold drives, with the npc table described in
// docs/npc-scripts.md. The script runs in the bots' sandbox, under its own CPU limit per call;
// a call that raises or runs out of CPU keeps the intents queued before it stopped.
//
// Only creep memory (npc.getMemory / npc.setMemory) is saved with the world. Lua globals
// last as long as the process.
type NPCScript struct {
	user    string
	fsys    fs.FS
	r       *rt.Runtime
	cleanup func()
	tickFn  rt.Value
	api     *rt.Table
	ordered *orderedIter

	// CPU is the budget of one call, in ms of the bots' CPU.
	CPU float64
	// OnError, if set, hears each error that differs from the one before.
	OnError func(msg string)

	log     logBook
	traceFn *rt.GoFunction
	trace   []string // the Lua stack of the last uncaught error

	mu        sync.Mutex
	lastError string
	lastText  string
	turn      NPCTurn

	// During a call.
	v      *engine.NPCView
	tables map[string]*rt.Table
}

// NPCTurn is what an NPCScript did in one tick, over every room it ran in.
type NPCTurn struct {
	Seq         uint64 // counts the ticks the script ran in, from 1
	Tick        int64
	Calls       int           // rooms run
	Used        float64       // CPU, summed over the rooms
	Wall        time.Duration // wall time, summed over the rooms
	Alloc       uint64        // bytes allocated, summed over the rooms (CPUTurn.Alloc)
	Interrupted bool          // a call ran out of CPU
	Failed      bool          // a call raised
}

const (
	defaultNPCScriptCPU = 50
	npcHelperCPU        = 5000 // golua units charged for each path helper call
)

// NewNPCScript loads main.lua from fsys, which holds the script's modules at its root, to
// drive user's creeps.
func NewNPCScript(user string, fsys fs.FS) (*NPCScript, error) {
	r, cleanup := newSandboxRuntime()
	s := &NPCScript{user: user, fsys: fsys, r: r, cleanup: cleanup, CPU: defaultNPCScriptCPU}
	s.ordered = installOrderedNext(r, botComplianceFlags)
	s.traceFn = s.fn("traceback", s.captureTrace, 1, false)
	env := r.GlobalEnv()
	env.Set(rt.StringValue("print"), rt.FunctionValue(s.fn("print", s.luaPrint, 0, true)))
	env.Set(rt.StringValue("require"), rt.FunctionValue(s.fn("require", s.luaRequire, 1, false)))
	s.api = s.newAPI()

	data, err := fs.ReadFile(fsys, "main.lua")
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("load main.lua: %w", err)
	}
	clos, err := r.CompileAndLoadLuaChunk("main.lua", data, rt.TableValue(env))
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("compile main.lua: %w", err)
	}
	ms := uint64(loadTimeLimit / time.Millisecond)
	var res rt.Value
	_, err = r.MainThread().CallContext(s.contextDef(ms*cpuUnitsPerMs, ms), func() (perr error) {
		defer recoverGoPanic("npc", &perr, nil)
		var callErr error
		res, callErr = callRoot(r.MainThread(), rt.FunctionValue(clos))
		return callErr
	})
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("execute main.lua: %w", err)
	}
	fn := extractTickFn(res)
	if fn == nil {
		cleanup()
		return nil, errors.New("main.lua must return a function or a table with tick")
	}
	s.tickFn = rt.FunctionValue(fn)
	return s, nil
}

func extractTickFn(res rt.Value) rt.Callable {
	if fn, ok := res.TryCallable(); ok {
		return fn
	}
	if tbl, ok := res.TryTable(); ok {
		if fn, ok := tblGet(tbl, "tick").TryCallable(); ok {
			return fn
		}
	}
	return nil
}

func (s *NPCScript) contextDef(cpu, wallMs uint64) rt.RuntimeContextDef {
	return rt.RuntimeContextDef{
		HardLimits:     rt.RuntimeResources{Cpu: max(cpu, 1), Memory: defaultMaxMemory, Millis: max(wallMs, 1)},
		RequiredFlags:  botComplianceFlags,
		FSAccess:       noFSAccess,
		MessageHandler: s.traceFn,
	}
}

// captureTrace records the Lua stack where an error was raised, as BotVM's does.
func (s *NPCScript) captureTrace(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	s.trace = luaTrace(c.Next())
	return c.PushingNext1(t.Runtime, c.Arg(0)), nil
}

// User is the NPC user the script drives.
func (s *NPCScript) User() string { return s.user }

// Name is the NPC user's name, as its log entries and the viewer show it.
func (s *NPCScript) Name() string { return engine.NPCUsername(s.user) }

// Tick runs the script over one room.
func (s *NPCScript) Tick(v *engine.NPCView) {
	if s.r == nil {
		return
	}
	s.v, s.tables = v, map[string]*rt.Table{}
	defer func() { s.v, s.tables = nil, nil; s.ordered.reset() }()
	tblSet(s.api, "room", rt.StringValue(v.Room()))
	tblSet(s.api, "time", rt.IntValue(v.GameTime()))

	wallMs := uint64(math.Ceil(2*s.CPU)) + 10
	th := s.r.MainThread()
	s.trace = nil
	start := time.Now()
	ctx, err := th.CallContext(s.contextDef(cpuUnits(s.CPU), wallMs), func() (perr error) {
		defer recoverGoPanic(s.Name(), &perr, nil)
		_, callErr := callRoot(th, s.tickFn, rt.TableValue(s.api))
		return callErr
	})
	killed := err != nil && ((ctx != nil && ctx.Status() == rt.StatusKilled) || errors.As(err, new(rt.ContextTerminationError)))
	s.mu.Lock()
	if s.turn.Tick != v.GameTime() || s.turn.Seq == 0 {
		s.turn = NPCTurn{Seq: s.turn.Seq + 1, Tick: v.GameTime()}
	}
	s.turn.Calls++
	s.turn.Wall += time.Since(start)
	if ctx != nil {
		used := ctx.UsedResources()
		s.turn.Used += unitsCPU(used.Cpu)
		s.turn.Alloc += used.Memory
	}
	s.turn.Interrupted = s.turn.Interrupted || killed
	s.turn.Failed = s.turn.Failed || (err != nil && !killed)
	s.mu.Unlock()
	if err != nil {
		if killed {
			err = fmt.Errorf("%w: %w", context.DeadlineExceeded, err)
		}
		s.failed(v, luaErrorText(err))
	}
}

// failed records a call's error: in the log, with its Lua stack, and as LastError.
func (s *NPCScript) failed(v *engine.NPCView, text string) {
	s.log.add(LogEntry{Tick: v.GameTime(), Level: LogError, Bot: s.Name(), Room: v.Room(), Message: text, Trace: s.trace})
	s.trace = nil
	s.mu.Lock()
	repeat := text == s.lastText
	s.lastError, s.lastText = fmt.Sprintf("%s at %d: %s", v.Room(), v.GameTime(), text), text
	msg := s.lastError
	s.mu.Unlock()
	if s.OnError != nil && !repeat {
		s.OnError(msg)
	}
}

// Turn is the script's latest tick.
func (s *NPCScript) Turn() NPCTurn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn
}

// LogEntries are the script's print() lines and errors, oldest first.
func (s *NPCScript) LogEntries() []LogEntry { return s.log.entries() }

// LastError is the last call's error, kept until another call fails.
func (s *NPCScript) LastError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastError
}

// Close shuts the runtime down.
func (s *NPCScript) Close() {
	if s.cleanup != nil {
		s.cleanup()
	}
	s.r, s.cleanup = nil, nil
}

func (s *NPCScript) fn(name string, f rt.GoFunctionFunc, nArgs int, etc bool) *rt.GoFunction {
	g := rt.NewGoFunction(f, name, nArgs, etc)
	g.SolemnlyDeclareCompliance(botComplianceFlags)
	return g
}

func (s *NPCScript) luaPrint(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	line := ""
	for i, a := range c.Etc() {
		if i > 0 {
			line += " "
		}
		str, err := base.ToString(t, a)
		if err != nil {
			str = a.TypeName()
		}
		line += str
	}
	if len(line) > maxLogLineLen {
		line = line[:maxLogLineLen]
	}
	tick := int64(0)
	if s.v != nil {
		tick = s.v.GameTime()
	}
	e := printEntry(s.Name(), tick, line)
	if e.Room == "" && s.v != nil {
		e.Room = s.v.Room() // the room the call is for
	}
	s.log.add(e)
	return c.Next(), nil
}

// luaRequire loads a module from the script's files once, as package.loaded keeps it.
func (s *NPCScript) luaRequire(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	var loaded *rt.Table
	if pkg, ok := s.r.GlobalEnv().Get(rt.StringValue("package")).TryTable(); ok {
		loaded, _ = pkg.Get(rt.StringValue("loaded")).TryTable()
	}
	if loaded != nil {
		if v := loaded.Get(rt.StringValue(name)); rt.Truth(v) {
			return c.PushingNext1(t.Runtime, v), nil
		}
	}
	rel, err := sanitizeModulePath(name)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %w", name, err)
	}
	t.RequireCPU(5000)
	data, err := fs.ReadFile(s.fsys, rel)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %w", name, err)
	}
	t.RequireSize(uintptr(len(data)))
	clos, err := s.r.CompileAndLoadLuaChunk(rel, data, rt.TableValue(s.r.GlobalEnv()))
	if err != nil {
		return nil, fmt.Errorf("require(%q): %w", name, err)
	}
	res, err := rt.Call1(t, rt.FunctionValue(clos))
	if err != nil {
		return nil, err
	}
	if res.IsNil() {
		res = rt.BoolValue(true)
	}
	if loaded != nil {
		loaded.Set(rt.StringValue(name), res)
	}
	return c.PushingNext1(t.Runtime, res), nil
}
