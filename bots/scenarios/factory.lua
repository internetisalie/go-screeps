-- The factory: the starter places it at RCL 7, turns deposit resources into their first
-- commodity with the bar it makes from base minerals, compresses its own mineral surplus while
-- that pays, and sells what it makes (bots/shared/factory.lua).

local sim = require("sim")

---An RCL 7 colony in W9N7 (its mineral oxygen) with a storage holding energy and `store`, a
---terminal beside it holding 20,000 energy and `terminal`, and a factory beside both.
local function colony(store, terminal)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 },
        minerals = { { x = 40, y = 10, amount = 50000, type = "O" } } })
    sim.bot("Starter", "starter", "W9N7", { level = 7, spawn = { 25, 25 } })
    store.energy = store.energy or 200000
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage", store = store }
    terminal = terminal or {}
    terminal.energy = 20000
    sim.structure { user = "Starter", room = "W9N7", x = 26, y = 21, type = "terminal", store = terminal }
    sim.structure { user = "Starter", room = "W9N7", x = 24, y = 21, type = "factory" }
end

---What the colony holds of res: in W9N7's storage, terminal and factory, and carried by its
---creeps.
local function held(res)
    local n = 0
    for _, s in ipairs(sim.structures("W9N7")) do
        if not s.site and (s.type == "storage" or s.type == "terminal" or s.type == "factory") then
            n = n + (s.store[res] or 0)
        end
    end
    for name in pairs(sim.memory("Starter").creeps or {}) do
        local c = sim.get(name)
        n = n + ((c and c.store[res]) or 0)
    end
    return n
end

-- At RCL 7 the planner puts the factory beside the storage, where the hub reaches it.
function test_starter_places_factory_beside_storage()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { level = 7, spawn = { 25, 25 } })
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 21, type = "storage" }
    for _ = 1, 300 do
        sim.tick()
        for _, s in ipairs(sim.structures("W9N7")) do
            if s.type == "factory" then
                local range = math.max(math.abs(s.x - 25), math.abs(s.y - 21))
                assert(range <= 2, "factory at " .. s.x .. "," .. s.y .. ", " .. range .. " from the storage")
                return
            end
        end
    end
    error("no factory placed in 300 ticks")
end

-- With silicon and utrium in the storage, the factory makes utrium bars, then wire from them,
-- and the terminal sells the wire.
function test_starter_makes_and_sells_wire()
    colony({ silicon = 2000, U = 2000 })
    local most = 0
    for _ = 1, 3000 do
        sim.tick()
        local wire = held("wire")
        if wire > most then
            most = wire
        elseif most >= 100 and wire < most then
            return
        end
    end
    error("wire: at most " .. most .. " held, none sold; utrium bars " .. held("utrium_bar") ..
        ", silicon " .. held("silicon") .. ", factory " .. tostring(sim.memory("Starter").rooms.W9N7.factory))
end

-- A buyer pays 20 credits for oxidant, far above what 500 oxygen fetches: the factory
-- compresses the oxygen beyond what the colony keeps rather than the terminal selling it raw,
-- so oxygen only leaves 500 at a time, into the factory's runs, down to the 3,000 it keeps,
-- though it starts in the terminal and a buyer takes 333 oxygen, which no run would.
function test_starter_compresses_its_mineral_surplus()
    colony({}, { O = 6000 })
    sim.order { type = "buy", resource = "O", price = 1, amount = 333, room = "W10N10" }
    sim.order { type = "buy", resource = "oxidant", price = 20, amount = 10000, room = "W10N10" }
    for _ = 1, 1500 do
        sim.tick()
        local o = held("O")
        assert((6000 - o) % 500 == 0, "oxygen down to " .. o .. ": not by factory runs alone")
        if o <= 3000 then
            assert(held("oxidant") > 0 or o == 3000, "no oxidant")
            return
        end
    end
    local mem = sim.memory("Starter").rooms.W9N7
    error("no oxidant in 1500 ticks; oxygen " .. held("O") .. ", factory " .. tostring(mem.factory) ..
        ", compress " .. tostring(mem.compress and mem.compress.pays))
end

-- A buyer pays 10 credits for oxygen, more than its oxidant would fetch: the terminal sells
-- the oxygen beyond what the colony keeps, and the factory leaves it alone.
function test_starter_sells_its_mineral_raw_when_that_pays_more()
    colony({ O = 6000 })
    sim.order { type = "buy", resource = "O", price = 10, amount = 10000, room = "W10N10" }
    for _ = 1, 1500 do
        sim.tick()
        assert(held("oxidant") == 0, "made oxidant")
        if held("O") <= 3000 then
            return
        end
    end
    error("oxygen still " .. held("O") .. " after 1500 ticks")
end

-- Scene: Running factory
-- Topic: Industry
-- Icon: factory
-- Camera: W9N7 factory
-- RCL 7 colony making wire from stocked silicon and utrium.
-- The starter's own base at RCL 7, built out by its planner, with 2,000 silicon and 2,000 U
-- beside its 200,000 energy. It makes utrium bars, then wire, and sells it.
function scene_running_factory()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 7 }
    sim.stock("W9N7", { silicon = 2000, U = 2000 })
end

-- Scene: Levelled factory
-- Topic: Industry
-- Icon: factory
-- Camera: W9N7 factory
-- RCL 8 colony at GPL 3 making switches in a level-1 factory.
-- The starter's base at RCL 8, built out by its planner, at GPL 3 with ops, silicon, utrium and
-- oxygen in its storage. Its operator operates the factory at level 1, and the factory makes
-- oxidant, utrium bars and wire, then switches, which it sells.
function scene_levelled_factory()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 8 }
    sim.stock("W9N7", { silicon = 2000, U = 3000, O = 3000, ops = 1000 })
    sim.power("Starter", 9000)
end
