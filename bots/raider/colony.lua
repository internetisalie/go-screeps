-- colony.lua: Object-oriented RaiderColony manager for an owned Raider room.
-- Coordinates home defense, economy, scouting, synchronized raid wave spawning, and planning.

local screeps <const> = require("screeps")

local EconomyAgent <const> = require("economy")
local RaiderPlanner <const> = require("planner")
local CombatAgent <const> = require("combat")
local Hive <const> = require("hive")

local PLANNER_INTERVAL <const> = 20

---@class RaiderRoleCounts
---@field harvester integer
---@field hauler integer
---@field upgrader integer
---@field builder integer
---@field defender integer
---@field scout integer
---@field brawler integer
---@field skirmisher integer
---@field medic integer
---@field total integer

---@class RaiderColony
---@field room Room
---@field rcl integer
---@field memory table<string, any>
---@field roomCounts RaiderRoleCounts
---@field globalCounts RaiderRoleCounts
---@field threatLevel integer
---@field hostiles Creep[]
local RaiderColony = {}
RaiderColony.__index = RaiderColony

---Create a zero-initialized RaiderRoleCounts table.
---@return RaiderRoleCounts
function RaiderColony.makeRoleCounter()
    return {
        harvester = 0,
        hauler = 0,
        upgrader = 0,
        builder = 0,
        defender = 0,
        scout = 0,
        brawler = 0,
        skirmisher = 0,
        medic = 0,
        total = 0,
    }
end

---Compute total energy cost of a creep body array.
---@param body BodyPartType[]
---@return integer
function RaiderColony.bodyCost(body)
    local total = 0
    for _, part in ipairs(body) do
        total = total + (screeps.COST[part] or 0)
    end
    return total
end

---Return minimum energy threshold required to spawn a given role.
---@param role string
---@return integer
function RaiderColony.minRoleCost(role)
    if role == "scout" then
        return 50
    elseif role == "hauler" then
        return 150
    elseif role == "defender" then
        return 190
    elseif role == "brawler" then
        return 260
    elseif role == "skirmisher" then
        return 250
    elseif role == "medic" then
        return 300
    end
    return 200
end

---Count all owned creeps globally by role.
---@return RaiderRoleCounts
function RaiderColony.countGlobalRoles()
    local counts = RaiderColony.makeRoleCounter()
    if not screeps.Game.creeps then
        return counts
    end
    for _, creep in pairs(screeps.Game.creeps) do
        counts.total = counts.total + 1
        local role = (creep.memory and creep.memory.role) or "harvester"
        if counts[role] ~= nil then
            counts[role] = counts[role] + 1
        end
    end
    return counts
end

---Construct a RaiderColony manager bound to an owned Room.
---@param room Room
---@param globalCounts RaiderRoleCounts
---@return RaiderColony
function RaiderColony.new(room, globalCounts)
    if not screeps.Memory.rooms then
        screeps.Memory.rooms = {}
    end
    if not screeps.Memory.rooms[room.name] then
        screeps.Memory.rooms[room.name] = room.memory or {}
    end
    return setmetatable({
        room = room,
        rcl = (room.controller and room.controller.level) or 0,
        memory = screeps.Memory.rooms[room.name],
        roomCounts = RaiderColony.makeRoleCounter(),
        globalCounts = globalCounts,
        threatLevel = 0,
        hostiles = {},
    }, RaiderColony)
end

---@return RaiderRoleCounts
function RaiderColony:countRoomRoles()
    local counts = RaiderColony.makeRoleCounter()
    -- Game.creeps, not FIND_MY_CREEPS: finds leave out creeps still spawning.
    local roomName = self.room.name
    for _, creep in pairs(screeps.Game.creeps or {}) do
        if creep.room and creep.room.name == roomName then
            counts.total = counts.total + 1
            local role = (creep.memory and creep.memory.role) or "harvester"
            if counts[role] ~= nil then
                counts[role] = counts[role] + 1
            end
        end
    end
    self.roomCounts = counts
    return counts
end

-- Wave members a colony spawned, wherever they are now. A wave gathers and
-- launches from its own colony (CombatAgent:handleRaidTransit), so each colony
-- fills its own wave: counting the whole bot's raiders let a colony spawn the
-- one member another colony lacked, which then waited at its own rally point
-- for a wave that never formed.
---@return RaiderRoleCounts
function RaiderColony:countWaveMembers()
    local counts = RaiderColony.makeRoleCounter()
    local roomName = self.room.name
    for _, creep in pairs(screeps.Game.creeps or {}) do
        local mem = creep.memory
        local role = mem and mem.role
        if (role == "brawler" or role == "skirmisher" or role == "medic") and mem.homeRoom == roomName then
            counts[role] = counts[role] + 1
            counts.total = counts.total + 1
        end
    end
    return counts
