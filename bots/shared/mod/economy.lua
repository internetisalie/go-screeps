-- Economy: harvesting, hauling, upgrading and building in the home room, and its links.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local energyPlan <const> = require("energy_plan")
local sourceSeats <const> = require("source_seats")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Compose <const> = require("compose")
local Hive <const> = require("hive")
local RoomPlanner <const> = require("planner")

-- Upgraders the colony grows to while energy goes unspent: its spawn energy full with nothing
-- to spawn, or more than STOCK_SURPLUS lying in containers and on the floor (storage counts
-- above STORAGE_RESERVE). While it raids, the stock is the assault's and the cap is lower.
-- While it has sites for structures its economy runs on, builders grow instead.
local MAX_SURPLUS_UPGRADERS <const> = 8
local MAX_SURPLUS_BUILDERS <const> = 4
local MAX_RAIDING_UPGRADERS <const> = 4
local STOCK_SURPLUS <const> = 1000
local STORAGE_RESERVE <const> = 20000
-- Energy a source yields per tick when fully harvested (3,000 every 300 ticks).
local SOURCE_RATE <const> = energyPlan.SOURCE_RATE
-- Ticks between measures of the hauling routes, which roads shorten as they are built.
local ROUTE_PERIOD <const> = 1500
-- How far ahead a dying worker reserves its replacement.
local LOOKAHEAD <const> = 300
-- Controller ticks to downgrade below which the first upgrader is a need.
local DOWNGRADE_GUARD <const> = 5000
-- Losses of the bootstrap needs: above every other need, the economy's first.
local LOSS_NO_INCOME <const> = 1000
local LOSS_NO_DELIVERY <const> = 900
-- What a miner or hauler still loses while the other side of the pipeline holds it back, as a
-- part of its share: enough to stay a need, little enough to come after the other side.
local HELD_BACK <const> = 0.1

