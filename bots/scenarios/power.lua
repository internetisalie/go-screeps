-- Power at RCL 8: the starter places the power spawn beside its storage and an observer near it,
-- its hub stocks the power spawn, which processes power into GPL while the colony has energy to
-- spare, and an operator power creep generates ops into the storage (bots/shared/power.lua).

local sim = require("sim")

---An RCL 8 colony in W9N7 with a storage holding store (and 300,000 energy unless given), a
---terminal holding 20,000 energy and term beside it (none for false), a power spawn, and its hub
---creep.
local function colony(store, term)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 8, spawn = { 25, 25 } })
    store.energy = store.energy or 300000
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage", store = store }
    if term ~= false then
        term = term or {}
        term.energy = 20000
        sim.structure { user = "Starter", room = "W9N7", x = 26, y = 21, type = "terminal", store = term }
    end
    sim.structure { user = "Starter", room = "W9N7", x = 24, y = 21, type = "powerSpawn" }
    sim.creep { user = "Starter", room = "W9N7", x = 25, y = 22, name = "hub_test", body = { "carry", "carry", "move" },
        memory = { role = "hub", room = "W9N7" } }
end

local function storageHolds(res)
    for _, s in ipairs(sim.structures("W9N7")) do
        if s.type == "storage" then
            return s.store[res] or 0
        end
    end
    return 0
end

-- At RCL 8 the planner puts the power spawn beside the storage, where the hub reaches it, the
-- observer near it, and the second and third spawns near it, each with open tiles round it.
function test_starter_places_power_spawn_observer_and_spawns()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 8, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage" }
    local found = {}
    for _ = 1, 300 do
        sim.tick()
        for _, s in ipairs(sim.structures("W9N7")) do
            if s.type == "powerSpawn" or s.type == "observer" then
                found[s.type] = math.max(math.abs(s.x - 25), math.abs(s.y - 21))
            end
        end
        local spawns = 0
        for _, s in ipairs(sim.structures("W9N7")) do
            if s.type == "spawn" then
                spawns = spawns + 1
                local range = math.max(math.abs(s.x - 25), math.abs(s.y - 21))
                assert(s.x == 25 and s.y == 25 or range >= 2 and range <= 3,
                    "spawn at " .. s.x .. "," .. s.y .. ", " .. range .. " from the storage")
            end
        end
        if found.powerSpawn and found.observer and spawns == 3 then
            assert(found.powerSpawn <= 2, "power spawn " .. found.powerSpawn .. " from the storage")
            assert(found.observer >= 3, "observer " .. found.observer .. " from the storage, among the hub's tiles")
            return
        end
    end
    error("power spawn " .. tostring(found.powerSpawn) .. ", observer " .. tostring(found.observer) .. ", or fewer than 3 spawns after 300 ticks")
end

-- At RCL 7 the colony keeps its one spawn: the factory goes beside the storage, no spawn near it.
function test_starter_keeps_one_spawn_at_rcl7()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 7, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage" }
    for _ = 1, 300 do
        sim.tick()
        local spawns, factory = 0, false
        for _, s in ipairs(sim.structures("W9N7")) do
            if s.type == "spawn" then spawns = spawns + 1 end
            if s.type == "factory" then factory = true end
        end
        assert(spawns == 1, spawns .. " spawns at RCL 7")
        if factory then return end
    end
    error("no factory after 300 ticks")
end

-- With power in the storage and energy to spare, the hub stocks the power spawn and it processes
-- a unit a tick.
function test_starter_processes_power()
    colony({ power = 300 })
    sim.tick(200)
    local done = sim.power("Starter")
    assert(done >= 100, done .. " power processed in 200 ticks")
end

-- Short of energy, the colony keeps its power: the hub brings no energy to the power spawn.
function test_starter_keeps_power_short_of_energy()
    colony({ power = 300, energy = 20000 })
    sim.tick(200)
    assert(sim.power("Starter") == 0, sim.power("Starter") .. " power processed with 40,000 energy held")
end

-- At GPL 2 the colony creates an operator with one level, has it learn GENERATE_OPS with the
-- other, spawns it at the power spawn, enables powers in its room and generates ops, which it
-- takes to the storage.
function test_starter_keeps_an_operator_generating_ops()
    colony({})
    sim.power("Starter", 4000)
    for _ = 1, 800 do
        sim.tick()
        if storageHolds("ops") >= 10 then
            assert(sim.get("operator_W9N7"), "ops without the operator in the world")
            return
        end
    end
    error(storageHolds("ops") .. " ops in the storage after 800 ticks")
end

