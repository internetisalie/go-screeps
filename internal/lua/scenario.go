package lua

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"

	rt "github.com/internetisalie/golua/runtime"

	"github.com/internetisalie/golua/lib/base"
	"github.com/internetisalie/golua/lib/mathlib"
	"github.com/internetisalie/golua/lib/packagelib"
	"github.com/internetisalie/golua/lib/stringlib"
	"github.com/internetisalie/golua/lib/tablelib"
	"github.com/internetisalie/golua/lib/utf8lib"

	"go-screeps/internal/engine"
)

// Scenarios are Lua test files run against the real engine and real bot code. A file defines
// global test_* functions, Lunity style; each runs in a fresh, empty world that it builds with
// the sim module (a global, also require("sim")), which bots never see:
//
//	sim.world{room=, seed=}          the generated sector W10N10–W0N0, before any other room
//	sim.develop{rcl=, gcl=, energy=, mineral=, hub=} the attached bots' rooms built out by their planners
//	sim.stock(room, {res = amount})  resources added to the room owner's storage (or terminal)
//	sim.raid{room=, x=, y=, kinds={...}, boosted=} invaders in on the edge nearest (x, y)
//	sim.mineral{room=, amount=}      the room's mineral set to hold amount (0: mined out)
//	sim.room(name, {rows = {...}, controller = {x, y} | false, sources = {{x, y}, ...},
//	         minerals = {{x, y, amount=, type=}, ...}})
//	sim.bot(user, code, room, opts?) attach bot code (a ScenarioBots key) owning room; opts.level sets the RCL, opts.spawn = {x, y} moves its spawn
//	sim.claim(user, room, opts?)     a further room for user's bot, with a spawn; opts as sim.bot's
//	sim.creep{user=, room=, x=, y=, body={...}, name=, memory={...}} -> name
//	sim.structure{user=, room=, x=, y=, type=} -> id of a finished structure
//	sim.resource{room=, x=, y=, amount=} -> id of a dropped energy pile
//	sim.power(user[, add])           power processed added to the user's total (its GPL); returns the total
//	sim.tick([n])                    run n ticks (default 1): bots, then the engine
//	sim.get(name) -> {room, x, y, fatigue, hits, user} | nil (a creep or a power creep in the world)
//	sim.memory(user[, patch]) -> copy of the bot's Memory, after merging patch's top-level keys
//	sim.time() -> Game.time as the bots see it
//
// A room defaults to all plain terrain with a controller at 25,25 and no sources. A bot
// runtime error fails the test, as does any Lua error in it. An optional global before() runs
// ahead of each test.

// ScenarioBot is bot code a scenario attaches with sim.bot.
type ScenarioBot struct {
	FS     fs.FS
	Subdir string
}

// ScenarioTest is a test_* function of a scenario file.
type ScenarioTest struct {
	Name string
	Line int
}

