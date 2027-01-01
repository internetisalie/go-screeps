-- Defence: threat, safe mode, towers and defenders, including aid to a neighbouring colony.
local screeps <const> = require("screeps")
local DefenseManager <const> = require("defense")
local CreepAgent <const> = require("roles")
local Hive <const> = require("hive")
local Compose <const> = require("compose")

-- Safe mode ticks left below which a peacetime guard is spawned: about one creep life.
local SAFE_MODE_GUARD_LEAD <const> = 1500
-- Losses for the arbiter: hostiles in the room threaten everything in it, below only a dead
-- economy; a neighbour that cannot kill its hostiles, less.
local LOSS_UNDER_ATTACK <const> = 800
local LOSS_AID <const> = 300
-- A standing guard is insurance: a little value per tick.
local GUARD_VALUE <const> = 2

---@type StrategyModule
local M = {
    name = "defense",
    provides = { "threatLevel" },
    roles = {
        defender = { priority = 300, first = true, minCost = 190, body = DefenseManager.buildDefenderBody, run = CreepAgent.runner("defender") },
    },
}

---A creep with attack parts and no heal is a defender.
function M.adopt(parts)
    if (parts[screeps.PART.HEAL] or 0) == 0
        and ((parts[screeps.PART.ATTACK] or 0) > 0 or (parts[screeps.PART.RANGED_ATTACK] or 0) > 0) then
        return "defender"
    end
end

---Threat, safe mode and towers; facts.threatLevel for the other modules.
---@param c Colony
function M.sense(c)
    c.defense:assessThreat()
    c.defense:checkSafeMode(c.counts.defender)
    c.defense:runTowers()
    c.facts.threatLevel = c.defense.threatLevel
end

---Defenders for the hostiles here, or a standing guard once safe mode runs low.
---@param c Colony
function M.wants(c, energyCap)
    local n = c.defense:desiredDefenders()
    -- A standing guard is wasted while safe mode keeps hostiles from attacking. Spawn it
    -- once safe mode has less than a creep's life to run.
    local safeLeft = (c.room.controller and c.room.controller.safeMode) or 0
    if n == 0 and c.rcl >= 2 and safeLeft < SAFE_MODE_GUARD_LEAD then
        if energyCap >= 500 then
            n = 2
        elseif energyCap >= 400 then
            n = 1
        end
    end
    return { defender = n }
end

---Under threat, defenders ahead of the economy (the first from whatever energy there is);
---at peace, a defender for a neighbouring colony that cannot kill its hostiles.
---@param c Colony
function M.urgent(c, energyAvail, energyCap)
    local desired = (c.memory.desiredRoles or {}).defender or 0
    if c.defense.threatLevel > 0 and c.counts.defender < desired then
        local budget = nil
        if c.counts.defender == 0 then
            budget = (energyAvail >= 320) and energyAvail or math.min(energyCap, 320)
        end
        return { { role = "defender", priority = 20, budget = budget } }
    end
    if c.defense.threatLevel == 0 then
        local aid = c:aidRoom()
        if aid then
            -- Its home is the room it defends, so it goes there and counts as that room's.
            return { { role = "defender", priority = 30, memory = { room = aid, aidFrom = c.room.name } } }
        end
    end
end

---Needs: defenders for hostiles here (the first from whatever energy there is), and one for a
---neighbour that cannot kill its own. Wants: the standing guard.
---@param c Colony
function M.requests(c, energyAvail, energyCap)
    local short, out = Compose.short(c, "defender"), {}
    if c.defense.threatLevel > 0 then
        for i = 1, short do
            local budget = nil
            if i == 1 and c.counts.defender == 0 then
                budget = (energyAvail >= 320) and energyAvail or math.min(energyCap, 320)
            end
            out[#out + 1] = Compose.need("defender", LOSS_UNDER_ATTACK,
                string.format("threat %d, %d hostiles", c.defense.threatLevel, #(c.defense.hostiles or {})), { budget = budget })
        end
        return out
    end
    local aid = c:aidRoom()
    if aid then
        out[#out + 1] = Compose.need("defender", LOSS_AID, "aid to " .. aid, { memory = { room = aid, aidFrom = c.room.name } })
    end
    return Compose.add(out, short, function() return Compose.want("defender", GUARD_VALUE, "standing guard") end)
end

---@param c Colony
function M.report(c)
    local d = c.defense
    Hive.noticeThreat(screeps.Memory, c.room.name, (d.threatLevel or 0) >= 2, #(d.hostiles or {}), d.enemyStrength or 0)
end

return M
