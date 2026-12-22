package lua

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// The LuaLS definitions in bots/types/library are written by hand. TestBotTypesMatchTheAPI
// holds their names to what bots and scenarios really get: it walks the live API from the
// modules down, following each field's declared class, and compares the names it meets with
// the names declared. Parameter and value types are not checked, nor the names in option
// tables, which only the caller writes.

// metaInputs are the classes a caller passes in, which the API never returns.
var metaInputs = []string{
	"FindPathOpts", "MoveToOpts", "PathFinderGoal", "PathFinderOpts", "PosLike", "SimBotOpts",
	"SimCreepSpec", "SimRoomOpts", "SimStructureSpec", "SpawnCreepOpts", "VisualStyle",
}

// metaClassOf is the class of each kind of object in a room.
var metaClassOf = map[string]string{
	engine.TypeCreep: "Creep", engine.TypePowerCreep: "PowerCreep", engine.TypeSource: "Source",
	engine.TypeMineral: "Mineral", engine.TypeDeposit: "Deposit", engine.TypeResource: "Resource",
	engine.TypeConstructionSite: "ConstructionSite", engine.TypeTombstone: "Tombstone", engine.TypeRuin: "Ruin",
	engine.StructureSpawn: "StructureSpawn", engine.StructureExtension: "StructureExtension",
	engine.StructureRoad: "StructureRoad", engine.StructureWall: "StructureWall",
	engine.StructureRampart: "StructureRampart", engine.StructureLink: "StructureLink",
	engine.StructureStorage: "StructureStorage", engine.StructureTower: "StructureTower",
	engine.StructureContainer: "StructureContainer", engine.StructureController: "StructureController",
	engine.StructureExtractor: "StructureExtractor", engine.StructureTerminal: "StructureTerminal",
	engine.StructureLab: "StructureLab", engine.StructureFactory: "StructureFactory",
	engine.StructurePowerSpawn: "StructurePowerSpawn", engine.StructureObserver: "StructureObserver",
	engine.StructurePowerBank: "StructurePowerBank", engine.StructureKeeperLair: "StructureKeeperLair",
	engine.StructureInvaderCore: "StructureInvaderCore",
}

func TestBotTypesMatchTheAPI(t *testing.T) {
	c := &metaCheck{classes: readMeta(t), met: map[string]map[string]bool{}, done: map[metaVisit]bool{}}
	c.walkBotAPI(t)
	c.walkSim(t)
	for _, problem := range c.problems() {
		t.Error(problem)
	}
}

// metaClass is one ---@class: its fields and methods with their types ("" for a function).
type metaClass struct {
	parent string
	names  map[string]string
	open   bool // it has [string], so any field goes
}

var (
	metaClassLine = regexp.MustCompile(`^---@class (\w+)(?:\s*:\s*(\w+))?`)
	metaFieldLine = regexp.MustCompile(`^---@field (\w+)\??\s+(.*)`)
	metaLocalLine = regexp.MustCompile(`^(?:local )?(\w+) = \{\}`)
	metaFuncLine  = regexp.MustCompile(`^function (\w+)[.:](\w+)`)
	metaWord      = regexp.MustCompile(`^\w+$`)
)

// readMeta reads the classes of bots/types/library.
func readMeta(t *testing.T) map[string]*metaClass {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "bots", "types", "library", "*.lua"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no definitions: %v", err)
	}
	classes := map[string]*metaClass{}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var cur *metaClass
		vars := map[string]*metaClass{}
		for _, line := range strings.Split(string(src), "\n") {
			if m := metaClassLine.FindStringSubmatch(line); m != nil {
				if classes[m[1]] != nil {
					t.Errorf("%s: class %s is defined twice", filepath.Base(file), m[1])
				}
				cur = &metaClass{parent: m[2], names: map[string]string{}}
				classes[m[1]] = cur
			} else if m := metaFieldLine.FindStringSubmatch(line); m != nil {
				cur.names[m[1]] = metaType(m[2])
			} else if strings.HasPrefix(line, "---@field [string]") {
				cur.open = true
			} else if m := metaLocalLine.FindStringSubmatch(line); m != nil {
				vars[m[1]] = cur
			} else if m := metaFuncLine.FindStringSubmatch(line); m != nil {
				if vars[m[1]] == nil {
					t.Fatalf("%s: %q is on no class", filepath.Base(file), line)
				}
				vars[m[1]].names[m[2]] = ""
			}
		}
	}
	return classes
}

