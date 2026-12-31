-- Remotes: mining one adjacent room, from the intel the scouting module keeps on the neighbours.
local screeps <const> = require("screeps")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local scanRoom <const> = require("room_scan")
local Compose <const> = require("compose")
local RemoteRooms <const> = require("remote_rooms")
local Strategic <const> = require("strategic")

-- Values for the arbiter, energy per tick. A remote source yields 10 per tick reserved and 5
-- unreserved; half of it is spent bringing it home.
local REMOTE_SHARE <const> = 0.5
local BUILDER_VALUE <const> = 2
local RESERVE_VALUE <const> = 5 -- per source: reserving doubles its yield
local RESERVE_LAPSE <const> = 1000 -- reservation ticks left below which renewing it is a need
local TRAVEL <const> = 50

local function remoteTarget(role)
    return function(c)
        return { targetRoom = RemoteRooms.assign(c.memory, c.room.name, role) }
    end
end

---@type StrategyModule
local M = {
    name = "remotes",
    provides = { "scoutNeighbours" },
    needs = { "threatLevel", "scout" },
    roles = {
        remoteHarvester = { priority = 302, minCost = 400, prespawn = 140, body = Colony.buildRemoteHarvesterBody,
            run = CreepAgent.runner("remoteHarvester"), spawnMemory = remoteTarget("remoteHarvester") },
        remoteHauler = { priority = 303, minCost = 200, prespawn = 120, body = Colony.buildRemoteHaulerBody,
            run = CreepAgent.runner("remoteHauler"), spawnMemory = remoteTarget("remoteHauler") },
        remoteBuilder = { priority = 304, minCost = 300, deferrable = true, body = Colony.buildWorkerBody,
            run = CreepAgent.runner("remoteBuilder"), spawnMemory = remoteTarget("remoteBuilder") },
        reserver = { priority = 305, minCost = 650, deferrable = true, body = function(budget) return Colony.buildClaimBody(budget, 2) end,
            run = CreepAgent.runner("reserver"), spawnMemory = remoteTarget("reserver") },
    },
}

---Sets facts.scoutNeighbours: the scouting module keeps the neighbours' intel fresh, from which
---the remote room is chosen.
function M.sense(c)
    c.facts.scoutNeighbours = true
end

---The rooms the plan gives the colony to mine, one a remote goal.
---@param c Colony
function M.orders(c, _, fresh)
    for i, goal in ipairs(RemoteRooms.GOALS) do
        Strategic.set(c.room.name, goal, c:chooseRemoteRoom(i, fresh))
    end
end

---Harvesters for a remote room, one a source up to 2.
local function minersOf(room, energyCap)
    return (energyCap >= 550 and RemoteRooms.sources(room) >= 2) and 2 or 1
end

local function reservationOf(room)
    local vis = screeps.Game.rooms and screeps.Game.rooms[room]
    return vis and vis.controller and vis.controller.reservation
end

---Remote miners, the haulers their energy takes, a builder and a reserver for each remote room while
---the home room is safe.
---@param c Colony
function M.wants(c, energyCap)
    local rcl, want = c.rcl, {}
    if rcl < 2 or energyCap < 450 or c.facts.threatLevel ~= 0 then
        return want
    end
    local add = function(role, n) want[role] = (want[role] or 0) + n end
    local anchor = c.room.storage or scanRoom(c.room, screeps.FIND.MY_SPAWNS)[1]
    for _, remote in ipairs(RemoteRooms.rooms(c.memory)) do
        if anchor then RemoteRooms.measure(c.memory, remote, anchor) end
        local miners = minersOf(remote, energyCap)
        add("remoteHarvester", miners)
        add("remoteHauler", math.max(miners, RemoteRooms.haulers(c.memory, remote, energyCap)))
        if rcl >= 3 and energyCap >= 550 then
            add("remoteBuilder", 1)
        end
        if rcl >= 3 and energyCap >= 650 then
            local res = reservationOf(remote)
            if not res or (res.ticksToEnd or 0) < 2500 then
                add("reserver", 1)
            end
        end
    end
    return want
end

---The haulers to ask for. The first hauler of a remote room waits for its first harvester: cheaper,
---it would come first and wait hundreds of ticks by the source. Later ones do not, or each handover
---between harvesters would hold them up.
local function haulersShort(c, rooms)
    local staffed, had = {}, c.memory.remoteStaffed
    had = type(had) == "table" and had or {}
    local harvesters, haulers = RemoteRooms.crew(c.memory, c.room.name, "remoteHarvester"), 0
    for _, room in ipairs(rooms) do
        staffed[room] = had[room] or harvesters[room] > 0 or nil
        haulers = haulers + (staffed[room] and RemoteRooms.haulers(c.memory, room, c.room.energyCapacityAvailable or 300) or 0)
    end
    c.memory.remoteStaffed = staffed
    return math.min(Compose.short(c, "remoteHauler"), math.max(0, haulers - (c.counts.remoteHauler or 0)))
end

---Wants: remote miners and haulers by the energy they bring home, a builder, and a reserver;
---renewing a reservation the remote's miners depend on is a need.
function M.requests(c)
    local out, rooms = {}, RemoteRooms.rooms(c.memory)
    local lapsing, unreserved = nil, rooms[1]
    for _, room in ipairs(rooms) do
        local res = reservationOf(room)
        if not res then
            unreserved = room
        elseif (res.ticksToEnd or 0) < RESERVE_LAPSE and (c.counts.remoteHarvester or 0) > 0 then
            lapsing = lapsing or room
        end
    end
    local mine = function(body) return math.min(10, 2 * Compose.parts(body, screeps.PART.WORK)) * REMOTE_SHARE end
    Compose.add(out, Compose.short(c, "remoteHarvester"), function() return Compose.want("remoteHarvester", mine, "remote mining", { travel = TRAVEL }) end)
    local trip = RemoteRooms.trip(c.memory)
    local haul = function(body) return 50 * Compose.parts(body, screeps.PART.CARRY) / trip end
    Compose.add(out, haulersShort(c, rooms), function() return Compose.want("remoteHauler", haul, "remote hauling", { travel = TRAVEL }) end)
    Compose.add(out, Compose.short(c, "remoteBuilder"), function() return Compose.want("remoteBuilder", BUILDER_VALUE, "remote roads", { travel = TRAVEL }) end)
    Compose.add(out, Compose.short(c, "reserver"), function()
        local room = lapsing or unreserved
        local value = RESERVE_VALUE * (room and RemoteRooms.sources(room) or 1)
        if lapsing then
            return Compose.need("reserver", value, "reservation of " .. lapsing .. " lapsing", { memory = { targetRoom = lapsing } })
        end
        return Compose.want("reserver", value, "reserving " .. tostring(room), { travel = TRAVEL, memory = { targetRoom = room } })
    end)
    return out
end

return M
