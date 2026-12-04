-- Room planning: layouts that must leave the room usable.

local sim = require("sim")

---Rows for a room whose only exit is on the bottom edge, x 27-37, behind a narrow pocket:
---row 46 opens at x 37-41 only, so of row 47 (where the exit wall goes) only the tiles
---near x 37 connect the room to the exit.
local function pocketRows()
    local rows = {}
    for y = 0, 49 do
        local r = {}
        for x = 0, 49 do
            local open
            if y == 0 or x == 0 or x == 49 then
                open = false
            elseif y <= 45 then
                open = true
            elseif y == 46 then
                open = x >= 37 and x <= 41
            elseif y == 47 then
                open = (x >= 27 and x <= 37) or x == 40
            else
                open = x >= 27 and x <= 37
            end
            r[#r + 1] = open and "." or "#"
        end
        rows[#rows + 1] = table.concat(r)
    end
    return rows
end

-- The exit wall's rampart gate went at the middle of the exit run, x 31-33 on row 47, with rock
-- above it, and walls on the only tiles that connect: the wall sealed the room's exit, and
-- remote creeps waited a lifetime for a path out (seed 1, W10N6, from about 75,000 ticks).
function test_starter_exit_gate_is_reachable()
    sim.room("W9N7", { rows = pocketRows(), sources = { { 10, 10 }, { 40, 10 } } })
    sim.bot("Starter", "starter", "W9N7")
    local plan
    for _ = 1, 50 do
        sim.tick()
        local rooms = sim.memory("Starter").rooms
        plan = rooms and rooms.W9N7 and rooms.W9N7.plan
        if plan and plan.perimeter then
            break
        end
    end
    assert(plan and plan.perimeter, "no plan with a perimeter after 50 ticks")
    local gates = {}
    for item in string.gmatch(plan.perimeter, "[^;]+") do
        local x, y, stype = string.match(item, "^(%d+),(%d+),(.*)$")
        if tonumber(y) == 47 and stype == "rampart" then
            gates[#gates + 1] = tonumber(x)
        end
    end
    table.sort(gates)
    assert(#gates > 0, "no gate on row 47: " .. plan.perimeter)
    local reachable = false
    for _, x in ipairs(gates) do
        reachable = reachable or (x >= 36 and x <= 37)
    end
    assert(reachable, "gates at x " .. table.concat(gates, ",") .. " on row 47; only 36-37 connect")
end
