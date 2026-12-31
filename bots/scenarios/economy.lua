-- Economy staffing: problems found by the idle-worker check (sim-bench -idle) in long matches.

local sim = require("sim")

---Two miners, one per source, the one named `expiring` with ttl ticks to live; then the
---replacement the colony would spawn for it. Returns the expiring miner's source and the
---replacement's.
local function handover(expiring)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7")
    local miners = {
        a = { x = 11, y = 11 },
        b = { x = 39, y = 39 },
    }
    for name, at in pairs(miners) do
        sim.creep {
            user = "Starter", room = "W9N7", x = at.x, y = at.y, name = "miner_" .. name,
            body = { "work", "work", "move" }, ttl = name == expiring and 100 or nil,
            memory = { role = "miner", room = "W9N7" },
        }
    end
    sim.tick()
    local creeps = sim.memory("Starter").creeps
    local a, b = creeps.miner_a.sourceId, creeps.miner_b.sourceId
    assert(a and b and a ~= b, "miners share a source: " .. tostring(a) .. ", " .. tostring(b))

    -- Inside the 80-tick handover the colony spawns the replacement.
    sim.tick(30)
    sim.creep {
        user = "Starter", room = "W9N7", x = 25, y = 30, name = "miner_new",
        body = { "work", "work", "move" }, memory = { role = "miner", room = "W9N7" },
    }
    sim.tick()
    creeps = sim.memory("Starter").creeps
    return creeps["miner_" .. expiring].sourceId, creeps.miner_new.sourceId
end

-- A replacement miner used to count the miner it replaces, find both sources taken and go to
-- the first, where it waited a lifetime behind a healthy miner while the other source went
-- unworked. Run once per source, so the first source is not right by chance.
function test_starter_replacement_miner_takes_expiring_source_a()
    local old, new = handover("a")
    assert(new == old, "replacement took " .. tostring(new) .. ", expiring miner works " .. tostring(old))
end

function test_starter_replacement_miner_takes_expiring_source_b()
    local old, new = handover("b")
    assert(new == old, "replacement took " .. tostring(new) .. ", expiring miner works " .. tostring(old))
end

-- A colony that claims its remote room to expand has no remote room left, and its remote
-- haulers stood by the spawn for the rest of their lives (seed 3, about 432,100 ticks in).
-- Without a remote room a remote hauler hauls at home.
function test_starter_remote_hauler_without_remote_hauls_at_home()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep {
        user = "Starter", room = "W9N7", x = 11, y = 11, name = "miner_a",
        body = { "work", "work", "move" }, memory = { role = "miner", room = "W9N7" },
    }
    sim.creep {
        user = "Starter", room = "W9N7", x = 20, y = 20, name = "remoteHauler_a",
        body = { "carry", "move" }, memory = { role = "remoteHauler", room = "W9N7" },
    }
    for _ = 1, 100 do
        sim.tick()
        if sim.memory("Starter").creeps.remoteHauler_a.working then
            return
        end
    end
    local c = sim.must("remoteHauler_a")
    error("remoteHauler_a never loaded energy; at " .. c.x .. "," .. c.y)
end

-- Remote harvesters stood by the spawn for their whole lives in the same way (seed 5, about
-- 462,000 ticks in). Without a remote room a remote harvester harvests at home.
function test_starter_remote_harvester_without_remote_harvests_at_home()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7")
    sim.creep {
        user = "Starter", room = "W9N7", x = 25, y = 25, name = "remoteHarvester_a",
        body = { "work", "work", "carry", "move", "move", "move" },
        memory = { role = "remoteHarvester", room = "W9N7" },
    }
    for _ = 1, 100 do
        sim.tick()
        if sim.memory("Starter").creeps.remoteHarvester_a.working then
            return
        end
    end
    local c = sim.must("remoteHarvester_a")
    error("remoteHarvester_a never filled up; at " .. c.x .. "," .. c.y)
end

