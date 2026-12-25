-- haulers.lua: the roles that carry energy: hauler, within the colony's room, and remoteHauler,
-- home from the room it mines remotely.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local scanRoom <const> = require("room_scan")
local Claims <const> = require("claims")

---@class CreepAgent
local CreepAgent = require("agent")

-- A storage holding this much energy refills spawns and extensions before the source containers.
local STOCKED_STORAGE <const> = 10000

---3. Hauler: refills spawns and extensions under half full from a stocked storage first; else
---collects dropped energy, loots tombstones, withdraws from a stocked storage when they need
---energy, then source containers/storage; and delivers to spawns, extensions, towers,
---controller container, and storage.
function CreepAgent:hauler()
    local creep = self.creep
    local room = self.room
    self:updateWorkingState()
    local job = self.memory.job
    if Hive.resume(creep, self.memory.working == true) then return end

    if not self.memory.working then
        local claims = Claims.of(creep, job and job.id)
        -- 1. A stocked storage first while spawns and extensions are under half full: it refills
        -- them at once with full loads, where dropped piles and the source containers refill them
        -- a part-load at a time at the sources' rate, and a big creep waits on them. The piles
        -- wait: they decay slowly.
        local low = (room.energyAvailable or 0) * 2 < (room.energyCapacityAvailable or 0)
        if low and CreepAgent.roomNeedsCriticalEnergy(room) then
            local storage = CreepAgent.findRoomStorage(room)
            if storage and CreepAgent.getUsedEnergy(storage.store) >= STOCKED_STORAGE then
                self.memory.fromStorage = true
                Hive.act(creep, "withdraw", storage)
                return
            end
        end

        -- 2. Dropped energy.
        local dropped = self:findDroppedEnergy(false, claims)
        if dropped then
            Hive.act(creep, "pickup", dropped)
            return
        end

        -- 2a. Tombstones with energy.
        local tomb = self:findEnergyTombstone(claims)
        if tomb then
            Hive.act(creep, "withdraw", tomb)
            return
        end

        -- 2b. A stocked storage when spawns, extensions or towers need energy: it refills them at
        -- once, where the source containers refill them at the sources' rate.
        if not low and CreepAgent.roomNeedsCriticalEnergy(room) then
            local storage = CreepAgent.findRoomStorage(room)
            if storage and CreepAgent.getUsedEnergy(storage.store) >= STOCKED_STORAGE then
                self.memory.fromStorage = true
                Hive.act(creep, "withdraw", storage)
                return
            end
        end

        -- 3. Source containers with energy.
        local srcContainers = claims:unclaimed(CreepAgent.findSourceContainers(room, 50), 50)
        if #srcContainers == 0 then
            srcContainers = claims:unclaimed(CreepAgent.findSourceContainers(room, 1), 1)
        end
        local srcContainer = CreepAgent.findClosest(creep.pos, srcContainers)
        if srcContainer then
            Hive.act(creep, "withdraw", srcContainer)
            return
        end

        -- 3a. Small piles, once no container has energy.
        local scraps = self:findDroppedEnergy(true, claims)
        if scraps then
            Hive.act(creep, "pickup", scraps)
            return
        end

        -- 4. Storage (when spawns, extensions, or towers need energy).
        if CreepAgent.roomNeedsCriticalEnergy(room) then
            local storage = CreepAgent.findRoomStorage(room)
            if storage and CreepAgent.getUsedEnergy(storage.store) > 0 then
                self.memory.fromStorage = true
                Hive.act(creep, "withdraw", storage)
                return
            end
        end

        -- 5. Fallback: any container with energy when critical structures need refilling.
        if CreepAgent.roomNeedsCriticalEnergy(room) then
            local anyC = self:findAnyEnergyContainer()
            if anyC then
                Hive.act(creep, "withdraw", anyC)
                return
            end
        end

        if CreepAgent.getUsedEnergy(creep.store) > 0 then
            self.memory.working = true
            return
        end
        self:parkBySpawn()
        return
    end

    -- Delivering energy.
    local target = self:findEnergyDeliveryTarget({
        includeControllerContainer = true,
        includeStorage = true,
    })
    if target then
        Hive.act(creep, "transfer", target)
        return
    end

    -- Fallback: supply an upgrader or builder with free energy capacity.
    local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    ---@type Creep[]
    local needy = {}
    for _, c in ipairs(myCreeps) do
        if c.id ~= creep.id and c.memory then
            local r = c.memory.role
            if (r == "upgrader" or r == "builder") and CreepAgent.getFreeEnergy(c.store) > 0 then
                table.insert(needy, c)
            end
        end
    end

    local recipient = CreepAgent.findClosest(creep.pos, needy)
    if recipient then
        Hive.act(creep, "transfer", recipient)
        return
    end

    self:parkBySpawn()
end

