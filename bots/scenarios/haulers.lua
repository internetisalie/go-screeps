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
