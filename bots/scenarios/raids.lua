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
    -- Counting the other colony's brawler and skirmisher would leave only the medic to spawn.
    local next = tostring(rm.nextSpawn)
    assert(next:find("brawler") or next:find("skirmisher"), "next spawn is " .. next .. ", not this colony's brawler or skirmisher")
end
