package bots

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go-screeps/bots/shared"
	"go-screeps/internal/engine"

	"github.com/internetisalie/golua/lib"
	"github.com/internetisalie/golua/lib/base"
	"github.com/internetisalie/golua/lib/mathlib"
	"github.com/internetisalie/golua/lib/packagelib"
	"github.com/internetisalie/golua/lib/stringlib"
	"github.com/internetisalie/golua/lib/tablelib"
	"github.com/internetisalie/golua/lib/utf8lib"
	rt "github.com/internetisalie/golua/runtime"

	botlua "go-screeps/internal/lua"
	"go-screeps/internal/luacover"
)

func newTestLuaRuntime(t *testing.T) *rt.Runtime {
	t.Helper()
	r := rt.New(io.Discard)
	cleanup := lib.LoadLibs(
		r,
		base.LibLoader,
		packagelib.LibLoader,
		tablelib.LibLoader,
		stringlib.LibLoader,
		mathlib.LibLoader,
		utf8lib.LibLoader,
	)
	t.Cleanup(func() {
		cleanup()
		r.Close(nil)
	})
	return r
}

// onChunk is told of each chunk a test loads, for the Lua coverage (TestMain); nil without it.
var onChunk func(r *rt.Runtime, name string, src []byte)

func TestMain(m *testing.M) {
	os.Exit(luacover.Main(m, func(chunk func(*rt.Runtime, string, []byte)) {
		onChunk, botlua.OnBotChunk = chunk, chunk
	}))
}

func loadChunk(r *rt.Runtime, name string, src []byte, env rt.Value) (*rt.Closure, error) {
	if onChunk != nil {
		onChunk(r, name, src)
	}
	return r.CompileAndLoadLuaChunk(name, src, env)
}

func doLuaString(r *rt.Runtime, name, src string) error {
	clos, err := loadChunk(r, name, []byte(src), rt.TableValue(r.GlobalEnv()))
	if err != nil {
		return err
	}
	_, err = rt.Call1(r.MainThread(), rt.FunctionValue(clos))
	return err
}

func doLuaStringRet(r *rt.Runtime, name, src string) (rt.Value, error) {
	clos, err := loadChunk(r, name, []byte(src), rt.TableValue(r.GlobalEnv()))
	if err != nil {
		return rt.NilValue, err
	}
	return rt.Call1(r.MainThread(), rt.FunctionValue(clos))
}

