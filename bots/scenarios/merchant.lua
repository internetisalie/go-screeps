-- The merchant: the starter's economy and industry plus the market module, which holds sell
-- orders under every other seller's and contests deposits (bots/shared/market.lua,
-- bots/shared/mod/market.lua).

local sim = require("sim")

---An RCL 6 colony of user's code in room, its mineral `mineral`, with a storage and a terminal
---holding 20,000 energy and `terminal`.
local function colony(user, code, room, mineral, terminal)
    sim.room(room, { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 },
        minerals = { { x = 40, y = 10, amount = 50000, type = mineral } } })
    sim.bot(user, code, room, { level = 6, spawn = { 25, 25 } })
    sim.structure { user = user, room = room, x = 25, y = 21, type = "storage", store = { energy = 100000 } }
    if terminal then
        terminal.energy = 20000
        sim.structure { user = user, room = room, x = 26, y = 21, type = "terminal", store = terminal }
    end
end

---What user's storage and terminal in room hold of res.
local function held(room, res)
    local n = 0
    for _, s in ipairs(sim.structures(room)) do
        if not s.site and (s.type == "storage" or s.type == "terminal") then
            n = n + (s.store[res] or 0)
        end
    end
    return n
end

-- The merchant offers its zynthium beyond the 3,000 it keeps a step under the NPCs' ask; the
-- starter, short of zynthium, buys from the cheapest seller, so it buys from the merchant. No
-- NPC takes a player's order, so the merchant's zynthium only leaves through the starter.
function test_merchant_undercuts_and_sells_to_the_starter()
    colony("Merchant", "merchant", "W9N7", "Z")
    colony("Starter", "starter", "W7N7", "O")
    sim.credits("Merchant", 3000)
    sim.credits("Starter", 20000)
    -- The merchant's terminal comes once the NPCs' orders stand, so it has an ask to undercut;
    -- the starter's once the merchant's order stands, so its first zynthium is the merchant's.
    for _ = 1, 20 do
        sim.tick()
    end
    sim.structure { user = "Merchant", room = "W9N7", x = 26, y = 21, type = "terminal", store = { energy = 20000, Z = 4500 } }
    for _ = 1, 20 do
        sim.tick()
    end
    sim.structure { user = "Starter", room = "W7N7", x = 26, y = 21, type = "terminal", store = { energy = 20000 } }
    for _ = 1, 2000 do
        sim.tick()
        local bought = held("W7N7", "Z")
        if bought > 0 then
            assert(held("W9N7", "Z") == 4500 - bought, "merchant zynthium " .. held("W9N7", "Z") ..
                ", starter bought " .. bought)
            assert(sim.credits("Merchant") > 3000, "merchant credits " .. sim.credits("Merchant"))
            return
        end
    end
    error("the starter bought no zynthium; merchant holds " .. held("W9N7", "Z") ..
        ", credits " .. sim.credits("Merchant"))
end

---An RCL 6 colony of user's code in W9N7 with a stocked storage and 20 full extensions, the
---highway W10N7 beside it holding a fresh deposit, a scout there that sees it, and a rival's
---unarmed worker beside the deposit. Returns the deposit's id.
local function depositColony(user, code)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } }, controller = { 25, 8 } })
    sim.room("W10N7", { controller = false })
    sim.bot(user, code, "W9N7", { level = 6, spawn = { 25, 25 } })
    sim.structure { user = user, room = "W9N7", x = 25, y = 21, type = "storage", store = { energy = 50000 } }
    for i = 0, 19 do
        sim.structure { user = user, room = "W9N7", x = 30 + i % 10, y = 30 + 2 * (i // 10), type = "extension", energy = 100 }
    end
    sim.creep { user = user, room = "W10N7", x = 20, y = 20, name = "scout_test", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W10N7" } }
    sim.creep { user = "Rival", room = "W10N7", x = 26, y = 26, name = "rival_worker",
        body = { "work", "work", "carry", "move" } }
    return sim.deposit { room = "W10N7", x = 25, y = 25, harvested = 0 }
end

-- An unarmed rival worker at the deposit does not keep the merchant away: it works the deposit.
function test_merchant_contests_a_deposit_beside_an_unarmed_rival()
    local id = depositColony("Merchant", "merchant")
    for _ = 1, 300 do
        sim.tick()
        if sim.memory("Merchant").rooms.W9N7.deposit == id then
            return
        end
    end
    error("the merchant chose no deposit; intel " .. tostring((sim.memory("Merchant").roomIntel or {}).W10N7))
end

-- The starter leaves a deposit where it saw any hostile creep lately, armed or not.
function test_starter_leaves_a_deposit_beside_a_rival()
    local id = depositColony("Starter", "starter")
    for _ = 1, 300 do
        sim.tick()
        assert(sim.memory("Starter").rooms.W9N7.deposit == nil, "the starter chose the deposit")
    end
    assert((sim.memory("Starter").deposits or {})[id], "the starter never saw the deposit")
end

-- Scene: Market rivalry
-- Topic: Market
-- Camera: W9N7 26 21
-- The starter against a merchant undercutting its orders.
-- The merchant in W9N7 holds zynthium and sells it a step under the NPCs' ask; the starter in
-- W7N7, short of zynthium, buys from it.
function scene_market_rivalry()
    colony("Merchant", "merchant", "W9N7", "Z")
    colony("Starter", "starter", "W7N7", "O")
    sim.credits("Merchant", 3000)
    sim.credits("Starter", 20000)
    sim.tick(20)
    sim.structure { user = "Merchant", room = "W9N7", x = 26, y = 21, type = "terminal", store = { energy = 20000, Z = 4500 } }
    sim.tick(20)
    sim.structure { user = "Starter", room = "W7N7", x = 26, y = 21, type = "terminal", store = { energy = 20000 } }
end
