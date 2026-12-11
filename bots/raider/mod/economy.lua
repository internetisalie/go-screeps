-- Economy: harvesters, haulers, upgraders and builders in the home room.
local screeps <const> = require("screeps")
local EconomyAgent <const> = require("economy")
local Compose <const> = require("compose")

-- Energy per tick a source yields, for the scoring arbiter's losses.
local SOURCE_RATE <const> = 10
-- How far ahead a dying harvester reserves its replacement, and how long before its death
-- the replacement should start (raid.lua's REPLACEMENT_LEAD_TICKS).
local LOOKAHEAD <const> = 300
local REPLACE_LEAD <const> = 80
-- Losses of the bootstrap needs: above every other need, the economy's first.
local LOSS_NO_INCOME <const> = 1000
local LOSS_NO_DELIVERY <const> = 900

local M = {
    name = "economy",
    roles = {
        harvester = {
            priority = 3, minCost = 200, run = EconomyAgent.run,
            body = function(budget, c) return EconomyAgent.buildHarvesterBody(budget, (c.counts.hauler or 0) > 0) end,
        },
        hauler = { priority = 4, minCost = 150, body = EconomyAgent.buildHaulerBody, run = EconomyAgent.run },
        upgrader = { priority = 5, minCost = 200, body = EconomyAgent.buildWorkerBody, run = EconomyAgent.run },
        builder = { priority = 6, minCost = 200, body = EconomyAgent.buildWorkerBody, run = EconomyAgent.run },
    },
}

---Every creep without a role gets a home; a carrier with no combat part is a hauler, and a
---worker is left to the default role (harvester).
function M.adopt(parts, creep)
    local mem = creep.memory
    mem.homeRoom = mem.homeRoom or mem.room or (creep.room and creep.room.name)
    if (parts[screeps.PART.HEAL] or 0) > 0 or (parts[screeps.PART.RANGED_ATTACK] or 0) > 0
        or (parts[screeps.PART.ATTACK] or 0) > 0 then
        return nil
    end
    if (parts[screeps.PART.WORK] or 0) == 0 and (parts[screeps.PART.CARRY] or 0) > 0 then
        return "hauler"
    end
end

---facts.income, the energy per tick the harvesters bring in, for the arbiter's reservations.
function M.sense(c)
    local sources = #(c.room:find(screeps.FIND.SOURCES) or {})
    c.memory.sourceCount = sources
    local wanted = math.max(1, (c.memory.desiredRoles or {}).harvester or 1)
    c.facts.income = SOURCE_RATE * math.max(1, sources) * math.min(1, (c.counts.harvester or 0) / wanted)
end

---Needs: income lost while a harvester or hauler is missing, and replacements for harvesters
---about to die. Wants: upgraders, by the energy they put into the controller, and builders.
function M.requests(c, energyAvail, energyCap)
    local d, n, out = c.memory.desiredRoles or {}, c.counts, {}
    local income = SOURCE_RATE * math.max(1, c.memory.sourceCount or 1)
    local share = function(role) return income / math.max(1, d[role] or 1) end
    local harvesters, haulers = Compose.short(c, "harvester"), Compose.short(c, "hauler")
    if n.harvester == 0 then
        out[#out + 1] = Compose.need("harvester", LOSS_NO_INCOME, "no harvester", { budget = "available" })
        harvesters = math.max(0, harvesters - 1)
    end
    local small = n.harvester < 2 and n.hauler == 0
    Compose.add(out, harvesters, function()
        return Compose.need("harvester", share("harvester"), "a source short of harvesters",
            { budget = small and math.min(energyAvail, 250) or nil })
    end)
    for _, ttl in ipairs(c.ttls.harvester or {}) do
        if ttl - REPLACE_LEAD <= LOOKAHEAD then
            out[#out + 1] = Compose.need("harvester", share("harvester"), "harvester dying",
                { from = ttl - REPLACE_LEAD, budget = math.min(energyCap, 300) })
        end
    end
    if n.harvester > 0 and n.hauler == 0 and haulers > 0 then
        out[#out + 1] = Compose.need("hauler", LOSS_NO_DELIVERY, "no hauler",
            { budget = energyAvail >= 150 and math.min(energyAvail, 300) or nil })
        haulers = haulers - 1
    end
    Compose.add(out, haulers, function() return Compose.need("hauler", share("hauler"), "energy left at the sources") end)

    -- The first upgrader is a need: the controller's level is the room's capacity, which sizes
    -- every wave. The rest are wants.
    local upgraders = Compose.short(c, "upgrader")
    if n.upgrader == 0 and upgraders > 0 then
        out[#out + 1] = Compose.need("upgrader", SOURCE_RATE, "no upgrader")
        upgraders = upgraders - 1
    end
    local work = function(body) return Compose.parts(body, screeps.PART.WORK) end
    Compose.add(out, upgraders, function() return Compose.want("upgrader", work, "upgrading", { travel = 20 }) end)
    local sites = #(c.room:find(screeps.FIND.MY_CONSTRUCTION_SITES) or {})
    local build = function(body) return work(body) * (sites > 0 and 5 or 1) end
    Compose.add(out, Compose.short(c, "builder"), function() return Compose.want("builder", build, "building", { travel = 20 }) end)
    return out
end

---The roster; c.wantHarvesters and c.ecoHealthy for the raid.
function M.wants(c, energyCap)
    local room, rcl, n, rmem = c.room, c.rcl, c.counts, c.memory
    local sources = room:find(screeps.FIND.SOURCES) or {} ---@type Source[]
    local sites = room:find(screeps.FIND.MY_CONSTRUCTION_SITES) or room:find(screeps.FIND.CONSTRUCTION_SITES) or {} ---@type ConstructionSite[]
    local sourceCount = math.max(1, #sources)

    local harvesters = math.max(2, math.min(3, sourceCount))
    c.wantHarvesters = harvesters
    c.ecoHealthy = n.harvester >= 2 and energyCap >= 300
    -- Count transitions below the established workforce, excluding bootstrap.
    if rmem.harvestersReady and n.harvester < harvesters then
        rmem.harvesterShortfalls = (rmem.harvesterShortfalls or 0) + 1
    end
    rmem.harvestersReady = n.harvester >= harvesters
    return {
        harvester = harvesters,
        hauler = (rcl >= 2 or sourceCount >= 2) and 2 or 1,
        upgrader = (rcl >= 2) and 2 or 1,
        builder = (#sites >= 4) and 2 or ((#sites > 0 or rcl >= 2) and 1 or 0),
    }
end

---The first harvester from the energy there is; then harvesters short (or the raid's reserved
---replacement, at 300) and haulers, small while the room has none to carry for it.
function M.urgent(c, energyAvail, energyCap)
    local n = c.counts
    if n.harvester == 0 then
        return { { role = "harvester", priority = 1, budget = "available" } }
    end
    local out, reserve = {}, c.reserve or 0
    if n.harvester < c.wantHarvesters or reserve > 0 then
        local budget = energyCap
        if reserve > 0 then budget = math.min(energyCap, 300) end
        if n.harvester < 2 and n.hauler == 0 then budget = math.min(energyAvail, 250) end
        out[#out + 1] = { role = "harvester", priority = 3, budget = budget }
    end
    if n.hauler < ((c.memory.desiredRoles or {}).hauler or 0) then
        local budget = energyCap
        if n.hauler == 0 and energyAvail >= 150 then budget = math.min(energyAvail, 300) end
        out[#out + 1] = { role = "hauler", priority = 4, budget = budget }
    end
    return out
end

---Every new creep's memory: its home, and the state the raider's agents start from.
function M.decorate(c, _, _, mem)
    mem.room = nil
    mem.homeRoom = c.room.name
    mem.delivering = false
    mem.state = "rally"
    mem.rallyWait = 0
end

return M
