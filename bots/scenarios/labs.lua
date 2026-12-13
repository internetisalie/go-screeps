-- Reactions: the starter's labs make the compounds its boosts use from what it holds.

local sim = require("sim")

---An RCL 6 colony with a storage and terminal stocked as given, three labs on the planner's
---stamp (inputs 29,15 and 30,16, output 29,14), and its hub creep. `labs` gives what each lab
---holds, in that order.
local function colony(stock, labs)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 6, spawn = { 25, 25 } })
    stock.energy = stock.energy or 50000
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage", store = stock }
    sim.structure { user = "Starter", room = "W9N7", x = 26, y = 21, type = "terminal", store = { energy = 20000 } }
    local at = { { 29, 15 }, { 30, 16 }, { 29, 14 } }
    for i, p in ipairs(at) do
        sim.structure { user = "Starter", room = "W9N7", x = p[1], y = p[2], type = "lab", store = labs and labs[i] }
    end
    sim.creep { user = "Starter", room = "W9N7", x = 27, y = 20, name = "hub_test",
        body = { "carry", "carry", "carry", "carry", "move", "move" }, memory = { role = "hub", room = "W9N7" } }
end

---What W9N7's storage, terminal and labs hold of res, and of res in the labs alone.
local function held(res)
    local total, inLabs = 0, 0
    for _, s in ipairs(sim.structures("W9N7")) do
        local n = s.store[res] or 0
        total = total + n
        if s.type == "lab" then
            inLabs = inLabs + n
        end
    end
    return total, inLabs
end

---Ticks until res is made, or fails after max.
local function until_made(res, max)
    for t = 1, max do
        sim.tick()
        if held(res) > 0 then
            return t
        end
    end
    error("no " .. res .. " after " .. max .. " ticks; batch " .. tostring(((sim.memory("Starter").rooms or {}).W9N7 or {}).lab))
end

-- With potassium and hydrogen in stock and no KH, the hub loads the input labs and the colony
-- makes KH, the haulers' boost.
function test_starter_reacts_kh_from_stock()
    colony({ K = 2000, H = 2000 })
    until_made("KH", 400)
    local lab = sim.memory("Starter").rooms.W9N7.lab
    assert(lab and lab.product == "KH", "batch " .. tostring(lab and lab.product))
end

-- With KH stocked, the colony works toward XGH2O from the bottom: ghodium from ZK and UL first.
function test_starter_reacts_ghodium_first()
    colony({ KH = 3000, ZK = 500, UL = 500, H = 1000 })
    until_made("G", 400)
end

-- From base minerals alone the colony runs the chain to GH, the upgraders' first boost: UL
-- and ZK, then ghodium from them, then GH. KH is stocked well past its target, since the
-- colony's new haulers are boosted with it.
function test_starter_reacts_chain_to_gh()
    colony({ KH = 2000, U = 300, L = 300, Z = 300, K = 300, H = 300 })
    until_made("GH", 2500)
end

-- An input lab holding a reagent the batch does not use is emptied before it is loaded.
function test_starter_clears_wrong_reagent()
    colony({ K = 2000, H = 2000 }, { { O = 100 } })
    until_made("KH", 500)
    local _, inLabs = held("O")
    assert(inLabs == 0, inLabs .. " oxygen left in the labs")
end

---Ticks until creep name has n parts boosted with res, or fails after max.
local function until_boosted(name, res, n, max)
    for _ = 1, max do
        sim.tick()
        local c = sim.get(name)
        if c and (c.boosts[res] or 0) >= n then
            return
        end
    end
    local c = sim.get(name)
    error(name .. " has " .. tostring(c and c.boosts[res]) .. " " .. res .. " parts after " .. max .. " ticks")
end

-- A hauler spawned to be boosted (memory.boost) waits at the boost lab while the hub loads it
-- with KH and energy, and goes to work with every CARRY part boosted.
function test_starter_boosts_hauler()
    colony({ KH = 1000 })
    sim.creep { user = "Starter", room = "W9N7", x = 25, y = 27, name = "hauler_test",
        body = { "carry", "carry", "carry", "carry", "move", "move" },
        memory = { role = "hauler", room = "W9N7", boost = "KH" } }
    until_boosted("hauler_test", "KH", 4, 150)
    sim.tick()
    assert(sim.memory("Starter").creeps.hauler_test.boost == nil, "still wants a boost")
end

-- An upgrader is boosted with the best of the upgraders' compounds in stock.
function test_starter_boosts_upgrader()
    colony({ GH2O = 1000 })
    sim.creep { user = "Starter", room = "W9N7", x = 25, y = 27, name = "upgrader_test",
        body = { "work", "work", "carry", "move" },
        memory = { role = "upgrader", room = "W9N7", boost = "GH2O" } }
    until_boosted("upgrader_test", "GH2O", 2, 150)
end

-- A creep with too little life ahead skips the boost and gets to work.
function test_starter_old_creep_skips_boost()
    colony({ KH = 1000 })
    sim.creep { user = "Starter", room = "W9N7", x = 25, y = 27, name = "hauler_old", ttl = 1000,
        body = { "carry", "carry", "move" }, memory = { role = "hauler", room = "W9N7", boost = "KH" } }
    sim.tick(3)
    assert(sim.memory("Starter").creeps.hauler_old.boost == nil, "old hauler still waits for a boost")
end

-- Scene: Labs reacting
-- Topic: Industry
-- Icon: flask
-- Camera: W9N7 lab
-- An RCL 6 colony making KH from stocked potassium and hydrogen.
-- The starter's base at RCL 6 with its three labs, and 2,000 K and 2,000 H in its storage. The
-- hub loads the input labs and the output lab makes KH, the haulers' boost.
function scene_labs_reacting()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 6 }
    sim.stock("W9N7", { K = 2000, H = 2000 })
end
