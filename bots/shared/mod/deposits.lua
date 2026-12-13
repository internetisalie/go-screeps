-- Deposits: scouting the highway rooms near the colony and working a deposit there while it
-- pays the trip (bots/shared/deposits.lua).
local screeps <const> = require("screeps")
local Deposits <const> = require("deposits")
local Hive <const> = require("hive")
local Compose <const> = require("compose")

-- A deposit unit is valued as a mineral harvester values a mineral unit: 5 energy (one WORK,
-- worth 1 a tick, mines one unit every 5 ticks). Half of it is spent bringing it home.
local UNIT_VALUE <const> = 5
local SHARE <const> = 0.5
-- A deposit scout's worth: what a scout for a neighbour is worth (remotes).
local SCOUT_VALUE <const> = 1

local function sent(c)
    return { deposit = c.memory.deposit, travel = c.memory.depositTravel }
end

local M = {
    name = "deposits",
    roles = {
        depositScout = { priority = 305, minCost = 50, deferrable = true, body = function() return { screeps.PART.MOVE } end,
            run = Deposits.runScout },
        depositHarvester = { priority = 306, minCost = 900, prespawn = 150, deferrable = true,
            body = Deposits.harvesterBody, run = Deposits.runHarvester, spawnMemory = sent },
        depositHauler = { priority = 307, minCost = 400, prespawn = 150, deferrable = true,
            body = Deposits.haulerBody, run = Deposits.runHauler, spawnMemory = sent },
    },
}

---A scout while a highway room near the colony is unseen lately; a harvester and its haulers
---while the colony has a deposit worth working (Deposits.choose).
function M.wants(c)
    local want = {}
    if Deposits.ready(c) and Deposits.scoutTarget(c.room.name) then
        want.depositScout = 1
    end
    if Deposits.choose(c) then
        want.depositHarvester, want.depositHauler = 1, c.memory.depositHaulers
    end
    return want
end

---Wants: the harvester by the units it harvests a tick, the haulers sharing that, each worth
---UNIT_VALUE energy, half of it spent on the trip.
function M.requests(c)
    local out, travel = {}, c.memory.depositTravel or 0
    Compose.add(out, Compose.short(c, "depositScout"), function()
        return Compose.want("depositScout", SCOUT_VALUE, "highway deposits unseen", { travel = 50 })
    end)
    local harvest = function(body)
        return Deposits.rate(c, Compose.parts(body, screeps.PART.WORK)) * UNIT_VALUE * SHARE
    end
    Compose.add(out, Compose.short(c, "depositHarvester"), function()
        return Compose.want("depositHarvester", harvest, "deposit", { travel = travel })
    end)
    local work = Compose.parts(Deposits.harvesterBody(c.room.energyCapacityAvailable or 0) or {}, screeps.PART.WORK)
    local haul = Deposits.rate(c, work) * UNIT_VALUE * SHARE / math.max(1, c.memory.depositHaulers or 1)
    Compose.add(out, Compose.short(c, "depositHauler"), function()
        return Compose.want("depositHauler", haul, "deposit hauling", { travel = travel })
    end)
    return out
end

function M.report(c)
    local name, id = c.room.name, c.memory.deposit
    local e = id and (screeps.Memory.deposits or {})[id]
    Hive.notice(screeps.Memory, 'deposit:' .. name, id,
        e and string.format('%s: working the %s deposit in %s (last cooldown %d)', name, e.type, e.room, e.lastCooldown or 0))
end

return M
