package bots

import "testing"

// powerRules runs src after loading the starter's power module as P, with check(got, want, msg),
// sc the mock screeps module, and store(t) a store over the table t.
func powerRules(t *testing.T, name, src string) {
	t.Helper()
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, name, `
local sc=require('screeps')
sc.STRUCTURE.POWER_SPAWN = "powerSpawn"
sc.RESOURCE.POWER, sc.RESOURCE.OPS = "power", "ops"
sc.PWR = { GENERATE_OPS = 1, OPERATE_FACTORY = 19 }
sc.POWER_CLASS = { OPERATOR = "operator" }
sc.POWER_SPAWN = { ENERGY_RATIO = 50 }
local built = {}
package.loaded.structures = setmetatable({}, { __call = function(_, room, kind) return built[kind] or {} end })
local P=require('power')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
local function store(t) t.getFreeCapacity = function(self) return 200 - (self.ops or 0) end return t end
`+src)
	if err != nil {
		t.Fatal(err)
	}
}

// TestPowerSpawnHubJobs: the hub tops the power spawn up with power from the terminal, then the
// storage, and with energy only while the room holds Power.ENERGY_FLOOR.
func TestPowerSpawnHubJobs(t *testing.T) {
	powerRules(t, "power_hub", `
local ps = { my = true, powerCapacity = 100, energyCapacity = 5000, store = { power = 50, energy = 2500 } }
built.powerSpawn = { ps }
local storage = { my = true, store = { power = 1000, energy = 60000 } }
local terminal = { my = true, store = { power = 0, energy = 0 } }
local room = { storage = storage, terminal = terminal }
local job = P.hubJob(room, 800)
check(job.res, "power", "power first") check(job.from, storage, "the terminal has none")
check(job.amount, 50, "up to what it holds")
terminal.store.power = 20
check(P.hubJob(room, 800).from, terminal, "the terminal first")
check(P.hubJob(room, 800).amount, 20, "what the terminal has")
ps.store.power = 51
job = P.hubJob(room, 800)
check(job.res, "energy", "power above half: energy") check(job.amount, 800, "a load")
check(job.from, storage, "the fuller store")
ps.store.energy = 2501
check(P.hubJob(room, 800), nil, "both above half")
ps.store.energy = 4900
check(P.hubJob(room, 800), nil, "energy above half")
ps.store.energy = 2000
storage.store.energy = 49999
check(P.hubJob(room, 800), nil, "under the energy floor")
storage.store.energy = 50000
check(P.hubJob(room, 5000).amount, 3000, "up to what it holds")
built.powerSpawn = {}
check(P.hubJob(room, 800), nil, "no power spawn")
`)
}

// TestPowerProcessAndLevels: processing needs a unit of power and its energy; free GPL levels are
// the level less one for each power creep and each of its levels.
func TestPowerProcessAndLevels(t *testing.T) {
	powerRules(t, "power_levels", `
local n = 0
local ps = { my = true, store = { power = 1, energy = 50 }, processPower = function() n = n + 1 end }
built.powerSpawn = { ps }
P.run({}) check(n, 1, "processed")
ps.store.energy = 49 P.run({}) check(n, 1, "short of energy")
ps.store.energy, ps.store.power = 50, 0 P.run({}) check(n, 1, "no power")
sc.Game.gpl = { level = 3 }
sc.Game.powerCreeps = {}
check(P.freeLevels(), 3, "no power creeps")
sc.Game.powerCreeps = { a = { level = 1 } }
check(P.freeLevels(), 1, "one of level 1")
sc.Game.powerCreeps = { a = { level = 1 }, b = { level = 0 } }
check(P.freeLevels(), 0, "and one of level 0")
`)
}

