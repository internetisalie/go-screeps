-- remote_rooms.lua: the rooms a colony mines remotely, one goal each (M.GOALS), which of them
-- each remote creep works, and how many haulers each takes to bring home what is mined there.

local screeps <const> = require("screeps")
local Goals <const> = require("goals")
local Hive <const> = require("hive")

local M = {}

---The goals that name a room to mine, the first chosen first: as many as a colony mines.
M.GOALS = { "remote", "remote2", "remote3" }

-- The CARRY and MOVE pairs of the largest remote hauler.
M.MAX_HAULER_PAIRS = 10

-- A creep with fewer ticks to live is about to be replaced: its successor takes its room.
local RETIRING <const> = 150
-- The energy capacity from which a remote harvester has the five WORK parts that drain a reserved source.
M.FULL_MINER = 800
-- Energy a tick a remote harvester brings out of a source: a reserved one's whole yield, or what three
-- WORK parts mine, but no more than a source gives in a room nobody has reserved.
local YIELD_FULL <const> = 10
local YIELD <const> = 6
local YIELD_UNRESERVED <const> = 5
-- Ticks of a hauler's trip spent loading and unloading.
local HANDLING <const> = 8
-- Haulers a source gets at most, however far it is: each creep costs CPU.
local MAX_HAULERS_PER_SOURCE <const> = 4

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

---The energy a remote hauler built for budget carries.
---@param budget integer
---@return integer
function M.carry(budget)
    return 50 * M.haulerPairs(budget)
end

---The CARRY and MOVE pairs of a remote hauler built for budget.
---@param budget integer
---@return integer
function M.haulerPairs(budget)
    return math.max(2, math.min(M.MAX_HAULER_PAIRS, budget // 100))
end

---Measure the ticks a hauler takes from anchor to each source of room, once it is in sight, and back
---loaded: it moves every tick but loaded through swamp, one tile in five.
---@param memory table the colony's memory
---@param room string
---@param anchor Structure where the energy goes: the storage, or the spawn before there is one
function M.measure(memory, room, anchor)
    local trips = memory.remoteTrips or {}
    memory.remoteTrips = trips
    local seen = screeps.Game.rooms and screeps.Game.rooms[room]
    if not seen or not screeps.PathFinder or (trips[room] and trips[room].from == anchor.id) then
        return
    end
    local out = { from = anchor.id }
    for i, src in ipairs(seen:find(screeps.FIND.SOURCES)) do
        local route = screeps.PathFinder.search(anchor.pos, { pos = src.pos, range = 1 },
            { plainCost = 1, swampCost = 5, maxOps = 10000, maxRooms = 4, roomCallback = Hive.structureCosts })
        if route.incomplete then return end
        out[i] = #route.path + route.cost + HANDLING
    end
    trips[room] = out
end

---The energy on its way home from room at any time while haulers keep up: each source's yield
---times its trip; nil until the trips are measured.
---@param memory table|nil the colony's memory
---@param room string
---@param capacity integer the energy capacity harvesters are built for
---@return integer|nil
local function onTheWay(memory, room, capacity)
    local trips = memory and memory.remoteTrips and memory.remoteTrips[room]
    if not trips then return nil end
    local seen = screeps.Game.rooms and screeps.Game.rooms[room]
    local reserved = seen and seen.controller and seen.controller.reservation
    local yield = not reserved and YIELD_UNRESERVED or capacity >= M.FULL_MINER and YIELD_FULL or YIELD
    local sum = 0
    for _, trip in ipairs(trips) do
        sum = sum + trip * yield
    end
    return sum
end

---The mean ticks of a hauler's trip over the rooms the colony mines, 100 until one is measured.
---@param memory table|nil the colony's memory
---@return number
function M.trip(memory)
    local sum, n = 0, 0
    for _, room in ipairs(M.rooms(memory)) do
        for _, trip in ipairs(memory and memory.remoteTrips and memory.remoteTrips[room] or {}) do
            sum, n = sum + trip, n + 1
        end
    end
    return n > 0 and sum / n or 100
end

---How many haulers bring home what room's harvesters mine; one a source until the way is measured.
---@param memory table|nil the colony's memory
---@param room string
---@param capacity integer the energy capacity haulers are built for
---@return integer
function M.haulers(memory, room, capacity)
    local sources, load = math.min(2, M.sources(room)), onTheWay(memory, room, capacity)
    if not load then return sources end
    return math.max(sources, math.min(MAX_HAULERS_PER_SOURCE * sources, -(-load // M.carry(capacity))))
end

---How many creeps of role a colony has for each room it mines, not counting those about to die.
---@param memory table|nil the colony's memory
---@param home string
---@param role string
---@return table<string, integer>
function M.crew(memory, home, role)
    local count = {} ---@type table<string, integer>
    for _, room in ipairs(M.rooms(memory)) do count[room] = 0 end
    for _, c in pairs(screeps.Game.creeps or {}) do
        local m = c.memory
        if m and m.role == role and (m.room or m.homeRoom) == home and count[m.targetRoom]
            and (c.ticksToLive or 1500) > RETIRING then
            count[m.targetRoom] = count[m.targetRoom] + 1
        end
    end
    return count
end

---The room a creep of role should work: the one it has while the colony mines it, else the one
---with the fewest of its role for its sources, or for the haulers it takes. A hauler goes to a room
---without a harvester yet (memory.remoteStaffed) only when they all are.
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
    for _, room in ipairs(rooms) do
        if room == held then
            return held
        end
    end
    local count = M.crew(memory, home, role)
    local staffed = memory and type(memory.remoteStaffed) == "table" and memory.remoteStaffed or {}
    local seen = screeps.Game.rooms and screeps.Game.rooms[home]
    local capacity = seen and seen.energyCapacityAvailable or 300
    local best, bestLoad = nil, math.huge
    for _, room in ipairs(rooms) do
        local load
        if role == "remoteHauler" then
            load = count[room] / M.haulers(memory, room, capacity) + (staffed[room] and 0 or 1000)
        else
            load = count[room] / math.min(2, M.sources(room))
        end
        if load < bestLoad then
            best, bestLoad = room, load
        end
    end
    return best
end

return M
