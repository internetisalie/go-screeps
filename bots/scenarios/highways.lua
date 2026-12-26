-- Highway rooms (a coordinate on a multiple of 10) have no controller, sources or mineral
-- (docs/world.md). The starter's home W9N7 borders one, W10N7; it must never pick it to mine or
-- to claim.

local sim = require("sim")

-- With intel on both neighbours, gathered by its own scouts, the starter mines the ordinary
-- room and leaves the highway alone, both as its remote and as its expansion.
function test_starter_never_mines_or_claims_a_highway()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W10N7", { controller = false })
    sim.room("W8N7", { sources = { { 25, 10 }, { 25, 40 } } })
    sim.bot("Starter", "starter", "W9N7")
    for _, r in ipairs({ "W10N7", "W8N7" }) do
        sim.creep {
            user = "Starter", room = r, x = 25, y = 25, name = "scout_" .. r, body = { "move" },
            memory = { role = "scout", room = "W9N7", targetRoom = r },
        }
    end
    for _ = 1, 300 do
        sim.tick()
        local mem = sim.memory("Starter")
        for name, c in pairs(mem.creeps or {}) do
            if c.role ~= "scout" and c.targetRoom == "W10N7" then
                error(name .. " (" .. tostring(c.role) .. ") was sent to the highway W10N7")
            end
        end
        local goals = ((mem.rooms or {}).W9N7 or {}).goals or {}
        assert((goals.remote or {}).target ~= "W10N7", "W10N7, a highway, is the remote")
        assert((goals.expand or {}).target ~= "W10N7", "W10N7, a highway, is the expansion target")
    end
    local mem = sim.memory("Starter")
    local intel = mem.roomIntel or {}
    assert(intel.W10N7 and intel.W10N7.sources == 0, "no intel on the highway W10N7")
    assert(intel.W8N7 and intel.W8N7.sources == 2, "no intel on W8N7")
    local remote = (((mem.rooms or {}).W9N7 or {}).goals or {}).remote or {}
    assert(remote.target == "W8N7", "remote is " .. tostring(remote.target) .. ", want W8N7")
end