// TestOperator: created with a free level, upgraded (GENERATE_OPS, else OPERATE_FACTORY), spawned
// once it has a level, and in the world enabling powers, generating ops, renewing and delivering.
func TestOperator(t *testing.T) {
	powerRules(t, "operator", `
local calls = {}
local function rec(name, code) return function(_, ...) calls[#calls + 1] = name return code or sc.OK end end
local ps = { my = true, id = "ps", store = {} }
built.powerSpawn = { ps }
local ctrl = { isPowerEnabled = false }
local room = { name = "W9N7", storage = { id = "st" }, controller = ctrl }
sc.Memory = {}
sc.Game.gpl = { level = 1 }
sc.Game.powerCreeps = {}
local created
sc.PowerCreep = { create = function(name, cls) created = name .. "/" .. cls return sc.OK end }
P.operate(room)
check(created, "operator_W9N7/operator", "created")
check(sc.Memory.powerCreeps.operator_W9N7.room, "W9N7", "its home in memory")
sc.Game.gpl.level = 0
created = nil
P.operate(room)
check(created, nil, "no free level")

local pc = { level = 0, upgrade = rec("upgrade"), spawn = rec("spawn") }
sc.Game.powerCreeps = { operator_W9N7 = pc }
P.operate(room)
check(#calls, 0, "level 0, no free level: nothing")
sc.Game.gpl.level = 2
P.operate(room)
check(table.concat(calls, ","), "upgrade", "upgraded; level 0 is not spawned")
pc.upgrade = function(_, power) calls[#calls + 1] = "upgrade" .. power return sc.OK end
for _, c in ipairs({ { {}, "upgrade1", "GENERATE_OPS first" },
    { { [1] = {} }, "upgrade19", "OPERATE_FACTORY second" },
    { { [1] = {}, [19] = {} }, "upgrade1", "then GENERATE_OPS" } }) do
    calls, pc.powers = {}, c[1]
    P.operate(room)
    check(table.concat(calls, ","), c[2], c[3])
end
calls, pc.powers = {}, nil
pc.level, sc.Game.gpl.level = 1, 2
P.operate(room)
check(table.concat(calls, ","), "spawn", "spawned with a level")

-- In the world.
calls = {}
local near = true
pc.pos = { isNearTo = function() return near end }
pc.room, pc.ticksToLive = room, 4000
pc.store = store({ ops = 0 })
pc.powers = { [1] = { cooldown = 0 } }
pc.moveTo, pc.enableRoom, pc.usePower = rec("moveTo"), rec("enableRoom", sc.ERR.NOT_IN_RANGE), rec("usePower")
pc.renew, pc.transfer = rec("renew"), rec("transfer")
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "enableRoom,moveTo", "enables powers first")
ctrl.isPowerEnabled = true
calls = {}
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "usePower", "generates ops, parked")
calls = {}
pc.powers[1].cooldown = 3
near = false
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "moveTo", "cooling down, back to the power spawn")
calls = {}
pc.store.ops = 10
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "transfer", "10 ops: to the storage")
calls = {}
pc.store.ops, pc.ticksToLive = 0, 999
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "renew", "renews under 1,000")
calls = {}
pc.ticksToLive = 1000
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "moveTo", "1,000 left: no renewal")
calls = {}
pc.room, near = { name = "W1N1" }, true
P.runOperator(pc, room, ps)
check(table.concat(calls, ","), "moveTo", "away from home")
`)
}

// TestOperatorOperatesFactory: an operator that knows OPERATE_FACTORY operates the factory when it
// has a levelled recipe to make and its effect is ending, takes ops from the storage for it, and
// keeps 100 ops back from the storage.
func TestOperatorOperatesFactory(t *testing.T) {
	powerRules(t, "operator_factory", `
sc.STRUCTURE.FACTORY = "factory"
sc.COMMODITIES = {
    wire = { components = { silicon = 100, energy = 40 } },
    composite = { level = 1, components = { utrium_bar = 20, energy = 20 } },
    crystal = { level = 2, components = { keanium_bar = 6, energy = 45 } },
}
local calls = {}
local function rec(name, code)
    return function(_, ...)
        local parts = { name }
        for _, v in ipairs({ ... }) do parts[#parts + 1] = type(v) ~= "table" and tostring(v) or v.range and "range" .. v.range or "T" end
        calls[#calls + 1] = table.concat(parts, " ")
        return code or sc.OK
    end
end
local ps = { my = true, id = "ps", store = {} }
local factory = { my = true, store = { utrium_bar = 0, energy = 0 } }
built.powerSpawn, built.factory = { ps }, { factory }
local storage = { my = true, store = { utrium_bar = 20, energy = 20, ops = 0 } }
local room = { name = "W9N7", storage = storage, controller = { isPowerEnabled = true } }
local pc = { level = 2, room = room, ticksToLive = 4000, store = store({ ops = 100 }),
    pos = { isNearTo = function() return true end },
    powers = { [1] = { cooldown = 3 }, [19] = { cooldown = 0 } } }
pc.moveTo, pc.usePower, pc.withdraw, pc.transfer = rec("moveTo"), rec("usePower"), rec("withdraw"), rec("transfer")
local function run(msg, want)
    calls = {}
    P.runOperator(pc, room, ps)
    check(table.concat(calls, ","), want, msg)
end
run("components for composite at level 1: operate", "usePower 19 T")
factory.effects = { { effect = 19, power = 19, level = 1, ticksRemaining = 50 } }
run("50 ticks left: not yet", "")
factory.effects[1].ticksRemaining = 49
run("49 ticks left: again", "usePower 19 T")
factory.effects, factory.level = nil, 2
run("a level-2 factory has no crystal components", "")
storage.store.keanium_bar, storage.store.energy = 6, 45
run("it has now", "usePower 19 T")
pc.powers[19].cooldown = 1
run("power cooling down", "")
pc.powers[19].cooldown, pc.store.ops = 0, 40
run("40 ops, none stored: keeps them", "")
storage.store.ops = 59
run("59 stored: still short", "")
storage.store.ops = 60
run("60 stored: takes them", "withdraw T ops 60")
pc.usePower = rec("usePower", sc.ERR.NOT_IN_RANGE)
pc.store.ops = 100
run("out of range: moves within 3", "usePower 19 T,moveTo T range3")
factory.effects = { { effect = 19, power = 19, level = 2, ticksRemaining = 500 } }
pc.store.ops = 109
run("operated: 9 spare ops stay", "")
pc.store.ops = 110
run("10 spare: to the storage", "transfer T ops 10")
pc.powers[19] = nil
pc.store.ops = 10
run("no OPERATE_FACTORY: all of them", "transfer T ops 10")
`)
}