---9. Remote Hauler: fast 1:1 CARRY/MOVE hauler ferrying energy from targetRoom back to homeRoom.
function CreepAgent:remoteHauler()
    local creep = self.creep
    local room = self.room
    local homeRoom = (self.memory and self.memory.room) or (room and room.name)
    if self.memory and not self.memory.room and homeRoom then
        self.memory.room = homeRoom
    end

    local rmem = screeps.Memory and screeps.Memory.rooms and screeps.Memory.rooms[homeRoom]
    if room.name == homeRoom and rmem then
        self.memory.targetRoom = rmem.remoteRoom
    elseif not self.memory.targetRoom and rmem then
        self.memory.targetRoom = rmem.remoteRoom
    end
    local targetRoom = self.memory.targetRoom
    -- No remote room, as when the colony claims it to expand: haul at home rather than wait
    -- out a lifetime by the spawn.
    if not targetRoom and room.name == homeRoom then
        self:hauler()
        return
    end

    self:updateWorkingState()

    -- Flee back home immediately if hostiles appear in a non-home room.
    if room.name ~= homeRoom then
        local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
        if #hostiles > 0 then
            self:moveAcrossExit(homeRoom, nil)
            return
        end
    end

    if not self.memory.working then
        -- Collecting energy in targetRoom.
        if not targetRoom then
            if CreepAgent.getUsedEnergy(creep.store) > 0 then
                self.memory.working = true
            elseif room.name ~= homeRoom then
                self:moveAcrossExit(homeRoom, nil)
            end
            return
        end

        if room.name ~= targetRoom then
            if room.name == homeRoom then
                local rIntel = screeps.Memory and screeps.Memory.roomIntel and screeps.Memory.roomIntel[targetRoom]
                if rIntel and (rIntel.hostiles or 0) > 0 then
                    self:parkBySpawn()
                    return
                end
            elseif CreepAgent.isOnEdge(creep.pos) then
                self:stepOffEdge()
                return
            end
            self:moveAcrossExit(targetRoom, nil)
            return
        end

        if CreepAgent.isOnEdge(creep.pos) then
            self:stepOffEdge()
            return
        end

        -- 1. Dropped energy in remote room.
        local dropped = self:findDroppedEnergy(true)
        if dropped then
            Hive.act(creep, "pickup", dropped)
            return
        end

        -- 2. Tombstones with energy.
        local tomb = self:findEnergyTombstone()
        if tomb then
            Hive.act(creep, "withdraw", tomb)
            return
        end

        -- 3. Remote containers with energy.
        local container = self:findAnyEnergyContainer()
        if container then
            Hive.act(creep, "withdraw", container)
            return
        end

        -- 4. If already carrying partial energy and nothing left to gather, head home.
        if CreepAgent.getUsedEnergy(creep.store) >= 50 then
            self.memory.working = true
            return
        end

        -- Otherwise stage near a remoteHarvester or source waiting for drops.
        local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
        ---@type Creep[]
        local harvesters = {}
        for _, c in ipairs(myCreeps) do
            if c.memory and c.memory.role == "remoteHarvester" then
                table.insert(harvesters, c)
            end
        end
        local anchor = CreepAgent.findClosest(creep.pos, harvesters) or self:findNearestSource()
        if anchor and anchor.pos and creep.pos:getRangeTo(anchor) > 2 then
            Hive.moveTo(creep, anchor)
        end
        return
    end

    -- Delivering energy back to homeRoom.
    if room.name ~= homeRoom then
        self:moveAcrossExit(homeRoom, nil)
        return
    end

    if CreepAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    local target = self:findEnergyDeliveryTarget({
        includeControllerContainer = true,
        includeStorage = true,
    })
    if target then
        Hive.act(creep, "transfer", target)
        return
    end

    -- Fallback: hand off to an upgrader or builder needing energy.
    local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    ---@type Creep[]
    local needy = {}
    for _, c in ipairs(myCreeps) do
        if c.id ~= creep.id and c.memory then
            local r = c.memory.role
            if (r == "upgrader" or r == "builder") and CreepAgent.getFreeEnergy(c.store) > 0 then
                table.insert(needy, c)
            end
        end
    end
    local recipient = CreepAgent.findClosest(creep.pos, needy)
    if recipient then
        Hive.act(creep, "transfer", recipient)
        return
    end

    -- Last resort: drop near primary spawn so haulers/upgraders can use it.
    local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
    local spawn = CreepAgent.findClosest(creep.pos, spawns)
    if spawn and spawn.pos then
        if creep.pos:getRangeTo(spawn) > 2 then
            Hive.moveTo(creep, spawn)
        elseif creep.drop and CreepAgent.getUsedEnergy(creep.store) > 0 then
            creep:drop(screeps.RESOURCE.ENERGY)
        end
    end
end

return CreepAgent
