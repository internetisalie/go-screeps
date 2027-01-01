-- Assault: waves of healers, dismantlers and attackers against an adjacent hostile room.
local screeps <const> = require("screeps")
local DefenseManager <const> = require("defense")
local CreepAgent <const> = require("roles")
local Compose <const> = require("compose")
local Goals <const> = require("goals")
local Strategic <const> = require("strategic")

-- Value for the arbiter of each wave member: energy denied the rival.
local WAVE_VALUE <const> = 3
local TRAVEL <const> = 50

local function attackTarget(c)
    return { targetRoom = Goals.target(c.memory, "attack") }
end

---@class AssaultModule: StrategyModule
local M = {
    name = "assault",
    provides = { "raiding" },
    needs = { "threatLevel" },
    roles = {
        healer = { priority = 400, first = true, minCost = 300, body = DefenseManager.buildHealerBody, run = CreepAgent.runner("healer"), spawnMemory = attackTarget },
        dismantler = { priority = 401, first = true, minCost = 300, body = DefenseManager.buildDismantlerBody, run = CreepAgent.runner("dismantler"), spawnMemory = attackTarget },
        assault = { priority = 402, first = true, minCost = 320, body = DefenseManager.buildAssaultBody, run = CreepAgent.runner("assault"), spawnMemory = attackTarget },
    },
}

---A creep with heal parts is a healer.
function M.adopt(parts)
    if (parts[screeps.PART.HEAL] or 0) > 0 then
        return "healer"
    end
end

---Whether the room sends waves: an adjacent hostile room is worth hitting and the home room is safe.
local function raiding(c, energyCap)
    return c.rcl >= 3 and energyCap >= 550 and c.facts.threatLevel == 0 and Goals.target(c.memory, "attack") ~= nil
end

---Sets facts.raiding, which holds back the economy's surplus upgraders.
---@param c Colony
function M.sense(c)
    c.facts.raiding = raiding(c, c.room.energyCapacityAvailable or 0)
end

local function healers(energyCap)
    return (energyCap >= 800) and 2 or 1
end

---The hits a tick a wave built from energyCap heals: its healers' HEAL parts.
function M.waveHeal(energyCap)
    local body = DefenseManager.buildHealerBody(energyCap)
    if not body then
        return 0
    end
    local wave = {}
    for i = 1, healers(energyCap) do wave[i] = { body = body } end
    return DefenseManager.hostileHeal(wave)
end

---The room the plan gives the colony to attack: a hostile neighbour whose towers a wave can outheal.
---@param c Colony
function M.orders(c, energyCap, fresh)
    Strategic.set(c.room.name, "attack", c:chooseAttackTarget(M.waveHeal(energyCap), fresh))
end

---A wave while the room is raiding.
---@param c Colony
function M.wants(c, energyCap)
    if raiding(c, energyCap) then
        return {
            assault = 2,
            dismantler = (energyCap >= 1000) and 2 or 1,
            healer = healers(energyCap),
        }
    end
end

function M.requests(c)
    local out = {}
    for _, role in ipairs({ "healer", "dismantler", "assault" }) do
        Compose.add(out, Compose.short(c, role), function() return Compose.want(role, WAVE_VALUE, "raiding " .. tostring(Goals.target(c.memory, "attack")), { travel = TRAVEL }) end)
    end
    return out
end

return M
