-- Economy: harvesting, hauling, upgrading and building in the home room, and its links.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local energyPlan <const> = require("energy_plan")
local sourceSeats <const> = require("source_seats")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")

-- Upgraders the colony adds while its spawn energy sits full with nothing to spawn.
local MAX_SURPLUS_UPGRADERS <const> = 4

local M = {
    name = "economy",
    roles = {
        miner = { priority = 100, minCost = 250, prespawn = 80, body = Colony.buildMinerBody, run = CreepAgent.runner("miner") },
        harvester = { priority = 101, prespawn = 80, body = Colony.buildWorkerBody, run = CreepAgent.runner("harvester") },
        hauler = { priority = 102, minCost = 150, prespawn = 80, body = Colony.buildHaulerBody, run = CreepAgent.runner("hauler") },
        upgrader = { priority = 103, body = Colony.buildWorkerBody, run = CreepAgent.runner("upgrader") },
        builder = { priority = 104, body = Colony.buildWorkerBody, run = CreepAgent.runner("builder") },
    },
}

---Carriers are haulers, heavy workers miners, and a B_ creep a builder; any other
---worker is left to the default role (harvester).
function M.adopt(parts, creep)
    if (parts[screeps.PART.HEAL] or 0) > 0 or (parts[screeps.PART.ATTACK] or 0) > 0
        or (parts[screeps.PART.RANGED_ATTACK] or 0) > 0 then
        return nil
    end
    local work, carry, move = parts[screeps.PART.WORK] or 0, parts[screeps.PART.CARRY] or 0, parts[screeps.PART.MOVE] or 0
    if work == 0 and carry > 0 then
        return "hauler"
    elseif work >= 3 and move <= 2 then
        return "miner"
    elseif creep.name and string.sub(creep.name, 1, 2) == "B_" then
        return "builder"
    end
end

function M.sense(c)
    c:runLinks()
end

---Harvesters, miners and haulers to staff the sources; upgraders and builders.
function M.wants(c, energyCap)
    local room, rcl = c.room, c.rcl
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    local sites = scanRoom(room, screeps.FIND.CONSTRUCTION_SITES) ---@type ConstructionSite[]
    local damaged = structuresOf.damaged(room)
    local dropped = scanRoom(room, screeps.FIND.DROPPED_RESOURCES) ---@type Resource[]

    local seats = {}
    for i, src in ipairs(sources) do
        seats[i] = sourceSeats(room, src)
    end
    local supply = energyPlan.staff(seats, c:countSourceContainers(sources), energyCap, rcl >= 2 or #dropped > 0)
    c.memory.energyPlan = nil -- retired cached plan from older saves

    local hasDamaged = false
    for _, s in ipairs(damaged) do
        if s.hits < s.hitsMax * 0.8 then
            hasDamaged = true
            break
        end
    end

    local upgraders, builders = 1, 0
    if rcl >= 2 then
        upgraders = 2
        -- Spawn energy full and nothing to spawn: the income outruns two upgraders, so
        -- add one more each time it happens, up to the cap. Below it, the extras age out.
        local idle = type(c.memory.nextSpawn) == "string" and c.memory.nextSpawn:sub(1, 4) == "idle"
        if idle and (room.energyAvailable or 0) >= energyCap and rcl < 8 then
            upgraders = math.min(MAX_SURPLUS_UPGRADERS, math.max(2, c.counts.upgrader + 1))
        end
    end
    if #sites >= 5 then
        builders = 2
    elseif #sites > 0 or hasDamaged or rcl >= 2 then
        builders = 1
    end
    return { harvester = supply.harvester, miner = supply.miner, hauler = supply.hauler, upgrader = upgraders, builder = builders }
end

---With no harvester or miner left, a harvester from whatever energy there is; with
---miners and no hauler, a hauler the same way.
function M.urgent(c)
    local n = c.counts
    if (n.harvester + n.miner) == 0 then
        return { { role = "harvester", priority = 0, budget = "available" } }
    elseif n.miner > 0 and n.hauler == 0 then
        return { { role = "hauler", priority = 1, budget = "available" } }
    end
end

return M
