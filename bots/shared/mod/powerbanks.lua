-- Power banks: cracking a bank in a highway room near the colony with attackers and healers, and
-- bringing its power home (bots/shared/powerbanks.lua). The highway scout and the observer that
-- find banks are the deposits module's.
local screeps <const> = require("screeps")
local PowerBanks <const> = require("powerbanks")
local Expedition <const> = require("expedition")
local Arbiter <const> = require("arbiter")
local Hive <const> = require("hive")
local Compose <const> = require("compose")

local function sent(c)
    return { bank = c.memory.powerBank, travel = c.memory.powerBankTravel }
end

-- Party creeps go out one generation ahead: a replacement is spawned this long before one dies.
local PRESPAWN <const> = 200

---@type StrategyModule
local M = {
    name = "powerbanks",
    provides = { "highwayTTL" },
    roles = {
        bankHealer = { priority = 308, minCost = 3000, prespawn = PRESPAWN, deferrable = true,
            body = PowerBanks.healerBody, run = PowerBanks.runHealer, spawnMemory = sent },
        bankAttacker = { priority = 309, minCost = 1040, prespawn = PRESPAWN, deferrable = true,
            body = PowerBanks.attackerBody, run = PowerBanks.runAttacker, spawnMemory = sent },
        bankHauler = { priority = 310, minCost = 400, deferrable = true,
            body = Expedition.haulerBody, run = PowerBanks.runHauler, spawnMemory = sent },
    },
}

---Has the deposits module, which scouts and observes the highways, look for banks too, and more often,
---while the colony is ready for them.
function M.sense(c)
    c.facts.highwayTTL = PowerBanks.ready(c) and PowerBanks.SCOUT_TTL or nil
end

---A healer for each pair the colony's bank needs and an attacker for each healer alive, and its
---haulers once an attacker is out (PowerBanks.choose, PowerBanks.party).
function M.wants(c)
    if not PowerBanks.choose(c) then
        return nil
    end
    local duos, haulers = PowerBanks.party(c)
    -- An attacker without a healer cannot strike, so each follows a healer out.
    return { bankHealer = duos, bankAttacker = math.min(duos, c.counts.bankHealer or 0), bankHauler = haulers }
end

---Wants while the colony has not started on its bank: each party creep earns its share of the
---bank's worth by the energy it costs, so the whole party scores the power's worth over its cost.
---Once the bank has been hit, a party that stalls loses all of it: its shortfalls are needs, each
---losing what the whole party makes of the power a tick (PowerBanks.loss). The haulers are needs
---from when they are due (PowerBanks.haulersDueIn), reserved before then: a room that needs more
---than its capacity for them saves while the pairs work, rather than starting as the bank breaks.
function M.requests(c)
    local out, ratio, travel = {}, c.memory.powerBankValue or 0, c.memory.powerBankTravel or 0
    local value = function(body) return ratio * Arbiter.bodyCost(body) / 1500 end
    local loss = PowerBanks.loss(c)
    for _, role in ipairs({ "bankHealer", "bankAttacker" }) do
        Compose.add(out, Compose.short(c, role), function()
            if loss then
                return Compose.need(role, loss, "power bank under attack", { travel = travel })
            end
            return Compose.want(role, value, "power bank", { travel = travel })
        end)
    end
    local due = PowerBanks.haulersDueIn(c) or 0
    return Compose.add(out, Compose.short(c, "bankHauler"), function()
        return Compose.need("bankHauler", loss or 0, "power bank haulers", { travel = travel, from = due })
    end)
end

function M.report(c)
    local name, id = c.room.name, c.memory.powerBank
    local e = id and (screeps.Memory.powerBanks or {})[id]
    Hive.notice(screeps.Memory, 'powerBank:' .. name, id,
        e and string.format('%s: cracking the power bank in %s (%d power, %d duos)', name, e.room, e.power or 0,
            c.memory.powerBankDuos or 0))
end

return M
