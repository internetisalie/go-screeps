-- strategic.lua: the bot's strategic planning tier (docs/strategy.md): one plan across its rooms of
-- which rooms each colony mines, claims and attacks. It holds a room until the colony can no longer
-- use it, and looks for a better one only once an epoch. In between it is checked often enough to
-- replace a room that is lost and to fill a place that is empty. The modules make the choices
-- (StrategyModule.orders); each colony takes its orders on as goals (goals.lua).

local screeps <const> = require("screeps")
local plans <const> = require("plans")
local runProcess <const> = require("process")

local M = {}

-- Ticks between reviews that choose every room anew.
local EPOCH <const> = 500
-- Ticks between checks, as often as a colony reviews its goals.
local CHECK <const> = 10
-- Ticks the orders stand after a check: a bot that no longer makes the choices, as one resumed with
-- other modules, drops them.
local LEASE <const> = 30

---The bot's plan: each colony's rooms by goal name, and the tick the next epoch starts.
---@return { orders: table<string, table<string, string>>, checked?: integer, epoch?: integer, colonies?: string }
local function plan()
    local p = screeps.Memory.strategy
    if not p then
        p = { orders = {} }
        screeps.Memory.strategy = p
    end
    return p
end

-- The rooms given this tick to places that were empty: work the CPU average does not show yet.
local added = { tick = -1, rooms = {} } ---@type { tick: integer, rooms: table<string, boolean> }

---The room the plan gives colony home for the goal name, or nil.
---@param home string
---@param name string
---@return string|nil
function M.target(home, name)
    local orders = plan().orders[home]
    return orders and orders[name]
end

---Order colony home to take room for the goal name; nil: none.
---@param home string
---@param name string
---@param room string|nil
function M.set(home, name, room)
    local orders = plan().orders
    orders[home] = orders[home] or {}
    if orders[home][name] ~= room then
        if room and not orders[home][name] then
            M.added()[room] = true
        end
        orders[home][name] = room
        plans.made("strategy", room and "order" or "cancel")
    end
end

---The rooms given to places that were empty this tick.
---@return table<string, boolean>
function M.added()
    local now = screeps.Game.time or 0
    if added.tick ~= now then
        added = { tick = now, rooms = {} }
    end
    return added.rooms
end

---The rooms the plan gives the colonies, but for home, for any of the goals names.
---@param home string|nil
---@param names string[]
---@return table<string, boolean>
function M.taken(home, names)
    local out = {}
    for colony, orders in pairs(plan().orders) do
        for _, name in ipairs(names) do
            if colony ~= home and orders[name] then out[orders[name]] = true end
        end
    end
    return out
end

---Colony home's orders as goals for it to hold.
---@param home string
---@return GoalProposal[]
function M.goals(home)
    local out, p = {}, plan()
    if (screeps.Game.time or 0) - (p.checked or -LEASE) >= LEASE then
        return out
    end
    for name, room in pairs(p.orders[home] or {}) do
        out[#out + 1] = { name = name, target = room, by = "strategy" }
    end
    table.sort(out, function(a, b) return a.name < b.name end)
    return out
end

---The colonies with their levels and energy capacities: a change in any is a major event.
local function signature(colonies)
    local parts = {}
    for i, c in ipairs(colonies) do
        parts[i] = string.format("%s:%d:%d", c.room.name, c.rcl or 0, c.room.energyCapacityAvailable or 0)
    end
    return table.concat(parts, " ")
end

---Review the plan when a check is due: every room anew at an epoch, else those that no longer serve
---and the places left empty. A colony won, lost or grown is reviewed at once.
---@param colonies RoomContext[]
---@param modules StrategyModule[]
function M.review(colonies, modules)
    local p, now = plan(), screeps.Game.time or 0
    colonies = { table.unpack(colonies) }
    table.sort(colonies, function(a, b) return a.room.name < b.room.name end)
    local sig = signature(colonies)
    runProcess(p, "strategy", "review", CHECK, sig ~= p.colonies, screeps.Game, function()
        local fresh = now >= (p.epoch or 0)
        if fresh then
            p.epoch = now + EPOCH
            plans.made("strategy", "epoch")
        end
        p.colonies, p.checked = sig, now
        local own = {}
        for _, c in ipairs(colonies) do own[c.room.name] = true end
        for home in pairs(p.orders) do
            if not own[home] then p.orders[home] = nil end
        end
        for _, c in ipairs(colonies) do
            for _, m in ipairs(modules) do
                if m.orders then m.orders(c, c.room.energyCapacityAvailable or 0, fresh) end
            end
        end
    end)
end

return M
