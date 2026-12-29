-- goals.lua: a colony's goals, the operational planning tier (docs/strategy.md). At each review
-- the modules propose the goals the colony should have; a goal proposed again is refreshed, and
-- one that is not ends. Between reviews the roles and the arbiter read the goals and choose none
-- themselves. A goal nobody refreshes lapses, so a colony whose reviews stop does not go on
-- serving a goal chosen long ago.

local screeps <const> = require("screeps")
local plans <const> = require("plans")
local Hive <const> = require("hive")

---@class ColonyGoal
---@field target? string  -- the room or the work it is about
---@field by? string      -- who set it: a module, or "strategy", the plan across rooms (strategic.lua)
---@field since integer   -- the tick it was set
---@field expires integer -- the tick it lapses unless refreshed

---@class GoalProposal
---@field name string
---@field target? string
---@field by? string

local M = {}

-- Ticks a goal outlives its last refresh: above the 20 between reviews the CPU limit puts off
-- (every 10 ticks, by up to 10 more; process.lua).
local LEASE <const> = 30

---@param memory table|nil the colony's memory
---@param name string
---@return ColonyGoal|nil
function M.get(memory, name)
    local g = memory and memory.goals and memory.goals[name]
    if g and (screeps.Game.time or 0) < g.expires then
        return g
    end
end

---The target of the colony's goal name, or nil when it has none.
---@param memory table|nil
---@param name string
---@return string|nil
function M.target(memory, name)
    local g = M.get(memory, name)
    return g and g.target
end

local function finish(room, goals, name, why)
    local g = goals[name]
    plans.ended("goal " .. name, why)
    goals[name] = nil
    Hive.notice(screeps.Memory, "goal:" .. room .. ":" .. name, nil,
        string.format("%s: goal %s%s ended: %s", room, name, g.target and (" " .. g.target) or "", why))
end

---Settle the colony's goals from what its modules propose, counting those made and ended.
---@param memory table
---@param room string
---@param proposals GoalProposal[]
function M.review(memory, room, proposals)
    local now = screeps.Game.time or 0
    local goals = memory.goals or {} ---@type table<string, ColonyGoal>
    memory.goals = goals
    local proposed = {}
    for _, p in ipairs(proposals) do proposed[p.name] = p end
    local names = {}
    for name in pairs(goals) do names[#names + 1] = name end
    table.sort(names)
    for _, name in ipairs(names) do
        local g, p = goals[name], proposed[name]
        if now >= g.expires then
            finish(room, goals, name, "lapsed")
        elseif not p then
            finish(room, goals, name, "dropped")
        elseif p.target ~= g.target then
            finish(room, goals, name, "replaced")
        end
    end
    for _, p in ipairs(proposals) do
        local g = goals[p.name]
        if not g then
            g = { target = p.target, by = p.by, since = now, expires = now }
            goals[p.name] = g
            plans.made("goal " .. p.name, "set")
            Hive.notice(screeps.Memory, "goal:" .. room .. ":" .. p.name, p.target or true,
                string.format("%s: goal %s%s", room, p.name, p.target and (" " .. p.target) or ""))
        end
        g.expires = now + LEASE
    end
end

return M
