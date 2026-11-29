-- Exit handling: a creep left on an exit tile at the end of a tick is moved across the border
-- (engine faf1bf0, as in Screeps), so any bot logic that leaves a creep there makes it bounce
-- between two rooms every tick.

local sim = require("sim")

---Rooms visited by `name` over `ticks` ticks, sampled after each tick.
---@return string[] rooms, integer crossings
local function track(name, ticks)
    local rooms, crossings, last = {}, 0, nil
    for _ = 1, ticks do
        sim.tick()
        local c = sim.get(name)
        if c then
            if last and c.room ~= last then
                crossings = crossings + 1
            end
            last = c.room
            rooms[#rooms + 1] = c.room
        end
    end
    return rooms, crossings
end

local function onEdge(c)
    return c.x == 0 or c.y == 0 or c.x == 49 or c.y == 49
end

-- The raider has no handler for roles the other bot spawned. Such a creep used to stand on
-- the exit where it was left and cross back and forth forever; it must be re-adopted and put
-- to work at home.
function test_raider_adopts_unknown_role_on_exit()
    sim.room("W8N8", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W7N8", { controller = false, sources = { { 25, 10 } } })
    sim.bot("Raider", "raider", "W8N8")
    local name = sim.creep {
        user = "Raider", room = "W8N8", x = 49, y = 25, name = "remoteBuilder_1",
        body = { "work", "carry", "move" },
        memory = { role = "remoteBuilder", room = "W8N8", homeRoom = "W8N8", targetRoom = "W7N8" },
    }
    local _, crossings = track(name, 20)
    local c = sim.get(name)
    assert(c, "creep died")
    assert(crossings <= 2, "crossed the W8N8/W7N8 border " .. crossings .. " times in 20 ticks")
    assert(c.room == "W8N8" and not onEdge(c), "ended at " .. c.room .. " " .. c.x .. "," .. c.y)
    local role = sim.memory("Raider").creeps[name].role
    assert(role == "harvester", "re-adopted as " .. tostring(role))
end

-- The raider's economy roles work whatever room they stand in. One adopted outside an owned
-- room would harvest there and never deliver; it must head home first.
function test_raider_economy_creep_outside_owned_room_goes_home()
    sim.room("W8N8", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W7N8", { controller = false, sources = { { 25, 10 } } })
    sim.bot("Raider", "raider", "W8N8")
    local name = sim.creep {
        user = "Raider", room = "W7N8", x = 25, y = 25, name = "remoteHauler_1",
        body = { "work", "carry", "move" },
        memory = { role = "remoteHauler", room = "W8N8", targetRoom = "W7N8" },
    }
    local rooms = track(name, 60)
    assert(rooms[#rooms] == "W8N8", "still in " .. tostring(rooms[#rooms]) .. " after 60 ticks")
end

-- A scout sent two rooms out used to treat the first room it entered as its target, turn
-- home after a few ticks and pick the same target again.
function test_starter_scout_reaches_two_hop_target()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W8N7", { controller = false })
    sim.room("W7N7", { controller = false })
    sim.bot("Starter", "starter", "W9N7")
    local name = sim.creep {
        user = "Starter", room = "W9N7", x = 40, y = 25, name = "scout_1", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W7N7" },
    }
    local rooms = track(name, 200)
    for _, r in ipairs(rooms) do
        if r == "W7N7" then
            return
        end
    end
    error("scout never reached W7N7; last in " .. tostring(rooms[#rooms]))
end

-- A scout retreats as soon as it sees hostiles. With recent hostile intel for the only
-- neighbour, a target behind it would send the scout in and straight back, so it must not be
-- picked at all.
function test_starter_scout_skips_targets_behind_hostile_room()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W8N7", { controller = false })
    sim.room("W7N7", { controller = false })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep { user = "Invader", room = "W8N7", x = 25, y = 25, name = "invader_1", body = { "attack", "move" } }
    sim.memory("Starter", {
        roomIntel = {
            W8N7 = { hostiles = 1, lastSeen = sim.time(), sources = 0, exits = { ["3"] = "W7N7", ["7"] = "W9N7" } },
        },
    })
    local name = sim.creep {
        user = "Starter", room = "W9N7", x = 25, y = 30, name = "scout_1", body = { "move" },
        memory = { role = "scout", room = "W9N7" },
    }
    local rooms = track(name, 60)
    for i, r in ipairs(rooms) do
        assert(r == "W9N7", "scout entered " .. r .. " at tick " .. i)
    end
end
