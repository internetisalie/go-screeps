-- Remotes: scouting the neighbours and mining one adjacent room.
local screeps <const> = require("screeps")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Hive <const> = require("hive")

local function remoteTarget(c)
    return { targetRoom = c.memory.remoteRoom }
end

local M = {
    name = "remotes",
    roles = {
        scout = { priority = 301, minCost = 50, deferrable = true, body = Colony.buildScoutBody, run = CreepAgent.runner("scout"),
            spawnMemory = function(c) return { targetRoom = c.memory.scoutTarget } end },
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

---A scout for a stale neighbour; remote miners, haulers, a builder and a reserver for the
---remote room while the home room is safe.
function M.wants(c, energyCap)
    c:updateRemoteRoom()
    local rcl, counts, want = c.rcl, c.counts, {}
    c.memory.scoutTarget = nil
    if rcl >= 2 and (counts.harvester + counts.miner) >= 1 and counts.hauler >= 1 then
        c.memory.scoutTarget = c:findRoomNeedingScout()
        if c.memory.scoutTarget then
            want.scout = 1
        end
    end
    local remote = c.memory.remoteRoom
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

function M.report(c)
    local name, r = c.room.name, c.memory.remoteRoom
    Hive.notice(screeps.Memory, 'remote:' .. name, r, r and string.format('%s: remote mining %s', name, r))
end

return M