func seedMockScreepsModule(t *testing.T, r *rt.Runtime) {
	t.Helper()
	src := `
		local screeps = {
			OK = 0,
			ERR = {
				NOT_OWNER = -1, NO_PATH = -2, NAME_EXISTS = -3, BUSY = -4,
				NOT_FOUND = -5, NOT_ENOUGH_ENERGY = -6, NOT_ENOUGH_RESOURCES = -6,
				NOT_ENOUGH_EXTENSIONS = -6, INVALID_TARGET = -7, FULL = -8,
				NOT_IN_RANGE = -9, INVALID_ARGS = -10, TIRED = -11, NO_BODYPART = -12,
				RCL_NOT_ENOUGH = -14, GCL_NOT_ENOUGH = -15,
			},
			DIR = {
				TOP = 1, TOP_RIGHT = 2, RIGHT = 3, BOTTOM_RIGHT = 4,
				BOTTOM = 5, BOTTOM_LEFT = 6, LEFT = 7, TOP_LEFT = 8,
			},
			TERRAIN = { PLAIN = 0, WALL = 1, SWAMP = 2 },
			FIND = {
				EXIT_TOP = 1, EXIT_RIGHT = 3, EXIT_BOTTOM = 5, EXIT_LEFT = 7, EXIT = 10,
				CREEPS = 101, MY_CREEPS = 102, HOSTILE_CREEPS = 103,
				SOURCES_ACTIVE = 104, SOURCES = 105, DROPPED_RESOURCES = 106,
				STRUCTURES = 107, MY_STRUCTURES = 108, HOSTILE_STRUCTURES = 109,
				FLAGS = 110, CONSTRUCTION_SITES = 111, MY_SPAWNS = 112,
				HOSTILE_SPAWNS = 113, MY_CONSTRUCTION_SITES = 114,
				HOSTILE_CONSTRUCTION_SITES = 115, MINERALS = 116, TOMBSTONES = 118,
			},
			PART = {
				MOVE = "move", WORK = "work", CARRY = "carry", ATTACK = "attack",
				RANGED_ATTACK = "ranged_attack", TOUGH = "tough", HEAL = "heal", CLAIM = "claim",
			},
			COST = {
				move = 50, work = 100, carry = 50, attack = 80,
				ranged_attack = 150, tough = 10, heal = 250, claim = 600,
			},
			RESOURCE = {
				ENERGY = "energy", HYDROGEN = "H", OXYGEN = "O", UTRIUM = "U",
				LEMERGIUM = "L", KEANIUM = "K", ZYNTHIUM = "Z", CATALYST = "X",
			},
			STRUCTURE = {
				SPAWN = "spawn", EXTENSION = "extension", ROAD = "road",
				WALL = "constructedWall", RAMPART = "rampart", LINK = "link",
				STORAGE = "storage", TOWER = "tower", CONTAINER = "container",
				CONTROLLER = "controller", EXTRACTOR = "extractor",
			},
			LOOK = {
				CREEPS = "creep", ENERGY = "energy", RESOURCES = "resource",
				SOURCES = "source", MINERALS = "mineral", STRUCTURES = "structure",
				FLAGS = "flag", CONSTRUCTION_SITES = "constructionSite",
				TERRAIN = "terrain", TOMBSTONES = "tombstone",
			},
			CREEP = { MAX_SIZE = 50, LIFE_TIME = 1500, CLAIM_LIFE_TIME = 600, SPAWN_TIME = 3, CARRY_CAPACITY = 50 },
			POWER = {
				HARVEST = 2, REPAIR = 100, BUILD = 5, ATTACK = 30, UPGRADE_CONTROLLER = 1,
				RANGED_ATTACK = 10, HEAL = 12, RANGED_HEAL = 4,
			},
			SOURCE = { ENERGY_CAPACITY = 3000 }, SPAWN = { ENERGY_CAPACITY = 300 },
			STORAGE = { CAPACITY = 1000000 }, CONTAINER = { CAPACITY = 2000 },
			LINK = { CAPACITY = 800 }, TOWER = { CAPACITY = 1000 },
			Game = {},
			Memory = { creeps = {}, rooms = {} },
			log = function() end,
		}
		package.loaded["screeps"] = screeps

		-- The planner's search (internal/htn) without its budget and limits.
		local htn = {}
		function htn.primitive(name, need, delta, args) return {name=name, need=need, delta=delta, args=args or {}} end
		function htn.compound(name, ...) return {name=name, methods={...}} end
		local function walk(facts, todo, steps)
			if #todo == 0 then return steps end
			local task, rest = todo[1], {table.unpack(todo, 2)}
			for _, method in ipairs(task.methods or {}) do
				local found = walk(facts, table.move(rest, 1, #rest, #method + 1, {table.unpack(method)}), steps)
				if found then return found end
			end
			if task.methods then return nil end
			for k, v in pairs(task.need) do if (facts[k] or 0) < v then return nil end end
			local after = {}
			for k, v in pairs(facts) do after[k] = v end
			for k, v in pairs(task.delta) do after[k] = (after[k] or 0) + v end
			return walk(after, rest, table.move({{name=task.name, args=task.args}}, 1, 1, #steps + 1, {table.unpack(steps)}))
		end
		function htn.plan(goal, facts)
			local steps = walk(facts, {goal}, {})
			return steps, not steps and "none" or nil
		end
		package.loaded["htn"] = htn
	`
	if err := doLuaString(r, "mock_screeps", src); err != nil {
		t.Fatalf("seedMockScreepsModule: %v", err)
	}
}

func preloadTable(t *testing.T, r *rt.Runtime) *rt.Table {
	t.Helper()
	pkg, ok := r.GlobalEnv().Get(rt.StringValue("package")).TryTable()
	if !ok {
		t.Fatalf("package table missing")
	}
	preload, ok := pkg.Get(rt.StringValue("preload")).TryTable()
	if !ok {
		t.Fatalf("package.preload table missing")
	}
	files := map[string][]byte{"hive": shared.Kernel, "compose": shared.Compose}
	for _, name := range []string{"compose_check", "arbiter", "goals", "strategic", "process", "plans"} {
		src, err := fs.ReadFile(shared.Lib, name+".lua")
		if err != nil {
			t.Fatal(err)
		}
		files[name] = src
	}
	for name, src := range files {
		fn, err := loadChunk(r, name+".lua", src, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(name), rt.FunctionValue(fn))
	}
	return preload
}

// botFile reads a bot's file as its VM does: the bot's own (sub/rel in fsys) first, else the
// shared library's.
func botFile(fsys fs.FS, sub, rel string) ([]byte, error) {
	data, err := fs.ReadFile(fsys, sub+"/"+rel)
	if errors.Is(err, fs.ErrNotExist) && shared.Has(rel) {
		return fs.ReadFile(shared.Lib, rel)
	}
	return data, err
}

