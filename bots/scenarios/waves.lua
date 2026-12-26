-- Assault waves and the defence against them: what a wave needs to leave, what its healers do
-- once its attackers are gone, and help for a colony that cannot kill what it faces.

local sim = require("sim")

local HEALER <const> = { "heal", "heal", "heal", "heal", "heal", "heal", "heal", "move", "move", "move", "move", "move", "move", "move" }

-- The starter at W9N7 with W8N7, east of it, known to belong to someone else: its attack target.
-- With enemy set, W8N7 is that player's, so a creep there sees it owned.
local function starterBesideEnemy(level, enemy)
    sim.room("W9N7", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W8N7", { sources = { { 10, 40 }, { 40, 10 } } })
    sim.bot("Starter", "starter", "W9N7", { level = level })
    if enemy then
        sim.bot("Other", "starter", "W8N7", { level = 3 })
    end
    sim.memory("Starter", {
        roomIntel = { W8N7 = { owner = "Other", structures = 3, sources = 2 } },
        rooms = { W9N7 = { goals = { attack = { target = "W8N7", since = 0, expires = 1000 } } } },
    })
end

-- Two healers made a wave of their own after waiting out the gather time, crossed into the
-- enemy room and healed each other there for ever, out of reach of its 1-ATTACK defenders.
function test_starter_healers_alone_are_no_wave()
    starterBesideEnemy(3)
    sim.creep { user = "Starter", room = "W9N7", x = 20, y = 25, name = "healer_a", body = HEALER, memory = { role = "healer", room = "W9N7" } }
    sim.creep { user = "Starter", room = "W9N7", x = 21, y = 25, name = "healer_b", body = HEALER, memory = { role = "healer", room = "W9N7" } }
    sim.memory("Starter", { rooms = { W9N7 = { goals = { attack = { target = "W8N7", since = 0, expires = 1000 } }, assaultGatherStart = -1000 } } })
    -- One tick: a wave that left would be marked "assault" now, before anything calls it back.
    sim.tick(1)
    local mem = sim.memory("Starter")
    local attack = (mem.rooms.W9N7.goals or {}).attack or {}
    assert(attack.target == "W8N7", "no attack goal: " .. tostring(attack.target))
    for _, name in ipairs { "healer_a", "healer_b" } do
        assert(mem.creeps[name].state ~= "assault", name .. " left on a wave with no attacker")
        assert(sim.get(name).room == "W9N7", name .. " is in " .. sim.get(name).room)
    end
end

-- A healer in the enemy room whose wave has no attacker left goes home.
function test_starter_orphaned_healer_goes_home()
    starterBesideEnemy(3, true)
    sim.creep { user = "Starter", room = "W8N7", x = 3, y = 25, name = "healer_a", body = HEALER, memory = { role = "healer", room = "W9N7", state = "assault" } }
    sim.tick(6)
    local at = sim.must("healer_a")
    assert(at.room == "W9N7", "the healer stayed in " .. at.room .. " at " .. at.x .. "," .. at.y)
end

-- Two healers out-heal every defender an RCL 2 colony with no extensions can build (1 ATTACK,
-- 30 a tick, against 168 of healing). The bot's larger colony next door sends defenders.
function test_starter_larger_colony_aids_outmatched_neighbour()
    starterBesideEnemy(6)
    sim.claim("Starter", "W8N7", { level = 2 })
    for i = 0, 9 do
        sim.structure { user = "Starter", room = "W9N7", type = "extension", x = 14 + i, y = 30 }
    end
    sim.creep { user = "Starter", room = "W9N7", x = 12, y = 10, name = "harvester_a", body = { "work", "carry", "move" }, memory = { role = "harvester", room = "W9N7" } }
    sim.creep { user = "Raider", room = "W8N7", x = 25, y = 30, name = "raider_heal_a", body = HEALER }
    sim.creep { user = "Raider", room = "W8N7", x = 24, y = 30, name = "raider_heal_b", body = HEALER }
    sim.tick(2)
    local rooms = sim.memory("Starter").rooms
    local threat = rooms.W8N7.threat
    assert(threat and threat.outmatched, "W8N7 not outmatched: heal " .. tostring(threat and threat.heal))
    assert(threat.heal == 168, "heal " .. tostring(threat.heal))
    assert(tostring(rooms.W9N7.nextSpawn):find("defender"), "W9N7's next spawn is " .. tostring(rooms.W9N7.nextSpawn))
end
