-- Deposits: scouting the highway rooms near the colony and working a deposit there while it
-- pays the trip (bots/shared/deposits.lua).
local screeps <const> = require("screeps")
local Deposits <const> = require("deposits")
local PowerBanks <const> = require("powerbanks")
local Goals <const> = require("goals")
local Hive <const> = require("hive")
local Compose <const> = require("compose")
local structuresOf <const> = require("structures")

-- A deposit unit is valued as a mineral harvester values a mineral unit: 5 energy (one WORK,
-- worth 1 a tick, mines one unit every 5 ticks). Half of it is spent bringing it home.
local UNIT_VALUE <const> = 5
local SHARE <const> = 0.5
-- A deposit scout's worth: what a scout for a neighbour is worth (remotes).
local SCOUT_VALUE <const> = 1

local function sent(c)
    return { deposit = Goals.target(c.memory, "deposit"), travel = c.memory.depositTravel }
end

---Whether the colony goes after power banks: the bot composes the powerbanks module (its sense
---sets facts.powerBanks) and the colony is ready for them.
local function forBanks(c)
    return c.facts.powerBanks == true and PowerBanks.ready(c)
end

---How long the colony lets a highway room go unseen: sooner while it goes after power banks.
local function highwayTTL(c)
    return forBanks(c) and PowerBanks.SCOUT_TTL or Deposits.HIGHWAY_TTL
end

---Whether the colony watches the highways: for deposits or for power banks.
local function watching(c)
    return Deposits.ready(c) or forBanks(c)
end

---The colony's active observer, if it has one.
local function observer(c)
    for _, o in ipairs(structuresOf(c.room, screeps.STRUCTURE.OBSERVER)) do
        if o.isActive == nil or o:isActive() then return o end
    end
    return nil
end

---@type StrategyModule
local M = {
    name = "deposits",
    roles = {
        depositScout = { priority = 305, minCost = 50, deferrable = true, body = function() return { screeps.PART.MOVE } end,
            run = Deposits.runScout, spawnMemory = function(c) return { ttl = highwayTTL(c) } end },
        depositHarvester = { priority = 306, minCost = 900, prespawn = 150, deferrable = true,
            body = Deposits.harvesterBody, run = Deposits.runHarvester, spawnMemory = sent },
        depositHauler = { priority = 307, minCost = 400, prespawn = 150, deferrable = true,
            body = Deposits.haulerBody, run = Deposits.runHauler, spawnMemory = sent },
    },
}

---The deposit goal: the highway deposit to work (Deposits.choose).
function M.goals(c)
    local id = Deposits.choose(c)
    return id and { { name = "deposit", target = id } } or nil
end

---A scout while a highway room near the colony is unseen lately and it has no observer to look;
---a harvester and its haulers while the colony has a deposit goal.
function M.wants(c)
    local want = {}
    if watching(c) and not observer(c) and Deposits.scoutTarget(c.room.name, nil, highwayTTL(c)) then
        want.depositScout = 1
    end
    if Goals.target(c.memory, "deposit") then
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

---An observer looks at the highway room near the colony unseen longest, one a tick.
function M.run(c)
    local o = watching(c) and observer(c)
    if not o then
        return
    end
    local target = Deposits.observeTarget(c.room.name, highwayTTL(c), c.memory.observed)
    if target and o:observeRoom(target) == screeps.OK then
        c.memory.observed = target
    end
end

function M.report(c)
    local name, id = c.room.name, Goals.target(c.memory, "deposit")
    local e = id and (screeps.Memory.deposits or {})[id]
    Hive.notice(screeps.Memory, 'deposit:' .. name, id,
        e and string.format('%s: working the %s deposit in %s (last cooldown %d)', name, e.type, e.room, e.lastCooldown or 0))
end

return M