// ScenarioEvent is one line of Lunar's Lunity test protocol (JSON, one object per line).
type ScenarioEvent struct {
	Event    string `json:"event"`
	Name     string `json:"name"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Duration int64  `json:"duration,omitempty"`
	Message  string `json:"message,omitempty"`
	Trace    string `json:"trace,omitempty"`
}

// maxScenarioTicks bounds one test, so a wait loop that never ends fails rather than hangs.
const maxScenarioTicks = 20000

var scenarioTestDecl = regexp.MustCompile(`(?m)^[ \t]*(?:function[ \t]+(test_[A-Za-z0-9_]*)[ \t]*\(|(test_[A-Za-z0-9_]*)[ \t]*=[ \t]*function\b)`)

// ScenarioTests lists the test_* functions declared at the start of a line in src, in order.
func ScenarioTests(src []byte) []ScenarioTest {
	var out []ScenarioTest
	for _, m := range scenarioTestDecl.FindAllSubmatchIndex(src, -1) {
		name := ""
		switch {
		case m[2] >= 0:
			name = string(src[m[2]:m[3]])
		case m[4] >= 0:
			name = string(src[m[4]:m[5]])
		}
		line := 1 + strings.Count(string(src[:m[0]]), "\n")
		out = append(out, ScenarioTest{Name: name, Line: line})
	}
	return out
}

// RunScenarioFile runs every test in a scenario file, emitting Lunity events, and returns how
// many failed. only, when non-empty, limits the run to those test names.
func RunScenarioFile(path string, src []byte, bots map[string]ScenarioBot, only []string, emit func(ScenarioEvent), log io.Writer) int {
	suite := path
	emit(ScenarioEvent{Event: "suite_start", Name: suite, File: path})
	failed := 0
	for _, t := range ScenarioTests(src) {
		if len(only) > 0 && !slices.Contains(only, t.Name) {
			continue
		}
		emit(ScenarioEvent{Event: "test_start", Name: t.Name, File: path, Line: t.Line})
		start := time.Now()
		err := RunScenarioTest(path, src, t.Name, bots, log)
		ms := time.Since(start).Milliseconds()
		if err != nil {
			failed++
			emit(ScenarioEvent{Event: "test_fail", Name: t.Name, File: path, Line: t.Line, Duration: ms, Message: err.Error()})
			continue
		}
		emit(ScenarioEvent{Event: "test_pass", Name: t.Name, File: path, Line: t.Line, Duration: ms})
	}
	emit(ScenarioEvent{Event: "suite_end", Name: suite, File: path})
	return failed
}

// RunScenarioTest runs one test function of a scenario file in a fresh world. print output
// goes to log.
func RunScenarioTest(path string, src []byte, test string, bots map[string]ScenarioBot, log io.Writer) error {
	runner := NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	_, err := runScenarioFunc(runner, path, src, test, bots, log)
	return err
}

// runScenarioFunc runs the global function fn of a scenario file, after before(), on runner,
// building its world with the sim module, and returns the bots sim.bot attached.
func runScenarioFunc(runner *LocalRunner, path string, src []byte, fn string, bots map[string]ScenarioBot, log io.Writer) ([]SceneBot, error) {
	if log == nil {
		log = io.Discard
	}
	h := &scenarioHost{runner: runner, world: runner.World(), bots: bots}

	r := rt.New(log)
	defer loadLibs(r, base.LibLoader, packagelib.LibLoader, tablelib.LibLoader,
		stringlib.LibLoader, mathlib.LibLoader, utf8lib.LibLoader)()
	installOrderedNext(r, 0)
	simMod := h.module()
	r.GlobalEnv().Set(rt.StringValue("sim"), rt.TableValue(simMod))
	if loaded, ok := tblGet(r.GlobalEnv(), "package").TryTable(); ok {
		if l, ok := tblGet(loaded, "loaded").TryTable(); ok {
			tblSet(l, "sim", rt.TableValue(simMod))
		}
	}

	chunk, err := r.CompileAndLoadLuaChunk(path, src, rt.TableValue(r.GlobalEnv()))
	if err != nil {
		return nil, err
	}
	th := r.MainThread()
	if _, err := callRoot(th, rt.FunctionValue(chunk)); err != nil {
		return nil, scenarioError(err)
	}
	if before := tblGet(r.GlobalEnv(), "before"); !before.IsNil() {
		if _, err := callRoot(th, before); err != nil {
			return nil, scenarioError(err)
		}
	}
	f := tblGet(r.GlobalEnv(), fn)
	if f.IsNil() {
		return nil, fmt.Errorf("%s: no global function %s", path, fn)
	}
	if _, err := callRoot(th, f); err != nil {
		return nil, scenarioError(err)
	}
	return h.attached, nil
}

// scenarioError strips golua's "error: " prefix, leaving "file:line: message".
func scenarioError(err error) error {
	if e, ok := rt.AsError(err); ok {
		if s, ok := e.Value().TryString(); ok {
			return errors.New(s)
		}
	}
	return err
}

type scenarioHost struct {
	runner   *LocalRunner
	world    *engine.World
	bots     map[string]ScenarioBot
	ticks    int
	attached []SceneBot // the bots sim.bot attached, in order
}

func (h *scenarioHost) module() *rt.Table {
	mod := rt.NewTable()
	def := func(name string, nArgs int, fn func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error)) {
		tblSet(mod, name, rt.FunctionValue(rt.NewGoFunction(func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
			next, err := fn(t, c)
			if err != nil {
				return nil, rt.NewError(rt.StringValue("sim."+name+": "+err.Error())).AddContext(c, -1)
			}
			return next, nil
		}, "sim."+name, nArgs, false)))
	}
	def("world", 1, h.generate)
	def("develop", 1, h.develop)
	def("stock", 2, h.stock)
	def("raid", 1, h.raid)
	def("mineral", 1, h.mineral)
	def("room", 2, h.room)
	def("bot", 4, h.bot)
	def("claim", 3, h.claim)
	def("creep", 1, h.creep)
	def("site", 1, h.site)
	def("structure", 1, h.structure)
	def("resource", 1, h.resource)
	def("deposit", 1, h.deposit)
	def("powerBank", 1, h.powerBank)
	def("order", 1, h.order)
	def("credits", 2, h.credits)
	def("power", 2, h.power)
	def("tick", 1, h.tick)
	def("get", 1, h.get)
	def("must", 1, h.must)
	def("structures", 1, h.structures)
	def("memory", 2, h.memory)
	def("time", 0, func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		h.world.RLock()
		now := h.world.GameTime
		h.world.RUnlock()
		return c.PushingNext1(t.Runtime, rt.IntValue(now)), nil
	})
	return mod
}

func fieldInt(t *rt.Table, key string) (int, bool) {
	f, ok := rt.ToFloat(tblGet(t, key))
	return int(f), ok
}

func fieldXY(v rt.Value) (*[2]int, error) {
	t, ok := v.TryTable()
	if !ok {
		return nil, errors.New("want {x, y}")
	}
	x, okx := rt.ToFloat(tblGetInt(t, 1))
	y, oky := rt.ToFloat(tblGetInt(t, 2))
	if !okx || !oky {
		x, okx = rt.ToFloat(tblGet(t, "x"))
		y, oky = rt.ToFloat(tblGet(t, "y"))
	}
	if !okx || !oky {
		return nil, errors.New("want {x, y}")
	}
	return &[2]int{int(x), int(y)}, nil
}

func (h *scenarioHost) room(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	f := engine.FixtureRoom{Controller: &[2]int{25, 25}}
	if opts, ok := argAt(c, 1).TryTable(); ok {
		if f, err = fixtureRoomOpts(f, opts); err != nil {
			return nil, err
		}
	}
	if _, err := h.world.AddFixtureRoom(name, f); err != nil {
		return nil, err
	}
	return c.Next(), nil
}

// fixtureRoomOpts reads sim.room's options table into f.
func fixtureRoomOpts(f engine.FixtureRoom, opts *rt.Table) (engine.FixtureRoom, error) {
	var err error
	if rows, ok := tblGet(opts, "rows").TryTable(); ok {
		for i := 1; ; i++ {
			s, ok := tblGetInt(rows, i).TryString()
			if !ok {
				break
			}
			f.Rows = append(f.Rows, s)
		}
	}
	v := tblGet(opts, "controller")
	if b, isBool := v.TryBool(); isBool && !b {
		f.Controller = nil
	} else if !v.IsNil() {
		if f.Controller, err = fieldXY(v); err != nil {
			return f, fmt.Errorf("controller: %w", err)
		}
	}
	if srcs, ok := tblGet(opts, "sources").TryTable(); ok {
		for i := 1; !tblGetInt(srcs, i).IsNil(); i++ {
			p, err := fieldXY(tblGetInt(srcs, i))
			if err != nil {
				return f, fmt.Errorf("sources[%d]: %w", i, err)
			}
			f.Sources = append(f.Sources, *p)
		}
	}
	if mins, ok := tblGet(opts, "minerals").TryTable(); ok {
		for i := 1; !tblGetInt(mins, i).IsNil(); i++ {
			v := tblGetInt(mins, i)
			p, err := fieldXY(v)
			if err != nil {
				return f, fmt.Errorf("minerals[%d]: %w", i, err)
			}
			t, _ := v.TryTable()
			amount, _ := fieldInt(t, "amount")
			kind, _ := tblGet(t, "type").TryString()
			f.Minerals = append(f.Minerals, engine.FixtureMineral{At: *p, Type: kind, Amount: amount})
		}
	}
	return f, nil
}

func (h *scenarioHost) bot(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.CheckNArgs(3); err != nil {
		return nil, err
	}
	user, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	code, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	room, err := c.StringArg(2)
	if err != nil {
		return nil, err
	}
	b, ok := h.bots[code]
	if !ok {
		names := make([]string, 0, len(h.bots))
		for k := range h.bots {
			names = append(names, k)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("no bot code %q (have %s)", code, strings.Join(names, ", "))
	}
	if err := h.runner.AttachEmbeddedBot(user, room, b.FS, b.Subdir); err != nil {
		return nil, err
	}
	h.attached = append(h.attached, SceneBot{User: user, Code: code, Room: strings.ToUpper(room)})
	if c.NArgs() > 3 {
		if err := h.setLevel(c, room); err != nil {
			return nil, err
		}
		if err := h.setSpawn(c, user, room); err != nil {
			return nil, err
		}
	}
	return c.Next(), nil
}

// claim gives user's bot a further room: its controller and a spawn, as SpawnBot lays them out,
// and opts as sim.bot's.
func (h *scenarioHost) claim(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}
	user, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	room, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	if h.botVM(user) == nil {
		return nil, fmt.Errorf("%s has no bot", user)
	}
	if _, err := h.world.SpawnBot(user, room); err != nil {
		return nil, err
	}
	if c.NArgs() > 2 {
		if err := h.setLevel(c, room); err != nil {
			return nil, err
		}
	}
	return c.Next(), nil
}

// setLevel applies sim.bot's opts.level to the controller of room.
func (h *scenarioHost) setLevel(c *rt.GoCont, room string) error {
	opts, err := c.TableArg(c.NArgs() - 1)
	if err != nil {
		return err
	}
	level, ok := fieldInt(opts, "level")
	if !ok {
		return nil
	}
	if level < 1 || level > 8 {
		return fmt.Errorf("level %d out of range", level)
	}
	h.world.Lock()
	defer h.world.Unlock()
	ctrl := h.world.Rooms[room].FindController()
	if ctrl == nil {
		return fmt.Errorf("room %s has no controller", room)
	}
	ctrl.Level, ctrl.Progress, ctrl.ProgressTotal = level, 0, engine.ControllerLevels[level]
	return nil
}

// setSpawn applies sim.bot's opts.spawn, {x, y}, moving the bot's spawn there.
func (h *scenarioHost) setSpawn(c *rt.GoCont, user, room string) error {
	opts, err := c.TableArg(3)
	if err != nil {
		return err
	}
	v := tblGet(opts, "spawn")
	if v.IsNil() {
		return nil
	}
	at, err := fieldXY(v)
	if err != nil {
		return fmt.Errorf("spawn: %w", err)
	}
	return h.world.MoveFixtureSpawn(user, room, at[0], at[1])
}

func (h *scenarioHost) botVM(user string) *BotVM {
	for _, vm := range h.runner.Bots() {
		if vm.Username == user {
			return vm
		}
	}
	return nil
}

func (h *scenarioHost) creep(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	user, _ := tblGet(spec, "user").TryString()
	room, _ := tblGet(spec, "room").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	if user == "" || room == "" || !okx || !oky {
		return nil, errors.New("want {user=, room=, x=, y=, body={...}}")
	}
	parts := bodyParts(spec)
	name, _ := tblGet(spec, "name").TryString()
	if name == "" {
		name = fmt.Sprintf("%s_%d_%d_%d", user, x, y, len(parts))
	}
	mem, hasMem := tblGet(spec, "memory").TryTable()
	var vm *BotVM
	if hasMem {
		if vm = h.botVM(user); vm == nil {
			return nil, fmt.Errorf("creep %s: memory given but %s has no bot", name, user)
		}
	}
	e, err := h.world.PlaceCreep(user, room, name, x, y, parts)
	if err != nil {
		return nil, err
	}
	if ttl, ok := fieldInt(spec, "ttl"); ok {
		h.world.Lock()
		e.AgeTime = h.world.GameTime + int64(ttl)
		h.world.Unlock()
	}
	if energy, ok := fieldInt(spec, "energy"); ok {
		h.world.Lock()
		if e.Store == nil {
			e.Store = map[string]int{}
		}
		e.Store[engine.ResourceEnergy] = energy
		h.world.Unlock()
	}
	if hasMem {
		if err := setCreepMemory(vm, name, mem); err != nil {
			return nil, err
		}
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(name)), nil
}

// site places a construction site, {user=, room=, x=, y=, type=}, and returns its id.
func (h *scenarioHost) site(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	user, _ := tblGet(spec, "user").TryString()
	room, _ := tblGet(spec, "room").TryString()
	kind, _ := tblGet(spec, "type").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	if user == "" || room == "" || kind == "" || !okx || !oky {
		return nil, errors.New("want {user=, room=, x=, y=, type=}")
	}
	id, code := h.world.CreateConstructionSite(h.world.EnsureUser(user), room, x, y, kind)
	if code != engine.OK {
		return nil, fmt.Errorf("site %s at %s %d,%d: error %d", kind, room, x, y, code)
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(id)), nil
}

// structure places a finished structure, {user=, room=, x=, y=, type=, energy=}, and returns its id.
func (h *scenarioHost) structure(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	user, _ := tblGet(spec, "user").TryString()
	room, _ := tblGet(spec, "room").TryString()
	kind, _ := tblGet(spec, "type").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	if user == "" || room == "" || kind == "" || !okx || !oky {
		return nil, errors.New("want {user=, room=, x=, y=, type=}")
	}
	id, err := h.world.AddFixtureStructure(user, room, kind, x, y)
	if err != nil {
		return nil, err
	}
	if energy, ok := fieldInt(spec, "energy"); ok {
		h.world.Lock()
		e := h.world.Rooms[room].Entities[id]
		if e.Store == nil {
			e.Store = map[string]int{}
		}
		e.Store[engine.ResourceEnergy] = energy
		h.world.Unlock()
	}
	if store, ok := tblGet(spec, "store").TryTable(); ok {
		h.world.Lock()
		e := h.world.Rooms[room].Entities[id]
		for k, v, ok := store.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = store.Next(k) {
			res, _ := k.TryString()
			if n, ok := rt.ToInt(v); ok && res != "" {
				e.AddStore(res, int(n))
			}
		}
		h.world.Unlock()
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(id)), nil
}

// resource drops energy, {room=, x=, y=, amount=}, and returns the pile's id.
func (h *scenarioHost) resource(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	amount, oka := fieldInt(spec, "amount")
	if room == "" || !okx || !oky || !oka {
		return nil, errors.New("want {room=, x=, y=, amount=}")
	}
	id, err := h.world.AddFixtureResource(room, x, y, amount)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(id)), nil
}

// deposit is sim.deposit{room, x, y, harvested}: a deposit of the highway room's type,
// harvested times over already, at (x, y) or with neither the open tile nearest the room's
// middle; returns its id and tile.
func (h *scenarioHost) deposit(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	harvested, _ := fieldInt(spec, "harvested")
	if room == "" {
		return nil, errors.New("want {room=, x=, y=, harvested=}")
	}
	if !okx || !oky { // the open tile nearest the room's middle
		var ok bool
		if x, y, ok = h.openTileNear(room, 25, 25); !ok {
			return nil, fmt.Errorf("%s has no open tile", room)
		}
	}
	id, err := h.world.AddFixtureDeposit(room, x, y, harvested)
	if err != nil {
		return nil, err
	}
	return c.PushingNext(t.Runtime, rt.StringValue(id), rt.IntValue(int64(x)), rt.IntValue(int64(y))), nil
}

// powerBank is sim.powerBank{room, x, y, power, hits}: a power bank holding power (1,000 if
// not given) with hits (POWER_BANK_HITS if not given) on (x, y), else on the open tile nearest
// the room's middle; returns its id, x and y.
func (h *scenarioHost) powerBank(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	room, _ := tblGet(spec, "room").TryString()
	x, okx := fieldInt(spec, "x")
	y, oky := fieldInt(spec, "y")
	if room == "" {
		return nil, errors.New("want {room=, x=, y=, power=, hits=}")
	}
	if !okx || !oky {
		var ok bool
		if x, y, ok = h.openTileNear(room, 25, 25); !ok {
			return nil, fmt.Errorf("%s has no open tile", room)
		}
	}
	power, ok := fieldInt(spec, "power")
	if !ok {
		power = 1000
	}
	hits, ok := fieldInt(spec, "hits")
	if !ok {
		hits = engine.PowerBankHits
	}
	id, err := h.world.AddFixturePowerBank(room, x, y, power, hits)
	if err != nil {
		return nil, err
	}
	return c.PushingNext(t.Runtime, rt.StringValue(id), rt.IntValue(int64(x)), rt.IntValue(int64(y))), nil
}

// order is sim.order{type, resource, price, amount, room}: an NPC order at a fixed price in
// credits; returns its id.
func (h *scenarioHost) order(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	spec, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	typ, _ := tblGet(spec, "type").TryString()
	res, _ := tblGet(spec, "resource").TryString()
	room, _ := tblGet(spec, "room").TryString()
	price, okp := rt.ToFloat(tblGet(spec, "price"))
	amount, oka := fieldInt(spec, "amount")
	if !okp || !oka {
		return nil, errors.New("want {type=, resource=, price=, amount=, room=}")
	}
	id, err := h.world.AddFixtureOrder(typ, res, engine.ToMillicredits(float64(price)), amount, room)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(id)), nil
}

// credits is sim.credits(user, add): gives a bot's user add credits (none when nil) and returns
// what it holds.
func (h *scenarioHost) credits(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	user, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	vm := h.botVM(user)
	if vm == nil {
		return nil, fmt.Errorf("%s has no bot", user)
	}
	if add, ok := rt.ToFloat(argAt(c, 1)); ok {
		h.world.AddCredits(vm.UserID, engine.ToMillicredits(float64(add)))
	}
	return c.PushingNext1(t.Runtime, rt.FloatValue(float64(h.world.Credits(vm.UserID))/1000)), nil
}

// power is sim.power(user, add): adds add to the power a bot's user has processed (none when nil),
// which sets its GPL, and returns the total.
func (h *scenarioHost) power(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	user, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	vm := h.botVM(user)
	if vm == nil {
		return nil, fmt.Errorf("%s has no bot", user)
	}
	if add, ok := rt.ToInt(argAt(c, 1)); ok {
		if h.world.UserPower == nil {
			h.world.UserPower = make(map[string]int)
		}
		h.world.UserPower[vm.UserID] += int(add)
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(h.world.UserPower[vm.UserID]))), nil
}

// bodyParts reads spec.body, a list of part names.
func bodyParts(spec *rt.Table) []string {
	var parts []string
	if body, ok := tblGet(spec, "body").TryTable(); ok {
		for i := 1; ; i++ {
			p, ok := tblGetInt(body, i).TryString()
			if !ok {
				break
			}
			parts = append(parts, p)
		}
	}
	return parts
}

// setCreepMemory writes a copy of mem to the bot's Memory.creeps[name].
func setCreepMemory(vm *BotVM, name string, mem *rt.Table) error {
	root, ok := vm.memoryRoot().TryTable()
	if !ok {
		return fmt.Errorf("creep %s: %s has no Memory table", name, vm.Username)
	}
	creeps, ok := tblGet(root, "creeps").TryTable()
	if !ok {
		creeps = rt.NewTable()
		tblSet(root, "creeps", rt.TableValue(creeps))
	}
	tblSet(creeps, name, goValueToLua(luaTableToMap(mem)))
	return nil
}

func (h *scenarioHost) tick(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	n := 1
	if c.NArgs() > 0 {
		n = optInt(c, 0)
	}
	for range n {
		if h.ticks++; h.ticks > maxScenarioTicks {
			return nil, fmt.Errorf("more than %d ticks in one test", maxScenarioTicks)
		}
		h.runner.StepTick()
		for _, vm := range h.runner.Bots() {
			if _, botErr := vm.Stats(); botErr != "" {
				return nil, fmt.Errorf("bot %s failed at tick %d: %s", vm.Username, h.world.GameTime, botErr)
			}
		}
	}
	return c.Next(), nil
}

func (h *scenarioHost) get(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, h.creepState(name)), nil
}

// must is get for a creep the test needs: one that is gone fails the test by name.
func (h *scenarioHost) must(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	state := h.creepState(name)
	if state.IsNil() {
		return nil, fmt.Errorf("no creep named %q", name)
	}
	return c.PushingNext1(t.Runtime, state), nil
}

// creepState is what get returns for the creep named name: nil when there is none.
func (h *scenarioHost) creepState(name string) rt.Value {
	names := h.world.RoomNames()
	h.world.RLock()
	defer h.world.RUnlock()
	for _, roomName := range names {
		room := h.world.Rooms[roomName]
		if room == nil {
			continue
		}
		for _, e := range room.Entities {
			if (e.Type != engine.TypeCreep && e.Type != engine.TypePowerCreep) || e.Name != name {
				continue
			}
			out := rt.NewTable()
			tblSet(out, "room", rt.StringValue(e.Room))
			tblSet(out, "x", rt.IntValue(int64(e.X)))
			tblSet(out, "y", rt.IntValue(int64(e.Y)))
			tblSet(out, "fatigue", rt.IntValue(int64(e.Fatigue)))
			tblSet(out, "hits", rt.IntValue(int64(e.Hits)))
			tblSet(out, "user", rt.StringValue(h.world.Users[e.User]))
			counts := map[string]int64{}
			for _, p := range e.Body {
				if p.Boost != "" {
					counts[p.Boost]++
				}
			}
			boosts := rt.NewTable()
			for res, n := range counts {
				tblSet(boosts, res, rt.IntValue(n))
			}
			tblSet(out, "boosts", rt.TableValue(boosts))
			store := rt.NewTable()
			for res, n := range e.Store {
				if n > 0 {
					tblSet(store, res, rt.IntValue(int64(n)))
				}
			}
			tblSet(out, "store", rt.TableValue(store))
			return rt.TableValue(out)
		}
	}
	return rt.NilValue
}

// structures lists a room's structures and construction sites, sorted by position, as
// {type, x, y, site, store}: a site's type is the structure it will be, and store what the
// structure holds.
func (h *scenarioHost) structures(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	h.world.RLock()
	defer h.world.RUnlock()
	out := rt.NewTable()
	room := h.world.Rooms[name]
	if room == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	var list []*engine.Entity
	for _, e := range room.Entities {
		if e.Type == engine.TypeConstructionSite || e.IsStructure() {
			list = append(list, e)
		}
	}
	slices.SortFunc(list, func(a, b *engine.Entity) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X), cmp.Compare(a.Type, b.Type))
	})
	for i, e := range list {
		row := rt.NewTable()
		typ, site := e.Type, e.Type == engine.TypeConstructionSite
		if site {
			typ = e.StructureType
		}
		tblSet(row, "type", rt.StringValue(typ))
		tblSet(row, "x", rt.IntValue(int64(e.X)))
		tblSet(row, "y", rt.IntValue(int64(e.Y)))
		tblSet(row, "site", rt.BoolValue(site))
		setOpt(row, "level", e.Level > 0, rt.IntValue(int64(e.Level)))
		store := rt.NewTable()
		for res, n := range e.Store {
			if n > 0 {
				tblSet(store, res, rt.IntValue(int64(n)))
			}
		}
		tblSet(row, "store", rt.TableValue(store))
		out.Set(rt.IntValue(int64(i+1)), rt.TableValue(row))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func (h *scenarioHost) memory(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	user, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	vm := h.botVM(user)
	if vm == nil {
		return nil, fmt.Errorf("%s has no bot", user)
	}
	root, ok := vm.memoryRoot().TryTable()
	if !ok {
		return nil, fmt.Errorf("%s has no Memory table", user)
	}
	if patch, ok := argAt(c, 1).TryTable(); ok {
		for k, v := range luaTableToMap(patch) {
			tblSet(root, k, goValueToLua(v))
		}
	}
	return c.PushingNext1(t.Runtime, goValueToLua(luaTableToMap(root))), nil
}
