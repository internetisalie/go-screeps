-- Raid: synchronized waves of brawlers, skirmishers and medics against the raid target.
local screeps <const> = require("screeps")
local CombatAgent <const> = require("combat")
local EconomyAgent <const> = require("economy")
local RaiderColony <const> = require("colony")
local Raid <const> = require("raid")
local Compose <const> = require("compose")

-- A wave member's worth, energy per tick: what the raid denies the target. The raider's
-- purpose, so above the starter's 3.
local WAVE_VALUE <const> = 5
local TRAVEL <const> = 50

local M = {
    name = "raid",
    roles = {
        brawler = { priority = 9, minCost = 260, body = CombatAgent.buildBrawlerBody, run = CombatAgent.run },
        skirmisher = { priority = 10, minCost = 250, body = CombatAgent.buildSkirmisherBody, run = CombatAgent.run },
        medic = { priority = 11, minCost = 300, body = CombatAgent.buildMedicBody, run = CombatAgent.run },
    },
}

---Healers are medics, ranged attackers skirmishers, other attackers brawlers.
function M.adopt(parts)
    if (parts[screeps.PART.HEAL] or 0) > 0 then
        return "medic"
    elseif (parts[screeps.PART.RANGED_ATTACK] or 0) > 0 then
        return "skirmisher"
    elseif (parts[screeps.PART.ATTACK] or 0) > 0 then
        return "brawler"
    end
end

---The wave while the economy is healthy, the room safe and there is a target: the squad two
---refills can pay for (raid.lua), or the legacy fixed wave. Sets c.op and c.reserve, the
---energy held back for a harvester's replacement.
function M.wants(c, energyCap)
    local brawlers, skirmishers, medics = 0, 0, 0
    local op, reserve = nil, 0
    local target = screeps.Memory.raidTarget
    if c.ecoHealthy and c.threatLevel == 0 and target then
        if not screeps.Memory.legacyRaid then
            reserve = Raid.reserve(c.room, c.counts, c.wantHarvesters, energyCap, RaiderColony.bodyCost, EconomyAgent.buildHarvesterBody)
            op = Raid.choose(c.memory, target, energyCap, reserve)
            if op then brawlers, skirmishers, medics = op.brawler, op.skirmisher, op.medic end
        else
            brawlers = (energyCap >= 800) and 3 or 2
            skirmishers = (energyCap >= 550) and 2 or 1
            if energyCap >= 800 then
                medics = 2
            elseif energyCap >= 550 then
                medics = 1
            end
        end
    end
    c.memory.raidPlanActive = op ~= nil
    c.op, c.reserve = op, reserve
    return { brawler = brawlers, skirmisher = skirmishers, medic = medics }
end

---The next wave member: brawlers and skirmishers in step, then medics, then the rest of the
---brawlers; each within its squad budget and the energy not reserved.
function M.urgent(c, energyAvail)
    local want, n = c.memory.desiredRoles or {}, c.counts
    local role = nil
    if n.brawler < (want.brawler or 0) and n.brawler <= n.skirmisher then
        role = "brawler"
    elseif n.skirmisher < (want.skirmisher or 0) then
        role = "skirmisher"
    elseif n.medic < (want.medic or 0) then
        role = "medic"
    elseif n.brawler < (want.brawler or 0) then
        role = "brawler"
    end
    if not role then return nil end
    local budget = nil
    if c.op then budget = math.min(c.op.budgets[role], energyAvail - c.reserve) end
    return { { role = role, priority = 8, budget = budget } }
end

---Wants: the wave's missing members, each within its squad budget and the energy not reserved.
function M.requests(c, energyAvail)
    local out = {}
    for _, role in ipairs({ "brawler", "skirmisher", "medic" }) do
        local budget = nil
        if c.op and c.op.budgets[role] then budget = math.min(c.op.budgets[role], energyAvail - c.reserve) end
        Compose.add(out, Compose.short(c, role), function()
            return Compose.want(role, WAVE_VALUE, "raiding " .. tostring(screeps.Memory.raidTarget), { travel = TRAVEL, budget = budget })
        end)
    end
    return out
end

return M