// metaType is the type at the start of a field's text, before its description.
func metaType(s string) string {
	return metaSplit(s, ' ')[0]
}

// metaSplit splits s at each sep outside brackets.
func metaSplit(s string, sep rune) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch {
		case strings.ContainsRune("({<", r):
			depth++
		case strings.ContainsRune(")}>", r):
			depth--
		case r == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

type metaVisit struct {
	table *rt.Table
	class string
}

// metaCheck collects the names met on live values of each class.
type metaCheck struct {
	classes map[string]*metaClass
	met     map[string]map[string]bool
	done    map[metaVisit]bool
	thread  *rt.Thread
}

// field returns the declared type of name in class or what it inherits.
func (c *metaCheck) field(class, name string) (string, bool) {
	for class != "" && c.classes[class] != nil {
		if typ, ok := c.classes[class].names[name]; ok {
			return typ, true
		}
		class = c.classes[class].parent
	}
	return "", false
}

func (c *metaCheck) see(class, name string) {
	if c.met[class] == nil {
		c.met[class] = map[string]bool{}
	}
	c.met[class][name] = true
}

// walk follows v, declared as typ. path names an inline {a: x} type.
func (c *metaCheck) walk(v rt.Value, typ, path string) {
	for _, alt := range metaSplit(typ, '|') {
		alt = strings.TrimSuffix(strings.TrimSpace(alt), "?")
		switch {
		case strings.HasSuffix(alt, "[]"):
			c.walkEach(v, strings.TrimSuffix(alt, "[]"), path+"[]")
		case strings.HasPrefix(alt, "table<"):
			kv := metaSplit(alt[len("table<"):len(alt)-1], ',')
			c.walkEach(v, strings.TrimSpace(kv[1]), path+"[]")
		case strings.HasPrefix(alt, "{"):
			c.classes[path] = inlineClass(alt)
			c.walkClass(v, path)
		case alt == "Structure" || alt == "RoomObject":
			// Any object: walkBotAPI walks one of each as its own class.
		case c.classes[alt] != nil:
			c.walkClass(v, alt)
		}
	}
}

func inlineClass(typ string) *metaClass {
	class := &metaClass{names: map[string]string{}}
	for _, f := range metaSplit(typ[1:len(typ)-1], ',') {
		name, t, _ := strings.Cut(f, ":")
		class.names[strings.TrimSuffix(strings.TrimSpace(name), "?")] = strings.TrimSpace(t)
	}
	return class
}

func (c *metaCheck) walkEach(v rt.Value, typ, path string) {
	if t, ok := v.TryTable(); ok {
		eachField(t, func(_, item rt.Value) { c.walk(item, typ, path) })
	}
}

func eachField(t *rt.Table, f func(k, v rt.Value)) {
	for k, v, ok := t.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = t.Next(k) {
		f(k, v)
	}
}

// walkClass notes the names v has of class, and follows the declared ones.
func (c *metaCheck) walkClass(v rt.Value, class string) {
	var mt *rt.Table
	t, isTable := v.TryTable()
	if isTable {
		if c.done[metaVisit{t, class}] {
			return
		}
		c.done[metaVisit{t, class}] = true
		c.meet(t, class)
		mt = t.Metatable()
	} else if ud, ok := v.TryUserData(); ok {
		mt = ud.Metatable()
	}
	if mt == nil {
		return
	}
	index := tblGet(mt, "__index")
	if it, ok := index.TryTable(); ok {
		c.meet(it, class)
	} else if isTable && !index.IsNil() {
		c.probe(v, class)
	}
}

// meet notes t's string keys. A class open to any field has only its functions noted.
func (c *metaCheck) meet(t *rt.Table, class string) {
	eachField(t, func(k, v rt.Value) {
		name, ok := k.TryString()
		if !ok {
			return
		}
		typ, declared := c.field(class, name)
		if !declared && c.classes[class].open && v.Type() != rt.FunctionType {
			return
		}
		c.see(class, name)
		c.walk(v, typ, class+"."+name)
	})
}

// probe reads each declared name of a class whose __index is a function, as nothing lists
// what such a function answers to.
func (c *metaCheck) probe(v rt.Value, class string) {
	for name, typ := range c.classes[class].names {
		field, err := rt.Index(c.thread, v, rt.StringValue(name))
		if err == nil && !field.IsNil() {
			c.see(class, name)
			c.walk(field, typ, class+"."+name)
		}
	}
}

// problems lists the names met but not declared, those declared but never met, and the
// classes never met at all.
func (c *metaCheck) problems() []string {
	var out []string
	for class, names := range c.met {
		for name := range names {
			if _, ok := c.field(class, name); !ok && metaWord.MatchString(name) {
				out = append(out, class+"."+name+" exists but has no definition")
			}
		}
	}
	metBelow := c.metBelow()
	for class, def := range c.classes {
		out = append(out, staleNames(class, def, metBelow[class])...)
	}
	sort.Strings(out)
	return out
}

// metBelow is the names met on each class or on one that extends it.
func (c *metaCheck) metBelow() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for class, names := range c.met {
		for up := class; up != "" && c.classes[up] != nil; up = c.classes[up].parent {
			if out[up] == nil {
				out[up] = map[string]bool{}
			}
			maps.Copy(out[up], names)
		}
	}
	return out
}