-- A mineral harvester that emptied the room's mineral stood by it for the rest of its life,
-- about 1000 ticks, since a mineral takes 50,000 to refill (lines6, every seed, from about
-- 160,000 ticks). With the mineral empty and nothing carried, it gives its body back.
function test_starter_mineral_harvester_recycles_when_mineral_is_empty()
    sim.room("W9N7", { sources = { { 10, 10 } }, minerals = { { 30, 30, amount = 0 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6 })
    sim.structure { user = "Starter", room = "W9N7", x = 30, y = 30, type = "extractor" }
    sim.structure { user = "Starter", room = "W9N7", x = 20, y = 20, type = "storage" }
    sim.creep {
        user = "Starter", room = "W9N7", x = 31, y = 31, name = "mineralHarvester_a",
        body = { "work", "work", "carry", "move" }, memory = { role = "mineralHarvester", room = "W9N7" },
    }
    for _ = 1, 150 do
        sim.tick()
        if not sim.get("mineralHarvester_a") then
            return
        end
    end
    local c = sim.must("mineralHarvester_a")
    error("mineralHarvester_a still alive by an empty mineral; at " .. c.x .. "," .. c.y)
end

-- The mineral it mines goes home: into the storage, where the terminal's sales and the labs draw on it.
function test_starter_mineral_harvester_brings_the_mineral_home()
    sim.room("W9N7", { sources = { { 10, 10 } }, minerals = { { 30, 30, amount = 5000 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 6 })
    sim.structure { user = "Starter", room = "W9N7", x = 30, y = 30, type = "extractor" }
    sim.structure { user = "Starter", room = "W9N7", x = 26, y = 26, type = "storage" }
    sim.creep {
        user = "Starter", room = "W9N7", x = 31, y = 31, name = "mineralHarvester_a",
        body = { "work", "work", "work", "work", "work", "carry", "move" }, memory = { role = "mineralHarvester", room = "W9N7" },
    }
    for _ = 1, 250 do
        sim.tick()
        for _, s in ipairs(sim.structures("W9N7")) do
            for res, n in pairs(s.type == "storage" and s.store or {}) do
                if res ~= "energy" and n > 0 then return end
            end
        end
    end
    error("no mineral in the storage")
end

-- In long matches the starter spent 15,000-23,000 ticks at RCL 2, using about a fifth of
-- its sources' output: static miners waited for 550 energy capacity and a source container,
-- so the room ran on one-WORK harvesters walking to the spawn. With 300 capacity at RCL 2
-- the sources now get miners that drop what they harvest for haulers to fetch.
function test_starter_drop_mines_at_rcl2_without_containers()
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    for _ = 1, 60 do
        sim.tick(10)
        local miners = 0
        for _, m in pairs(sim.memory("Starter", {}).creeps or {}) do
            if m.role == "miner" then miners = miners + 1 end
        end
        if miners >= 1 then
            return
        end
    end
    error("no miner by tick " .. sim.time() .. " at RCL 2 with 300 energy capacity")
end

-- A 300-capacity miner has 2 WORK, 4 energy a tick of a source's 10, so the source gets
-- three, as many as its open tiles allow. One beside a container harvests next to the one
-- on it, rather than queueing for the container's tile.
function test_starter_small_miners_share_a_source()
    sim.room("W9N7", { sources = { { 25, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = 2 })
    sim.structure { user = "Starter", room = "W9N7", x = 25, y = 11, type = "container" }
    for _ = 1, 150 do
        sim.tick(10)
        local harvesting = 0
        for name, m in pairs(sim.memory("Starter", {}).creeps or {}) do
            local c = sim.get(name)
            if m.role == "miner" and c and math.abs(c.x - 25) <= 1 and math.abs(c.y - 10) <= 1 then
                harvesting = harvesting + 1
            end
        end
        if harvesting >= 2 then
            return
        end
    end
    error("fewer than two miners beside the source by tick " .. sim.time())
end

-- A world restored from a save made before a role existed keeps a roster in Memory
-- without it until the next refresh, and spawning compared the missing role's count
-- with nil every tick until then. The stale roster is refreshed on the next tick.
function test_starter_refreshes_a_roster_saved_without_a_role()
    sim.room("W9N7", { controller = { 25, 25 } })
    sim.bot("Starter", "starter", "W9N7", { level = 4 })
    sim.tick()
    local rooms = sim.memory("Starter", {}).rooms
    local room = rooms.W9N7
    assert(room.desiredRoles and room.desiredRoles.hub, "no roster after the first tick")
    room.desiredRoles.hub = nil
    sim.memory("Starter", { rooms = rooms })
    sim.tick()
    local roster = sim.memory("Starter", {}).rooms.W9N7.desiredRoles
    assert(roster.hub ~= nil, "the roster saved without hub was kept")
end

-- Scene: Fresh colony
-- Topic: Economy
-- Icon: colonies
-- Camera: W9N7 spawn
-- A starter alone at RCL 1 with a spawn and nothing else built.
-- Watch it harvest, upgrade, plan its base and scout the sector from nothing.
function scene_fresh_colony()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
end
