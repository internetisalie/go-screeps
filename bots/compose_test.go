package bots

import (
	"strings"
	"testing"
)

// composeScript sets up a room with one spawn and two modules for compose.lua, and helpers
// that run a tick and return what the spawn was asked for.
const composeScript = `
	local screeps = require("screeps")
	local Compose = require("compose")
	local ran = {}
	local function role(priority, extra)
		local r = { priority = priority, body = function(budget)
			if budget < 100 then return nil end
			local b = {}
			for _ = 1, budget // 100 do b[#b + 1] = "work" end
			return b
		end, run = function(creep) ran[#ran + 1] = creep.name end }
		for k, v in pairs(extra or {}) do r[k] = v end
		return r
	end
	local wanted, urgent = { a = 1, b = 1, c = 1 }, nil
	local econ = { name = "econ", roles = { a = role(100, { prespawn = 50 }), b = role(101) },
		wants = function() return { a = wanted.a, b = wanted.b } end,
		urgent = function() return urgent end }
	local grow = { name = "grow", roles = { c = role(300, { deferrable = true, spawnMemory = function() return { targetRoom = "W2N1" } end }) },
		wants = function() return { c = wanted.c } end,
		decorate = function(_, r, _, mem) mem.decorated = r end }
	local spawned
	local spawn = { spawnCreep = function(_, body, name, opts) spawned = { body = body, name = name, memory = opts.memory }; return screeps.OK end }
	local room = { name = "W1N1", energyAvailable = 300, energyCapacityAvailable = 500, controller = { my = true, level = 3 } }
	screeps.Game = { time = 7, rooms = { W1N1 = room }, creeps = {}, cpu = { bucket = 1000 } }
	screeps.Memory = { creeps = {}, rooms = { W1N1 = {} } }
	local bot
	-- rebuild makes the bot again with extra composition options.
	local function rebuild(extra)
		local spec = { modules = { econ, grow }, defaultRole = "a",
			newRoom = function(r) return { room = r, rcl = 3, memory = screeps.Memory.rooms[r.name] } end,
			primarySpawn = function() return spawn end, bucketSave = 200, bucketCritical = 50 }
		for k, v in pairs(extra or {}) do spec[k] = v end
		bot = Compose.bot(spec)
	end
	rebuild()
	local function tick()
		spawned = nil
		screeps.Memory.rooms.W1N1.desiredRoles = nil
		bot.loop(screeps.Game, screeps.Memory)
		return spawned, screeps.Memory.rooms.W1N1.nextSpawn
	end
	local function creep(name, r, ttl)
		screeps.Game.creeps[name] = { name = name, memory = { role = r, room = "W1N1" }, ticksToLive = ttl, room = room }
	end
`

