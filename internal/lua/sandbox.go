package lua

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"
	"time"

	"go-screeps/internal/engine"

	"github.com/internetisalie/golua/lib/base"
	"github.com/internetisalie/golua/lib/mathlib"
	"github.com/internetisalie/golua/lib/packagelib"
	"github.com/internetisalie/golua/lib/stringlib"
	"github.com/internetisalie/golua/lib/tablelib"
	"github.com/internetisalie/golua/lib/utf8lib"
	rt "github.com/internetisalie/golua/runtime"
	"github.com/internetisalie/golua/safeio"
)

const (
	defaultMaxLogs      = 500
	defaultMaxMemory    = TurnMemoryLimit
	cpuUnitsPerMs       = 70_000 // golua units per CPU: ~14 ns per Lua instruction, measured
	loadCPU             = 2000   // CPU for loading a bot's modules, outside tick accounting
	maxLogLineLen       = 4096
	maxVisualsPerTick   = 500
	maxVisualPolyPoints = 256
	maxPathFinderOps    = 20000
	maxPathFinderGoals  = 64
	maxCreepBodyParts   = 50
	maxRequiresPerTick  = 64

	botComplianceFlags = rt.ComplyCpuSafe | rt.ComplyMemSafe | rt.ComplyTimeSafe | rt.ComplyIoSafe
)

// BotVM manages a single sandboxed golua (Lua 5.4) VM for one Screeps player.
type storeRef struct {
	room string
	id   string
}

type BotVM struct {
	// MoveTrace is an optional replay observer, called on the bot's tick goroutine.
	MoveTrace func(MoveSample)
	Username  string
	UserID    string
	R         *rt.Runtime
	cleanup   func()
	CPU       CPUConfig // Screeps-style allowance; see cpu.go
	Bucket    float64   // Game.cpu.bucket, carried between turns
	LastTurn  CPUTurn
	statsMu   sync.RWMutex
	LastCPU   time.Duration
	LastError string
	// Interrupts counts turns cut short at tickLimit.
	Interrupts int
	// failure is the latest run of failed turns, under statsMu; failureKind
	// tells a repeat of it from a new failure (see logError).
	failure        TurnFailure
	failureKind    string
	worldReads     int     // world read locks the running binding holds; see rlockWorld
	loadCPU        float64 // overrides loadCPU and consoleCPU in tests
	turnLimit      float64
	limit          float64 // Game.cpu.limit for this turn, from the GCL at its start
	turnSeq        uint64
	mem            memSnapshot
	console        *consoleOutput // set while a console command runs; collects print()
	consoleGlobals *rt.Table      // the console's environment; see consoleEnv

	// Built-in screeps module table and bot tick entrypoint.
	screepsMod *rt.Table
	htnMod     *rt.Table
	planning   PlanningStats
	loopFn     rt.Callable

	// Source loader configuration (either embedded FS or local directory). The step changes them
	// (setSource) and reads them freely; anyone else reads them through Script, under sourceMu.
	sourceMu      sync.RWMutex
	fsys          fs.FS
	subdir        string
	dirPath       string
	modTimes      map[string]time.Time
	reloaded      *ReloadStatus // the last reload, guarded by statsMu
	lastLoad      ReloadStatus  // CPU and Wall of the last successful main.lua run
	loadedModules map[string]bool
	requireCount  int

	// Per-tick state used by API bindings.
	world       *engine.World
	tickStart   time.Time
	tickContext context.Context      // non-nil only while the bot loop is running
	ents        map[string]*entWrap  // game object wrappers, kept across ticks
	rooms       map[string]*roomWrap // room wrappers, rebuilt each tick
	ownerTbls   map[string]*rt.Table
	wrapSerial  uint64
	storeMeta   map[*rt.Table]storeRef
	entityRoom  map[string]string
	findIDs     map[roomQuery][]string // sorted, unfiltered matches for this tick
	searches    map[string]*PathSearch // each creep's last moveTo search
	// searching is the moveTo search findPathCosts and findPathSteps record into, or nil.
	searching    *PathSearch
	visibleRooms map[string]bool
	roomMeta     map[*rt.Table]string
	visualMeta   map[*rt.Table]string
	visualCount  int

	// Reusable metatables.
	roomMT       *rt.Table
	roomPosMT    *rt.Table
	terrainMT    *rt.Table
	visualMT     *rt.Table
	storeMT      *rt.Table
	creepMT      *rt.Table
	spawnMT      *rt.Table
	towerMT      *rt.Table
	linkMT       *rt.Table
	terminalMT   *rt.Table
	labMT        *rt.Table
	factoryMT    *rt.Table
	powerSpawnMT *rt.Table
	observerMT   *rt.Table
	powerCreepMT *rt.Table
	// routeSection is the Memory table moveTo keeps a path in: "creeps" unless set.
	routeSection string
	marketMT     *rt.Table
	structMT     *rt.Table // every other structure: isActive, destroy
	rampartMT    *rt.Table // ramparts: isActive, destroy, setPublic
	siteMT       *rt.Table // construction sites: remove
	flagMT       *rt.Table
	flags        flagState
	flagsTbl     *rt.Table // this turn's Game.flags

	eventLogs map[string]*rt.Table // this turn's parsed Room.getEventLog results, by room
	segs      segmentState
	costMatMT *rt.Table

	log logBook

	// gameTime is the tick the current turn runs in, for log entries.
	gameTime int64
	// trace is the Lua stack of the last uncaught error (see captureTrace).
	trace   []string
	traceFn *rt.GoFunction
	// aborts records where a turn stopped when a Go panic unwound it: a CPU
	// limit kill or a panic in a binding, which skip the message handler.
	aborts abortTrace
	// ordered replaces next and pairs with a reproducible key order.
	ordered *orderedIter
}

