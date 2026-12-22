-- Parking: creeps with nothing to do wait near the spawn. Where they waited, they shut ways.

local sim = require("sim")

-- A band of rock across the room with a one-tile gap at 28,22: the spawn's only way north.
local function gapRoom()
    local rows = {}
    for y = 0, 49 do
        if y == 22 then
            rows[#rows + 1] = string.rep("#", 28) .. "." .. string.rep("#", 21)
        else
            rows[#rows + 1] = string.rep(".", 50)
        end
    end
    return rows
end

---Ticks the room and fails unless name leaves the gap for a tile with open ground all round.
local function leavesGap(rows, name)
    for _ = 1, 60 do
        sim.tick()
    end
    local c = sim.must(name)
    for x = c.x - 1, c.x + 1 do
        for y = c.y - 1, c.y + 1 do
            if rows[y + 1]:sub(x + 1, x + 1) == "#" then
                error(name .. " waits at " .. c.x .. "," .. c.y .. ", beside rock: in the way through the gap")
            end
        end
    end
end

-- Idle defenders held within two tiles of spawn+(3,-3). In W7N6 (seed 5, about 410,000 ticks in)
-- that is the one way out of the ring of extensions round the spawn, and two defenders
-- standing there kept builders, haulers and miners in for a thousand ticks at a time.
function test_starter_idle_defender_parks_out_of_the_way()
    local rows = gapRoom()
    sim.room("W9N7", { rows = rows, controller = { 10, 40 } })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep {
        user = "Starter", room = "W9N7", x = 28, y = 22, name = "defender_a",
        body = { "attack", "move" }, memory = { role = "defender", room = "W9N7" },
    }
    leavesGap(rows, "defender_a")
end

-- A hauler with nothing to fetch stood wherever it was.
function test_starter_idle_hauler_parks_out_of_the_way()
    local rows = gapRoom()
    sim.room("W9N7", { rows = rows, controller = { 10, 40 } })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep {
        user = "Starter", room = "W9N7", x = 28, y = 22, name = "hauler_a",
        body = { "carry", "move" }, memory = { role = "hauler", room = "W9N7" },
    }
    leavesGap(rows, "hauler_a")
end