-- At GPL 3 the operator learns OPERATE_FACTORY with its second level. The colony holds a
-- composite's components, a level-1 recipe, so the operator takes the storage's 100 ops and
-- operates the factory, which takes level 1 from it.
function test_starter_operates_its_factory()
    colony({ utrium_bar = 20, zynthium_bar = 20, ops = 100 })
    sim.structure { user = "Starter", room = "W9N7", x = 24, y = 20, type = "factory" }
    sim.power("Starter", 9000)
    for _ = 1, 600 do
        sim.tick()
        for _, s in ipairs(sim.structures("W9N7")) do
            if s.type == "factory" and s.level then
                assert(s.level == 1, "factory at level " .. s.level)
                return
            end
        end
    end
    error("the factory was not operated in 600 ticks; " .. storageHolds("ops") .. " ops in the storage")
end

---Whether a structure in W9N7 holds a switch.
local function switchMade()
    for _, s in ipairs(sim.structures("W9N7")) do
        if (s.store.switch or 0) > 0 then
            return true
        end
    end
    return false
end

-- With raw silicon, utrium and oxygen in the storage and the market paying well for switches, the
-- colony plans a switch, a level-1 commodity: it makes oxidant, utrium bars and wire, keeping the
-- wire from trade (the silicon makes no more than the switch takes), and once it holds a switch's
-- components its operator operates the factory and the factory makes one.
function test_starter_makes_a_level_1_commodity()
    colony({ silicon = 200, U = 1000, O = 1000, ops = 100 })
    sim.order { type = "buy", resource = "switch", price = 2000, amount = 100, room = "W10N10" }
    sim.order { type = "buy", resource = "wire", price = 30, amount = 10000, room = "W10N10" }
    sim.structure { user = "Starter", room = "W9N7", x = 24, y = 20, type = "factory" }
    sim.power("Starter", 9000)
    for _ = 1, 3000 do
        sim.tick()
        if switchMade() then
            return
        end
    end
    local mem = sim.memory("Starter")
    local chain = mem.rooms and mem.rooms.W9N7 and mem.rooms.W9N7.chain
    error("no switch in 3,000 ticks; target " .. tostring(chain and chain.target))
end

-- Trade keeps the chain's pieces: once the operator is in the world, 100 wire in the terminal,
-- which a buyer would take, waits there for the switch.
function test_starter_keeps_its_chain_from_trade()
    colony({ U = 1000, O = 1000, ops = 100 }, false)
    sim.order { type = "buy", resource = "switch", price = 2000, amount = 100, room = "W10N10" }
    sim.order { type = "buy", resource = "wire", price = 30, amount = 10000, room = "W10N10" }
    sim.structure { user = "Starter", room = "W9N7", x = 24, y = 20, type = "factory" }
    sim.power("Starter", 9000)
    for _ = 1, 300 do
        sim.tick()
        if sim.get("operator_W9N7") then
            break
        end
    end
    assert(sim.get("operator_W9N7"), "no operator in 300 ticks")
    sim.structure { user = "Starter", room = "W9N7", x = 26, y = 21, type = "terminal", store = { energy = 20000, wire = 100 } }
    for _ = 1, 1500 do
        sim.tick()
        if switchMade() then
            return
        end
    end
    error("no switch in 1,500 ticks")
end

-- At GPL 1 the colony creates its operator, but a level-0 operator has no power to use: it stays
-- out of the world.
function test_starter_waits_for_a_level_to_spawn_its_operator()
    colony({ energy = 20000 })
    sim.power("Starter", 1000)
    sim.tick(100)
    local mem = sim.memory("Starter")
    assert(mem.powerCreeps and mem.powerCreeps.operator_W9N7, "no operator created")
    assert(sim.get("operator_W9N7") == nil, "the operator was spawned")
end

-- Scene: Power bank and operator
-- Topic: Industry
-- Icon: bolt
-- Camera: W9N7 powerSpawn
-- An RCL 8 colony at GPL 2 with a power bank in the highway next door.
-- The starter's base at RCL 8, built out by its planner with its power spawn, observer and three
-- spawns, 3,000 power in the storage and 4,000 already processed, so its operator spawns and
-- generates ops. A 3,000-power bank stands in the highway room to its west, with a scout beside
-- it; the colony sends a healer and an attacker to it once its economy's creeps are spawned.
function scene_power_bank_and_operator()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 8 }
    sim.stock("W9N7", { power = 3000 })
    sim.power("Starter", 4000)
    local _, x, y = sim.powerBank { room = "W10N7", power = 3000 }
    for _, d in ipairs({ { 1, 0 }, { -1, 0 }, { 0, 1 }, { 0, -1 }, { 1, 1 }, { -1, -1 }, { 1, -1 }, { -1, 1 } }) do
        if pcall(sim.creep, { user = "Starter", room = "W10N7", x = x + d[1], y = y + d[2], name = "scout_bank",
                body = { "move" }, memory = { role = "scout", room = "W9N7", targetRoom = "W10N7" } }) then
            break
        end
    end
end
