-- Choose a wave composition that two full spawn-energy refills can pay for.
-- Refills are forecasts, not money in the bank: each member's body is built from
-- the energy there is at its spawn. Each member must also fit within one refill.
local screeps <const> = require("screeps")

-- Preferred squad first; each entry lists members in spawn order with body budgets.
local SQUADS <const> = {
    { { "brawler", 280 }, { "skirmisher", 260 }, { "medic", 300 } },
    { { "brawler", 260 }, { "skirmisher", 250 } },
}

---@class RaiderOperation
---@field target string
---@field available integer
---@field size integer
---@field brawler integer
---@field skirmisher integer
---@field medic integer
---@field budgets table<string, integer>

local Raid = {}

---@param squad table
---@param available integer
---@return boolean
local function affordable(squad, available)
    local total = 0
    for _, member in ipairs(squad) do
        if member[2] > available then
            return false
        end
        total = total + member[2]
    end
    return total <= 2 * available
end

---Reuse a compatible operation or commit a complete replacement.
---@param memory table<string, any> Room memory shared with the spawn executor.
---@param target string
---@param cap integer
---@param reserve integer
---@return RaiderOperation|nil
function Raid.choose(memory, target, cap, reserve)
    local available = cap - reserve
    local op = memory.raidOperation
    if op and op.target == target and op.available == available then
        return op
    end
    -- Retired retry throttle from the planner-based version.
    memory.retryRaidTarget, memory.retryAvailable, memory.retryRaidAt = nil, nil, nil
    for _, squad in ipairs(SQUADS) do
        if affordable(squad, available) then
            op = {
                target = target, available = available, size = #squad,
                brawler = 0, skirmisher = 0, medic = 0, budgets = {},
            }
            for _, member in ipairs(squad) do
                op[member[1]] = op[member[1]] + 1
                op.budgets[member[1]] = member[2]
            end
            memory.raidOperation = op
            return op
        end
    end
    return nil -- never execute a stale incompatible plan
end

return Raid
