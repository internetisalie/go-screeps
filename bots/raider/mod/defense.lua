-- Defence: the room's threat, its towers and its defenders.
local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local CombatAgent <const> = require("combat")
local Compose <const> = require("compose")

-- What a threatened room loses while it lacks a defender: above the economy's needs but the
-- bootstrap harvester's, as in the starter.
local LOSS_UNDER_ATTACK <const> = 800

local M = {
    name = "defense",
    roles = {
        defender = { priority = 2, minCost = 190, body = CombatAgent.buildDefenderBody, run = CombatAgent.run },
    },
}

---Defenders wanted: one per two hostiles, 1 to 3, while the room is threatened.
local function wanted(c)
    if c.threatLevel > 0 then
        return math.min(3, math.max(1, math.ceil(#c.hostiles / 2)))
    end
    return 0
end

---The threat (facts.threatLevel) and the towers' targets.
function M.sense(c)
    c.threatLevel, c.hostiles = CombatAgent.assessThreat(c.room)
    CombatAgent.runTowers(c.room, c.hostiles)
    c.facts.threatLevel = c.threatLevel
end

function M.wants(c)
    return { defender = wanted(c) }
end

---A defender while short: the first from the energy there is, up to 550.
function M.urgent(c, energyAvail)
    local have = c.counts.defender or 0
    if have >= wanted(c) then return nil end
    local budget = nil
    if have == 0 and energyAvail >= 190 then budget = math.min(energyAvail, 550) end
    return { { role = "defender", priority = 2, budget = budget } }
end

---Needs: each defender short while threatened, the first from the energy there is.
function M.requests(c, energyAvail)
    local out, reason = {}, string.format("threat %d, %d hostiles", c.threatLevel, #c.hostiles)
    for i = 1, Compose.short(c, "defender") do
        local budget = nil
        if i == 1 and (c.counts.defender or 0) == 0 and energyAvail >= 190 then budget = math.min(energyAvail, 550) end
        out[#out + 1] = Compose.need("defender", LOSS_UNDER_ATTACK, reason, { budget = budget })
    end
    return out
end

---An attack's start and end. threatLevel scores one per hostile plus its combat parts: above
---the hostile count means someone is armed.
function M.report(c)
    local hostiles = #(c.hostiles or {})
    Hive.noticeThreat(screeps.Memory, c.room.name, c.threatLevel > hostiles, hostiles, c.threatLevel)
end

return M
