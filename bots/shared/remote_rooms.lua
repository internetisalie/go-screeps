-- remote_rooms.lua: the rooms a colony mines remotely, one goal each (M.GOALS), and which of them
-- each remote creep works.

local screeps <const> = require("screeps")
local Goals <const> = require("goals")

local M = {}

---The goals that name a room to mine, the first chosen first: as many as a colony mines.
M.GOALS = { "remote", "remote2", "remote3" }

-- A creep with fewer ticks to live is about to be replaced: its successor takes its room.
local RETIRING <const> = 150

---The rooms the colony mines, the first chosen first.
---@param memory table|nil the colony's memory
---@return string[]
function M.rooms(memory)
    local out, seen = {}, {}
    for _, goal in ipairs(M.GOALS) do
        local room = Goals.target(memory, goal)
        if room and not seen[room] then
            out[#out + 1], seen[room] = room, true
        end
    end
    return out
end

---How many sources the room has, as last seen; 1 when it was not.
---@param room string
---@return integer
function M.sources(room)
    local info = screeps.Memory.roomIntel and screeps.Memory.roomIntel[room]
    return (info and info.sources) or 1
end

---The room a creep of role should work: the one it has while the colony mines it, else the one
---with the fewest of its role for its sources.
---@param memory table|nil the colony's memory
---@param home string
---@param role string
---@param creep? Creep
---@return string|nil
function M.assign(memory, home, role, creep)
    local rooms = M.rooms(memory)
    if #rooms < 2 then
        return rooms[1]
    end
    local held = creep and creep.memory.targetRoom
    local count = {} ---@type table<string, integer>
    for _, room in ipairs(rooms) do
        if room == held then
            return held
        end
        count[room] = 0
    end
    for _, c in pairs(screeps.Game.creeps or {}) do
        local m = c.memory
        if m and m.role == role and (m.room or m.homeRoom) == home and count[m.targetRoom]
            and (c.ticksToLive or 1500) > RETIRING then
            count[m.targetRoom] = count[m.targetRoom] + 1
        end
    end
    local best, bestLoad = nil, math.huge
    for _, room in ipairs(rooms) do
        local load = count[room] / math.min(2, M.sources(room))
        if load < bestLoad then
            best, bestLoad = room, load
        end
    end
    return best
end

return M