// staleNames are the problems with class's definition, given the names met on it.
func staleNames(class string, def *metaClass, met map[string]bool) []string {
	switch input := slices.Contains(metaInputs, class); {
	case input && met != nil:
		return []string{class + " is listed as an input but the API returns it"}
	case input || len(def.names) == 0:
		return nil
	case met == nil:
		return []string{class + " is defined but the test meets none: remove it, sample it, or list it in metaInputs"}
	}
	var out []string
	for name := range def.names {
		if !met[name] {
			out = append(out, class+"."+name+" is defined but does not exist")
		}
	}
	return out
}

// walkBotAPI walks the screeps and htn modules in a turn of a world that has one of every
// object, each with every optional field set.
func (c *metaCheck) walkBotAPI(t *testing.T) {
	w := metaWorld(t)
	user := w.EnsureUser("Alice")
	vm := NewBotVM("Alice", user)
	t.Cleanup(vm.Close)
	c.thread = vm.R.MainThread()
	// htn.plan works only in a turn, so the turn leaves its plan in a global.
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(`
local htn = require("htn")
return function()
    planned = htn.plan(htn.primitive("eat", {food = 1}, {food = -1}, {n = 1}), {food = 1})
end`)}}, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	for name := range vm.marketMethods() {
		c.see("GameMarket", name)
	}
	for name := range vm.flagMethods() {
		c.see("Flag", name)
	}
	c.walkClass(rt.TableValue(vm.screepsMod), "screeps")
	c.walkClass(rt.TableValue(vm.htnModule()), "HTNModule")
	for typ, class := range metaClassOf {
		if c.classes[class] == nil {
			t.Errorf("%s has no class %s", typ, class)
			continue
		}
		obj := vm.wrapEntityByID("all-" + typ)
		if obj == nil {
			t.Fatalf("no %s in the test's world", typ)
		}
		c.walkClass(rt.TableValue(obj), class)
	}
	for typ := range engine.StructureKinds {
		if metaClassOf[typ] == "" {
			t.Errorf("structure %s has no class in metaClassOf", typ)
		}
	}
	samples := runSamples(t, vm.R, `
local screeps = require("screeps")
local Game = screeps.Game
local room = Game.rooms.W1N1
local from = screeps.RoomPosition(5, 5, "W1N1")
return {
    {"RoomTerrain", room:getTerrain()},
    {"PathStep[]", room:findPath(from, screeps.RoomPosition(9, 5, "W1N1"))},
    {"PathFinderResult", screeps.PathFinder.search(from, {pos = screeps.RoomPosition(9, 5, "W1N1"), range = 1})},
    {"CostMatrix", screeps.PathFinder.CostMatrix.new()},
    {"RouteStep[]", Game.map.findRoute("W1N1", "W2N1")},
    {"LookResult[]", room:lookAtArea(0, 0, 49, 49, true)},
    {"RoomEvent[]", room:getEventLog()},
    {"MarketHistoryEntry[]", Game.market.getHistory("H")},
    {"MarketOrder[]", Game.market.getAllOrders()},
    {"HTNStep[]", planned},
}`)
	c.walkSamples(t, samples)
}

