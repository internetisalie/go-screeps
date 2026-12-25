-- haulers.lua: the roles that carry energy: hauler, within the colony's room, and remoteHauler,
-- home from the room it mines remotely.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local scanRoom <const> = require("room_scan")
local Claims <const> = require("claims")
local HaulPlan <const> = require("haul_plan")

---@class CreepAgent
local CreepAgent = require("agent")

-- A storage holding this much energy refills spawns and extensions before the source containers.
local STOCKED_STORAGE <const> = 10000

---The energy the hauler could collect, by the step of its trip that would (haul_plan.lua), and the
---facts that choose among them.
---@param held? string the target it was on its way to
---@return HTNFacts facts, table<string, { action: string, target: table }> steps
function CreepAgent:collectable(held)
    local creep, room, memory = self.creep, self.room, self.memory
    local claims = Claims.of(creep, held)
    local storage = CreepAgent.findRoomStorage(room)
    local stored = storage and CreepAgent.getUsedEnergy(storage.store) or 0

    -- Finding a pile writes memory.pileId; only the step chosen may (hauler).
    local pileId = memory.pileId
    local pile = self:findDroppedEnergy(false, claims)
    local scraps = not pile and self:findDroppedEnergy(true, claims) or nil
    memory.pileId = pileId

    local containers = claims:unclaimed(CreepAgent.findSourceContainers(room, 50), 50)
    if #containers == 0 then
        containers = claims:unclaimed(CreepAgent.findSourceContainers(room, 1), 1)
    end
    local found = {
        pile = pile,
        tomb = self:findEnergyTombstone(claims),
        source = CreepAgent.findClosest(creep.pos, containers),
        scraps = scraps,
        container = self:findAnyEnergyContainer(),
    }
    local facts = {
        low = (room.energyAvailable or 0) * 2 < (room.energyCapacityAvailable or 0) and 1 or 0,
        critical = CreepAgent.roomNeedsCriticalEnergy(room) and 1 or 0,
        stocked = stored >= STOCKED_STORAGE and 1 or 0,
        stored = stored > 0 and 1 or 0,
        load = CreepAgent.getUsedEnergy(creep.store) > 0 and 1 or 0,
    }
    local steps = {}
    for name, target in pairs(found) do
        facts[name] = 1
        steps[name] = { action = (name == "pile" or name == "scraps") and "pickup" or "withdraw", target = target }
    end
    for _, name in ipairs({ "refill", "stocked", "storage" }) do
        steps[name] = { action = "withdraw", target = storage }
    end
    return facts, steps
end

---Where the hauler could bring its load, by the step of the delivery that would.
---@return HTNFacts facts, table<string, { action: string, target: table }> steps
function CreepAgent:deliverable()
    local creep = self.creep
    local store = self:findEnergyDeliveryTarget({
        includeControllerContainer = true,
        includeStorage = true,
    })
    if store then
        return { store = 1 }, { store = { action = "transfer", target = store } }
    end
    ---@type Creep[]
    local needy = {}
    for _, c in ipairs(scanRoom(self.room, screeps.FIND.MY_CREEPS)) do
        if c.id ~= creep.id and c.memory then
            local r = c.memory.role
            if (r == "upgrader" or r == "builder") and CreepAgent.getFreeEnergy(c.store) > 0 then
                table.insert(needy, c)
            end
        end
    end
    local worker = CreepAgent.findClosest(creep.pos, needy)
    if worker then
        return { worker = 1 }, { worker = { action = "transfer", target = worker } }
    end
    return {}, {}
end

---3. Hauler: carries out the first step of a planned trip (haul_plan.lua) as a job, and plans again
---when the job ends: the load is taken or brought, the target is gone, or the job is due for review.
function CreepAgent:hauler()
    local creep, memory = self.creep, self.memory
    self:updateWorkingState()
    local job, working = memory.job, memory.working == true
    if Hive.resume(creep, working) then return end
    HaulPlan.ended("hauler", job, working)

    local facts, steps
    if working then
        facts, steps = self:deliverable()
    else
        facts, steps = self:collectable(job and job.id)
    end
    local name = HaulPlan.first("hauler", working and HaulPlan.DELIVERY or HaulPlan.TRIP, facts)
    if not name then return end

    if not working and name ~= "refill" then
        memory.pileId = (name == "pile" or name == "scraps") and steps[name].target.id or nil
    end
    if name == "refill" or name == "stocked" or name == "storage" then
        memory.fromStorage = true
    end
    if name == "leave" then
        memory.working = true
    elseif name == "park" then
        self:parkBySpawn()
    else
        Hive.act(creep, steps[name].action, steps[name].target)
    end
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
