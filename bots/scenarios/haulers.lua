-- Haulers: which energy they go for.

local sim = require("sim")

-- In seed 2, W8N7 (about 430,000 ticks in), a 7,000-energy pile lay on a full container 70
-- road tiles from the spawn, and a source's overflow refilled a pile near the spawn. Haulers
-- chose by range and reviewed their job every 15 ticks: on the long road the pile behind them
-- was nearer as the crow flies whenever it refilled past 25, so they turned back, lost it to
-- another creep, set out again and turned back again: 400 ticks to and fro on one road.
function test_starter_hauler_keeps_to_the_pile_it_set_out_for()
    local rows = {}
    for _ = 0, 49 do
        rows[#rows + 1] = string.rep(".", 50)
    end
    sim.room("W9N7", { rows = rows, controller = { 5, 5 }, sources = { { 45, 5 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    local far = sim.resource { room = "W9N7", x = 45, y = 40, amount = 3000 }
    local body = {}
    for _ = 1, 10 do
        body[#body + 1] = "carry"
        body[#body + 1] = "move"
    end
    sim.creep {
        user = "Starter", room = "W9N7", x = 10, y = 40, name = "hauler_a",
        body = body, memory = { role = "hauler", room = "W9N7", working = false },
    }
    for _ = 1, 10 do
        sim.tick()
    end
    local c = sim.must("hauler_a")
    assert(c.x > 14, "hauler_a did not set out for the far pile; at " .. c.x .. "," .. c.y)
    -- A pile appears behind it, nearer by range than the one ahead.
    sim.resource { room = "W9N7", x = 12, y = 40, amount = 200 }
    local furthest = c.x
    for _ = 1, 40 do
        sim.tick()
        c = sim.must("hauler_a")
        assert(c.x >= furthest - 1, "hauler_a turned back to the nearer pile: at " .. c.x .. "," .. c.y
            .. " after reaching x " .. furthest)
        furthest = math.max(furthest, c.x)
        if math.max(math.abs(c.x - 45), math.abs(c.y - 40)) <= 1 then
            return
        end
    end
    error("hauler_a did not reach the far pile " .. far .. " in 50 ticks; at " .. c.x .. "," .. c.y)
end

-- An open room with the starter's bot in it, for the claims below; returns a hauler's body of
-- pairs CARRY and MOVE parts. sources are its sources' tiles, one in the far corner by default.
local function openRoom(pairs, sources)
    local rows = {}
    for _ = 0, 49 do
        rows[#rows + 1] = string.rep(".", 50)
    end
    sim.room("W9N7", { rows = rows, controller = { 5, 5 }, sources = sources or { { 45, 5 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    local body = {}
    for _ = 1, pairs do
        body[#body + 1] = "carry"
        body[#body + 1] = "move"
    end
    return body
end

local function hauler(name, x, y, body)
    sim.creep {
        user = "Starter", room = "W9N7", x = x, y = y, name = name, body = body,
        memory = { role = "hauler", room = "W9N7", working = false },
    }
end

-- Two empty haulers side by side, the nearer pile only one load: the second goes for the other pile.
function test_starter_haulers_do_not_share_one_load()
    local body = openRoom(4)
    hauler("hauler_a", 20, 40, body)
    hauler("hauler_b", 20, 41, body)
    sim.resource { room = "W9N7", x = 28, y = 40, amount = 200 }
    sim.resource { room = "W9N7", x = 8, y = 40, amount = 200 }
    for _ = 1, 5 do
        sim.tick()
    end
    local a, b = sim.must("hauler_a"), sim.must("hauler_b")
    assert((a.x - 20) * (b.x - 20) < 0, "both haulers went the same way: at x " .. a.x .. " and " .. b.x)
end

-- A pile that holds both loads is shared.
function test_starter_haulers_share_a_pile_that_fills_both()
    local body = openRoom(4)
    hauler("hauler_a", 20, 40, body)
    hauler("hauler_b", 20, 41, body)
    sim.resource { room = "W9N7", x = 28, y = 40, amount = 1000 }
    sim.resource { room = "W9N7", x = 8, y = 40, amount = 200 }
    for _ = 1, 5 do
        sim.tick()
    end
    local a, b = sim.must("hauler_a"), sim.must("hauler_b")
    assert(a.x > 20 and b.x > 20, "a hauler left the nearer pile, which held both loads: at x " .. a.x .. " and " .. b.x)
end

-- A hauler keeps to the container it set out for when another claims it on the way, though one
-- nobody claims lies nearer: giving way to each new claim turned haulers back and forth between two.
function test_starter_hauler_keeps_the_load_another_claims_later()
    local body = openRoom(4, { { 41, 41 }, { 7, 41 } })
    local far = sim.structure { user = "Starter", room = "W9N7", x = 40, y = 40, type = "container", energy = 200 }
    sim.structure { user = "Starter", room = "W9N7", x = 8, y = 40, type = "container" }
    hauler("hauler_a", 10, 40, body)
    sim.tick(5)
    pcall(sim.resource, { room = "W9N7", x = 8, y = 40, amount = 200 }) -- an error, as the container takes it all
    sim.creep {
        user = "Starter", room = "W9N7", x = 40, y = 5, name = "hauler_b", body = body,
        memory = {
            role = "hauler", room = "W9N7", working = false,
            job = { v = 1, id = far, action = "withdraw", range = 1, room = "W9N7", role = "hauler", review = sim.time() + 1000 },
        },
    }
    sim.tick(20)
    local a = sim.must("hauler_a")
    assert(a.x > 28, "the hauler turned back from its load: at x " .. a.x)
end

-- Memory.plans counts what haulers planned, by first step, and why the plans ended.
function test_starter_haulers_count_their_plans()
    hauler("hauler_a", 20, 40, openRoom(1))
    sim.resource { room = "W9N7", x = 24, y = 40, amount = 100 }
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 38, type = "extension" }
    sim.tick(12)
    local plans = sim.memory("Starter").plans.hauler
    local made, ended = plans.made, plans.ended
    assert((made.pile or 0) >= 1 and (made.store or 0) >= 1, "a trip: " .. tostring(made.pile) .. " piles, " .. tostring(made.store) .. " stores")
    assert((ended.done or 0) >= 1 and not ended.refused, "loaded: " .. tostring(ended.done) .. " done, " .. tostring(ended.refused) .. " refused")
end

-- A hauler sets off for its next stop on the tick it is done at one: it leaves its pile on the tick
-- it takes it, and an extension on the tick it fills it.
function test_starter_hauler_leaves_on_the_tick_it_acts()
    local body = openRoom(2)
    hauler("hauler_a", 20, 40, body)
    sim.resource { room = "W9N7", x = 21, y = 40, amount = 400 }
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 30, type = "extension" }
    sim.structure { user = "Starter", room = "W9N7", x = 26, y = 30, type = "extension" }
    local was, stood = nil, {}
    for _ = 1, 25 do
        sim.tick()
        local a = sim.must("hauler_a")
        local at = a.x .. "," .. a.y
        if at == was then
            stood[#stood + 1] = at
        end
        was = at
        if a.y > 35 and #stood > 0 then break end
        if a.x >= 25 and (a.store.energy or 0) == 0 then break end
    end
    assert(#stood == 0, "stood still at " .. table.concat(stood, " "))
end

-- With a part-load a hauler goes on to a pile on its way home, and leaves one across the room: the
-- way there would bring less a tick than the load it has.
local function topUp(x, y)
    hauler("hauler_a", 30, 40, openRoom(4))
    sim.resource { room = "W9N7", x = 31, y = 40, amount = 150 }
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 30, type = "extension" }
    local pile = sim.resource { room = "W9N7", x = x, y = y, amount = 100 }
    for _ = 1, 4 do
        sim.tick()
        local job = sim.memory("Starter", {}).creeps.hauler_a.job
        if job and job.id == pile then return true end
    end
    return false
end

function test_starter_hauler_tops_up_on_its_way()
    assert(topUp(27, 38), "the pile on the way was left")
end

function test_starter_hauler_leaves_a_far_top_up()
    assert(not topUp(47, 5), "crossed the room for the rest of its load")
end