// loadLibs runs loaders and returns their cleanups, last first. It is golua's
// lib.LoadLibs without that package, which would link golib's Go interop,
// iolib, oslib and debuglib into the binary.
func loadLibs(r *rt.Runtime, loaders ...packagelib.Loader) func() {
	var cleanups []func()
	for _, loader := range loaders {
		if cleanup := loader.Run(r); cleanup != nil {
			cleanups = append(cleanups, cleanup)
		}
	}
	return func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}
}

// newSandboxRuntime is a Lua 5.4 runtime with only the safe standard libraries: no io, os,
// debug, file loading or package searchers, leaving package.loaded.
func newSandboxRuntime() (*rt.Runtime, func()) {
	r := rt.New(io.Discard)

	// Open only safe standard libraries (no io, os, debug, golib, runtimelib).
	// packagelib.LibLoader is required by tablelib/stringlib/mathlib/utf8lib registration;
	// all filesystem/loader fields on package are stripped immediately below.
	cleanup := loadLibs(
		r,
		base.LibLoader,
		packagelib.LibLoader,
		tablelib.LibLoader,
		stringlib.LibLoader,
		mathlib.LibLoader,
		utf8lib.LibLoader,
	)

	env := r.GlobalEnv()

	// Remove filesystem / unsafe base globals.
	env.Set(rt.StringValue("dofile"), rt.NilValue)
	env.Set(rt.StringValue("loadfile"), rt.NilValue)
	env.Set(rt.StringValue("collectgarbage"), rt.NilValue)

	// Strip all host filesystem and C/Lua loader hooks from package, leaving only package.loaded.
	if pkgTbl, ok := env.Get(rt.StringValue("package")).TryTable(); ok {
		pkgTbl.Set(rt.StringValue("loadlib"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("searchpath"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("searchers"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("preload"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("path"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("cpath"), rt.NilValue)
		pkgTbl.Set(rt.StringValue("config"), rt.NilValue)
	}

	return r, cleanup
}

// NewBotVM creates a sandboxed Lua 5.4 VM for username/userID with the built-in require("screeps") module.
func NewBotVM(username, userID string) *BotVM {
	r, cleanup := newSandboxRuntime()
	env := r.GlobalEnv()

	vm := &BotVM{
		Username:      username,
		UserID:        userID,
		R:             r,
		cleanup:       cleanup,
		CPU:           DefaultCPUConfig(),
		Bucket:        DefaultCPUConfig().BucketMax,
		loadedModules: make(map[string]bool),
		storeMeta:     make(map[*rt.Table]storeRef, 64),
		entityRoom:    make(map[string]string, 128),
		visibleRooms:  make(map[string]bool, 8),
		roomMeta:      make(map[*rt.Table]string, 8),
		visualMeta:    make(map[*rt.Table]string, 8),
	}

	vm.traceFn = vm.newGoFunc("traceback", vm.captureTrace, 1, false)
	r.AddDebugger(&vm.aborts, rt.HookFlagAbort)
	vm.ordered = installOrderedNext(r, botComplianceFlags)

	// Install sandboxed print() and require(). No Screeps platform globals are placed in _G.
	printFn := vm.newGoFunc("print", vm.luaPrint, 0, true)
	env.Set(rt.StringValue("print"), rt.FunctionValue(printFn))
	env.Set(rt.StringValue("require"), rt.FunctionValue(vm.newGoFunc("require", vm.luaRequire, 1, false)))

	// Build the built-in require("screeps") module and reusable metatables.
	vm.initAPI()

	return vm
}

var noFSAccess = func() *safeio.FSAccess {
	a, err := safeio.Unrestricted.Restrict(nil)
	if err != nil {
		panic("lua sandbox: failed to create restricted FSAccess: " + err.Error())
	}
	return a
}()

// contextDef builds sandbox limits, cpu in golua units. There is no wall-clock
// limit: how long a call takes depends on the machine, so it is a metric
// (TurnSample.Wall), never a reason to stop a bot.
func (vm *BotVM) contextDef(cpu uint64) rt.RuntimeContextDef {
	return rt.RuntimeContextDef{
		HardLimits: rt.RuntimeResources{
			Cpu:    max(cpu, 1),
			Memory: defaultMaxMemory,
		},
		RequiredFlags:  botComplianceFlags,
		FSAccess:       noFSAccess,
		MessageHandler: vm.traceFn,
	}
}

// loadContextLimits bounds module loading and console commands.
func (vm *BotVM) loadContextLimits() uint64 {
	return cpuUnits(cmp.Or(vm.loadCPU, loadCPU))
}

// Stats returns the last tick's CPU duration and error string in a thread-safe manner.
func (vm *BotVM) Stats() (time.Duration, string) {
	vm.statsMu.RLock()
	defer vm.statsMu.RUnlock()
	return vm.LastCPU, vm.LastError
}

// Turn reports the metered cost of the bot's last turn.
func (vm *BotVM) Turn() CPUTurn {
	vm.statsMu.RLock()
	defer vm.statsMu.RUnlock()
	return vm.LastTurn
}

func (vm *BotVM) setStats(cpu time.Duration, errStr string) {
	vm.statsMu.Lock()
	vm.LastCPU = cpu
	vm.LastError = errStr
	vm.statsMu.Unlock()
}

func (vm *BotVM) newGoFunc(name string, fn rt.GoFunctionFunc, nArgs int, hasEtc bool) *rt.GoFunction {
	gf := rt.NewGoFunction(fn, name, nArgs, hasEtc)
	gf.SolemnlyDeclareCompliance(botComplianceFlags)
	return gf
}

// DoString compiles and executes a Lua chunk in the VM's global environment inside a sandboxed CallContext.
func (vm *BotVM) DoString(src string) error {
	if vm.R == nil {
		return fmt.Errorf("bot VM %q is closed", vm.Username)
	}
	clos, err := vm.R.CompileAndLoadLuaChunk("<string>", []byte(src), rt.TableValue(vm.R.GlobalEnv()))
	if err != nil {
		return err
	}
	ctx, err := vm.R.MainThread().CallContext(vm.contextDef(vm.loadContextLimits()), func() (perr error) {
		defer recoverGoPanic(vm.Username, &perr, vm.releaseWorld)
		_, callErr := callRoot(vm.R.MainThread(), rt.FunctionValue(clos))
		return callErr
	})
	if err != nil {
		var termErr rt.ContextTerminationError
		if (ctx != nil && ctx.Status() == rt.StatusKilled) || errors.As(err, &termErr) {
			return fmt.Errorf("%w: %w", context.DeadlineExceeded, err)
		}
		return err
	}
	return nil
}

// Close shuts down the underlying Lua runtime.
func (vm *BotVM) Close() {
	if vm.cleanup != nil {
		vm.cleanup()
		vm.cleanup = nil
	}
	if vm.R != nil {
		vm.R.Close(nil)
		vm.R = nil
	}
}

// AppendEntry adds an entry to the VM's log ring buffer.
func (vm *BotVM) AppendEntry(e LogEntry) {
	vm.appendEntry(e)
}

// appendEntry adds e to the log and returns it as stored, numbered.
func (vm *BotVM) appendEntry(e LogEntry) LogEntry { return vm.log.add(e) }

// LogEntries returns a thread-safe copy of the buffered log, oldest first.
func (vm *BotVM) LogEntries() []LogEntry { return vm.log.entries() }

// Logs returns the buffered log as plain-text lines (LogEntry.String).
func (vm *BotVM) Logs() []string {
	entries := vm.LogEntries()
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.String()
	}
	return out
}

func (vm *BotVM) luaPrint(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	args := c.Etc()
	t.RequireCPU(uint64(len(args)*10 + 10))
	var b strings.Builder
	for i, v := range args {
		if i > 0 {
			if b.Len() >= maxLogLineLen {
				break
			}
			b.WriteByte('\t')
		}
		s, err := base.ToString(t, v)
		if err != nil {
			s = v.TypeName()
		}
		rem := maxLogLineLen - b.Len()
		if rem <= 0 {
			break
		}
		if len(s) > rem {
			b.WriteString(s[:rem])
			break
		}
		b.WriteString(s)
	}
	msg := b.String()
	if vm.console != nil {
		vm.console.printLine(msg)
		return c.Next(), nil
	}
	vm.AppendEntry(vm.printEntry(msg))
	return c.Next(), nil
}

// callRoot calls fn from a root of its own, as a turn, a load or a console
// command starts. rt.Call1 roots a call at the thread's current continuation,
// which after a call that failed is still the frame that failed: the next
// call's stack would lead back into it, so its traceback would go on into the
// last failure's frames, and keep them alive.
func callRoot(th *rt.Thread, fn rt.Value, args ...rt.Value) (rt.Value, error) {
	term := rt.NewTerminationWith(nil, 1, false)
	if err := rt.Call(th, fn, args, term); err != nil {
		return rt.NilValue, err
	}
	return term.Get(0), nil
}

// callLoop runs the bot's loop, then saves RawMemory segments, as the driver does, even when
// the loop raised.
func (vm *BotVM) callLoop(th *rt.Thread) error {
	if vm.loopFn == nil {
		return nil
	}
	_, err := callRoot(th, rt.FunctionValue(vm.loopFn), tblGet(vm.screepsMod, "Game"), tblGet(vm.screepsMod, "Memory"))
	if segErr := vm.saveSegments(); err == nil {
		err = segErr
	}
	return err
}

// turnError names a failed turn for the log and TurnFailure. A turn that
// ended part way, killed at the CPU limit or by a Go panic, loses its Memory
// changes; a killed one also counts as interrupted and as using its whole limit.
func (vm *BotVM) turnError(err error, ctx rt.RuntimeContext, turn *CPUTurn, snapshotted bool) (logMsg, kind string, outErr error) {
	logMsg, kind = luaErrorText(err), luaErrorText(err)
	var termErr rt.ContextTerminationError
	killed := (ctx != nil && ctx.Status() == rt.StatusKilled) || errors.As(err, &termErr)
	switch {
	case killed:
		logMsg = fmt.Sprintf("CPU limit exceeded (%.0f CPU); turn stopped, Memory changes discarded", turn.TickLimit)
		kind = "cpu limit"
		turn.Interrupted = true
		turn.Used = max(turn.Used, turn.TickLimit)
		err = fmt.Errorf("%w: %w", ErrCPULimit, err)
	case errors.Is(err, ErrGoPanic):
		// The binding stopped part way, so Memory may be half updated.
		logMsg += "; Memory changes discarded"
		kind = "go panic"
	default:
		return logMsg, kind, err
	}
	if vm.trace == nil {
		// The unwinding skipped the message handler; the abort hook saw
		// the frame that was running.
		vm.trace = vm.aborts.trace
	}
	if snapshotted {
		tblSet(vm.screepsMod, "Memory", vm.mem.restore())
	}
	return logMsg, kind, err
}

// RunTick executes one tick of the bot's exported loop(Game, Memory) function against world.
// The whole turn, Game preparation included, is metered against Game.cpu.tickLimit
// (see cpu.go). An interrupted turn keeps its intents and loses its Memory changes.
func (vm *BotVM) RunTick(world *engine.World) error {
	if vm.R == nil {
		return fmt.Errorf("bot VM %q is closed", vm.Username)
	}

	world.RLock()
	vm.gameTime = world.GameTime
	gcl, _, _ := world.UserGCLInfoLocked(vm.UserID)
	world.RUnlock()
	vm.limit = vm.CPU.normalized().limitAt(gcl)
	vm.trace = nil
	vm.aborts.trace = nil
	vm.ordered.reset()

	// Check for disk hot-reload before refreshing Game and calling loop().
	if vm.dirPath != "" {
		if _, err := vm.CheckReload(); err != nil {
			vm.setStats(0, err.Error())
			msg := "reload error: " + luaErrorText(err)
			vm.logError(msg, msg)
			return err
		}
	}

	vm.world = world
	vm.tickStart = time.Now()
	limit := vm.tickLimit()
	vm.turnLimit = limit
	def := vm.contextDef(cpuUnits(limit))
	snapshotted := false
	th := vm.R.MainThread()
	ctx, err := th.CallContext(def, func() (perr error) {
		defer recoverGoPanic(vm.Username, &perr, vm.releaseWorld)
		var cancel context.CancelFunc
		vm.tickContext, cancel = context.WithCancel(context.Background())
		defer func() { cancel(); vm.tickContext = nil }()
		th.RequireCPU(chargeTurn)
		vm.mem.take(tblGet(vm.screepsMod, "Memory"))
		snapshotted = true
		th.RequireCPU(uint64(vm.mem.values) * chargeMemValue)
		vm.refreshGame(world)
		return vm.callLoop(th)
	})
	elapsed := time.Since(vm.tickStart)

	vm.turnSeq++
	turn := CPUTurn{Seq: vm.turnSeq, TickLimit: limit}
	if ctx != nil {
		used := ctx.UsedResources()
		turn.Used, turn.Alloc = unitsCPU(used.Cpu), used.Memory
	}
	logMsg, kind := "", ""
	if err != nil {
		logMsg, kind, err = vm.turnError(err, ctx, &turn, snapshotted)
	}
	vm.settleBucket(turn.Used)
	turn.Bucket = vm.Bucket
	vm.statsMu.Lock()
	vm.LastTurn = turn
	if turn.Interrupted {
		vm.Interrupts++
	}
	vm.statsMu.Unlock()

	if err != nil {
		vm.setStats(elapsed, err.Error())
		vm.logError(kind, logMsg)
		return err
	}

	vm.setStats(elapsed, "")
	vm.turnSucceeded()
	return nil
}
