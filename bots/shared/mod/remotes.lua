-- Remotes: mining one adjacent room, from the intel the scouting module keeps on the neighbours.
local screeps <const> = require("screeps")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Compose <const> = require("compose")
local Goals <const> = require("goals")

-- Values for the arbiter, energy per tick. A remote source yields 10 per tick reserved and 5
-- unreserved; half of it is spent bringing it home.
local REMOTE_SHARE <const> = 0.5
local BUILDER_VALUE <const> = 2
local RESERVE_VALUE <const> = 5 -- per source: reserving doubles its yield
local RESERVE_LAPSE <const> = 1000 -- reservation ticks left below which renewing it is a need
local TRAVEL <const> = 50

local function remoteTarget(c)
    return { targetRoom = Goals.target(c.memory, "remote") }
end

---@type StrategyModule
local M = {
    name = "remotes",
    provides = { "scoutNeighbours" },
    needs = { "threatLevel", "scout" },
    roles = {
        remoteHarvester = { priority = 302, minCost = 400, prespawn = 140, body = Colony.buildRemoteHarvesterBody,
            run = CreepAgent.runner("remoteHarvester"), spawnMemory = remoteTarget },
        remoteHauler = { priority = 303, minCost = 200, prespawn = 120, body = Colony.buildRemoteHaulerBody,
            run = CreepAgent.runner("remoteHauler"), spawnMemory = remoteTarget },
        remoteBuilder = { priority = 304, minCost = 300, deferrable = true, body = Colony.buildWorkerBody,
            run = CreepAgent.runner("remoteBuilder"), spawnMemory = remoteTarget },
        reserver = { priority = 305, minCost = 650, deferrable = true, body = function(budget) return Colony.buildClaimBody(budget, 2) end,
            run = CreepAgent.runner("reserver"), spawnMemory = remoteTarget },
    },
}

---Sets facts.scoutNeighbours: the scouting module keeps the neighbours' intel fresh, from which
---the remote room is chosen.
function M.sense(c)
    c.facts.scoutNeighbours = true
end

---The remote goal: the neighbour worth mining, if any.
---@param c Colony
function M.goals(c)
    local room = c:chooseRemoteRoom()
    return room and { { name = "remote", target = room } } or nil
end

---Remote miners, haulers, a builder and a reserver for the remote room while the home room is
---safe.
---@param c Colony
function M.wants(c, energyCap)
    local rcl, want = c.rcl, {}
    local remote = Goals.target(c.memory, "remote")
    if rcl >= 2 and energyCap >= 450 and c.facts.threatLevel == 0 and remote then
        local rIntel = screeps.Memory and screeps.Memory.roomIntel and screeps.Memory.roomIntel[remote]
        local remoteSources = (rIntel and rIntel.sources) or 1
        want.remoteHarvester = (energyCap >= 550 and remoteSources >= 2) and 2 or 1
        want.remoteHauler = (want.remoteHarvester >= 2) and 2 or 1
        if rcl >= 3 and energyCap >= 550 then
            want.remoteBuilder = 1
        end
        if rcl >= 3 and energyCap >= 650 then
            local remVis = screeps.Game.rooms and screeps.Game.rooms[remote]
            local remRes = remVis and remVis.controller and remVis.controller.reservation
            if not remRes or (remRes.ticksToEnd or 0) < 2500 then
                want.reserver = 1
            end
        end
    end
    return want
end

---Wants: remote miners and haulers by the energy they bring home, a builder, and a reserver;
---renewing a reservation the remote's miners depend on is a need.
function M.requests(c)
    local out, remote = {}, Goals.target(c.memory, "remote")
    local intel = remote and screeps.Memory.roomIntel and screeps.Memory.roomIntel[remote]
    local sources = (intel and intel.sources) or 1
    local mine = function(body) return math.min(10, 2 * Compose.parts(body, screeps.PART.WORK)) * REMOTE_SHARE end
    Compose.add(out, Compose.short(c, "remoteHarvester"), function() return Compose.want("remoteHarvester", mine, "remote mining", { travel = TRAVEL }) end)
    local haul = 10 * REMOTE_SHARE * sources / math.max(1, (c.memory.desiredRoles or {}).remoteHauler or 1)
    -- The first hauler of a remote room waits for its first harvester: cheaper, it would come first
    -- and wait hundreds of ticks by the source. Later ones do not, or each handover between
    -- harvesters would hold them up.
    if (c.counts.remoteHarvester or 0) > 0 then
        c.memory.remoteStaffed = remote
    end
    local haulers = c.memory.remoteStaffed == remote and Compose.short(c, "remoteHauler") or 0
    Compose.add(out, haulers, function() return Compose.want("remoteHauler", haul, "remote hauling", { travel = TRAVEL }) end)
    Compose.add(out, Compose.short(c, "remoteBuilder"), function() return Compose.want("remoteBuilder", BUILDER_VALUE, "remote roads", { travel = TRAVEL }) end)
    local vis = remote and screeps.Game.rooms and screeps.Game.rooms[remote]
    local res = vis and vis.controller and vis.controller.reservation
    local lapsing = res and (res.ticksToEnd or 0) < RESERVE_LAPSE and (c.counts.remoteHarvester or 0) > 0
    Compose.add(out, Compose.short(c, "reserver"), function()
        if lapsing then
            return Compose.need("reserver", RESERVE_VALUE * sources, "reservation of " .. remote .. " lapsing")
        end
        return Compose.want("reserver", RESERVE_VALUE * sources, "reserving " .. tostring(remote), { travel = TRAVEL })
    end)
    return out
end

return M
