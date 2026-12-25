-- Builders: problems found by the idle-worker check (sim-bench -idle) in long matches.

local sim = require("sim")

-- The bottom of W11N5 (seed 3, about 300,000 ticks in) is swamp, and its exit walls lie the
-- long way round a band of rock from where builders arrive. A 500-op path search never found
-- them: every builder tried each site in turn and waited out its life.
local W11N5 = {
    "################..........########################",
    "###~~..~~~###~~~..........~~~~####################",
    "##~~~~~~~~~~~~~~..........~~~~~###################",
    "##~~~~~~~~~~~~~~~~~.......~~~~~~~~~~~~~~~~~~~~~###",
    "###~~~~~~~~~~~~~~~.........~~~~~~~~~~~~~~~~~~~~.##",
    "###~~~~~~~~~~~~~~~.........~~~~~~~~~~~~~~~~~~~~~.#",
    "###~~~~~~~~~~~~~~~.........~~~~~~~~~~~~~~~~~~~~~.#",
    "...#~~~~~~~~~~~~~~..........~~~~~~~~~~~~~~~~~~~~.#",
    "...#~~~~~~~~~~~~~~~..........~~~~~~~~~~~~~~~~~~~~#",
    "...~~~~~~~~~~~~~~~~~..........~~~~~~~~~~~~~~~~~~~#",
    "....~~~~~~~~~~~~~~~~~~~~~~.....~~~~~~~~.....~~~~~#",
    ".......~~~~~~~~~~~~~~~~~~~~....~~~~~~~.......~~~##",
    "........~~~~~~..~~~~~~~~~~~~..~~~~~~~~.......~~~##",
    ".................~~~~~~~~~~~~~~~~~~~~~..........##",
    "..................~~~~~~~~~~~~~~~~~~~~~~~~~.....##",
    "####...............~~~~~####~~~~~~~~~~~~~~~.....##",
    "####...........##############~~~~~~~~~~~.......###",
    "###...........################~~~~~~~~~........###",
    "###...........#################~~~~~~~~~.......###",
    "###...........##################~~~~~~~~~......###",
    "###............###~~~~~~~~~~####~~~~~~~~~......###",
    "###.............~~~~~~~~...~~####~~~~~~~~~.....###",
    "##..............~~~~~~~.....~~###~~~~~~~~~~~~~..##",
    "##..............~~~~~~.......~####~~~~~~~~~~~~~...",
    "#..............~~~~~~.........####~~~~~~~~~~~~~...",
    "#............~~~~~~~~.........~##~~~~~~~~~~~~~~...",
    "##..........~~~~~~~~~.........~~~~~~~~~~~~~~~~~...",
    "##..........~~~~~~~~~~.......~~~~~~~~~~~~~~~~~~...",
    "###.........~~~~~~~.........~~~~~~~~~~~~~~~~~~~...",
    "###.........~~~~~~...........~~~~~~~~~~~~~~~~~~...",
    "###..........~~~~~......######~~~~~~~~~~~~~~~~~...",
    "##............~~~......#######~~~~~~~~~~~~~~~~~...",
    "##.....................#######~~~~~~~~~~~~~~~~~...",
    "....................~~~######~~~~~~~~~~~~~~~~~~###",
    "....................~~~####~~~~~~~~~~~~...~~~~.###",
    "......................####~~~~~~~~~~~~~........###",
    "......................####~~~~~~~~~~~~~........###",
    "......................####~~~~~~~~~~~~~........###",
    "###...................#####~~~~~~~~~~~~........###",
    "###...................######~~~~~~~~~~~~........##",
    "###.................~~#######~~~~~~~~~~~~........#",
    "##~~.............~~~~~~#######~~~~~~~~~~~~....~~.#",
    "#~~~~~~~~~~~~...~~~~~~~#######~~~~~~~~~~~~~~~~~~~#",
    "#~~~~~~~~~~~~~~~~~~~~~~~######~~~~~~~~~~~~~~~~~~~#",
    "#~~~~~~~~~~~~~~~~~~~~~~~~#####~~~~~~~~~~~~~~~~~~##",
    "#~~~~~~~~~~~~~~~~~~~~~~~~#####~~~~~~~~~~~~~~~~~~##",
    "##~~~~~~~~~~~~~~~~~~~~~~~######~~~~~~~~~~~~~~~~~##",
    "###########.~~~~~~~~~~~~#######........~~~~~~~~###",
    "#############~~~~~~~~##########........~##########",
    "###############################........###########",
}

