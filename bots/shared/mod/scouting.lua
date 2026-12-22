-- Scouting: the one scout role, for the modules that need rooms looked at. A room's scout keeps
-- the neighbours' intel fresh while a module asks for it (facts.scoutNeighbours, from remotes),
-- and else explores for a raid target while one asks for that (facts.explore, from raid).
local screeps <const> = require("screeps")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local CombatAgent <const> = require("combat")
local Compose <const> = require("compose")

local STALE_INTEL <const> = 250
-- A scout's worth: the intel the remote or the raid waves need.
local SCOUT_VALUE <const> = 1
local TRAVEL <const> = 50

local neighbourScout <const> = CreepAgent.runner("scout")

---A scout spawned to explore runs as a combat scout; any other keeps the neighbours scouted.
local function runScout(creep)
    if creep and creep.memory and creep.memory.explore then
        CombatAgent.run(creep)
    else
        neighbourScout(creep)
    end
end

---@type StrategyModule
local M = {
    name = "scouting",
    roles = {
        scout = { priority = 301, minCost = 50, deferrable = true, body = Colony.buildScoutBody, run = runScout,
            spawnMemory = function(c)
                if c.facts.scoutNeighbours or not c.facts.explore then return { targetRoom = c.memory.scoutTarget } end
                return { explore = true }
            end },
    },
}

---A body with nothing but MOVE (or other non-working, non-combat parts) is a scout.
function M.adopt(parts)
    if (parts[screeps.PART.HEAL] or 0) > 0 or (parts[screeps.PART.RANGED_ATTACK] or 0) > 0
        or (parts[screeps.PART.ATTACK] or 0) > 0 then
        return nil
    end
    if (parts[screeps.PART.WORK] or 0) == 0 and (parts[screeps.PART.CARRY] or 0) == 0 then
        return "scout"
    end
end

---Whether the raid needs a scout: none alive anywhere, and no target or stale intel on it.
local function exploring(room)
    for _, creep in pairs(screeps.Game.creeps or {}) do
        if ((creep.memory and creep.memory.role) or "harvester") == "scout" then return false end
    end
    if #CombatAgent.getAdjacentRooms(room) == 0 then return false end
    local target = screeps.Memory.raidTarget
    if not target then return true end
    local info = screeps.Memory.scoutedRooms and screeps.Memory.scoutedRooms[target]
    return not info or ((screeps.Game.time or 0) - (info.lastSeen or 0)) > STALE_INTEL
end

---A scout for a stale neighbour once the economy has a worker and a hauler; else one exploring.
---@param c Colony
function M.wants(c)
    local counts = c.counts
    c.memory.scoutTarget = nil
    if c.facts.scoutNeighbours and c.rcl >= 2 and ((counts.harvester or 0) + (counts.miner or 0)) >= 1
        and (counts.hauler or 0) >= 1 then
        c.memory.scoutTarget = c:findRoomNeedingScout()
        if c.memory.scoutTarget then return { scout = 1 } end
    end
    return { scout = (c.facts.explore and exploring(c.room)) and 1 or 0 }
end

---Wants: the scout, for stale intel on a neighbour or on the raid target.
function M.requests(c)
    local reason = c.memory.scoutTarget and "stale intel" or "raid target unknown or stale"
    return Compose.add({}, Compose.short(c, "scout"), function()
        return Compose.want("scout", SCOUT_VALUE, reason, { travel = TRAVEL })
    end)
end

return M
