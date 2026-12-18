-- Scouting: one scout while there is no raid target, or the target's intel is stale.
local screeps <const> = require("screeps")
local CombatAgent <const> = require("combat")
local Compose <const> = require("compose")

local STALE_INTEL <const> = 250
-- A scout's worth: it finds the raid target the waves need.
local SCOUT_VALUE <const> = 1

---@type StrategyModule
local M = {
    name = "scouting",
    roles = {
        scout = { priority = 7, minCost = 50, body = function() return { screeps.PART.MOVE } end, run = CombatAgent.run },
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

---Whether the bot needs a scout: none alive anywhere, and no target or stale intel on it.
local function needsScout(room)
    for _, creep in pairs(screeps.Game.creeps or {}) do
        if ((creep.memory and creep.memory.role) or "harvester") == "scout" then return false end
    end
    if #CombatAgent.getAdjacentRooms(room) == 0 then return false end
    local target = screeps.Memory.raidTarget
    if not target then return true end
    local info = screeps.Memory.scoutedRooms and screeps.Memory.scoutedRooms[target]
    return not info or ((screeps.Game.time or 0) - (info.lastSeen or 0)) > STALE_INTEL
end

function M.wants(c)
    return { scout = needsScout(c.room) and 1 or 0 }
end

function M.requests(c)
    return Compose.add({}, Compose.short(c, "scout"), function()
        return Compose.want("scout", SCOUT_VALUE, "raid target unknown or stale", { travel = 50 })
    end)
end

return M