function test_starter_builder_reaches_site_round_swamp()
    sim.room("W11N5", { rows = W11N5, controller = { 39, 12 }, sources = { { 5, 16 }, { 6, 27 } } })
    sim.bot("Starter", "starter", "W11N5", { level = 4 })
    for x = 31, 33 do
        sim.site { user = "Starter", room = "W11N5", x = x, y = 47, type = "constructedWall" }
    end
    sim.creep {
        user = "Starter", room = "W11N5", x = 24, y = 45, name = "builder_a", energy = 50,
        body = { "work", "carry", "move", "move" }, memory = { role = "builder", room = "W11N5", working = true },
    }
    for _ = 1, 300 do
        sim.tick()
        local c = sim.get("builder_a")
        if c and c.y >= 44 and c.x >= 28 and c.x <= 36 then
            return
        end
    end
    local c = sim.must("builder_a")
    error("builder_a never got within range of the walls at 31-33,47; at " .. c.x .. "," .. c.y)
end

-- In long matches the starter took 15,000 ticks to build its five RCL 2 extensions: a road
-- site within range 3 outranked every extension, and roads are placed along the paths
-- builders walk. The tier now comes first; being in range only breaks ties within it.
function test_starter_builder_puts_extension_before_nearby_road()
    sim.room("W9N7", { sources = { { 10, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    local road = sim.site { user = "Starter", room = "W9N7", x = 31, y = 20, type = "road" }
    sim.site { user = "Starter", room = "W9N7", x = 40, y = 32, type = "extension" }
    sim.creep {
        user = "Starter", room = "W9N7", x = 30, y = 20, name = "builder_a", energy = 50,
        body = { "work", "carry", "move" }, memory = { role = "builder", room = "W9N7", working = true },
    }
    sim.tick(3)
    local order = sim.memory("Starter", {}).creeps.builder_a.builderOrder
    assert(order, "builder_a has no order")
    assert(order.target ~= road, "builder_a chose the road beside it over the extension")
end

-- A miner on the source container at 39,40 in W10N7 (seed 5, about 413,000 ticks in) stood on
-- the shortest way from the builders to the rampart sites on the bottom wall. A creep is routed
-- round creeps after two consecutive ticks stuck, but a builder waited 2^failures ticks between
-- tries, never tried twice running, and put every site on cooldown in turn: 38,000 idle
-- creep-ticks in 100,000.
function test_starter_builder_goes_round_a_creep_in_its_way()
    local rows = {}
    for y = 0, 49 do
        if y == 10 then
            rows[#rows + 1] = string.rep("#", 11) .. "." .. "##" .. "." .. string.rep("#", 35)
        else
            rows[#rows + 1] = string.rep(".", 50)
        end
    end
    sim.room("W9N7", { rows = rows, controller = { 11, 2 } })
    sim.bot("Starter", "starter", "W9N7")
    sim.site { user = "Starter", room = "W9N7", type = "road", x = 11, y = 16 }
    -- Another player's creep in the gap at 11,10, on the shortest way; the gap at 14,10 is open.
    sim.creep { user = "Other", room = "W9N7", x = 11, y = 10, name = "blocker", body = { "move" } }
    sim.creep {
        user = "Starter", room = "W9N7", x = 11, y = 8, name = "builder_a", energy = 50,
        body = { "work", "carry", "move" }, memory = { role = "builder", room = "W9N7", working = true },
    }
    for _ = 1, 60 do
        sim.tick()
        local c = sim.must("builder_a")
        if c.y >= 13 then
            return
        end
    end
    local c = sim.must("builder_a")
    error("builder_a never got round the blocker; at " .. c.x .. "," .. c.y)
end

-- A builder in a pocket whose one way out another creep blocks for good gives the site outside up
-- for one it can reach, rather than pace between the pocket's dead ends.
function test_starter_builder_leaves_a_site_behind_a_blocked_way_out()
    local rows = {}
    for y = 0, 49 do
        local row = {}
        for x = 0, 49 do
            local wall = x >= 29 and x <= 41 and y >= 19 and y <= 31 and (x == 29 or x == 41 or y == 19 or y == 31)
            row[#row + 1] = (wall and not (x == 41 and y == 25)) and "#" or "."
        end
        rows[#rows + 1] = table.concat(row)
    end
    sim.room("W9N7", { rows = rows, controller = { 5, 5 }, sources = { { 45, 5 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    sim.creep {
        user = "Starter", room = "W9N7", x = 41, y = 25, body = { "carry" }, name = "parked",
        memory = { role = "hauler", room = "W9N7" },
    }
    local site = sim.site { user = "Starter", room = "W9N7", x = 20, y = 25, type = "extension" }
    sim.site { user = "Starter", room = "W9N7", x = 32, y = 21, type = "road" }
    sim.creep {
        user = "Starter", room = "W9N7", x = 40, y = 25, name = "builder_a", energy = 100,
        body = { "work", "carry", "carry", "move", "move", "move" },
        memory = {
            role = "builder", room = "W9N7", working = true,
            builderOrder = { v = 1, room = "W9N7", target = site, action = "build" },
        },
    }
    local turns, was, before = 0, nil, nil
    for _ = 1, 60 do
        sim.tick()
        local c = sim.must("builder_a")
        local at = c.x .. "," .. c.y
        if at ~= was then
            if at == before then
                turns = turns + 1
            end
            was, before = at, was
        end
    end
    assert(turns < 10, "the builder stepped back to the tile it came from " .. turns .. " times")
    local c = sim.must("builder_a")
    assert((c.store.energy or 0) < 100, "the builder did not turn to the site it could reach: at " .. c.x .. "," .. c.y)
end

-- A builder's trip, step by step: fetch from the nearest pile, build, and with nothing left to build
-- upgrade the controller; and the counts of the plans it made.
function test_starter_builder_trip()
    sim.room("W9N7", { controller = { 30, 25 }, sources = { { 10, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    sim.resource { room = "W9N7", x = 25, y = 25, amount = 60 }
    sim.site { user = "Starter", room = "W9N7", x = 27, y = 27, type = "constructedWall" } -- one energy builds it
    sim.creep {
        user = "Starter", room = "W9N7", x = 24, y = 25, name = "builder_a",
        body = { "work", "carry", "move" }, memory = { role = "builder", room = "W9N7" },
    }
    local seen = {}
    for _ = 1, 40 do
        sim.tick()
        local memory = sim.memory("Starter", {})
        local m = memory.creeps.builder_a
        local name = m.working and m.builderOrder and m.builderOrder.action or m.step and m.step.name
        if name and seen[#seen] ~= name then
            seen[#seen + 1] = name
        end
        if name == "upgrade" then
            local plans = memory.plans.builder
            assert(plans.made.pile == 1 and plans.made.build == 1 and plans.made.upgrade == 1, "plans made once each")
            assert(plans.ended.done == 2, "the pile and the site done, got " .. tostring(plans.ended.done))
            break
        end
    end
    assert(table.concat(seen, " ") == "pile build upgrade", "steps: " .. table.concat(seen, " "))
end

-- A step refused, as a pile whose way is blocked, is planned round on the same tick.
function test_starter_builder_plans_round_a_refused_step()
    sim.room("W9N7", { controller = { 30, 25 }, sources = { { 10, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    local pile = sim.resource { room = "W9N7", x = 28, y = 25, amount = 200 }
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 25, type = "container", energy = 500 }
    sim.creep {
        user = "Starter", room = "W9N7", x = 24, y = 25, name = "builder_a",
        body = { "work", "carry", "move" },
        memory = { role = "builder", room = "W9N7", blockedJob = { id = pile, untilTick = 100000000 } },
    }
    sim.tick(2)
    local step = sim.memory("Starter", {}).creeps.builder_a.step
    assert(step and step.name == "container", "step: " .. tostring(step and step.name))
end

-- A worker whose job is due for review keeps to the container it set out for, though it is by now
-- nearer another, as one that filled on its way.
function test_starter_builder_keeps_to_its_energy()
    sim.room("W9N7", { controller = { 30, 40 }, sources = { { 10, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    local far = sim.structure { user = "Starter", room = "W9N7", x = 15, y = 25, type = "container", energy = 500 }
    sim.structure { user = "Starter", room = "W9N7", x = 33, y = 25, type = "container", energy = 500 }
    sim.creep {
        user = "Starter", room = "W9N7", x = 30, y = 25, name = "builder_a",
        body = { "work", "carry", "move" },
        memory = { role = "builder", room = "W9N7", step = { name = "container", id = far, action = "withdraw" } },
    }
    sim.tick(3)
    local job = sim.memory("Starter", {}).creeps.builder_a.job
    assert(job and job.id == far, "turned to the nearer container")
end

-- A worker passes over a container whose energy another creep is on its way to take.
function test_starter_builder_leaves_claimed_energy()
    sim.room("W9N7", { controller = { 30, 40 }, sources = { { 10, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 25, type = "container", energy = 60 }
    local far = sim.structure { user = "Starter", room = "W9N7", x = 38, y = 25, type = "container", energy = 60 }
    for i, name in ipairs({ "builder_a", "builder_b" }) do
        sim.creep {
            user = "Starter", room = "W9N7", x = 25 + i, y = 25, name = name,
            body = { "work", "carry", "move" }, memory = { role = "builder", room = "W9N7" },
        }
    end
    sim.tick(2)
    local creeps = sim.memory("Starter", {}).creeps
    local a, b = creeps.builder_a.step, creeps.builder_b.step
    assert(a and b and a.id ~= b.id, "both set out for one container")
    assert(a.id == far or b.id == far, "one goes to the far container")
end