func TestComposeArbiter(t *testing.T) {
	cases := []struct{ name, src string }{
		{"the first role short is built for capacity and saved for", `
			local s, next = tick()
			assert(s == nil and next == "saving for a", tostring(next))
			room.energyAvailable = 500
			s = tick()
			assert(s and s.name == "a_7" and #s.body == 5, "want a_7 of 5 parts, got " .. tostring(s and s.name))`},
		{"roster order", `
			creep("a1", "a", 1000)
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "b_7", "want b_7, got " .. tostring(s and s.name))`},
		{"saves for the first role and spawns nothing below it", `
			creep("a1", "a", 1000)
			room.energyAvailable = 50
			local s, next = tick()
			assert(s == nil, "spawned " .. tostring(s and s.name))
			assert(next == "saving for b", next)`},
		{"a creep inside its role's prespawn does not count", `
			creep("a1", "a", 40)
			creep("b1", "b", 40)
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "a_7", "want a_7, got " .. tostring(s and s.name))`},
		{"an urgent request beats the roster, with its budget and memory", `
			urgent = { { role = "b", priority = 0, budget = "available", memory = { aidFrom = "W1N1" } } }
			local s = tick()
			assert(s and s.name == "b_7", "want b_7, got " .. tostring(s and s.name))
			assert(#s.body == 3 and s.memory.aidFrom == "W1N1", "body or memory")`},
		{"an urgent request below a short role waits", `
			urgent = { { role = "c", priority = 200 } }
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "a_7", "want a_7, got " .. tostring(s and s.name))`},
		{"spawn memory and decorations", `
			creep("a1", "a", 1000); creep("b1", "b", 1000)
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "c_7", "want c_7, got " .. tostring(s and s.name))
			assert(s.memory.targetRoom == "W2N1" and s.memory.decorated == "c" and s.memory.room == "W1N1", "memory")`},
		{"idle when every role is full", `
			creep("a1", "a", 1000); creep("b1", "b", 1000); creep("c1", "c", 1000)
			local s, next = tick()
			assert(s == nil and next == "idle (economy full)", tostring(next))`},
		{"deferrable roles skip their turn when the bucket is critical", `
			creep("a1", "a", 1000); creep("c1", "c", 1000)
			screeps.Game.cpu.bucket = 10
			tick()
			assert(#ran == 1 and ran[1] == "a1", "ran " .. table.concat(ran, ","))`},
		{"a low bucket holds the turn under the limit, and the other creeps stand idle", `
			for i = 1, 4 do creep("a" .. i, "a", 1000); creep("b" .. i, "b", 1000) end
			creep("c1", "c", 1000)
			screeps.Game.cpu = { bucket = 150, limit = 10, getUsed = function() return 3 + #ran end }
			tick()
			-- From 3, creeps run until 9 of 10 CPU are used: every a, then two of the b.
			assert(table.concat(ran, ",") == "a4,a1,a2,a3,b4,b1", "ran " .. table.concat(ran, ","))
			assert(screeps.Memory.plans.b.made.budget == 2 and screeps.Memory.plans.c.made.budget == 1, "the idle are counted")
			ran, screeps.Game.time = {}, 8
			tick()
			assert(table.concat(ran, ",") == "a1,a2,a3,a4,b1,b2", "others wait the next tick: " .. table.concat(ran, ","))
			ran, screeps.Game.cpu.bucket = {}, 300
			tick()
			assert(#ran == 6, "held until the bucket has twice bucketSave: " .. #ran)
			ran, screeps.Game.cpu.bucket = {}, 400
			tick()
			assert(#ran == 9, "then every creep runs: " .. #ran)`},
		{"a bot sits the tick out while the bucket cannot pay for a turn", `
			creep("a1", "a", 1000)
			screeps.Game.cpu = { bucket = 29, limit = 10 }
			tick()
			assert(#ran == 0 and screeps.Memory.plans.bot.made.budget == 1, "ran " .. #ran)
			screeps.Game.cpu.bucket = 30
			tick()
			assert(#ran == 1, "then it takes its turn")`},
		{"when CPU is short, roles marked first run first and deferrable ones last", `
			econ.roles.b.first = true
			econ.roles.a.deferrable = true
			grow.roles.c.deferrable = nil
			rebuild()
			creep("a1", "a", 1000); creep("b1", "b", 1000); creep("c1", "c", 1000)
			screeps.Game.cpu = { bucket = 150, limit = 10, getUsed = function() return 0 end }
			tick()
			assert(table.concat(ran, ",") == "b1,c1,a1", "ran " .. table.concat(ran, ","))`},
		{"a name prefix", `
			rebuild { namePrefix = "R_" }
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "R_a_7", "want R_a_7, got " .. tostring(s and s.name))`},
		{"homeOf decides the room a creep counts for", `
			rebuild { homeOf = function(cr) return cr.memory.home end }
			creep("a1", "a", 1000); screeps.Game.creeps.a1.memory.home = "W9N9"
			creep("b1", "b", 1000); screeps.Game.creeps.b1.memory.home = "W1N1"
			room.energyAvailable = 500
			local s = tick()
			assert(s and s.name == "a_7", "a1 counts elsewhere, b1 here: want a_7, got " .. tostring(s and s.name))`},
		{"a role no module owns is re-adopted only with adoptUnknown", `
			screeps.Game.creeps.x = { name = "x", memory = { role = "zz" }, ticksToLive = 1000, room = room, body = {} }
			tick()
			assert(screeps.Game.creeps.x.memory.role == "zz", "kept by default: " .. tostring(screeps.Game.creeps.x.memory.role))
			rebuild { adoptUnknown = true }
			tick()
			assert(screeps.Game.creeps.x.memory.role == "a", "re-adopted: " .. tostring(screeps.Game.creeps.x.memory.role))`},
		{"a creep without a role takes the default", `
			screeps.Game.creeps.x = { name = "x", memory = {}, ticksToLive = 1000, room = room, body = {} }
			tick()
			assert(screeps.Game.creeps.x.memory.role == "a", tostring(screeps.Game.creeps.x.memory.role))`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTestLuaRuntime(t)
			seedMockScreepsModule(t, r)
			preloadTable(t, r)
			if err := doLuaString(r, "compose_case", composeScript+c.src); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestComposeOneOwnerPerRole refuses a composition in which two modules claim a role.
func TestComposeOneOwnerPerRole(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadTable(t, r)
	err := doLuaString(r, "compose_dup", `
		local Compose = require("compose")
		local spec = { priority = 1, body = function() end, run = function() end }
		Compose.bot { modules = { { name = "x", roles = { defender = spec } }, { name = "y", roles = { defender = spec } } } }`)
	if err == nil || !strings.Contains(err.Error(), "role defender is claimed by x and y") {
		t.Fatalf("got %v", err)
	}
}
