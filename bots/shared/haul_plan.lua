-- haul_plan.lua: a hauler's trip as tasks for the planner (docs/htn.md), and the count of what was
-- planned and why plans ended. The order of a task's methods is the hauler's preference; haulers.lua
-- gathers the facts and carries the steps out.

local screeps <const> = require("screeps")
local htn <const> = require("htn")

local ENERGY <const> = screeps.RESOURCE.ENERGY
local SLICE <const> = 0.1 -- CPU for one plan; a trip takes about a hundredth

---@class HaulPlan
local M = {}

---A step that needs every one of facts to hold.
---@param name string
---@param delta HTNFacts
---@param ... string
---@return HTNTask
local function step(name, delta, ...)
    local need = {}
    for _, fact in ipairs({ ... }) do
        need[fact] = 1
    end
    return htn.primitive(name, need, delta)
end

local LOAD <const> = { load = 1 }

-- Where to collect. A stocked storage comes first while spawns and extensions are under half full: it
-- refills them at once with full loads, where dropped piles and the source containers refill them a
-- part-load at a time at the sources' rate, and a big creep waits on them. The piles wait: they
-- decay slowly. Over half full it comes after the piles, and still before the source containers.
local collect <const> = htn.compound("collect",
    { step("refill", LOAD, "low", "critical", "stocked") },
    { step("pile", LOAD, "pile") },
    { step("tomb", LOAD, "tomb") },
    { step("stocked", LOAD, "critical", "stocked") },
    { step("source", LOAD, "source") },
    { step("scraps", LOAD, "scraps") }, -- small piles, once no container has energy
    { step("storage", LOAD, "critical", "stored") },
    { step("container", LOAD, "critical", "container") })

---Collect a load and deliver it; with nothing to collect, deliver a part-load, or else wait.
M.TRIP = htn.compound("trip",
    { collect, step("deliver", {}, "load") },
    { step("leave", {}, "load"), step("deliver", {}, "load") },
    { step("park", {}) })

---Bring the load to a store that needs it, or to a worker, or wait for one.
M.DELIVERY = htn.compound("delivery",
    { step("store", {}, "store") },
    { step("worker", {}, "worker") },
    { step("park", {}) })

---The counts of role's plans, kept in Memory.plans: made, by first step, and ended, by reason.
---@param role string
---@return { made: table<string, integer>, ended: table<string, integer> }
local function counts(role)
    local all = screeps.Memory.plans or {}
    screeps.Memory.plans = all
    all[role] = all[role] or { made = {}, ended = {} }
    return all[role]
end

---Why a job ends, for the count: the creep is loaded or empty ("done"), its target is gone, or has
---nothing left to take or no room left ("served"), the job is due for review, or was refused, as by
---a way that is blocked.
---@param job table
---@param working boolean
---@return string
local function reason(job, working)
    local gathering = job.action == "pickup" or job.action == "withdraw"
    if gathering == working then
        return "done"
    end
    local target = screeps.Game.getObjectById(job.id)
    if not target then
        return "gone"
    end
    local store = target.store
    local left = store and (gathering and store:getUsedCapacity(ENERGY) or store:getFreeCapacity(ENERGY))
    if store and (left or 0) == 0 then
        return "served"
    elseif screeps.Game.time >= job.review then
        return "review"
    end
    return "refused"
end

---Counts the end of role's job, if it had one, for the reason why, else the one seen.
---@param role string
---@param job? table
---@param working boolean
---@param why? string
function M.ended(role, job, working, why)
    if job then
        local ended = counts(role).ended
        why = why or reason(job, working)
        ended[why] = (ended[why] or 0) + 1
    end
end

---The first step of role's plan for goal from facts; nil when the turn has no CPU left to plan.
---@param role string
---@param goal HTNTask
---@param facts HTNFacts
---@return string|nil
function M.first(role, goal, facts)
    local steps, why = htn.plan(goal, facts, SLICE)
    local name = steps and steps[1] and steps[1].name
    local made = counts(role).made
    local key = name or why or "none"
    made[key] = (made[key] or 0) + 1
    return name
end

return M