end

---@return boolean
function RaiderColony:needsScout()
    if self.globalCounts.scout > 0 then
        return false
    end
    local adj = CombatAgent.getAdjacentRooms(self.room)
    if #adj == 0 then
        return false
    end
    if not screeps.Memory.raidTarget then
        return true
    end
    local info = screeps.Memory.scoutedRooms and screeps.Memory.scoutedRooms[screeps.Memory.raidTarget]
    if not info or ((screeps.Game.time or 0) - (info.lastSeen or 0)) > 250 then
        return true
    end
    return false
end

---Manage spawning for economy, home defense, scouting, and synchronized raid waves.
function RaiderColony:manageSpawning()
    local room = self.room
    local rmem = self.memory
    local roomCounts = self.roomCounts
    local wave = self:countWaveMembers()
    local rcl = self.rcl

    local energyAvail = room.energyAvailable or 0
    local energyCap = math.max(energyAvail, room.energyCapacityAvailable or energyAvail)

    local sources = room:find(screeps.FIND.SOURCES) or {} ---@type Source[]
    local sites = room:find(screeps.FIND.MY_CONSTRUCTION_SITES) or room:find(screeps.FIND.CONSTRUCTION_SITES) or {} ---@type ConstructionSite[]
    local sourceCount = math.max(1, #sources)

    local wantHarvesters = math.max(2, math.min(3, sourceCount))
    local wantHaulers = (rcl >= 2 or sourceCount >= 2) and 2 or 1
    local wantUpgraders = (rcl >= 2) and 2 or 1
    local wantBuilders = (#sites >= 4) and 2 or ((#sites > 0 or rcl >= 2) and 1 or 0)
    local wantDefenders = (self.threatLevel > 0) and math.min(3, math.max(1, math.ceil(#self.hostiles / 2))) or 0
    local wantScout = self:needsScout() and 1 or 0

    local ecoHealthy = (roomCounts.harvester >= 2 and energyCap >= 300)
    -- Count transitions below the established workforce, excluding bootstrap.
    if rmem.harvestersReady and roomCounts.harvester < wantHarvesters then
        rmem.harvesterShortfalls = (rmem.harvesterShortfalls or 0) + 1
    end
    rmem.harvestersReady = roomCounts.harvester >= wantHarvesters
    local wantBrawlers, wantSkirmishers, wantMedics = 0, 0, 0
    local op, reserve = nil, 0
    if ecoHealthy and self.threatLevel == 0 and screeps.Memory.raidTarget then
        if not screeps.Memory.legacyRaid then
            local Raid = require("raid")
            reserve = Raid.reserve(room, roomCounts, wantHarvesters, energyCap, RaiderColony.bodyCost, EconomyAgent.buildHarvesterBody)
            op = Raid.choose(rmem, screeps.Memory.raidTarget, energyCap, reserve)
            if op then wantBrawlers, wantSkirmishers, wantMedics = op.brawler, op.skirmisher, op.medic end
        else
            wantBrawlers = (energyCap >= 800) and 3 or 2
            wantSkirmishers = (energyCap >= 550) and 2 or 1
            if energyCap >= 800 then
                wantMedics = 2
            elseif energyCap >= 550 then
                wantMedics = 1
            end
        end
    end

    rmem.raidPlanActive = op ~= nil
    rmem.desiredRoles = {
        harvester = wantHarvesters,
        hauler = wantHaulers,
        upgrader = wantUpgraders,
        builder = wantBuilders,
        defender = wantDefenders,
        scout = wantScout,
        brawler = wantBrawlers,
        skirmisher = wantSkirmishers,
        medic = wantMedics,
    }

    -- The goal's progress for the viewer's bot card: energy saved toward the
    -- next body, or ticks of the body spawning. Cleared for goals without one.
    rmem.nextSpawnHave, rmem.nextSpawnNeed = nil, nil
    local spawn = RaiderPlanner.getPrimarySpawn(room)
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

    local roleToSpawn = nil
    local budget = energyCap

    if roomCounts.harvester == 0 then
        roleToSpawn = "harvester"
        budget = energyAvail
    elseif roomCounts.defender < wantDefenders then
        roleToSpawn = "defender"
        if roomCounts.defender == 0 and energyAvail >= 190 then
            budget = math.min(energyAvail, 550)
        end
    elseif roomCounts.harvester < wantHarvesters or reserve > 0 then
        roleToSpawn = "harvester"
        if reserve > 0 then budget = math.min(energyCap, 300) end
        if roomCounts.harvester < 2 and roomCounts.hauler == 0 then
            budget = math.min(energyAvail, 250)
        end
    elseif roomCounts.hauler < wantHaulers then
        roleToSpawn = "hauler"
        if roomCounts.hauler == 0 and energyAvail >= 150 then
            budget = math.min(energyAvail, 300)
        end
    elseif roomCounts.upgrader < wantUpgraders then
        roleToSpawn = "upgrader"
    elseif roomCounts.builder < wantBuilders then
        roleToSpawn = "builder"
    elseif wantScout > 0 then
        roleToSpawn = "scout"
        budget = 50
    elseif wave.brawler < wantBrawlers and wave.brawler <= wave.skirmisher then
        roleToSpawn = "brawler"
    elseif wave.skirmisher < wantSkirmishers then
        roleToSpawn = "skirmisher"
    elseif wave.medic < wantMedics then
        roleToSpawn = "medic"
    elseif wave.brawler < wantBrawlers then
        roleToSpawn = "brawler"
    end

    if not roleToSpawn then
        rmem.nextSpawn = "idle (economy full)"
        return
    end

    ---@type BodyPartType[]|nil
    if op and (roleToSpawn == 'brawler' or roleToSpawn == 'skirmisher' or roleToSpawn == 'medic') then
        local bodyBudget = op.budgets[roleToSpawn]
        budget = math.min(bodyBudget, energyAvail - reserve)
    end
    local body = nil
    if roleToSpawn == "harvester" then
        body = EconomyAgent.buildHarvesterBody(budget, roomCounts.hauler > 0)
    elseif roleToSpawn == "hauler" then
        body = EconomyAgent.buildHaulerBody(budget)
    elseif roleToSpawn == "upgrader" or roleToSpawn == "builder" then
        body = EconomyAgent.buildWorkerBody(budget)
    elseif roleToSpawn == "defender" then
        body = CombatAgent.buildDefenderBody(budget)
    elseif roleToSpawn == "scout" then
        body = { screeps.PART.MOVE }
    elseif roleToSpawn == "brawler" then
        body = CombatAgent.buildBrawlerBody(budget)
    elseif roleToSpawn == "skirmisher" then
        body = CombatAgent.buildSkirmisherBody(budget)
    elseif roleToSpawn == "medic" then
        body = CombatAgent.buildMedicBody(budget)
    end

    if not body then
        rmem.nextSpawn = "saving for " .. roleToSpawn
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, RaiderColony.minRoleCost(roleToSpawn)
        return
    end

    local cost = RaiderColony.bodyCost(body)
    if op and op[roleToSpawn] and cost > energyAvail - reserve then
        rmem.nextSpawn = 'reserving for harvester'
        return
    end
    if energyAvail < cost then
        rmem.nextSpawn = "saving for " .. roleToSpawn
        rmem.nextSpawnHave, rmem.nextSpawnNeed = energyAvail, cost
        return
    end

    local name = "R_" .. roleToSpawn .. "_" .. tostring(screeps.Game.time or 0)
    local res = spawn:spawnCreep(body, name, {
        memory = {
            role = roleToSpawn,
            homeRoom = room.name,
            working = false,
            delivering = false,
            state = "rally",
            rallyWait = 0,
        },
    })
    rmem.nextSpawn = (res == screeps.OK) and ("spawning " .. roleToSpawn) or ("waiting to spawn " .. roleToSpawn)
end


---Run one full tick for this owned Raider colony.
function RaiderColony:run()
    self:countRoomRoles()
    self.threatLevel, self.hostiles = CombatAgent.assessThreat(self.room)
    CombatAgent.runTowers(self.room, self.hostiles)
    self:manageSpawning()
    -- threatLevel scores one per hostile plus its combat parts: above the
    -- hostile count means someone is armed.
    local hostiles = #(self.hostiles or {})
    Hive.noticeThreat(screeps.Memory, self.room.name, self.threatLevel > hostiles, hostiles, self.threatLevel)

end

function RaiderColony:plan()
    RaiderPlanner.planRoom(self.room,self.rcl)
    return not self.memory.layoutDraft
end

return RaiderColony