func TestStarterFSEmbed(t *testing.T) {
	required := []string{
		"main.lua",
		"roles.lua",
		"planner.lua",
		"defense.lua",
	}
	for _, name := range required {
		data, err := botFile(StarterFS, "starter", name)
		if err != nil {
			t.Fatalf("failed to read %s from StarterFS: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
}

func TestStarterLuaCompileAndSmoke(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)

	mainSrc, err := fs.ReadFile(StarterFS, "starter/main.lua")
	if err != nil {
		t.Fatalf("read main.lua: %v", err)
	}
	mainRet, err := doLuaStringRet(r, "starter/main.lua", string(mainSrc))
	if err != nil {
		t.Fatalf("load main.lua in golua: %v", err)
	}
	mainTbl, ok := mainRet.TryTable()
	if !ok {
		t.Fatalf("expected starter/main.lua to return a table, got %s", mainRet.TypeName())
	}
	loopFn := mainTbl.Get(rt.StringValue("loop"))
	if loopFn.Type() != rt.FunctionType {
		t.Fatalf("expected returned loop to be a function, got %s", loopFn.TypeName())
	}

	// Smoke-test loop() with a mocked room (RCL 5, planner tick, visuals, spawning, towers, links, creeps).
	mockSetup := `
		local screeps = require("screeps")
		local OK = screeps.OK
		local FIND = screeps.FIND
		local STRUCTURE = screeps.STRUCTURE

		screeps.Memory = { creeps = { dead_creep = { role = "harvester" } }, rooms = {} }

		local function makePos(x, y)
			local p = { x = x, y = y }
			function p:getRangeTo(targetOrX, ty)
				local tx, y2
				if type(targetOrX) == "table" then
					local tp = targetOrX.pos or targetOrX
					tx, y2 = tp.x, tp.y
				else
					tx, y2 = targetOrX, ty
				end
				return math.max(math.abs(self.x - tx), math.abs(self.y - y2))
			end
			function p:findClosestByRange(list)
				local best, bestD = nil, 999
				for _, item in ipairs(list) do
					local d = self:getRangeTo(item)
					if d < bestD then bestD = d; best = item end
				end
				return best
			end
			return p
		end

		local function makeStore(used, cap)
			local s = {}
			function s:getUsedCapacity() return used end
			function s:getFreeCapacity() return cap - used end
			return s
		end

		local spawn = {
			id = "spawn1",
			name = "Spawn1",
			structureType = STRUCTURE.SPAWN,
			pos = makePos(25, 25),
			store = makeStore(300, 300),
			hits = 5000,
			hitsMax = 5000,
			spawning = false,
		}
		function spawn:spawnCreep(body, name, opts)
			self.lastSpawn = { body = body, name = name, opts = opts }
			return OK
		end

		local source1 = { id = "src1", pos = makePos(15, 25), energy = 3000 }
		local ctrl = { id = "ctrl1", pos = makePos(35, 25), level = 5, my = true }
		local tower = {
			id = "tower1",
			structureType = STRUCTURE.TOWER,
			pos = makePos(23, 25),
			store = makeStore(600, 1000),
			hits = 3000,
			hitsMax = 3000,
		}
		function tower:attack() return OK end
		function tower:heal() return OK end
		function tower:repair() return OK end

		local terrain = {}
		function terrain:get(x, y) return 0 end

		local visual = { circles = 0, lines = 0 }
		function visual:circle() self.circles = self.circles + 1 end
		function visual:line() self.lines = self.lines + 1 end

		local room = {
			name = "W1N1",
			controller = ctrl,
			energyAvailable = 800,
			energyCapacityAvailable = 1800,
			visual = visual,
			sitesCreated = 0,
		}
		function room:getTerrain() return terrain end
		function room:createConstructionSite(x, y, stype)
			self.sitesCreated = self.sitesCreated + 1
			return OK
		end

		local function makeCreep(id, name, role, x, y, used, cap)
			local c = {
				id = id,
				name = name,
				room = room,
				pos = makePos(x, y),
				store = makeStore(used, cap),
				hits = 100,
				hitsMax = 100,
				memory = { role = role, working = (used > 0) },
			}
			function c:moveTo() return OK end
			function c:harvest() return OK end
			function c:transfer() return OK end
			function c:withdraw() return OK end
			function c:pickup() return OK end
			function c:build() return OK end
			function c:repair() return OK end
			function c:upgradeController() return OK end
			function c:attack() return OK end
			function c:rangedAttack() return OK end
			function c:say() return OK end
			return c
		end

		local creepsList = {
			makeCreep("c1", "harv_1", "harvester", 20, 25, 0, 100),
			makeCreep("c2", "miner_1", "miner", 16, 25, 0, 50),
			makeCreep("c3", "haul_1", "hauler", 24, 25, 50, 100),
			makeCreep("c4", "upg_1", "upgrader", 34, 25, 50, 100),
			makeCreep("c5", "bld_1", "builder", 26, 25, 50, 100),
			makeCreep("c6", "def_1", "defender", 25, 23, 0, 0),
		}

		function room:find(what)
			if what == FIND.SOURCES then return { source1 } end
			if what == FIND.MY_SPAWNS then return { spawn } end
			if what == FIND.MY_STRUCTURES then return { spawn, tower } end
			if what == FIND.STRUCTURES then return { spawn, tower } end
			if what == FIND.MY_CREEPS then return creepsList end
			if what == FIND.HOSTILE_CREEPS then return {} end
			if what == FIND.CONSTRUCTION_SITES then return {} end
			if what == FIND.DROPPED_RESOURCES then return {} end
			if what == FIND.TOMBSTONES then return {} end
			return {}
		end

		local creepsMap = {}
		local byId = { src1 = source1, spawn1 = spawn, ctrl1 = ctrl, tower1 = tower }
		for _, c in ipairs(creepsList) do
			creepsMap[c.name] = c
			byId[c.id] = c
		end

		screeps.Game = {
			time = 25,
			rooms = { W1N1 = room },
			creeps = creepsMap,
			spawns = { Spawn1 = spawn },
			getObjectById = function(id) return byId[id] end,
		}
	`
	if err := doLuaString(r, "mockSetup", mockSetup); err != nil {
		t.Fatalf("mock setup failed: %v", err)
	}

	screepsVal, err := doLuaStringRet(r, "getScreeps", `return require("screeps")`)
	if err != nil {
		t.Fatalf("get screeps module: %v", err)
	}
	screepsTbl := screepsVal.AsTable()
	if _, err := rt.Call1(r.MainThread(), loopFn, screepsTbl.Get(rt.StringValue("Game")), screepsTbl.Get(rt.StringValue("Memory"))); err != nil {
		t.Fatalf("loop() smoke tick failed: %v", err)
	}

	// Verify dead_creep was cleaned up and planner created construction sites.
	verify := `
		local screeps = require("screeps")
		local Memory, Game = screeps.Memory, screeps.Game
		assert(Memory.creeps.dead_creep == nil, "dead_creep should be cleaned up")
		assert(Memory.rooms.W1N1 ~= nil and Memory.rooms.W1N1.threat ~= nil, "threat memory should be populated")
		assert(Memory.rooms.W1N1.layoutDraft and not Memory.rooms.W1N1.plan, "draft must not replace the active plan halfway through")
		local Colony=require('colony');local hive=require('hive');local c=Colony.new(Game.rooms.W1N1)
		for i=1,100 do Game.time=Game.time+1;hive.maintain(Memory,Game,{c},Colony.plan,25);if Memory.rooms.W1N1.plan then break end end
		assert(Memory.rooms.W1N1.plan ~= nil, "planner memory should be populated")
		assert(Game.rooms.W1N1.sitesCreated > 0, "planner should place construction sites at RCL 5")
		assert(Game.rooms.W1N1.visual.circles == 0 and Game.rooms.W1N1.visual.lines == 0, "bot emitted visual commands")
		local haul = Game.creeps.haul_1
		haul.memory.working = false
		haul.memory.job = {v=1,id='src1',action='pickup',range=1,room='W1N1',role='hauler',review=Game.time+10}
		haul.store.getFreeCapacity=function() return 0 end
		haul.store.getUsedCapacity=function() return 100 end
		local delivered=false
		function haul:transfer() delivered=true; return screeps.OK end
		require('roles').run(haul)
		assert(delivered,'full hauler must deliver on this tick despite its previous pickup order')
		assert(haul.memory.ahead=='empty' and not haul.memory.working,'delivered, it looks ahead to its next load')
	`
	if err := doLuaString(r, "verify", verify); err != nil {
		t.Fatalf("post-tick assertions failed: %v", err)
	}
}

func TestRaiderFSEmbed(t *testing.T) {
	required := []string{
		"main.lua",
		"combat.lua",
		"raid.lua",
		"mod/raid.lua",
		"mod/scouting.lua",
	}
	for _, name := range required {
		data, err := botFile(RaiderFS, "raider", name)
		if err != nil {
			t.Fatalf("failed to read %s from RaiderFS: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
}

func TestRaiderRuns200TicksCleanly(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 42)
	w.GenerateRoom("W2N1", 99)

	if _, err := w.SpawnBot("Raider", "W1N1"); err != nil {
		t.Fatalf("SpawnBot Raider: %v", err)
	}
	if _, err := w.SpawnBot("Rival", "W2N1"); err != nil {
		t.Fatalf("SpawnBot Rival: %v", err)
	}

	runner := botlua.NewLocalRunner(w, "W1N1")
	defer runner.Close()

	if err := runner.AttachEmbeddedBot("Raider", "W1N1", RaiderFS, "raider"); err != nil {
		t.Fatalf("AttachEmbeddedBot Raider: %v", err)
	}

	botList := runner.Bots()
	if len(botList) != 1 {
		t.Fatalf("expected 1 attached bot, got %d", len(botList))
	}
	vm := botList[0]

	w.RLock()
	startTime := w.GameTime
	w.RUnlock()

	const totalTicks = 220
	for tick := 1; tick <= totalTicks; tick++ {
		runner.StepTick()
		if vm.LastError != "" {
			t.Fatalf("Raider Lua error at tick %d: %s", tick, vm.LastError)
		}
	}

	snap := runner.Snapshot()
	if snap.GameTime != startTime+totalTicks {
		t.Fatalf("expected GameTime=%d, got %d", startTime+totalTicks, snap.GameTime)
	}

	creeps := 0
	sites := 0
	for _, obj := range snap.Objects {
		switch obj.Type {
		case engine.TypeCreep:
			if obj.User == vm.UserID {
				creeps++
			}
		case engine.TypeConstructionSite:
			if obj.User == vm.UserID {
				sites++
			}
		}
	}

	t.Logf("Raider 220-tick summary: creeps=%d sites=%d visuals=%d", creeps, sites, len(snap.Visuals))

	if creeps == 0 {
		t.Fatalf("expected Raider to spawn creeps within %d ticks, got 0", totalTicks)
	}
	if len(snap.Visuals) != 0 {
		t.Fatalf("unexpected bot-authored visuals")
	}
}

func TestRaiderScoutingAndCombatSmoke(t *testing.T) {
	r := newTestLuaRuntime(t)
	env := r.GlobalEnv()
	seedMockScreepsModule(t, r)

	preloadStarter(t, r) // the raider composes the starter's economy and defence
	preload := preloadTable(t, r)
	for _, mod := range []struct{ name, path string }{
		{"combat", "combat.lua"},
		{"raid", "raid.lua"},
		{"mod.raid", "mod/raid.lua"},
		{"mod.scouting", "mod/scouting.lua"},
	} {
		src, err := botFile(RaiderFS, "raider", mod.path)
		if err != nil {
			t.Fatalf("read %s: %v", mod.path, err)
		}
		fn, err := loadChunk(r, mod.path, src, rt.TableValue(env))
		if err != nil {
			t.Fatalf("compile %s: %v", mod.path, err)
		}
		preload.Set(rt.StringValue(mod.name), rt.FunctionValue(fn))
	}

	mainSrc, err := fs.ReadFile(RaiderFS, "raider/main.lua")
	if err != nil {
		t.Fatalf("read raider/main.lua: %v", err)
	}
	mainRet, err := doLuaStringRet(r, "raider/main.lua", string(mainSrc))
	if err != nil {
		t.Fatalf("load raider/main.lua: %v", err)
	}
	mainTbl, ok := mainRet.TryTable()
	if !ok {
		t.Fatalf("expected raider/main.lua to return a table, got %s", mainRet.TypeName())
	}
	loopFn := mainTbl.Get(rt.StringValue("loop"))
	if loopFn.Type() != rt.FunctionType {
		t.Fatalf("expected returned loop to be a function, got %s", loopFn.TypeName())
	}
	env.Set(rt.StringValue("__test_loop"), loopFn)

	script := `
		local screeps = require("screeps")
		local OK = screeps.OK
		local ERR = screeps.ERR
		local FIND = screeps.FIND
		local PART = screeps.PART
		local STRUCTURE = screeps.STRUCTURE

		screeps.Memory = { creeps = {}, rooms = {} }
		local function makePos(x, y, rn)
			local p = { x = x, y = y, roomName = rn }
			function p:getRangeTo(a, b)
				local tx, ty
				if type(a) == "table" then
					local tp = a.pos or a
					tx, ty = tp.x, tp.y
				else
					tx, ty = a, b
				end
				return math.max(math.abs(self.x - tx), math.abs(self.y - ty))
			end
			function p:findClosestByRange(list)
				local best, bestD = nil, 999
				for _, item in ipairs(list) do
					local d = self:getRangeTo(item)
					if d < bestD then bestD = d; best = item end
				end
				return best
			end
			return p
		end
		local function makeStore(used, cap)
			local s = {}
			function s:getUsedCapacity() return used end
			function s:getFreeCapacity() return cap - used end
			return s
		end

		local terrain = { get = function() return 0 end }
		local visual = {
			circles = 0, lines = 0, texts = 0,
			circle = function(self) self.circles = self.circles + 1 end,
			line = function(self) self.lines = self.lines + 1 end,
			text = function(self) self.texts = self.texts + 1 end,
		}

		local homeSpawn = {
			id = "sp1", name = "Spawn1", structureType = STRUCTURE.SPAWN,
			pos = makePos(25, 25, "W1N1"), store = makeStore(300, 300),
			hits = 5000, hitsMax = 5000, spawning = false,
			spawnCreep = function() return OK end,
		}
		local enemySpawn = {
			id = "esp1", name = "EnemySpawn", structureType = STRUCTURE.SPAWN,
			pos = makePos(25, 25, "W2N1"), store = makeStore(300, 300),
			hits = 5000, hitsMax = 5000,
		}
		local enemyCreep = {
			id = "ec1", name = "EnemyWorker",
			pos = makePos(22, 25, "W2N1"), hits = 100, hitsMax = 100,
			body = { { type = PART.WORK, hits = 100 }, { type = PART.MOVE, hits = 100 } },
		}

		local homeRoom = {
			name = "W1N1",
			controller = { id = "c1", pos = makePos(30, 30, "W1N1"), level = 3, my = true },
			energyAvailable = 800, energyCapacityAvailable = 800,
			visual = visual, memory = {},
			getTerrain = function() return terrain end,
			createConstructionSite = function() return OK end,
			findExitTo = function(_, tgt) if tgt == "W2N1" then return FIND.EXIT_LEFT end return ERR.NO_PATH end,
		}
		local enemyRoom = {
			name = "W2N1",
			controller = { id = "c2", pos = makePos(30, 30, "W2N1"), level = 2, my = false, owner = { username = "Rival" } },
			energyAvailable = 0, energyCapacityAvailable = 0,
			visual = visual, memory = {},
			getTerrain = function() return terrain end,
			findExitTo = function(_, tgt) if tgt == "W1N1" then return FIND.EXIT_RIGHT end return ERR.NO_PATH end,
		}

		local function makeCreep(id, name, role, room, x, y, body, hits, hitsMax)
			local c = {
				id = id, name = name, room = room, pos = makePos(x, y, room.name),
				store = makeStore(0, 50), body = body, hits = hits or 200, hitsMax = hitsMax or 200,
				memory = { role = role, homeRoom = "W1N1", targetRoom = "W2N1", state = "raid" },
				attacked = 0, ranged = 0, healed = 0, moved = 0,
			}
			function c:moveTo() self.moved = self.moved + 1; return OK end
			function c:attack() self.attacked = self.attacked + 1; return OK end
			function c:rangedAttack() self.ranged = self.ranged + 1; return OK end
			function c:heal() self.healed = self.healed + 1; return OK end
			function c:rangedHeal() self.healed = self.healed + 1; return OK end
			return c
		end

		local scout = makeCreep("s1", "R_scout_1", "scout", enemyRoom, 20, 20, { { type = PART.MOVE, hits = 100 } }, 100, 100)
		local brawler = makeCreep("b1", "R_brawler_1", "brawler", enemyRoom, 21, 25, { { type = PART.ATTACK, hits = 100 }, { type = PART.MOVE, hits = 100 } }, 200, 200)
		local skirm = makeCreep("k1", "R_skirm_1", "skirmisher", enemyRoom, 20, 25, { { type = PART.RANGED_ATTACK, hits = 100 }, { type = PART.MOVE, hits = 100 } }, 200, 200)
		local medic = makeCreep("m1", "R_medic_1", "medic", enemyRoom, 19, 25, { { type = PART.HEAL, hits = 100 }, { type = PART.MOVE, hits = 100 } }, 200, 200)
		local hurtBrawler = makeCreep("b2", "R_brawler_2", "brawler", enemyRoom, 20, 26, { { type = PART.ATTACK, hits = 100 }, { type = PART.MOVE, hits = 100 } }, 30, 200)

		function homeRoom:find(what)
			if what == FIND.MY_SPAWNS then return { homeSpawn } end
			if what == FIND.MY_STRUCTURES or what == FIND.STRUCTURES then return { homeSpawn } end
			if what == FIND.EXIT_LEFT then return { makePos(0, 25, "W1N1") } end
			return {}
		end
		function enemyRoom:find(what)
			if what == FIND.HOSTILE_SPAWNS then return { enemySpawn } end
			if what == FIND.HOSTILE_CREEPS then return { enemyCreep } end
			if what == FIND.HOSTILE_STRUCTURES then return { enemySpawn } end
			if what == FIND.MY_CREEPS then return { scout, brawler, skirm, medic, hurtBrawler } end
			if what == FIND.EXIT_RIGHT then return { makePos(49, 25, "W2N1") } end
			return {}
		end

		screeps.Game = {
			time = 40,
			rooms = { W1N1 = homeRoom, W2N1 = enemyRoom },
			creeps = {
				R_scout_1 = scout,
				R_brawler_1 = brawler,
				R_skirm_1 = skirm,
				R_medic_1 = medic,
				R_brawler_2 = hurtBrawler,
			},
			spawns = { Spawn1 = homeSpawn },
			map = {
				describeExits = function(rn)
					if rn == "W1N1" then return { ["7"] = "W2N1" } end
					if rn == "W2N1" then return { ["3"] = "W1N1" } end
					return {}
				end,
			},
		}

		__test_loop(screeps.Game, screeps.Memory)

		assert(screeps.Memory.raidTarget == "W2N1", "scout/intel should record W2N1 as Memory.raidTarget")
		assert(brawler.attacked > 0, "brawler should attack hostile creep in range")
		assert(skirm.ranged > 0, "skirmisher should rangedAttack hostile creep in range")
		assert(medic.healed > 0, "medic should heal wounded brawler")
		assert(hurtBrawler.moved > 0, "low-HP brawler (<25%) should retreat toward medic")

		-- No attack lands in another player's safe mode: the room is no target until it ends.
		local CombatAgent = require("combat")
		enemyRoom.controller.safeMode = 500
		CombatAgent.updateIntel(enemyRoom)
		assert(screeps.Memory.scoutedRooms.W2N1.safeModeUntil == 540, "intel should record when safe mode ends")
		assert(screeps.Memory.raidTarget == nil, "a room in safe mode should not stay the raid target")
		screeps.Game.time = 541
		enemyRoom.controller.safeMode = nil
		CombatAgent.updateIntel(enemyRoom)
		assert(screeps.Memory.raidTarget == "W2N1", "the room should be the target again once its safe mode has ended")
	`
	if err := doLuaString(r, "raiderSmoke", script); err != nil {
		t.Fatalf("raider scouting & combat smoke failed: %v", err)
	}
}

func TestNPCScriptFS(t *testing.T) {
	if fsys, err := NPCScriptFS(engine.KeeperUserID, "lua"); err != nil {
		t.Error(err)
	} else if _, err := fs.Stat(fsys, "main.lua"); err != nil {
		t.Errorf("bundled keeper script: %v", err)
	}
	if fsys, err := NPCScriptFS(engine.InvaderUserID, "lua"); err != nil {
		t.Error(err)
	} else if b, err := fs.ReadFile(fsys, "main.lua"); err != nil || !strings.Contains(string(b), "Invaders") {
		t.Errorf("bundled invader script: %v", err)
	}
	if _, err := NPCScriptFS("9", "lua"); err == nil {
		t.Error("a user with no bundled script got one")
	}
	if _, err := NPCScriptFS(engine.KeeperUserID, "npc/no-such-dir"); err == nil {
		t.Error("a missing directory was accepted")
	}
	if fsys, err := NPCScriptFS(engine.KeeperUserID, "npc/keeper"); err != nil {
		t.Error(err)
	} else if _, err := fs.Stat(fsys, "main.lua"); err != nil {
		t.Errorf("directory script: %v", err)
	}
}

// preloadStarter registers the starter's Lua modules (and mod.*) for require, in r's global
// environment; the screeps mock must be seeded first.
func preloadStarter(t *testing.T, r *rt.Runtime) {
	t.Helper()
	env := r.GlobalEnv()
	preload := preloadTable(t, r)
	modules := []struct {
		modName string
		path    string
	}{
		{"roles", "roles.lua"},
		{"builder_orders", "builder_orders.lua"},
		{"agent", "agent.lua"},
		{"haulers", "haulers.lua"},
		{"claims", "claims.lua"},
		{"plans", "plans.lua"},
		{"goals", "goals.lua"},
		{"strategic", "strategic.lua"},
		{"remote_rooms", "remote_rooms.lua"},
		{"haul_plan", "haul_plan.lua"},
		{"build_plan", "build_plan.lua"},
		{"builders", "builders.lua"},
		{"process", "process.lua"},
		{"energy_plan", "energy_plan.lua"},
		{"hub_load", "hub_load.lua"},
		{"labs", "labs.lua"},
		{"power", "power.lua"},
		{"hub", "hub.lua"},
		{"trade", "trade.lua"},
		{"factory", "factory.lua"},
		{"market", "market.lua"},
		{"source_seats", "source_seats.lua"},
		{"room_scan", "room_scan.lua"},
		{"structures", "structures.lua"},
		{"lab_stamp", "lab_stamp.lua"},
		{"planner", "planner.lua"},
		{"defense", "defense.lua"},
		{"cpu_budget", "cpu_budget.lua"},
		{"colony", "colony.lua"},
		{"site_sweep", "site_sweep.lua"},
		{"mod.defense", "mod/defense.lua"},
		{"mod.economy", "mod/economy.lua"},
		{"combat", "combat.lua"},
		{"mod.scouting", "mod/scouting.lua"},
		{"mod.remotes", "mod/remotes.lua"},
		{"mod.expansion", "mod/expansion.lua"},
		{"mod.industry", "mod/industry.lua"},
		{"expedition", "expedition.lua"},
		{"deposits", "deposits.lua"},
		{"mod.deposits", "mod/deposits.lua"},
		{"powerbanks", "powerbanks.lua"},
		{"mod.powerbanks", "mod/powerbanks.lua"},
		{"mod.assault", "mod/assault.lua"},
	}

	for _, mod := range modules {
		src, err := botFile(StarterFS, "starter", mod.path)
		if err != nil {
			t.Fatalf("read %s: %v", mod.path, err)
		}
		fn, err := loadChunk(r, mod.path, src, rt.TableValue(env))
		if err != nil {
			t.Fatalf("compile %s in golua: %v", mod.path, err)
		}
		preload.Set(rt.StringValue(mod.modName), rt.FunctionValue(fn))
	}
}

func TestCompositionStockAndUnknown(t *testing.T) {
	for _, name := range []string{"starter", "raider"} {
		fsys, sub, err := Composition(name)
		if err != nil || sub != name {
			t.Fatalf("Composition(%q) = %q, %v", name, sub, err)
		}
		if _, err := fs.Stat(fsys, sub+"/main.lua"); err != nil {
			t.Fatalf("Composition(%q): %v", name, err)
		}
	}
	if _, sub, err := Composition(" economy + raid "); err != nil || sub != "economy+raid" {
		t.Fatalf("Composition(\" economy + raid \") = %q, %v; want economy+raid", sub, err)
	}
	for _, bad := range []string{"nosuch", "economy+nosuch", "hivemind", ""} {
		if _, _, err := Composition(bad); err == nil {
			t.Fatalf("Composition(%q): want an error", bad)
		}
	}
}

// A mix of modules runs from the shared library, and each module it lists has its roles: a
// mix without the raid module spawns no wave, one with it reads the raider's settings.
func TestCompositionMixesRunCleanly(t *testing.T) {
	for _, spec := range []string{"economy+defense", "defense+economy+raid+scouting", "economy+defense+scouting+remotes+expansion+industry+assault"} {
		t.Run(spec, func(t *testing.T) {
			w := engine.NewWorld()
			w.GenerateRoom("W1N1", 42)
			runner := botlua.NewLocalRunner(w, "W1N1")
			defer runner.Close()
			fsys, sub, err := Composition(spec)
			if err != nil {
				t.Fatal(err)
			}
			if err := runner.AttachEmbeddedBot("Mix", "W1N1", fsys, sub); err != nil {
				t.Fatalf("attach %s: %v", spec, err)
			}
			vm := runner.Bots()[0]
			for tick := 1; tick <= 220; tick++ {
				runner.StepTick()
				if vm.LastError != "" {
					t.Fatalf("%s: Lua error at tick %d: %s", spec, tick, vm.LastError)
				}
			}
			creeps := 0
			for _, obj := range runner.Snapshot().Objects {
				if obj.Type == engine.TypeCreep && obj.User == vm.UserID {
					creeps++
				}
			}
			if creeps == 0 {
				t.Fatalf("%s spawned no creeps in 220 ticks", spec)
			}
		})
	}
}

// The stock compositions' module lists match their main.lua (its require("mod.x") calls, or the
// names it gives mix), and ModuleOrder holds every module once, keeping each stock composition's
// order.
func TestCompositionModulesMatchTheirScripts(t *testing.T) {
	re := regexp.MustCompile(`require\("mod\.([a-z]+)"\)`)
	mix := regexp.MustCompile(`require\("mix"\) \{([^}]*)\}`)
	quoted := regexp.MustCompile(`"([a-z]+)"`)
	for name, want := range CompositionModules {
		src, err := fs.ReadFile(Compositions[name], name+"/main.lua")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			got = append(got, m[1])
		}
		if list := mix.FindStringSubmatch(string(src)); list != nil {
			for _, m := range quoted.FindAllStringSubmatch(list[1], -1) {
				got = append(got, m[1])
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s/main.lua composes %v, CompositionModules says %v", name, got, want)
		}
		last := -1
		for _, m := range want {
			i := slices.Index(ModuleOrder, m)
			if i <= last {
				t.Fatalf("ModuleOrder %v breaks %s's order %v at %q", ModuleOrder, name, want, m)
			}
			last = i
		}
	}
	if got := slices.Sorted(slices.Values(ModuleOrder)); !slices.Equal(got, Modules()) {
		t.Fatalf("ModuleOrder %v, modules %v", ModuleOrder, Modules())
	}
}
