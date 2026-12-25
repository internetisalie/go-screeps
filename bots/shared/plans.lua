-- plans.lua: what the roles that plan their work share (docs/htn.md): the steps of a task, asking
-- the planner for the first one, and the count of what was planned and why plans ended. Each role's
-- tasks are in a file of their own (haul_plan.lua, build_plan.lua).

local screeps <const> = require("screeps")
local htn <const> = require("htn")

local ENERGY <const> = screeps.RESOURCE.ENERGY
local SLICE <const> = 0.1 -- CPU for one plan; a trip takes about a hundredth

local M = {}

---A step that needs every one of facts to hold.
---@param name string
---@param delta HTNFacts
---@param ... string
---@return HTNTask
function M.step(name, delta, ...)
    local need = {}
    for _, fact in ipairs({ ... }) do
        need[fact] = 1
    end
    return htn.primitive(name, need, delta)
end

---The counts of role's plans, kept in Memory.plans: made, by first step, and ended, by reason.
---@param role string
---@return { made: table<string, integer>, ended: table<string, integer> }
local function counts(role)
    local all = screeps.Memory.plans or {}
    screeps.Memory.plans = all
    all[role] = all[role] or { made = {}, ended = {} }
    return all[role]
end

---Counts a plan role made, by its first step.
---@param role string
---@param name string
function M.made(role, name)
    local made = counts(role).made
    made[name] = (made[name] or 0) + 1
end

---Counts a plan of role's that ended, by reason.
---@param role string
---@param why string
function M.ended(role, why)
    local ended = counts(role).ended
    ended[why] = (ended[why] or 0) + 1
end

---Why a job ends, for the count: the creep is loaded or empty ("done"), its target is gone, or has
---nothing left to take or no room left ("served"), the job is due for review, or was refused, as by
---a way that is blocked.
---@param job table
---@param working boolean
---@return string
function M.reason(job, working)
    local gathering = job.action == "pickup" or job.action == "withdraw" or job.action == "harvest"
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

---The first step of the plan for goal from facts, or nil and why: "none" when nothing can be done
---from them, "budget" when the turn has no CPU left to plan.
---@param goal HTNTask
---@param facts HTNFacts
---@return string|nil name, string|nil why
function M.first(goal, facts)
    local steps, why = htn.plan(goal, facts, SLICE)
    local name = steps and steps[1] and steps[1].name
    return name, not name and (why or "none") or nil
end

return M
