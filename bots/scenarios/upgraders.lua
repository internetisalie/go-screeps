-- Upgraders: where they draw energy for the controller.

local sim = require("sim")

-- The controller link at 20,34 in W8N7 (seed 1, about 400,000 ticks in) is open on two
-- tiles, and full upgraders stand on both while they upgrade. The others tried the link,
-- were refused it as a blocked job, and stood for its twelve ticks, then tried it again:
-- 61,000 idle creep-ticks in 100,000, with a storage four tiles away.
function test_starter_upgrader_refused_the_controller_link_draws_from_storage()
    local rows = {}
    for _ = 0, 49 do
        rows[#rows + 1] = string.rep(".", 50)
    end
    -- Rock round the link at 12,10 but for 13,10, where another player's creep stands.
    for _, p in ipairs({ { 11, 9 }, { 12, 9 }, { 13, 9 }, { 11, 10 }, { 11, 11 }, { 12, 11 }, { 13, 11 } }) do
        local r = rows[p[2] + 1]
        rows[p[2] + 1] = r:sub(1, p[1]) .. "#" .. r:sub(p[1] + 2)
    end
    sim.room("W9N7", { rows = rows, controller = { 10, 12 } })
    sim.bot("Starter", "starter", "W9N7", { level = 5 })
    sim.structure { user = "Starter", room = "W9N7", type = "link", x = 12, y = 10, energy = 800 }
    sim.structure { user = "Starter", room = "W9N7", type = "storage", x = 30, y = 30, energy = 5000 }
    sim.creep { user = "Other", room = "W9N7", x = 13, y = 10, name = "blocker", body = { "move" } }
    sim.creep {
        user = "Starter", room = "W9N7", x = 20, y = 20, name = "upgrader_a",
        body = { "work", "carry", "move" }, memory = { role = "upgrader", room = "W9N7" },
    }
    for _ = 1, 150 do
        sim.tick()
        if sim.memory("Starter", {}).creeps.upgrader_a.working then
            return
        end
    end
    local c = sim.must("upgrader_a")
    error("upgrader_a never loaded energy; at " .. c.x .. "," .. c.y)
end
