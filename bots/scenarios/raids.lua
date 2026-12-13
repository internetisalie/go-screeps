-- Raid waves: the raider gathers each wave at its own colony and launches it from there.

local sim = require("sim")

-- A colony fills its own wave. Counting the whole bot's raiders, a second colony spawned only
-- the medic the first colony's wave lacked; it waited at its own rally point for a brawler and
-- skirmisher that were gathering elsewhere, and died there.
function test_raider_colony_fills_its_own_wave()
    sim.room("W8N8", { sources = { { 10, 10 }, { 40, 40 } } })
    sim.room("W7N8", { controller = false })
    sim.bot("Raider", "raider", "W8N8", { level = 2 })
    for i = 0, 4 do
        sim.structure { user = "Raider", room = "W8N8", type = "extension", x = 20 + 2 * i, y = 34 }
    end
    local n = 0
    local function put(room, role, home, body, extra)
        n = n + 1
        local memory = { role = role, homeRoom = home, working = false }
        for k, v in pairs(extra or {}) do memory[k] = v end
        sim.creep {
            user = "Raider", room = room, x = 5 + n * 2, y = 40, name = role .. "_" .. n,
            body = body, memory = memory,
        }
    end
    local worker = { "work", "carry", "move" }
    for _, role in ipairs { "harvester", "harvester", "hauler", "hauler", "upgrader", "upgrader", "builder", "builder" } do
        put("W8N8", role, "W8N8", worker)
    end
    put("W8N8", "scout", "W8N8", { "move" })
    -- Another colony's wave, already on its way.
    put("W7N8", "brawler", "W7N7", { "attack", "move" }, { state = "raid" })
    put("W7N8", "skirmisher", "W7N7", { "ranged_attack", "move" }, { state = "raid" })
    sim.memory("Raider", { raidTarget = "W9N8" })

    sim.tick()
    local rm = sim.memory("Raider").rooms.W8N8
    local op = rm.raidOperation
    assert(op and op.medic == 1 and op.brawler == 1, "no brawler-skirmisher-medic operation: " .. tostring(rm.nextSpawn))
    -- This colony is short of its own brawler and skirmisher (wantSince lists wants not yet met),
    -- whatever its economy spawns first. Counting the other colony's would leave only the medic.
    local short = rm.wantSince or {}
    assert(short.brawler and short.skirmisher, "this colony's wave is not short of a brawler and skirmisher: " .. tostring(rm.nextSpawn))
end

-- Scene: Raid incoming
-- Topic: Combat
-- Icon: towerdps
-- Camera: W9N7 tower
-- One tower against a boosted five-creep invader squad from the north.
-- The starter's base at RCL 4, built out by its planner, as a boosted squad of two melee, a
-- ranged and two healer invaders enters on the north edge. The fight lasts about 60 ticks.
function scene_raid_incoming()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 4 }
    sim.raid { room = "W9N7", x = 25, y = 0, boosted = true,
        kinds = { "bigMelee", "bigMelee", "bigRanged", "bigHealer", "bigHealer" } }
end
