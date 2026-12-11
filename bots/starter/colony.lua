-- colony.lua: Object-oriented Colony manager for an owned Screeps room.
-- Coordinates defense, links, spawning, remote mining, counter-assaults, and planning.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")

local RoomPlanner <const> = require("planner")
local DefenseManager <const> = require("defense")

local runProcess <const> = require("process")
local energyPlan <const> = require("energy_plan")
local sourceSeats <const> = require("source_seats")
local CpuBudget <const> = require("cpu_budget")
local Hive <const> = require("hive")
local Hub <const> = require("hub")
local Labs <const> = require("labs")
local Trade <const> = require("trade")
local SCOUT_INTEL_TTL <const> = 1500
local HOSTILE_INTEL_TTL <const> = 250
-- Upgraders the colony adds while its spawn energy sits full with nothing to spawn.
local MAX_SURPLUS_UPGRADERS <const> = 4
-- Safe mode ticks left below which a peacetime guard is spawned: about one creep life.
local SAFE_MODE_GUARD_LEAD <const> = 1500

---@type table<string, integer>
local PRESPAWN_TTL <const> = {
    miner = 80, -- MINER_HANDOVER in roles.lua
    hauler = 80,
    harvester = 80,
    remoteHarvester = 140,
    remoteHauler = 120,
    hub = 30,
}

---@class RoleCounts
---@field harvester integer
---@field miner integer
---@field hauler integer
---@field upgrader integer
---@field builder integer
---@field defender integer
---@field assault integer
---@field dismantler integer
---@field healer integer
---@field scout integer
---@field remoteHarvester integer
---@field remoteHauler integer
---@field remoteBuilder integer
---@field mineralHarvester integer
---@field hub integer
---@field reserver integer
---@field claimer integer
---@field pioneer integer
---@field total? integer

---@class Colony
---@field room Room
---@field rcl integer
---@field memory table<string, any>
---@field defense DefenseManager
---@field counts RoleCounts
local Colony = {}
Colony.__index = Colony

---@param store? Store
---@return integer
function Colony.getUsedEnergy(store)
    if not store then
        return 0
    end
    return store:getUsedCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@param store? Store
---@return integer
function Colony.getFreeEnergy(store)
    if not store then
        return 0
    end
    return store:getFreeCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@param body BodyPartType[]
