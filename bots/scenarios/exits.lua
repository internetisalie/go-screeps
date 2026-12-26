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

-- A 2-hop target picked through a safe neighbour used to be approached by findExitTo's route,
-- which can run through the hostile one: the scout stepped in, saw the hostiles, went home and
-- picked the same target, for hundreds of ticks. It must go around. (The way home from the
-- target may cross the hostile room: the scout then retreats home, which is where it is going.)
function test_starter_scout_goes_around_hostile_neighbour()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W9N8", { controller = false })
    sim.room("W10N7", { controller = false })
    sim.room("W10N8", { controller = false })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep { user = "Invader", room = "W9N8", x = 25, y = 25, name = "invader_1", body = { "attack", "move" } }
    sim.memory("Starter", {
        roomIntel = {
            W9N8 = { hostiles = 1, lastSeen = sim.time(), sources = 0, exits = { ["5"] = "W9N7", ["7"] = "W10N8" } },
            W10N7 = { hostiles = 0, lastSeen = sim.time(), sources = 0, exits = { ["1"] = "W10N8", ["3"] = "W9N7" } },
        },
    })
    local name = sim.creep {
        user = "Starter", room = "W9N7", x = 25, y = 10, name = "scout_1", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W10N8" },
    }
    local rooms = track(name, 200)
    for i, r in ipairs(rooms) do
        if r == "W10N8" then
            return
        end
        assert(r ~= "W9N8", "scout entered hostile W9N8 at tick " .. i)
    end
    error("scout never reached W10N8; last in " .. tostring(rooms[#rooms]))
end

-- Exit tiles are walkable, so the way to an exit could run along the room's edge (here a
-- corridor beside it), step onto another exit and leave the room it meant to cross.
function test_starter_scout_keeps_off_other_exits()
    local rows = {}
    for y = 0, 49 do
        if y == 0 then
            rows[#rows + 1] = string.rep("#", 11) .. string.rep(".", 38) .. "#"
        elseif y < 40 then
            rows[#rows + 1] = ".." .. string.rep("#", 9) .. string.rep(".", 39)
        else
            rows[#rows + 1] = string.rep(".", 50)
        end
    end
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W8N7", { controller = false, rows = rows })
    sim.room("W8N8", { controller = false })
    sim.bot("Starter", "starter", "W9N7")
    local name = sim.creep {
        user = "Starter", room = "W8N7", x = 1, y = 5, name = "scout_1", body = { "move" },
        memory = { role = "scout", room = "W9N7", targetRoom = "W8N8" },
    }
    local rooms, crossings = track(name, 150)
    for i, r in ipairs(rooms) do
        if r == "W8N8" then
            return
        end
        assert(r == "W8N7", "scout left W8N7 for " .. r .. " at tick " .. i)
    end
    error("scout never reached W8N8 (" .. crossings .. " crossings)")
end

-- A raider on the exit tile into the starter's room steps in and out every tick. A defender
-- that walked back to its patrol post whenever the room looked clear let it in again and
-- never came within reach: hundreds of ticks with no blow struck. Holding on lets it hit.
function test_starter_defender_hits_creep_bouncing_on_exit()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W9N8", { controller = false })
    sim.bot("Starter", "starter", "W9N7")
    local raider = sim.creep { user = "Raider", room = "W9N7", x = 24, y = 0, name = "raider_1", body = { "tough", "move" } }
    sim.creep {
        user = "Starter", room = "W9N7", x = 26, y = 4, name = "defender_1", body = { "attack", "move" },
        memory = { role = "defender", room = "W9N7" },
    }
    local start = sim.get(raider).hits
    for _ = 1, 40 do
        sim.tick()
        local c = sim.get(raider)
        if not c or c.hits < start then
            return
        end
    end
    error("defender never hit the raider bouncing on the exit")
end

---Rows for a room whose east exit at y 26-27 opens into a strip one tile wide, x 48, walled
---off from the room at x 47 except below y 27, as an exit wall leaves it; with east, the
---rows of the neighbour beyond that exit.
local function stripRows(east)
    local rows = {}
    for y = 0, 49 do
        local r = {}
        for x = 0, 49 do
            local wall
            if east then
                wall = x <= 1 and y >= 20 and y <= 25
            else
                wall = (x == 47 and y >= 20 and y <= 27) or (x >= 48 and y >= 20 and y <= 25)
            end
            r[#r + 1] = wall and "#" or "."
        end
        rows[#rows + 1] = table.concat(r)
    end
    return rows
end

-- Assault creeps back from a called-off raid stood still on the first tiles off the exit,
-- and those that came after had nowhere to step, so the engine carried them back across:
-- a dismantler bounced on the border for 955 ticks (seed 1, about 300,800 ticks in).
function test_starter_assault_home_clears_exit()
    sim.room("W9N7", { rows = stripRows(), sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W8N7", { rows = stripRows(true), controller = false })
    sim.bot("Starter", "starter", "W9N7")
    local mem = { role = "dismantler", room = "W9N7", state = "assault" }
    local body = { "work", "move" }
    sim.creep { user = "Starter", room = "W9N7", x = 48, y = 26, name = "dismantler_a", body = body, memory = mem }
    sim.creep { user = "Starter", room = "W9N7", x = 48, y = 27, name = "dismantler_b", body = body, memory = mem }
    sim.creep { user = "Starter", room = "W8N7", x = 1, y = 26, name = "dismantler_c", body = body, memory = mem }
    local rooms, crossings = track("dismantler_c", 40)
    local c = sim.get("dismantler_c")
    assert(c and c.room == "W9N7" and not onEdge(c),
        "dismantler_c ends in " .. tostring(c and c.room) .. " after " .. crossings .. " crossings")
    assert(crossings <= 2, crossings .. " crossings; last rooms " .. table.concat(rooms, ",", math.max(1, #rooms - 5)))
end

-- A wave whose target was gone stood at home for the rest of its life: two dismantlers waited
-- 1500 ticks each (seed 1, about 400,700 ticks in). Without a target it goes back to a spawn.
function test_starter_assault_without_target_is_recycled()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep {
        user = "Starter", room = "W9N7", x = 25, y = 40, name = "dismantler_a",
        body = { "work", "move" }, memory = { role = "dismantler", room = "W9N7" },
    }
    sim.tick(150)
    local c = sim.get("dismantler_a")
    assert(c == nil, "dismantler_a still at " .. tostring(c and (c.x .. "," .. c.y)) .. " after 150 ticks without a target")
end

-- A creep crossing onto an exit tile whose neighbours in the new room are all taken cannot step
-- off the edge, and the move across returns it to the room it left. Crossing at the same tile
-- again repeated that every tick, for as long as the tiles stayed taken (seed 4, W9N5 into W9N6
-- at tick 491,100: a two-tile-wide entry into W9N6 with creeps working in it).
local EDGE_SOUTH = {
    "#################....#############################",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
}
local EDGE_NORTH = {
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "..................................................",
    "#################....#############################",
    "#################....#############################",
}

function test_starter_crosses_elsewhere_when_landing_is_blocked()
    sim.room("W9N5", { rows = EDGE_SOUTH, sources = { { 10, 40 }, { 40, 40 } }, controller = { 25, 30 } })
    sim.room("W9N6", { rows = EDGE_NORTH, controller = false, sources = { { 25, 10 } } })
    sim.bot("Starter", "starter", "W9N5")
    -- No MOVE parts: they hold 17,48 and 18,48 whatever they try.
    for i, x in ipairs { 17, 18 } do
        sim.creep { user = "Starter", room = "W9N6", x = x, y = 48, name = "remoteBuilder_" .. i, body = { "work", "carry" },
            memory = { role = "remoteBuilder", room = "W9N5", targetRoom = "W9N6", working = false } }
    end
    local name = sim.creep {
        user = "Starter", room = "W9N5", x = 17, y = 1, name = "remoteHauler_1",
        body = { "carry", "carry", "move", "move" },
        memory = { role = "remoteHauler", room = "W9N5", targetRoom = "W9N6", working = false,
            exitTile = { room = "W9N5", dir = 1, x = 17, y = 0 } },
    }
    sim.memory("Starter", {
        roomIntel = { W9N6 = { sources = 1, hostiles = 0, structures = 0, lastSeen = 0 } },
        rooms = { W9N5 = { goals = { remote = { target = "W9N6", since = 0, expires = 1000 } }, remoteEstablished = true } },
    })
    local _, crossings = track(name, 30)
    local c = sim.get(name)
    assert(c and c.room == "W9N6" and not onEdge(c),
        "after 30 ticks at " .. tostring(c and (c.room .. " " .. c.x .. "," .. c.y)) .. ", " .. crossings .. " crossings")
    assert(crossings <= 4, crossings .. " crossings in 30 ticks")
end

-- A builder routed out of its room had no role logic for elsewhere and stood there for the rest
-- of its life (seed 4, W9N6 at tick 492,620).
function test_starter_home_role_outside_its_room_goes_home()
    sim.room("W9N5", { sources = { { 10, 40 }, { 40, 40 } }, controller = { 25, 30 } })
    sim.room("W9N6", { controller = false, sources = { { 25, 10 } } })
    sim.bot("Starter", "starter", "W9N5")
    local name = sim.creep {
        user = "Starter", room = "W9N6", x = 25, y = 30, name = "builder_1",
        body = { "work", "carry", "move" }, energy = 50,
        memory = { role = "builder", room = "W9N5", working = true },
    }
    local rooms = track(name, 60)
    assert(rooms[#rooms] == "W9N5", "still in " .. tostring(rooms[#rooms]) .. " after 60 ticks")
end

-- W9N8 (seed 3, about 410,000 ticks in) reaches its east exit through a corridor one tile wide.
-- Remote creeps bound out met loaded haulers bound home in it. Each, stuck, planned round the
-- other as a wall, found no path in a corridor one tile wide, and backed off from the exit
-- standing still; with neither moving into the other's tile the engine never swapped them.
-- 66,000 idle creep-ticks in 40,000.
local function corridorHome()
    local rows = {}
    for y = 0, 49 do
        if y >= 20 and y <= 29 then
            rows[#rows + 1] = string.rep("#", 46) .. "." .. "###"
        elseif y <= 30 or y >= 41 then
            rows[#rows + 1] = string.rep(".", 49) .. "#"
        else
            rows[#rows + 1] = string.rep(".", 50)
        end
    end
    return rows
end

local function corridorRemote()
    local rows = {}
    for y = 0, 49 do
        if y >= 31 and y <= 40 then
            rows[#rows + 1] = string.rep(".", 50)
        else
            rows[#rows + 1] = "#" .. string.rep(".", 49)
        end
    end
    return rows
end

function test_starter_remote_creeps_pass_head_on_in_a_corridor()
    sim.room("W9N5", { rows = corridorHome(), sources = { { 10, 10 }, { 30, 10 } }, controller = { 20, 5 } })
    sim.room("W8N5", { rows = corridorRemote(), controller = false, sources = { { 25, 35 } } })
    sim.bot("Starter", "starter", "W9N5", { level = 4 }) -- a storage below RCL 4 holds nothing more
    sim.structure { user = "Starter", room = "W9N5", type = "storage", x = 25, y = 12 }
    for i, y in ipairs { 23, 22, 21 } do
        sim.creep {
            user = "Starter", room = "W9N5", x = 46, y = y, name = "remoteHauler_out" .. i,
            body = { "carry", "move" }, memory = { role = "remoteHauler", room = "W9N5", targetRoom = "W8N5", working = false },
        }
    end
    sim.creep {
        user = "Starter", room = "W9N5", x = 46, y = 25, name = "remoteHauler_home", energy = 50,
        body = { "carry", "move" }, memory = { role = "remoteHauler", room = "W9N5", targetRoom = "W8N5", working = true },
    }
    sim.memory("Starter", {
        roomIntel = { W8N5 = { sources = 1, hostiles = 0, structures = 0, lastSeen = 0 } },
        rooms = { W9N5 = { goals = { remote = { target = "W8N5", since = 0, expires = 1000 } }, remoteEstablished = true } },
    })
    for _ = 1, 80 do
        sim.tick()
        local out, home = sim.must("remoteHauler_out3"), sim.must("remoteHauler_home")
        if (out.room == "W8N5" or out.y > 29) and home.room == "W9N5" and home.y < 20 then
            return
        end
    end
    local out, home = sim.must("remoteHauler_out3"), sim.must("remoteHauler_home")
    error("still in the corridor after 80 ticks: out at " .. out.room .. " " .. out.x .. "," .. out.y
        .. ", home at " .. home.room .. " " .. home.x .. "," .. home.y)
end
