-- CPU headroom for growth. Every room the bot works (owned or remote) adds
-- creeps, structures and planning that cost CPU on every later tick, and the
-- bucket only covers bursts: a bot whose average sits above Game.cpu.limit
-- drains it and starts shedding work. So a colony takes on a new room only
-- when the average CPU per tick, plus one room's share of it, still fits
-- under the limit with some margin.
local screeps <const> = require("screeps")
local Goals <const> = require("goals")

-- The average follows CPU over roughly the last 1/ALPHA ticks.
local ALPHA <const> = 0.01
-- Growth leaves this fraction of the limit for bursts and planning.
local HEADROOM <const> = 0.9
-- Below this bucket the bot is already shedding work (see main.lua).
local BUCKET_GROW <const> = 200

local M = {}

---Fold this tick's CPU into the running average kept in Memory.
---@param memory Memory
---@param used number
function M.record(memory, used)
    local avg = memory.cpuAvg
    memory.cpuAvg = avg and (avg + ALPHA * (used - avg)) or used
end

---Rooms the bot works: owned rooms and the colonies' remote rooms.
---@param game Game
---@param memory Memory
---@return integer
function M.roomsWorked(game, memory)
    local n, seen = 0, {}
    for name, room in pairs(game.rooms or {}) do
        if room.controller and room.controller.my then
            n, seen[name] = n + 1, true
        end
    end
    for _, rmem in pairs(memory.rooms or {}) do
        local remote = type(rmem) == "table" and Goals.target(rmem, "remote")
        if remote and not seen[remote] then
            n, seen[remote] = n + 1, true
        end
    end
    return n
end

---Whether the average CPU leaves room for one more worked room.
---@param game Game
---@param memory Memory
---@return boolean
function M.canGrow(game, memory)
    local avg, cpu = memory.cpuAvg, game.cpu
    if not (avg and cpu and cpu.limit) then
        return false
    end
    if (cpu.bucket or 0) < BUCKET_GROW then
        return false
    end
    local n = math.max(M.roomsWorked(game, memory), 1)
    return avg * (n + 1) / n <= cpu.limit * HEADROOM
end

---canGrow for the live Game and Memory.
---@return boolean
function M.canGrowNow()
    return M.canGrow(screeps.Game, screeps.Memory)
end

return M
