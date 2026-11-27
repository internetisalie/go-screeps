-- Compare wave commitments over two full spawn-energy refills. Refills are
-- forecasts, not money in the bank: colony.lua checks live cash at each spawn.
local htn <const> = require("htn")
local screeps <const> = require("screeps")
local RETRY_TICKS <const> = 10
local REPLACEMENT_LEAD_TICKS <const> = 80

---@param role string
---@param cost integer
---@return HTNTask
local function member(role, cost)
    return htn.primitive(role, { funds = cost, perSpawn = cost }, { funds = -cost }, { budget = cost })
end

local wave <const> = htn.compound("assemble",
    { member("brawler", 280), member("skirmisher", 260), member("medic", 300) },
    { member("brawler", 260), member("skirmisher", 250) })

---@class RaiderOperation
---@field target string
---@field available integer
---@field steps HTNStep[]
---@field size integer
---@field brawler integer
---@field skirmisher integer
---@field medic integer
---@field budgets table<string, integer>

local Raid = {}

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
    local tick = screeps.Game.time
    if memory.retryRaidTarget == target and memory.retryAvailable == available and tick < memory.retryRaidAt then
        return nil
    end
    local steps = htn.plan(wave, { funds = 2 * available, perSpawn = available })
    if not steps then
        memory.retryRaidTarget, memory.retryAvailable, memory.retryRaidAt = target, available, tick + RETRY_TICKS
        return nil -- never execute a stale incompatible plan
    end
    op = {
        target = target, available = available, steps = steps, size = #steps,
        brawler = 0, skirmisher = 0, medic = 0, budgets = {},
    }
    for _, step in ipairs(steps) do
        op[step.name] = op[step.name] + 1
        op.budgets[step.name] = step.args.budget
    end
    memory.raidOperation = op
    return op
end

---@param room Room
---@param counts RaiderRoleCounts
---@param wanted integer
---@param cap integer
---@param bodyCost fun(body: BodyPartType[]): integer
---@param buildHarvester fun(budget: integer, hasHauler: boolean): BodyPartType[]|nil
---@return integer energy
function Raid.reserve(room, counts, wanted, cap, bodyCost, buildHarvester)
    local durable = counts.harvester
    local creeps = room:find(screeps.FIND.MY_CREEPS) or {} ---@type Creep[]
    for _, creep in ipairs(creeps) do
        if creep.memory.role == "harvester" and creep.ticksToLive and creep.ticksToLive <= REPLACEMENT_LEAD_TICKS then
            durable = durable - 1
        end
    end
    -- Buy a workable replacement before the old harvester expires rather
    -- than waiting for enough energy for the largest possible body.
    if durable >= wanted then
        return 0
    end
    local body = buildHarvester(math.min(cap, 300), counts.hauler > 0)
    return body and bodyCost(body) or 0
end

return Raid
