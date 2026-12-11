-- Economy: harvesting, hauling, upgrading and building in the home room, and its links.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local energyPlan <const> = require("energy_plan")
local sourceSeats <const> = require("source_seats")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Compose <const> = require("compose")

-- Upgraders the colony grows to while energy goes unspent: its spawn energy full with nothing
-- to spawn, or more than STOCK_SURPLUS lying in containers and on the floor (storage counts
-- above STORAGE_RESERVE). While it raids, the stock is the assault's and the cap is lower.
local MAX_SURPLUS_UPGRADERS <const> = 8
local MAX_RAIDING_UPGRADERS <const> = 4
local STOCK_SURPLUS <const> = 1000
local STORAGE_RESERVE <const> = 20000
-- Energy a source yields per tick when fully harvested (3,000 every 300 ticks).
local SOURCE_RATE <const> = 10
-- How far ahead a dying worker reserves its replacement.
local LOOKAHEAD <const> = 300
-- Controller ticks to downgrade below which the first upgrader is a need.
local DOWNGRADE_GUARD <const> = 5000
-- Losses of the bootstrap needs: above every other need, the economy's first.
local LOSS_NO_INCOME <const> = 1000
local LOSS_NO_DELIVERY <const> = 900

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

---Links; facts.income, the energy per tick the room's workers bring in, for the arbiter's
---reservations.
function M.sense(c)
    c:runLinks()
    local d, n = c.memory.desiredRoles or {}, c.counts
    local staffed = (n.miner or 0) + (n.harvester or 0)
    local wanted = math.max(1, (d.miner or 0) + (d.harvester or 0))
    c.facts.income = SOURCE_RATE * (c.memory.sourceCount or 1) * math.min(1, staffed / wanted)
end

---Needs: income lost while a worker is missing, and the replacements of workers about to die;
---the first upgrader when the controller nears a downgrade. Wants: upgraders, by the energy
---they put into the controller, and builders, by what they build.
function M.requests(c)
    local d, n, out = c.memory.desiredRoles or {}, c.counts, {}
    local income = SOURCE_RATE * (c.memory.sourceCount or 1)
    local harvesters, haulers = Compose.short(c, "harvester"), Compose.short(c, "hauler")
    if (n.harvester + n.miner) == 0 then
        out[#out + 1] = Compose.need("harvester", LOSS_NO_INCOME, "no harvester or miner", { budget = "available" })
        harvesters = math.max(0, harvesters - 1)
    elseif n.miner > 0 and n.hauler == 0 then
        out[#out + 1] = Compose.need("hauler", LOSS_NO_DELIVERY, "miners but no hauler", { budget = "available" })
        haulers = math.max(0, haulers - 1)
    end
    local share = function(role) return income / math.max(1, d[role] or 1) end
    Compose.add(out, Compose.short(c, "miner"), function() return Compose.need("miner", share("miner"), "a source short of miners") end)
    Compose.add(out, harvesters, function() return Compose.need("harvester", share("harvester"), "a source short of harvesters") end)
    Compose.add(out, haulers, function() return Compose.need("hauler", share("hauler"), "energy left at the sources") end)
    for _, role in ipairs({ "miner", "harvester", "hauler" }) do
        local lead = M.roles[role].prespawn
        for _, ttl in ipairs(c.ttls[role] or {}) do
            if ttl - lead <= LOOKAHEAD then
                out[#out + 1] = Compose.need(role, share(role), role .. " dying", { from = ttl - lead })
            end
        end
    end

    local upgraders = Compose.short(c, "upgrader")
    local downgrade = c.room.controller and c.room.controller.ticksToDowngrade
    if upgraders > 0 and n.upgrader == 0 and downgrade and downgrade < DOWNGRADE_GUARD then
        out[#out + 1] = Compose.need("upgrader", income, "controller downgrading")
        upgraders = upgraders - 1
    end
    local work = function(body) return Compose.parts(body, screeps.PART.WORK) end
    Compose.add(out, upgraders, function() return Compose.want("upgrader", work, "upgrading", { travel = 20 }) end)
    local sites = #scanRoom(c.room, screeps.FIND.CONSTRUCTION_SITES)
    local build = function(body) return work(body) * (sites > 0 and 5 or 1) end
    Compose.add(out, Compose.short(c, "builder"), function() return Compose.want("builder", build, "building", { travel = 20 }) end)
    return out
end

---Energy lying unspent in the room: in containers, on the floor, and in storage above its reserve.
---@param room Room
---@param dropped Resource[]
---@return integer
function M.stock(room, dropped)
    local total = 0
    for _, r in ipairs(dropped) do
        if r.resourceType == screeps.RESOURCE.ENERGY then total = total + (r.amount or 0) end
    end
    for _, s in ipairs(scanRoom(room, screeps.FIND.STRUCTURES)) do
        if s.structureType == screeps.STRUCTURE.CONTAINER then
            total = total + (s.store and s.store:getUsedCapacity(screeps.RESOURCE.ENERGY) or 0)
        end
    end
    local storage = room.storage
    if storage and storage.store then
        total = total + math.max(0, storage.store:getUsedCapacity(screeps.RESOURCE.ENERGY) - STORAGE_RESERVE)
    end
    return total
end

---How many upgraders the room wants: one at RCL 1, two from RCL 2. While energy goes unspent
---(the spawn idle and full, or a stock above STOCK_SURPLUS while not raiding) one more than it
---has each time the roster runs, up to the cap; once it is spent, the extras age out.
---@param rcl integer
---@param have integer upgraders alive
---@param full boolean spawn energy full with nothing to spawn
---@param stock integer M.stock
---@param raiding boolean
---@return integer
function M.upgraders(rcl, have, full, stock, raiding)
    if rcl < 2 then return 1 end
    if rcl >= 8 or not (full or not raiding and stock > STOCK_SURPLUS) then return 2 end
    local cap = raiding and MAX_RAIDING_UPGRADERS or MAX_SURPLUS_UPGRADERS
    return math.min(cap, math.max(2, have + 1))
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
    c.memory.sourceCount = #sources
    local supply = energyPlan.staff(seats, c:countSourceContainers(sources), energyCap, rcl >= 2 or #dropped > 0)
    c.memory.energyPlan = nil -- retired cached plan from older saves

    local hasDamaged = false
    for _, s in ipairs(damaged) do
        if s.hits < s.hitsMax * 0.8 then
            hasDamaged = true
            break
        end
    end

    local idle = type(c.memory.nextSpawn) == "string" and c.memory.nextSpawn:sub(1, 4) == "idle"
    local full = idle and (room.energyAvailable or 0) >= energyCap
    local stock = rcl >= 2 and M.stock(room, dropped) or 0
    local upgraders, builders = M.upgraders(rcl, c.counts.upgrader or 0, full, stock, c.facts.raiding == true), 0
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