// walkSim walks the scenario module and what it returns.
func (c *metaCheck) walkSim(t *testing.T) {
	runner := NewLocalRunner(engine.NewWorld(), "")
	t.Cleanup(runner.Close)
	h := &scenarioHost{runner: runner, world: runner.World()}
	mod := h.module()
	c.walkClass(rt.TableValue(mod), "sim")
	r := rt.New(io.Discard)
	r.GlobalEnv().Set(rt.StringValue("sim"), rt.TableValue(mod))
	c.thread = r.MainThread()
	samples := runSamples(t, r, `
sim.room("W1N1")
sim.creep{user = "A", room = "W1N1", x = 5, y = 5, name = "c", body = {"carry", "move"}, energy = 10}
sim.structure{user = "A", room = "W1N1", x = 6, y = 6, type = "factory", energy = 10}
return {{"SimCreepState", sim.get("c")}, {"SimStructure[]", sim.structures("W1N1")}}`)
	h.world.Lock()
	for _, e := range h.world.Rooms["W1N1"].Entities {
		if e.Type == engine.StructureFactory {
			e.Level = 1
		}
	}
	h.world.Unlock()
	c.walkSamples(t, samples)
	c.walkSamples(t, runSamples(t, r, `return {{"SimStructure[]", sim.structures("W1N1")}}`))
}

// runSamples runs src, which returns {type, value} pairs.
func runSamples(t *testing.T, r *rt.Runtime, src string) *rt.Table {
	t.Helper()
	chunk, err := r.CompileAndLoadLuaChunk("samples", []byte(src), rt.TableValue(r.GlobalEnv()))
	if err != nil {
		t.Fatal(err)
	}
	v, err := callRoot(r.MainThread(), rt.FunctionValue(chunk))
	if err != nil {
		t.Fatal(err)
	}
	return v.AsTable()
}

func (c *metaCheck) walkSamples(t *testing.T, samples *rt.Table) {
	t.Helper()
	eachField(samples, func(_, v rt.Value) {
		typ := tblGetInt(v.AsTable(), 1).AsString()
		value := tblGetInt(v.AsTable(), 2)
		if list, ok := value.TryTable(); value.IsNil() || ok && strings.HasSuffix(typ, "[]") && list.Len() == 0 {
			t.Errorf("the test's world gives no %s", typ)
		}
		c.walk(value, typ, typ)
	})
}

