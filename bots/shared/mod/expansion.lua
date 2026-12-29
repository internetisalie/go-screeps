-- Expansion: claiming an adjacent two-source room and building its first spawn.
local screeps <const> = require("screeps")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Compose <const> = require("compose")
local Goals <const> = require("goals")
local Strategic <const> = require("strategic")

-- Values for the arbiter: a new room's sources, eventually, shared over the creeps that win it.
local CLAIM_VALUE <const> = 10
local PIONEER_VALUE <const> = 5
local TRAVEL <const> = 50

local function expandTarget(c)
    return { targetRoom = Goals.target(c.memory, "expand") }
end

---@type StrategyModule
local M = {
    name = "expansion",
    needs = { "threatLevel" },
    roles = {
        claimer = { priority = 310, minCost = 650, deferrable = true, body = function(budget) return Colony.buildClaimBody(budget, 1) end,
            run = CreepAgent.runner("claimer"), spawnMemory = expandTarget },
        pioneer = { priority = 311, minCost = 300, deferrable = true, body = Colony.buildWorkerBody,
            run = CreepAgent.runner("pioneer"), spawnMemory = expandTarget },
    },
}

---The room the plan gives the colony to claim next, until its first spawn stands.
---@param c Colony
function M.orders(c, _, fresh)
    Strategic.set(c.room.name, "expand", c:chooseExpandRoom(c.facts.claimMinerals, fresh))
end

---A claimer for the room GCL lets us take, then pioneers to build its spawn.
---@param c Colony
function M.wants(c, energyCap)
    local expandRoom = Goals.target(c.memory, "expand")
    if c.rcl >= Colony.CLAIM_LEVEL and energyCap >= Colony.CLAIM_CAPACITY and c.facts.threatLevel == 0 and expandRoom then
        local expVis = screeps.Game.rooms and screeps.Game.rooms[expandRoom]
        if expVis and expVis.controller and expVis.controller.my then
            return { pioneer = 2 }
        end
        return { claimer = 1 }
    end
end

function M.requests(c)
    local out = Compose.add({}, Compose.short(c, "claimer"), function() return Compose.want("claimer", CLAIM_VALUE, "claiming " .. tostring(Goals.target(c.memory, "expand")), { travel = TRAVEL }) end)
    return Compose.add(out, Compose.short(c, "pioneer"), function() return Compose.want("pioneer", PIONEER_VALUE, "building a spawn", { travel = TRAVEL }) end)
end

return M
