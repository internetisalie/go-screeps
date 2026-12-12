package bots

import "testing"

// scoringScript sets up a room for compose.lua's scoring arbiter: roles whose body is one
// WORK per 100 energy, a module whose requests are reqs, and a tick() that returns what each
// spawn was asked for.
const scoringScript = `
	local screeps = require("screeps")
	local Compose = require("compose")
	local function role()
		return { body = function(budget)
			if budget < 100 then return nil end
			local b = {}
			for _ = 1, budget // 100 do b[#b + 1] = "work" end
			return b
		end, run = function() end }
	end
	reqs = {}
	local m = { name = "m", roles = { a = role(), b = role(), c = role() }, requests = function() return reqs end }
	local spawned = {}
	local function spawnOf(name)
		return { name = name, spawnCreep = function(_, body, cname, opts)
			spawned[#spawned + 1] = { spawn = name, body = body, name = cname, memory = opts.memory }
			return screeps.OK
		end }
	end
	spawns = { spawnOf("s1") }
	room = { name = "W1N1", energyAvailable = 300, energyCapacityAvailable = 300, controller = { my = true, level = 3 } }
	screeps.Game = { time = 7, rooms = { W1N1 = room }, creeps = {}, cpu = { bucket = 1000 } }
	screeps.Memory = { creeps = {}, rooms = { W1N1 = {} } }
	income = 0
	local bot = Compose.bot { modules = { m, { name = "econ", sense = function(c) c.facts.income = income end } },
		arbiter = "scoring", defaultRole = "a",
		newRoom = function(r) return { room = r, rcl = 3, memory = screeps.Memory.rooms[r.name] } end,
		primarySpawn = function() return spawns[1] end, spawns = function() return spawns end }
	function tick()
		spawned = {}
		bot.loop(screeps.Game, screeps.Memory)
		return spawned, screeps.Memory.rooms.W1N1.nextSpawn
	end
	need, want = Compose.need, Compose.want
	function expect(got, ...)
		local names = { ... }
		assert(#got == #names, "spawned " .. #got .. ", want " .. #names)
		for i, n in ipairs(names) do
			assert(got[i].memory.role == n, "spawn " .. i .. " is " .. got[i].memory.role .. ", want " .. n)
		end
	end
`

func TestComposeScoring(t *testing.T) {
	cases := []struct{ name, src string }{
		{"a need beats any want, and the room saves for it", `
			reqs = { want("a", 1000, "cheap and valuable", { budget = 100 }), need("b", 1, "expensive", { budget = 500 }) }
			room.energyCapacityAvailable = 500
			local got, next = tick()
			expect(got)
			assert(next:find("saving for b", 1, true), next)`},
		{"due needs go by loss, largest first", `
			spawns = { spawns[1], { name = "s2", spawnCreep = spawns[1].spawnCreep } }
			reqs = { need("a", 5, "small", { budget = 100 }), need("b", 50, "big", { budget = 100 }) }
			expect(tick(), "b", "a")`},
		{"wants go by value per energy over their life", `
			reqs = { want("a", 2, "low", { budget = 100 }), want("b", 1, "high per energy", { budget = 100 }), want("c", 3, "dear", { budget = 300 }) }
			local got = tick()
			expect(got, "a")`},
		{"a value may be a function of the body", `
			reqs = { want("a", 1, "flat", { budget = 100 }), want("b", function(body) return 2 * #body end, "two per part", { budget = 300 }) }
			room.energyAvailable = 300
			expect(tick(), "b")`},
		{"travel shortens the life a want is worth", `
			reqs = { want("a", 1, "far", { budget = 100, travel = 1000 }), want("b", 1, "near", { budget = 100 }) }
			expect(tick(), "b")`},
		{"a reservation holds a want that would still be spawning when it must start", `
			reqs = { want("a", 1, "slow", { budget = 300 }), need("b", 5, "dying", { budget = 100, from = 8 }) }
			room.energyAvailable, room.energyCapacityAvailable = 500, 500 -- energy enough for both
			local got, next = tick()
			expect(got)
			assert(next:find("holding for b", 1, true), next)`},
		{"a want short enough to finish first takes the spawn", `
			reqs = { want("a", 1, "quick", { budget = 100 }), need("b", 5, "dying", { budget = 100, from = 8 }) }
			room.energyAvailable, income = 300, 0
			expect(tick(), "a")`},
		{"a second spawn frees the first for a want", `
			spawns = { spawns[1], { name = "s2", spawnCreep = spawns[1].spawnCreep } }
			reqs = { want("a", 1, "slow", { budget = 100 }), need("b", 5, "dying", { budget = 100, from = 2 }) }
			expect(tick(), "a")`},
		{"a reservation keeps the energy it will need", `
			reqs = { want("a", 1, "spends", { budget = 200 }), need("b", 5, "dying", { budget = 300, from = 100 }) }
			local got = tick()
			expect(got)
			income = 3 -- 100 left, plus 3 a tick over the 91 ticks before it must start
			expect(tick(), "a")`},
		{"capacity bounds the energy held at once, not owed in all", `
			-- Two replacements of 300 each, 500 ticks apart: the spawn refills between them.
			reqs = { want("a", 1, "spends", { budget = 100 }), need("b", 5, "dying", { budget = 300, from = 300 }),
				need("c", 5, "dying later", { budget = 300, from = 800 }) }
			income = 2 -- 200 left, 600 by the first start, capped at 300; 1,000 more by the second
			expect(tick(), "a")
			reqs[3] = need("c", 5, "dying soon after", { budget = 300, from = 330 })
			expect((tick())) -- 30 ticks bring back 60 of the 300 the second one needs`},
		{"the best want is saved for", `
			reqs = { want("a", 10, "best", { budget = 300 }), want("b", 1, "worse", { budget = 100 }) }
			room.energyAvailable = 200
			local got, next = tick()
			expect(got)
			assert(next == "saving for a", next)`},
		{"spawns in one tick get distinct names", `
			spawns = { spawns[1], { name = "s2", spawnCreep = spawns[1].spawnCreep } }
			reqs = { need("a", 5, "x", { budget = 100 }), need("a", 5, "y", { budget = 100 }) }
			local got = tick()
			expect(got, "a", "a")
			assert(got[1].name ~= got[2].name, got[1].name)`},
		{"idle with nothing asked", `
			local got, next = tick()
			expect(got)
			assert(next == "idle (economy full)", next)`},
		{"a want short for too long is reported", `
			reqs = { want("a", 1, "never", { budget = 900 }) }
			local logged = {}
			print = function(s) logged[#logged + 1] = s end
			tick()
			screeps.Game.time = 3007
			tick()
			assert(#logged == 1 and logged[1]:find("a wanted for 3000 ticks", 1, true), table.concat(logged, "|"))`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTestLuaRuntime(t)
			seedMockScreepsModule(t, r)
			preloadTable(t, r)
			if err := doLuaString(r, "scoring_case", scoringScript+c.src); err != nil {
				t.Fatal(err)
			}
		})
	}
}
