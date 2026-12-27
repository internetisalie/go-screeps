-- Highway deposits: the starter notes the deposits its creeps see and works one while its
-- harvester would bring home enough over its life to pay the trip (bots/shared/deposits.lua).

local sim = require("sim")

---An RCL 6 colony in W9N7 with a stocked storage and 20 full extensions (capacity 1,300), the
---highway W10N7 beside it holding a deposit harvested `harvested` times over, and a scout there
---that sees it. Returns the deposit's id.
local function colony(harvested)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.room("W10N7", { controller = false })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage", store = { energy = 50000 } }
    for i = 0, 19 do
        sim.structure { user = "Starter", room = "W9N7", x = 30 + i % 10, y = 30 + 2 * (i // 10), type = "extension", energy = 100 }
    end
    sim.creep { user = "Starter", room = "W10N7", x = 20, y = 20, name = "scout_test", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W10N7" } }
    return sim.deposit { room = "W10N7", x = 25, y = 25, harvested = harvested }
end

---The deposit the colony's deposit goal is about, if it has one.
local function goal()
    local g = (sim.memory("Starter").rooms.W9N7.goals or {}).deposit
    return g and g.target
end

---Give the colony the deposit goal id, as if it had chosen it, and a harvester out there.
local function working(id)
    local rooms = sim.memory("Starter").rooms
    rooms.W9N7.goals = rooms.W9N7.goals or {}
    rooms.W9N7.goals.deposit = { target = id, since = sim.time(), expires = sim.time() + 30 }
    sim.memory("Starter", { rooms = rooms })
    sim.creep { user = "Starter", room = "W10N7", x = 24, y = 24, name = "harvester_test",
        body = { "work", "work", "work", "work", "work", "carry", "move", "move", "move", "move", "move", "move" },
        memory = { role = "depositHarvester", room = "W9N7", deposit = id } }
end

---How much of res W9N7's storage holds.
local function stored(res)
    for _, s in ipairs(sim.structures("W9N7")) do
        if s.type == "storage" then
            return s.store[res] or 0
        end
    end
    return 0
end

local function creepsWithRole(role)
    local n = 0
    for _, c in pairs(sim.memory("Starter").creeps or {}) do
        if c.role == role then n = n + 1 end
    end
    return n
end

-- A fresh deposit next door pays the trip: the colony sends a harvester and haulers, and what
-- they bring home lands in the storage.
function test_starter_brings_home_a_fresh_deposit()
    local id = colony(0)
    local res
    for _ = 1, 3000 do
        sim.tick()
        local mem = sim.memory("Starter")
        res = res or ((mem.deposits or {})[id] or {}).type
        if res and stored(res) > 0 then
            assert(goal() == id, "colony's deposit " .. tostring(goal()))
            return
        end
    end
    error("no " .. tostring(res) .. " in the storage after 3000 ticks; deposit " ..
        tostring(goal()))
end

-- A deposit cooling down for 64 ticks a harvest gives a harvester well under 1,000 units over
-- its life: the colony notes it and leaves it alone.
function test_starter_leaves_a_slow_deposit()
    local id = colony(10000)
    sim.tick(600)
    local mem = sim.memory("Starter")
    local e = (mem.deposits or {})[id]
    assert(e and e.lastCooldown == 64, "deposit not noted: " .. tostring(e and e.lastCooldown))
    assert(goal() == nil, "colony works it")
    assert(creepsWithRole("depositHarvester") == 0, "a deposit harvester was spawned")
end

-- A deposit cooling down for 15 ticks a harvest is not worth starting on, but a colony already
-- working it goes on, though a rival's worker stands beside it and a raider is at home.
function test_starter_keeps_a_deposit_it_works()
    local id = colony(3000)
    sim.tick(100)
    assert(goal() == nil, "started on a slow deposit")
    working(id)
    sim.creep { user = "Rival", room = "W10N7", x = 26, y = 26, name = "rival_worker", body = { "work", "carry", "move" } }
    sim.creep { user = "Rival", room = "W9N7", x = 45, y = 5, name = "rival_raider", body = { "tough", "attack", "move" } }
    for t = 1, 100 do
        sim.tick()
        assert(goal() == id, "gave the deposit up after " .. t .. " ticks")
    end
end

-- One that has slowed to 64 ticks a harvest is given up at the next review, and its harvester
-- goes home and is recycled.
function test_starter_gives_up_a_deposit_that_slows()
    local id = colony(10000)
    sim.tick(100)
    working(id)
    for _ = 1, 300 do
        sim.tick()
        if goal() == nil and creepsWithRole("depositHarvester") == 0 then return end
    end
    error("goal " .. tostring(goal()) .. ", harvesters " .. creepsWithRole("depositHarvester"))
end

-- No creep has seen the highway three rooms off, past where the colony's scout goes for
-- remotes: the colony sends a deposit scout, which finds the deposit there.
function test_starter_scouts_the_highways_near_it()
    sim.room("W7N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.room("W8N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.room("W9N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.room("W10N7", { controller = false })
    sim.bot("Starter", "starter", "W7N7", { level = 6, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W7N7", x = 25, y = 21, type = "storage", store = { energy = 50000 } }
    for i = 0, 19 do
        sim.structure { user = "Starter", room = "W7N7", x = 30 + i % 10, y = 30 + 2 * (i // 10), type = "extension", energy = 100 }
    end
    local id = sim.deposit { room = "W10N7", x = 25, y = 25, harvested = 0 }
    for _ = 1, 1500 do
        sim.tick()
        local e = (sim.memory("Starter").deposits or {})[id]
        if e then
            assert(e.room == "W10N7", "noted in " .. tostring(e.room))
            return
        end
    end
    error("deposit not noted after 1500 ticks; deposit scouts " .. creepsWithRole("depositScout"))
end

-- Scene: Deposit in reach
-- Topic: Industry
-- Icon: resources
-- Camera: W10N7 deposit
-- A fresh deposit in the highway beside an RCL 6 colony whose mineral is mined out.
-- The starter's base at RCL 6 in W9N7, and a deposit in the highway room to its west with a
-- scout beside it. The colony picks the deposit at once and sends a deposit harvester once its
-- economy's creeps are spawned, about 600 ticks in.
function scene_deposit_worked()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 6 }
    sim.mineral { room = "W9N7", amount = 0 } -- a colony works its own mineral before a deposit
    local _, x, y = sim.deposit { room = "W10N7" }
    -- A scout beside the deposit, so the colony knows of it at once.
    for _, d in ipairs({ { 1, 0 }, { -1, 0 }, { 0, 1 }, { 0, -1 }, { 1, 1 }, { -1, -1 }, { 1, -1 }, { -1, 1 } }) do
        if pcall(sim.creep, { user = "Starter", room = "W10N7", x = x + d[1], y = y + d[2], name = "scout_deposit",
                body = { "move" }, memory = { role = "scout", room = "W9N7", targetRoom = "W10N7" } }) then
            break
        end
    end
end