---@class EconomyModule: StrategyModule
local M = {
    name = "economy",
    provides = { "income" },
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
---@param c Colony
function M.sense(c)
    c:runLinks()
    local d, n = c.memory.desiredRoles or {}, c.counts
    local staffed = (n.miner or 0) + (n.harvester or 0)
    local wanted = math.max(1, (d.miner or 0) + (d.harvester or 0))
    c.facts.income = SOURCE_RATE * (c.memory.sourceCount or 1) * math.min(1, staffed / wanted)
end

---The income each missing miner, harvester and hauler loses: its share of the sources' yield.
---Energy counts once delivered, so while miners or haulers are staffed to a smaller part of
---what the room wants than the other, a creep of the other kind adds nothing until they catch up.
---@param d table<string, integer> desired roles
---@param n table<string, integer> counts
---@param income number energy per tick the sources yield
---@return table<string, number>
function M.losses(d, n, income)
    local share = function(role) return income / math.max(1, d[role] or 1) end
    local loss = { miner = share("miner"), harvester = share("harvester"), hauler = share("hauler") }
    if (d.miner or 0) > 0 and (d.hauler or 0) > 0 then
        local mined, hauled = (n.miner or 0) / d.miner, (n.hauler or 0) / d.hauler
        if hauled < mined then
            loss.miner = loss.miner * HELD_BACK
        elseif mined < hauled then
            loss.hauler = loss.hauler * HELD_BACK
        end
    end
    return loss
end

---Needs: income lost while a worker is missing, and the replacements of workers about to die;
---the first upgrader when the controller nears a downgrade. Wants: upgraders, by the energy
---they put into the controller, and builders, by what they build.
---@param c Colony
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
    local loss = M.losses(d, n, income)
    local share = function(role) return loss[role] end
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

---Whether energy goes unspent: the spawn idle and full, or a stock above STOCK_SURPLUS while
---not raiding.
---@param full boolean spawn energy full with nothing to spawn
---@param stock integer M.stock
---@param raiding boolean
---@return boolean
function M.surplus(full, stock, raiding)
    return full or (not raiding and stock > STOCK_SURPLUS)
end

---How many upgraders the room wants: one at RCL 1, two from RCL 2. While energy goes unspent
---and nothing the economy runs on is left to build, one more than it has each time the roster
---runs, up to the cap; once it is spent, the extras age out.
---@param rcl integer
---@param have integer upgraders alive
---@param full boolean spawn energy full with nothing to spawn
---@param stock integer M.stock
---@param raiding boolean
---@param building? boolean sites for structures the economy runs on (M.keySites)
---@return integer
function M.upgraders(rcl, have, full, stock, raiding, building)
    if rcl < 2 then return 1 end
    if rcl >= 8 or building or not M.surplus(full, stock, raiding) then return 2 end
    local cap = raiding and MAX_RAIDING_UPGRADERS or MAX_SURPLUS_UPGRADERS
    return math.min(cap, math.max(2, have + 1))
end

---How many builders the room wants: two for five sites or more, else one for any work. While
---energy goes unspent and it has sites the economy runs on, one more than it has each time the
---roster runs, up to MAX_SURPLUS_BUILDERS.
---@param base integer builders for the room's work
---@param have integer builders alive
---@param full boolean
---@param stock integer
---@param raiding boolean
---@param building boolean
---@return integer
function M.builders(base, have, full, stock, raiding, building)
    if not building or not M.surplus(full, stock, raiding) then return base end
    return math.min(MAX_SURPLUS_BUILDERS, math.max(base, have + 1))
end

---Whether any site is for a structure the economy runs on: spawns, extensions and towers, and
---containers, storage and links (builders' first two tiers).
---@param sites ConstructionSite[]
---@return boolean
function M.keySites(sites)
    for _, s in ipairs(sites) do
        if CreepAgent.sitePriority(s.structureType) <= 2 then return true end
    end
    return false
end

---Round trips from the primary spawn to each source for a hauler, as energyPlan.haulers takes
---them, measured every ROUTE_PERIOD ticks. Empty without a spawn or PathFinder.
---@param c table colony
---@param sources Source[]
---@return integer[]
function M.trips(c, sources)
    local now, r = screeps.Game.time or 0, c.memory.routes
    if r and r.n == #sources and now < (r.at or 0) + ROUTE_PERIOD then return r.trips end
    local spawn = RoomPlanner.getPrimarySpawn(c.room)
    local search = screeps.PathFinder and screeps.PathFinder.search
    if not spawn or not search then return {} end
    local trips = {}
    for i, src in ipairs(sources) do
        local res = search(spawn.pos, { pos = src.pos, range = 1 }, {
            plainCost = energyPlan.ROUTE.plainCost,
            swampCost = energyPlan.ROUTE.swampCost,
            maxOps = 4000,
            roomCallback = Hive.structureCosts,
        })
        trips[i] = res and res.path and ((res.cost or 0) + #res.path) or 0
    end
    c.memory.routes = { at = now, n = #sources, trips = trips }
    return trips
end

---Harvesters, miners and haulers to staff the sources; upgraders and builders.
---@param c Colony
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
    local carry = Compose.parts(Colony.buildHaulerBody(energyCap) or {}, screeps.PART.CARRY) * 50
    local supply = energyPlan.staff(seats, c:countSourceContainers(sources), energyCap, rcl >= 2 or #dropped > 0,
        M.trips(c, sources), carry)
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
    local raiding, building = c.facts.raiding == true, rcl >= 2 and M.keySites(sites)
    local upgraders, builders = M.upgraders(rcl, c.counts.upgrader or 0, full, stock, raiding, building), 0
    if #sites >= 5 then
        builders = 2
    elseif #sites > 0 or hasDamaged or rcl >= 2 then
        builders = 1
    end
    builders = M.builders(builders, c.counts.builder or 0, full, stock, raiding, building)
    return { harvester = supply.harvester, miner = supply.miner, hauler = supply.hauler, upgrader = upgraders, builder = builders }
end

---With no harvester or miner left, a harvester from whatever energy there is; with
---miners and no hauler, a hauler the same way.
---@param c Colony
function M.urgent(c)
    local n = c.counts
    if (n.harvester + n.miner) == 0 then
        return { { role = "harvester", priority = 0, budget = "available" } }
    elseif n.miner > 0 and n.hauler == 0 then
        return { { role = "hauler", priority = 1, budget = "available" } }
    end
end

return M
