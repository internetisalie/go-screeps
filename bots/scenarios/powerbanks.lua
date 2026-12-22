-- Power banks: the starter notes the banks its creeps and observer see, and cracks one with
-- attackers and healers when a party it can build breaks it before it decays and its power is
-- worth the party's cost; haulers bring the power home (bots/shared/powerbanks.lua).

local sim = require("sim")

---An RCL 8 colony in home with a stocked storage, three spawns and 60 full extensions (capacity
---12,900).
local function colony(home)
    sim.room(home, { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", home, { level = 8, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = home, x = 25, y = 21, type = "storage", store = { energy = 300000 } }
    sim.structure { user = "Starter", room = home, x = 21, y = 25, type = "spawn" }
    sim.structure { user = "Starter", room = home, x = 29, y = 25, type = "spawn" }
    for i = 0, 59 do
        sim.structure { user = "Starter", room = home, x = 10 + 2 * (i % 15), y = 30 + 2 * (i // 15), type = "extension", energy = 200 }
    end
end

---W9N7's colony with a scout in the highway W10N7 beside it, which holds a bank of power and
---hits. Returns the bank's id.
local function bankNextDoor(power, hits)
    colony("W9N7")
    sim.room("W10N7", { controller = false })
    sim.creep { user = "Starter", room = "W10N7", x = 20, y = 20, name = "scout_test", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W10N7" } }
    return sim.powerBank { room = "W10N7", x = 25, y = 25, power = power, hits = hits }
end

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

---Party creeps of role alive now, by name.
local function partyNames(role)
    local out = {}
    for name, c in pairs(sim.memory("Starter").creeps or {}) do
        if c.role == role and sim.get(name) then out[#out + 1] = name end
    end
    return out
end

-- A bank next door worth its party: the colony sends a healer, then an attacker it keeps at full
-- hits, cracks the bank, and brings all the power home; the haulers set out only as the bank
-- nears breaking.
function test_starter_cracks_a_bank_and_brings_the_power_home()
    local id = bankNextDoor(2000, 300000)
    local chosen = false
    for _ = 1, 3000 do
        sim.tick()
        local mem = sim.memory("Starter")
        chosen = chosen or mem.rooms.W9N7.powerBank == id
        local e = (mem.powerBanks or {})[id]
        if e and not e.broken and #partyNames("bankHauler") > 0 then
            assert(e.hits <= 200000, "haulers out with the bank at " .. e.hits .. " hits")
        end
        for _, name in ipairs(partyNames("bankAttacker")) do
            local a = sim.must(name)
            assert(a.hits >= 3400, name .. " down to " .. a.hits .. " hits")
        end
        if stored("power") == 2000 then
            assert(chosen, "power home without the colony choosing the bank")
            return
        end
    end
    local mem = sim.memory("Starter")
    error(string.format("%d power home after 3000 ticks; chosen %s, bank %s, healers %d, attackers %d, haulers %d",
        stored("power"), tostring(chosen), tostring(mem.rooms.W9N7.powerBank), creepsWithRole("bankHealer"),
        creepsWithRole("bankAttacker"), creepsWithRole("bankHauler")))
end

-- A bank one pair breaks in a few dozen ticks: the haulers go out once the attacker does, and
-- it holds the last blow until they are beside the bank, so none of the power decays.
function test_starter_holds_the_last_blow_for_its_haulers()
    bankNextDoor(2000, 30000)
    local attacked = false
    for _ = 1, 2000 do
        sim.tick()
        attacked = attacked or creepsWithRole("bankAttacker") > 0
        assert(attacked or creepsWithRole("bankHauler") == 0, "haulers out before an attacker")
        if stored("power") == 2000 then
            return
        end
    end
    error(stored("power") .. " power home after 2000 ticks")
end

-- A full bank of 500 power is worth 25,000 energy, less than the three pairs it takes: the
-- colony notes it and leaves it alone.
function test_starter_leaves_a_bank_not_worth_its_party()
    local id = bankNextDoor(500, nil)
    sim.tick(300)
    local mem = sim.memory("Starter")
    assert((mem.powerBanks or {})[id], "bank not noted")
    assert(mem.rooms.W9N7.powerBank == nil, "colony goes after it")
    assert(creepsWithRole("bankAttacker") + creepsWithRole("bankHealer") == 0, "a bank party was spawned")
end

-- The highway three rooms off was last seen 2,000 ticks ago: fresh enough for deposits, stale
-- for banks. The colony's observer looks again and finds the bank there, and no scout is sent.
function test_starter_observes_the_highways_near_it()
    colony("W7N7")
    sim.structure { user = "Starter", room = "W7N7", x = 35, y = 20, type = "observer" }
    sim.room("W8N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.room("W9N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.room("W10N7", { controller = false })
    local id = sim.powerBank { room = "W10N7", x = 25, y = 25 }
    sim.memory("Starter", { highways = { W10N7 = sim.time() - 2000 } })
    for _ = 1, 200 do
        sim.tick()
        assert(creepsWithRole("depositScout") == 0, "a highway scout was sent")
    end
    local e = (sim.memory("Starter").powerBanks or {})[id]
    assert(e, "bank not noted after 200 ticks")
    assert(e.room == "W10N7" and e.free == 8, "noted in " .. tostring(e.room) .. " with " .. tostring(e.free) .. " free tiles")
end