// metaWorld is marketLuaWorld after a sale from Alice to Bob, with one of every object in
// W1N1 as "all-<type>", its every field set.
func metaWorld(t *testing.T) *engine.World {
	t.Helper()
	w := marketLuaWorld(t)
	if _, err := w.AddFixtureRoom("W2N1", engine.FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	digger, err := w.PlaceCreep("Alice", "W1N1", "Digger", 30, 30, []string{engine.PartWork, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	w.Rooms["W1N1"].Entities["src"] = &engine.Entity{ID: "src", Type: engine.TypeSource, Room: "W1N1", X: 31, Y: 30, Energy: 3000, EnergyCapacity: 3000}
	runTurn(t, w, "Bob", `
    screeps.RawMemory.setActiveSegments({1})
    screeps.RawMemory.segments[1] = "hello"
    screeps.RawMemory.setPublicSegments({1})`)
	runTurn(t, w, "Alice", `
    screeps.RawMemory.setActiveForeignSegment("Bob", 1)
    is(Game.rooms.W1N1:createFlag(3, 3, "Here"), "Here", "createFlag")
    is(Game.market.createOrder(ORDER.SELL, RES.HYDROGEN, 1.5, 1000, "W1N1"), OK, "createOrder")`)
	w.Step()
	w.Step()
	runTurn(t, w, "Bob", `
    local o = Game.market.getAllOrders({roomName = "W1N1", resourceType = RES.HYDROGEN})[1]
    is(Game.market.deal(o.id, 300, "W3N1"), OK, "deal")`)
	runTurn(t, w, "Alice", `
    is(Game.creeps.Digger:harvest(Game.getObjectById("src")), OK, "harvest")
    is(Game.rooms.W1N1.terminal:send(RES.HYDROGEN, 100, "W3N1", "a gift"), OK, "send")`)
	w.Step()

	w.Lock()
	defer w.Unlock()
	user, soon := digger.User, w.GameTime+100
	w.PowerCreeps["all-powerCreep"] = &engine.PowerCreep{
		ID: "all-powerCreep", User: user, Name: "Op", ClassName: engine.PowerClassOperator, Level: 1, HitsMax: 2000,
		StoreCapacity: 200, Powers: map[int]*engine.PowerCreepPower{1: {Level: 1}}, SpawnCooldownTime: soon, DeleteTime: soon,
	}
	n := 0
	for typ := range metaClassOf {
		n++
		e := &engine.Entity{
			ID: "all-" + typ, Type: typ, Room: "W1N1", X: 1 + n, Y: 10, User: user, Hits: 100, HitsMax: 100,
			Store: map[string]int{engine.ResourceEnergy: 5, engine.ResourceHydrogen: 5}, StoreCapacity: 1000,
			Body: []engine.BodyPart{{Type: engine.PartWork, Hits: 100, Boost: "UO"}}, AgeTime: soon,
			SpawningInfo:         &engine.SpawningInfo{Name: "Next", NeedTime: 9, SpawnTime: soon, Directions: []int{1}},
			NextRegenerationTime: soon, MineralType: engine.ResourceHydrogen, DepositType: "mist", NextSpawnTime: soon,
			Level: 1, DowngradeTime: soon, SafeMode: soon, SafeModeCooldown: soon, ReservationUser: user, ReservationEndTime: soon,
			UpgradeBlocked: soon, StructureType: engine.StructureRoad, ResourceType: engine.ResourceEnergy, Amount: 1,
			CreepID: "gone", CreepName: "Gone", DeathTime: 1, DecayTime: soon, NextDecayTime: soon, CooldownTime: soon,
			Ruin:    &engine.RuinInfo{ID: "was", Type: engine.StructureRoad, HitsMax: 100, User: user},
			Effects: []engine.Effect{{Effect: 1, Power: 1, Level: 1, EndTime: soon}}, Core: &engine.CoreInfo{DeployTime: soon},
		}
		switch typ {
		case engine.TypeCreep, engine.TypePowerCreep, engine.StructureSpawn, engine.TypeConstructionSite:
			e.Name = "All " + typ
		}
		w.Rooms["W1N1"].Entities[e.ID] = e
	}
	return w
}