---@return integer
function Colony.bodyCost(body)
    local total = 0
    for _, part in ipairs(body) do
        total = total + (screeps.COST[part] or 0)
    end
    return total
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildWorkerBody(budget)
    if budget < 200 then
        return nil
    end
    ---@type BodyPartType[]
    local body = { screeps.PART.WORK, screeps.PART.CARRY, screeps.PART.MOVE }
    local cost = 200
    while cost + 200 <= budget and #body + 3 <= 18 do
        table.insert(body, screeps.PART.WORK)
        table.insert(body, screeps.PART.CARRY)
        table.insert(body, screeps.PART.MOVE)
        cost = cost + 200
    end
    if cost + 100 <= budget and #body + 2 <= 18 then
        table.insert(body, screeps.PART.CARRY)
        table.insert(body, screeps.PART.MOVE)
    end
    return body
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildMinerBody(budget)
    if budget < 250 then
        return nil
    end
    -- WORK first (energy_plan sizes the miner count to it), then MOVE, then a CARRY
    -- for a source link and a second MOVE when they fit.
    local body = {}
    local work = energyPlan.minerWork(budget)
    for _ = 1, work do
        body[#body + 1] = screeps.PART.WORK
    end
    body[#body + 1] = screeps.PART.MOVE
    local cost = work * 100 + 50
    if cost + 50 <= budget then
        body[#body + 1] = screeps.PART.CARRY
        cost = cost + 50
    end
    if cost + 50 <= budget then
        body[#body + 1] = screeps.PART.MOVE
    end
    return body
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildHaulerBody(budget)
    if budget < 150 then
        return nil
    end
    ---@type BodyPartType[]
    local body = { screeps.PART.CARRY, screeps.PART.CARRY, screeps.PART.MOVE }
    local cost = 150
    while cost + 150 <= budget and #body + 3 <= 18 do
        table.insert(body, screeps.PART.CARRY)
        table.insert(body, screeps.PART.CARRY)
        table.insert(body, screeps.PART.MOVE)
        cost = cost + 150
    end
    if cost + 100 <= budget and #body + 2 <= 18 then
        table.insert(body, screeps.PART.CARRY)
        table.insert(body, screeps.PART.MOVE)
    end
    return body
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildScoutBody(budget)
    if budget < 50 then
        return nil
    end
    return { screeps.PART.MOVE }
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildRemoteHarvesterBody(budget)
    if budget < 400 then
        return nil
    end
    if budget >= 550 then
        return { screeps.PART.WORK, screeps.PART.WORK, screeps.PART.WORK, screeps.PART.CARRY, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE }
    end
    return { screeps.PART.WORK, screeps.PART.WORK, screeps.PART.CARRY, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE }
end

---@param budget integer
---@return BodyPartType[]|nil
function Colony.buildRemoteHaulerBody(budget)
    if budget < 200 then
        return nil
    end
    local pairsCount = math.max(2, math.min(5, math.min(budget, 500) // 100))
    ---@type BodyPartType[]
    local body = {}
    for _ = 1, pairsCount do
        table.insert(body, screeps.PART.CARRY)
    end
    for _ = 1, pairsCount do
        table.insert(body, screeps.PART.MOVE)
    end
    return body
end

---@param role string
---@return integer
function Colony.minRoleCost(role)
    if role == "miner" then
        return 250
    elseif role == "hauler" then
        return 150
    elseif role == "defender" then
        return 190
    elseif role == "assault" then
        return 320
    elseif role == "dismantler" then
        return 300
    elseif role == "healer" then
        return 300
    elseif role == "scout" then
        return 50
    elseif role == "remoteHarvester" then
        return 400
    elseif role == "remoteHauler" then
        return 200
    elseif role == "remoteBuilder" then
        return 300
    elseif role == "mineralHarvester" then
        return 400
    elseif role == "hub" then
        return 150
    elseif role == "reserver" or role == "claimer" then
        return 650
    elseif role == "pioneer" then
        return 300
    end
    return 200
end

---Build a controller claimer/reserver body (CLAIM + MOVE, up to 2 pairs for reserver).
---@param budget integer
---@param maxPairs integer
---@return BodyPartType[]|nil
function Colony.buildClaimBody(budget, maxPairs)
    if budget < 650 then
        return nil
    end
    local pairsCount = math.min(maxPairs, budget // 650)
    ---@type BodyPartType[]
    local body = {}
    for _ = 1, pairsCount do
        table.insert(body, screeps.PART.CLAIM)
        table.insert(body, screeps.PART.MOVE)
    end
    return body
end

---@param roomName string
---@return string[]
function Colony.getAdjacentRoomNames(roomName)
    ---@type string[]
    local result = {}
    if not roomName or not screeps.Game.map or not screeps.Game.map.describeExits then
        return result
    end
    local exits = screeps.Game.map.describeExits(roomName)
    if type(exits) ~= "table" then
        return result
    end
    for _, adjName in pairs(exits) do
        if type(adjName) == "string" and adjName ~= "" then
            table.insert(result, adjName)
        end
    end
    table.sort(result)
    return result
end

---Create a Colony controller for an owned Room.
---@param room Room
---@return Colony
function Colony.new(room)
    if not screeps.Memory.rooms then
        screeps.Memory.rooms = {}
    end
    if not screeps.Memory.rooms[room.name] then
        screeps.Memory.rooms[room.name] = room.memory or {}
    end
    local self = setmetatable({
        room = room,
        rcl = (room.controller and room.controller.level) or 0,
        memory = screeps.Memory.rooms[room.name],
        defense = DefenseManager.new(room),
        counts = {
            harvester = 0,
            miner = 0,
            hauler = 0,
            upgrader = 0,
            builder = 0,
            defender = 0,
            assault = 0,
            healer = 0,
            scout = 0,
            remoteHarvester = 0,
            remoteHauler = 0,
            total = 0,
        },
    }, Colony)
    return self
end

---@return RoleCounts
local function emptyCounts()
    return {
        harvester = 0,
        miner = 0,
        hauler = 0,
        upgrader = 0,
        builder = 0,
        defender = 0,
        assault = 0,
        dismantler = 0,
        healer = 0,
        scout = 0,
        remoteHarvester = 0,
        remoteHauler = 0,
        remoteBuilder = 0,
        mineralHarvester = 0,
        hub = 0,
        reserver = 0,
        claimer = 0,
        pioneer = 0,
        total = 0,
    }
end

-- Role counts for every home room, computed in one pass over Game.creeps per
-- tick rather than one pass per colony.
local countsTick, countsByHome = nil, {} ---@type integer|nil, table<string, RoleCounts>

local function countAllRoles()
    local now = screeps.Game.time
    if countsTick == now then
        return countsByHome
    end
    countsTick, countsByHome = now, {}
    for _, creep in pairs(screeps.Game.creeps) do
        local home = (creep.memory and creep.memory.room) or (creep.room and creep.room.name)
        if home then
            local counts = countsByHome[home]
            if not counts then
                counts = emptyCounts()
                countsByHome[home] = counts
            end
            counts.total = counts.total + 1
            local role = (creep.memory and creep.memory.role) or "harvester"
            local lead = PRESPAWN_TTL[role]
            local expiring = lead and (not creep.spawning) and creep.ticksToLive and creep.ticksToLive <= lead
            if counts[role] ~= nil and not expiring then
                counts[role] = counts[role] + 1
            end
        end
    end
    return countsByHome
end

---Count active (non-expiring) creeps belonging to this colony by role.
---@return RoleCounts
function Colony:countRoles()
    if screeps.Game.creeps then
        local counts = countAllRoles()[self.room.name] or emptyCounts()
        self.counts = counts
        return counts
    end

    local counts = emptyCounts()
    local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    for _, creep in ipairs(myCreeps) do
        counts.total = counts.total + 1
        local role = (creep.memory and creep.memory.role) or "harvester"
        if counts[role] ~= nil then
            counts[role] = counts[role] + 1
        end
    end
    self.counts = counts
    return counts
end

---@return string|nil
function Colony:findRoomNeedingScout()
    local adj = Colony.getAdjacentRoomNames(self.room.name)
    if #adj == 0 then
        return nil
    end
    local now = screeps.Game.time or 0
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local best = nil
    local oldestSeen = now + 1
    for _, rName in ipairs(adj) do
        local info = intelMap[rName]
        local seen = (info and info.lastSeen) or -9999
        local ttl = (info and (info.hostiles or 0) > 0) and HOSTILE_INTEL_TTL or SCOUT_INTEL_TTL
        if (not info) or (now - seen > ttl) then
            if seen < oldestSeen then
                oldestSeen = seen
                best = rName
            end
        end
    end
    if best then
        return best
    end

    -- Multi-hop (2-hop) intel refresh: check neighbors of known 1-hop rooms.
    local hop2Seen = { [self.room.name] = true } ---@type table<string, boolean>
    for _, rName in ipairs(adj) do
        hop2Seen[rName] = true
    end
    local hop2 = {} ---@type string[]
    for _, rName in ipairs(adj) do
        local info = intelMap[rName]
        if info and type(info.exits) == "table" then
            for _, nextName in pairs(info.exits) do
                if type(nextName) == "string" and nextName ~= "" and not hop2Seen[nextName] then
                    hop2Seen[nextName] = true
                    table.insert(hop2, nextName)
                end
            end
        end
    end
    table.sort(hop2)
    for _, rName in ipairs(hop2) do
        local info = intelMap[rName]
        local seen = (info and info.lastSeen) or -9999
        local ttl = (info and (info.hostiles or 0) > 0) and HOSTILE_INTEL_TTL or SCOUT_INTEL_TTL
        if (not info) or (now - seen > ttl) then
            if seen < oldestSeen then
                oldestSeen = seen
                best = rName
            end
        end
    end
    return best
end

---Select up to 1 adjacent unowned, safe room with sources for remote mining.
---A colony takes on its first remote only when CPU leaves room for it; one
---that already mines a remote may keep it, or move to a better one.
---@return string|nil
function Colony:updateRemoteRoom()
    local adj = Colony.getAdjacentRoomNames(self.room.name)
    if #adj == 0 then
        self.memory.remoteRoom = nil
        return nil
    end
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local chosen = nil
    local bestSources = 0
    for _, rName in ipairs(adj) do
        local info = intelMap[rName]
        if info and (info.owner == nil or info.owner == "") and (info.hostiles or 0) == 0 and (info.sources or 0) > 0 then
            if info.sources > bestSources then
                bestSources = info.sources
                chosen = rName
            end
        end
    end
    if chosen and not (self.memory.remoteEstablished or self.memory.remoteRoom) then
        if not CpuBudget.canGrowNow() then
            chosen = nil
        end
    end
    self.memory.remoteRoom = chosen
    if chosen then
        self.memory.remoteEstablished = true
    end
    return chosen
end

---Select an adjacent unowned, safe 2-source room for GCL expansion when GCL
---permits and CPU leaves room for it. A target already chosen is kept.
---@return string|nil
function Colony:updateExpandRoom()
    local gclLevel = (screeps.Game.gcl and screeps.Game.gcl.level) or 1
    local ownedCount = 0
    if screeps.Game.rooms then
        for _, r in pairs(screeps.Game.rooms) do
            if r.controller and r.controller.my then
                ownedCount = ownedCount + 1
            end
        end
    end
    -- Keep existing expansion target while it's newly claimed and still building its first Spawn.
    local cur = self.memory.expandRoom
    if cur and screeps.Game.rooms and screeps.Game.rooms[cur] then
        local expRoom = screeps.Game.rooms[cur]
        if expRoom.controller and expRoom.controller.my then
            local sp = expRoom:find(screeps.FIND.MY_SPAWNS) or {}
            if #sp > 0 then
                self.memory.expandRoom = nil
                return nil
            end
            return cur
        end
    end
    if ownedCount >= gclLevel or not (cur or CpuBudget.canGrowNow()) then
        self.memory.expandRoom = nil
        return nil
    end
    local adj = Colony.getAdjacentRoomNames(self.room.name)
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local best = nil
    local bestSources = 0
    for _, rName in ipairs(adj) do
        local info = intelMap[rName]
        if info and (info.owner == nil or info.owner == "") and (info.hostiles or 0) == 0 and (info.sources or 0) >= 2 then
            if info.sources > bestSources then
                bestSources = info.sources
                best = rName
            end
        end
    end
    self.memory.expandRoom = best
    return best
end

---Identify an adjacent hostile-owned room for coordinated counter-assault waves.
---@return string|nil
function Colony:updateAttackTarget()
    local myOwner = (self.room.controller and self.room.controller.owner and self.room.controller.owner.username) or nil
    local adj = Colony.getAdjacentRoomNames(self.room.name)
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local enemyRoom = nil
    for _, rName in ipairs(adj) do
        local info = intelMap[rName]
        -- A room left with only its controller is no target: waves would stand in it with
        -- nothing to hit until the controller downgrades, thousands of ticks later.
        local worthIt = info and (info.structures == nil or info.structures > 0 or (info.hostiles or 0) > 0)
        if info and info.owner and info.owner ~= "" and info.owner ~= myOwner and worthIt then
            enemyRoom = rName
            break
        end
    end
    self.memory.attackTarget = enemyRoom
    return enemyRoom
end

---@param sources Source[]
---@return integer
function Colony:countSourceContainers(sources)
    local structs = structuresOf(self.room, screeps.STRUCTURE.CONTAINER)
    local ready = 0
    for _, src in ipairs(sources) do
        if src.pos then
            for _, s in ipairs(structs) do
                if s.structureType == screeps.STRUCTURE.CONTAINER and s.pos and src.pos:getRangeTo(s) <= 1 then
                    ready = ready + 1
                    break
                end
            end
        end
    end
    return ready
end

---Compute desired role targets for this colony.
---@param energyCap integer
---@return RoleCounts targets
---@return string|nil scoutTarget
function Colony:computeTargetRoster(energyCap)
    local room = self.room
    local rcl = self.rcl
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    local sites = scanRoom(room, screeps.FIND.CONSTRUCTION_SITES) ---@type ConstructionSite[]
    local damaged = structuresOf.damaged(room)
    local dropped = scanRoom(room, screeps.FIND.DROPPED_RESOURCES) ---@type Resource[]

    local seats = {}
    for i, src in ipairs(sources) do
        seats[i] = sourceSeats(room, src)
    end
    local srcContainers = self:countSourceContainers(sources)
    local supply = energyPlan.staff(seats, srcContainers, energyCap, rcl >= 2 or #dropped > 0)
    self.memory.energyPlan = nil -- retired cached plan from older saves

    local hasDamaged = false
    for _, s in ipairs(damaged) do
        if s.hits < s.hitsMax * 0.8 then
            hasDamaged = true
            break
        end
    end

    ---@type RoleCounts
    local targets = {
        harvester = supply.harvester,
        miner = supply.miner,
        hauler = supply.hauler,
        upgrader = 1,
        builder = 0,
        defender = self.defense:desiredDefenders(),
        assault = 0,
        dismantler = 0,
        healer = 0,
        scout = 0,
        remoteHarvester = 0,
        remoteHauler = 0,
        remoteBuilder = 0,
        mineralHarvester = 0,
        hub = 0,
        reserver = 0,
        claimer = 0,
        pioneer = 0,
    }

    if rcl >= 2 then
        targets.upgrader = 2
        -- Spawn energy full and nothing to spawn: the income outruns two upgraders, so
        -- add one more each time it happens, up to the cap. Below it, the extras age out.
        local idle = type(self.memory.nextSpawn) == "string" and self.memory.nextSpawn:sub(1, 4) == "idle"
        if idle and (room.energyAvailable or 0) >= energyCap and rcl < 8 then
            targets.upgrader = math.min(MAX_SURPLUS_UPGRADERS, math.max(2, self.counts.upgrader + 1))
        end
    end

    if #sites >= 5 then
        targets.builder = 2
    elseif #sites > 0 or hasDamaged or rcl >= 2 then
        targets.builder = 1
    end

    -- A standing guard is wasted while safe mode keeps hostiles from attacking. Spawn it
    -- once safe mode has less than a creep's life to run.
    local safeLeft = (room.controller and room.controller.safeMode) or 0
    if targets.defender == 0 and rcl >= 2 and safeLeft < SAFE_MODE_GUARD_LEAD then
        if energyCap >= 500 then
            targets.defender = 2
        elseif energyCap >= 400 then
            targets.defender = 1
        end
    end

    local scoutTarget = nil
    if rcl >= 2 and (self.counts.harvester + self.counts.miner) >= 1 and self.counts.hauler >= 1 then
        scoutTarget = self:findRoomNeedingScout()
        if scoutTarget then
            targets.scout = 1
        end
    end

    if rcl >= 2 and energyCap >= 450 and self.defense.threatLevel == 0 and self.memory.remoteRoom then
        local rIntel = screeps.Memory and screeps.Memory.roomIntel and screeps.Memory.roomIntel[self.memory.remoteRoom]
        local remoteSources = (rIntel and rIntel.sources) or 1
        targets.remoteHarvester = (energyCap >= 550 and remoteSources >= 2) and 2 or 1
        targets.remoteHauler = (targets.remoteHarvester >= 2) and 2 or 1
        if rcl >= 3 and energyCap >= 550 then
            targets.remoteBuilder = 1
        end
        if rcl >= 3 and energyCap >= 650 then
            local remVis = screeps.Game.rooms and screeps.Game.rooms[self.memory.remoteRoom]
            local remRes = remVis and remVis.controller and remVis.controller.reservation
            if not remRes or (remRes.ticksToEnd or 0) < 2500 then
                targets.reserver = 1
            end
        end
    end

    -- GCL room expansion: claim a safe 2-source room and send pioneers to build its Spawn1.
    local expandRoom = self:updateExpandRoom()
    if rcl >= 3 and energyCap >= 650 and self.defense.threatLevel == 0 and expandRoom then
        local expVis = screeps.Game.rooms and screeps.Game.rooms[expandRoom]
        if expVis and expVis.controller and expVis.controller.my then
            targets.pioneer = 2
        else
            targets.claimer = 1
        end
    end

    -- Mineral harvesting at RCL 6+ when an Extractor and Storage are built and mineral is active.
    if rcl >= 6 and energyCap >= 800 and self.defense.threatLevel == 0 then
        local hasExtractor = #structuresOf(room, screeps.STRUCTURE.EXTRACTOR) > 0
        local hasStorage = #structuresOf(room, screeps.STRUCTURE.STORAGE) > 0
        if hasExtractor and hasStorage then
            local minerals = scanRoom(room, screeps.FIND.MINERALS) ---@type Mineral[]
            if minerals[1] and (minerals[1].mineralAmount or 0) > 0 then
                targets.mineralHarvester = 1
            end
        end
    end

    -- A hub creep once the storage and terminal both stand.
    if room.storage and room.terminal and room.terminal.my then
        targets.hub = 1
    end

    self:updateAttackTarget()
    if rcl >= 3 and energyCap >= 550 and self.defense.threatLevel == 0 and self.memory.attackTarget then
        targets.assault = 2
        targets.dismantler = (energyCap >= 1000) and 2 or 1
        targets.healer = (energyCap >= 800) and 2 or 1
    end

    return targets, scoutTarget
end

-- Every role a roster names, for rosterStale.
local ROSTER_ROLES <const> = {}
for role in pairs(emptyCounts()) do
    if role ~= "total" then ROSTER_ROLES[#ROSTER_ROLES + 1] = role end
end

---Whether roster, kept in Memory between refreshes, lacks a role: one saved before the role
---was added, as by a world restored from an older save, until the next refresh.
---@param roster table|nil
---@return boolean
local function rosterStale(roster)
    if not roster then return true end
    for _, role in ipairs(ROSTER_ROLES) do
        if roster[role] == nil then return true end
    end
    return false
end

---Manage creep spawning for this colony with bootstrap, defense, economy, remote, and assault priorities.
function Colony:manageSpawning()
    local room = self.room
    local rmem = self.memory
    local energyAvail = room.energyAvailable or 0
    local energyCap = math.max(energyAvail, room.energyCapacityAvailable or energyAvail)
    local urgent = rosterStale(rmem.desiredRoles) or rmem.rosterLevel ~= self.rcl
        or rmem.rosterCapacity ~= energyCap or rmem.rosterThreat ~= self.defense.threatLevel
    runProcess(rmem, room.name, "roster", 10, urgent, screeps.Game, function()
        self:updateRemoteRoom()
        rmem.desiredRoles, rmem.scoutTarget = self:computeTargetRoster(energyCap)
        rmem.rosterLevel, rmem.rosterCapacity, rmem.rosterThreat = self.rcl, energyCap, self.defense.threatLevel
    end)
    local targets, scoutTarget = rmem.desiredRoles, rmem.scoutTarget

    -- The goal's progress for the viewer's bot card: energy saved toward the
    -- next body, or ticks of the body spawning. Cleared for goals without one.
    rmem.nextSpawnHave, rmem.nextSpawnNeed = nil, nil
    local spawn = RoomPlanner.getPrimarySpawn(room)
    if not spawn then
        rmem.nextSpawn = "no spawn"
        return
    end
    if spawn.spawning then
        local sname = (type(spawn.spawning) == "table" and spawn.spawning.name) or nil
        rmem.nextSpawn = sname and ("spawning " .. tostring(sname)) or "spawning"
        local need = type(spawn.spawning) == "table" and spawn.spawning.needTime
        if need and need > 0 then
            rmem.nextSpawnHave, rmem.nextSpawnNeed = need - (spawn.spawning.remainingTime or 0), need
        end
        return
    end

    local counts = self.counts
    local roleToSpawn = nil
    local budget = energyCap
    local aidRoom = nil ---@type string|nil

    if (counts.harvester + counts.miner) == 0 then
        roleToSpawn = "harvester"
        budget = energyAvail
    elseif counts.miner > 0 and counts.hauler == 0 then
        roleToSpawn = "hauler"
        budget = energyAvail
    elseif self.defense.threatLevel > 0 and counts.defender < targets.defender then
        roleToSpawn = "defender"
        if counts.defender == 0 then
            if energyAvail >= 320 then
                budget = energyAvail
            else
                budget = math.min(energyCap, 320)
            end
        end
    elseif self.defense.threatLevel == 0 and self:aidRoom() then
        -- A neighbouring colony of ours has hostiles it cannot kill: send it a defender.
        roleToSpawn = "defender"
        aidRoom = self:aidRoom()
    elseif counts.miner < targets.miner then
        roleToSpawn = "miner"
    elseif counts.harvester < targets.harvester then
        roleToSpawn = "harvester"
    elseif counts.hauler < targets.hauler then
        roleToSpawn = "hauler"
    elseif counts.upgrader < targets.upgrader then
        roleToSpawn = "upgrader"
    elseif counts.builder < targets.builder then
        roleToSpawn = "builder"
    elseif counts.hub < targets.hub then
        roleToSpawn = "hub"
    elseif counts.mineralHarvester < targets.mineralHarvester then
        -- Ahead of remotes and expansion: one creep, and the only source of what the terminal sells.
        roleToSpawn = "mineralHarvester"
    elseif counts.defender < targets.defender then
        roleToSpawn = "defender"
    elseif counts.scout < targets.scout then
        roleToSpawn = "scout"
    elseif counts.remoteHarvester < targets.remoteHarvester then
        roleToSpawn = "remoteHarvester"
    elseif counts.remoteHauler < targets.remoteHauler then
        roleToSpawn = "remoteHauler"
    elseif counts.remoteBuilder < targets.remoteBuilder then
        roleToSpawn = "remoteBuilder"
    elseif counts.reserver < targets.reserver then
        roleToSpawn = "reserver"
    elseif counts.claimer < targets.claimer then
        roleToSpawn = "claimer"
    elseif counts.pioneer < targets.pioneer then
        roleToSpawn = "pioneer"
    elseif counts.healer < targets.healer then
        roleToSpawn = "healer"
    elseif counts.dismantler < targets.dismantler then
        roleToSpawn = "dismantler"
    elseif counts.assault < targets.assault then
        roleToSpawn = "assault"
    end

    if not roleToSpawn then
        rmem.nextSpawn = "idle (economy full)"
        return
    end

    ---@type BodyPartType[]|nil
    local body
    if roleToSpawn == "miner" then
        body = Colony.buildMinerBody(budget)
    elseif roleToSpawn == "hauler" then
        body = Colony.buildHaulerBody(budget)
    elseif roleToSpawn == "defender" then
        body = DefenseManager.buildDefenderBody(budget)
    elseif roleToSpawn == "assault" then
        body = DefenseManager.buildAssaultBody(budget)
    elseif roleToSpawn == "dismantler" then
        body = DefenseManager.buildDismantlerBody(budget)
    elseif roleToSpawn == "healer" then
        body = DefenseManager.buildHealerBody(budget)
    elseif roleToSpawn == "scout" then
        body = Colony.buildScoutBody(budget)
    elseif roleToSpawn == "remoteHarvester" then
        body = Colony.buildRemoteHarvesterBody(budget)
    elseif roleToSpawn == "remoteHauler" then
        body = Colony.buildRemoteHaulerBody(budget)
    elseif roleToSpawn == "reserver" then
        body = Colony.buildClaimBody(budget, 2)
    elseif roleToSpawn == "claimer" then
        body = Colony.buildClaimBody(budget, 1)
    elseif roleToSpawn == "hub" then
        body = Hub.body(budget)
    elseif roleToSpawn == "mineralHarvester" or roleToSpawn == "pioneer" then
        body = Colony.buildWorkerBody(budget)
    else
        body = Colony.buildWorkerBody(budget)
    end

    if not body then
        rmem.nextSpawn = "saving for " .. roleToSpawn
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, Colony.minRoleCost(roleToSpawn)
        return
    end

    local cost = Colony.bodyCost(body)
    if energyAvail < cost then
        rmem.nextSpawn = "saving for " .. roleToSpawn
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, cost
        return
    end

    local creepMem = {
        role = roleToSpawn,
        room = room.name,
        working = false,
    }
    if aidRoom then
        -- Its home is the room it defends, so it goes there and counts as that room's.
        creepMem.room, creepMem.aidFrom = aidRoom, room.name
    elseif roleToSpawn == "scout" and scoutTarget then
        creepMem.targetRoom = scoutTarget
    elseif (roleToSpawn == "remoteHarvester" or roleToSpawn == "remoteHauler" or roleToSpawn == "remoteBuilder" or roleToSpawn == "reserver") and rmem.remoteRoom then
        creepMem.targetRoom = rmem.remoteRoom
    elseif (roleToSpawn == "claimer" or roleToSpawn == "pioneer") and rmem.expandRoom then
        creepMem.targetRoom = rmem.expandRoom
    elseif (roleToSpawn == "assault" or roleToSpawn == "dismantler" or roleToSpawn == "healer") and rmem.attackTarget then
        creepMem.targetRoom = rmem.attackTarget
    end

    creepMem.boost = Labs.pickBoost(room, roleToSpawn, body)
    local name = roleToSpawn .. "_" .. tostring(screeps.Game.time or 0)
    local res = spawn:spawnCreep(body, name, { memory = creepMem })
    rmem.nextSpawn = (res == screeps.OK) and ("spawning " .. roleToSpawn) or ("waiting to spawn " .. roleToSpawn)
end

---Execute automated link energy transfers (source links -> controller link / hub link).
function Colony:runLinks()
    local room = self.room
    local myStructs = scanRoom(room, screeps.FIND.MY_STRUCTURES) ---@type Structure[]
    if not myStructs or #myStructs == 0 then
        return
    end

    ---@type StructureLink[]
    local links = {}
    ---@type StructureStorage|nil
    local storage = nil
    for _, s in ipairs(myStructs) do
        if s.structureType == screeps.STRUCTURE.LINK then
            table.insert(links, s --[[@as StructureLink]])
        elseif s.structureType == screeps.STRUCTURE.STORAGE then
            storage = s --[[@as StructureStorage]]
        end
    end
    if #links < 2 then
        return
    end

    local ctrl = room.controller
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    ---@type StructureLink|nil
    local ctrlLink = nil
    ---@type StructureLink|nil
    local hubLink = nil
    ---@type StructureLink[]
    local sourceLinks = {}

    for _, link in ipairs(links) do
        local isSourceLink = false
        for _, src in ipairs(sources) do
            if src.pos and link.pos and src.pos:getRangeTo(link) <= 3 then
                isSourceLink = true
                break
            end
        end
        if ctrl and ctrl.pos and link.pos and ctrl.pos:getRangeTo(link) <= 3 then
            ctrlLink = link
        elseif isSourceLink then
            table.insert(sourceLinks, link)
        elseif storage and storage.pos and link.pos and storage.pos:getRangeTo(link) <= 3 then
            hubLink = link
        elseif not hubLink then
            hubLink = link
        end
    end

    ---@param sender? StructureLink
    ---@param receiver? StructureLink
    ---@return boolean
    local function tryTransfer(sender, receiver)
        if not sender or not receiver or sender.id == receiver.id or not sender.transferEnergy then
            return false
        end
        if (sender.cooldown or 0) > 0 then
            return false
        end
        if Colony.getUsedEnergy(sender.store) < 400 or Colony.getFreeEnergy(receiver.store) < 200 then
            return false
        end
        if sender:transferEnergy(receiver) == screeps.OK then
            return true
        end
        return false
    end

    for _, sLink in ipairs(sourceLinks) do
        if not tryTransfer(sLink, ctrlLink) then
            tryTransfer(sLink, hubLink)
        end
    end
    if hubLink and ctrlLink then
        tryTransfer(hubLink, ctrlLink)
    end
end



local AID_RECENT <const> = 20 -- ticks since a neighbour last saw its hostiles for it to still need aid
local AID_MAX <const> = 3     -- defenders a colony sends one neighbour at a time

---An adjacent colony of ours whose hostiles out-heal every defender it can build, when this
---colony's defenders (of its larger energy capacity) would out-damage them and it has sent
---too few yet; nil when none needs help.
---@return string|nil
function Colony:aidRoom()
    local now = screeps.Game.time or 0
    local mine = self.room.energyCapacityAvailable or 300
    local dmg = DefenseManager.bodyDamage(DefenseManager.buildDefenderBody(mine))
    if dmg <= 0 then
        return nil
    end
    for _, rName in ipairs(Colony.getAdjacentRoomNames(self.room.name)) do
        local r = screeps.Game.rooms and screeps.Game.rooms[rName]
        local threat = screeps.Memory.rooms and screeps.Memory.rooms[rName] and screeps.Memory.rooms[rName].threat
        if r and r.controller and r.controller.my and threat and threat.outmatched
            and now - (threat.lastSeen or 0) <= AID_RECENT and mine > (r.energyCapacityAvailable or 300) then
            local sent = 0
            for _, c in pairs(screeps.Game.creeps) do
                if c.memory and c.memory.aidFrom and c.memory.room == rName then
                    sent = sent + 1
                end
            end
            if sent < AID_MAX and sent * dmg <= (threat.heal or 0) then
                return rName
            end
        end
    end
    return nil
end

---Run one full tick for this owned colony.
function Colony:run()
    self:countRoles()
    self.defense:assessThreat()
    self.defense:checkSafeMode(self.counts.defender)
    self.defense:runTowers()
    self:runLinks()
    self:manageSpawning()
    self:runLabs()
    self:trade()
    self:reportDecisions()
end

---Keep the colony's reactions going (labs.lua); trade.lua keeps every base mineral in stock.
function Colony:runLabs()
    if self.room.controller and self.room.controller.level >= 6 then
        Labs.run(self.room, self.memory)
    end
end

---Deal on the market through the room's terminal, every few ticks.
function Colony:trade()
    local room = self.room
    if not (room.terminal and room.terminal.my) then
        return
    end
    runProcess(self.memory, room.name, "trade", 5, false, screeps.Game, function()
        Trade.run(room)
    end)
end

---Log the colony's standing decisions when they change.
function Colony:reportDecisions()
    local name, mem, memory = self.room.name, self.memory, screeps.Memory
    local d = self.defense
    Hive.noticeThreat(memory, name, (d.threatLevel or 0) >= 2, #(d.hostiles or {}), d.enemyStrength or 0)
    Hive.notice(memory, 'remote:' .. name, mem.remoteRoom,
        mem.remoteRoom and string.format('%s: remote mining %s', name, mem.remoteRoom))
    Hive.notice(memory, 'expand:' .. name, mem.expandRoom,
        mem.expandRoom and string.format('%s: expanding to %s', name, mem.expandRoom))
    Hive.notice(memory, 'attack:' .. name, mem.attackTarget,
        mem.attackTarget and string.format('%s: raiding %s', name, mem.attackTarget) or (name .. ': raid called off'))
end

function Colony:plan()
    RoomPlanner.planRoom(self.room, self.rcl)
    return not self.memory.layoutDraft
end

return Colony
