-- haulers.lua: the roles that carry energy: hauler, within the colony's room, and remoteHauler,
-- home from the room it mines remotely.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local scanRoom <const> = require("room_scan")
local Claims <const> = require("claims")
local HaulPlan <const> = require("haul_plan")
local Plans <const> = require("plans")
local RemoteRooms <const> = require("remote_rooms")

---@class CreepAgent
local CreepAgent = require("agent")

-- A storage holding this much energy refills spawns and extensions before the source containers.
local STOCKED_STORAGE <const> = 10000
-- The share of a load a remote hauler goes home with once there is nothing left to gather, and the
-- ticks left to live below which it goes home with what it has.
local FULL_ENOUGH <const> = 0.8
local HOMEWARD_TICKS <const> = 150

---Whether topping up a part-load at target is worth the way: it must add at least as much a tick, over
---the detour, as setting off home now brings on the round trip.
---@param target table
---@param home table where loads go
---@return boolean
function CreepAgent:worthTopUp(target, home)
    local creep = self.creep
    local used, free = CreepAgent.getUsedEnergy(creep.store), CreepAgent.getFreeEnergy(creep.store)
    local way = creep.pos:getRangeTo(home)
    local detour = creep.pos:getRangeTo(target) + target.pos:getRangeTo(home) - way
    local gain = math.min(free, target.amount or CreepAgent.getUsedEnergy(target.store))
    return gain * 2 * math.max(way, 1) >= used * math.max(detour, 1)
end

---The energy the hauler could collect, by the step of its trip that would (haul_plan.lua), and the
---facts that choose among them.
---@param held? string the target it was on its way to
---@param loaded boolean whether it carries energy
---@return HTNFacts facts, table<string, { action: string, target: table }> steps
function CreepAgent:collectable(held, loaded)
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
    local home = storage or scanRoom(room, screeps.FIND.MY_SPAWNS)[1]
    if loaded and home then
        for name, target in pairs(found) do
            if not self:worthTopUp(target, home) then found[name] = nil end
        end
    end
    local facts = {
        low = (room.energyAvailable or 0) * 2 < (room.energyCapacityAvailable or 0) and 1 or 0,
        critical = CreepAgent.roomNeedsCriticalEnergy(room) and 1 or 0,
        stocked = stored >= STOCKED_STORAGE and 1 or 0,
        stored = stored > 0 and 1 or 0,
        load = loaded and 1 or 0,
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
---@param spent? string a store it leaves full
---@return HTNFacts facts, table<string, { action: string, target: table }> steps
function CreepAgent:deliverable(spent)
    local creep = self.creep
    local store = self:findEnergyDeliveryTarget({
        includeControllerContainer = true,
        includeStorage = true,
        except = spent,
    })
    if store then
        return { store = 1 }, { store = { action = "transfer", target = store } }
    end
    ---@type Creep[]
    local needy = {}
    for _, c in ipairs(scanRoom(self.room, screeps.FIND.MY_CREEPS)) do
        if c.id ~= creep.id and c.id ~= spent and c.memory then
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

---The first step of the hauler's plan, with what carries it out; nil when there is no CPU to plan.
---@param working boolean whether it delivers
---@param held? string
---@param loaded boolean
---@param spent? string a store it leaves full
---@return string|nil name, { action: string, target: table }|nil step
function CreepAgent:nextHaul(working, held, loaded, spent)
    local memory = self.memory
    local facts, steps
    if working then
        facts, steps = self:deliverable(spent)
    else
        facts, steps = self:collectable(held, loaded)
    end
    local name, why = Plans.first(working and HaulPlan.DELIVERY or HaulPlan.TRIP, facts)
    Plans.made("hauler", name or why --[[@as string]])
    if not name then return nil, nil end
    if not working and name ~= "refill" then
        memory.pileId = (name == "pile" or name == "scraps") and steps[name].target.id or nil
    end
    if name == "refill" or name == "stocked" or name == "storage" then
        memory.fromStorage = true
    end
    return name, steps[name]
end

---Looks ahead on the tick the hauler's job is done: from the load it will have, plans the next stop
---and sets off for it, where it would else stand a tick at each. memory.ahead keeps the load
---foreseen, "full" or "empty", for the next tick to check. With a part-load taken it does not: a
---source container fills again under its miner, and the next tick sees whether it is worth staying.
---@param job table
function CreepAgent:lookAhead(job)
    local creep, memory = self.creep, self.memory
    local target = screeps.Game.getObjectById(job.id) ---@type table|nil
    if not target then return end
    local used, free = CreepAgent.getUsedEnergy(creep.store), CreepAgent.getFreeEnergy(creep.store)
    local working, spent = true, nil
    if job.action ~= "transfer" then
        if (target.amount or CreepAgent.getUsedEnergy(target.store)) < free then return end
        memory.ahead, memory.pileId = "full", nil
    elseif CreepAgent.getFreeEnergy(target.store) >= used then
        working = false
        memory.ahead, memory.fromStorage = "empty", false
    else
        spent = job.id
    end
    memory.working = working
    Plans.ended("hauler", spent and "served" or "done")
    memory.job = nil
    local _, step = self:nextHaul(working, nil, working, spent)
    if step then
        Hive.aim(creep, step.action, step.target)
    end
end

---3. Hauler: carries out the first step of a planned trip (haul_plan.lua) as a job, and plans again
---when the job ends: the load is taken or brought, the target is gone, or the job is due for review.
function CreepAgent:hauler()
    local creep, memory = self.creep, self.memory
    local used, free = CreepAgent.getUsedEnergy(creep.store), CreepAgent.getFreeEnergy(creep.store)
    if (memory.ahead == "full" and free > 0) or (memory.ahead == "empty" and used > 0) then
        -- Another creep was first at the target: the load is not the one foreseen.
        if memory.job then Plans.ended("hauler", "misjudged") end
        memory.working, memory.job = memory.ahead == "empty", nil
    end
    memory.ahead = nil
    self:updateWorkingState()
    local job, working = memory.job, memory.working == true
    local resumed, done = Hive.resume(creep, working)
    if not resumed then
        if job then Plans.ended("hauler", Plans.reason(job, working)) end
        local name, step = self:nextHaul(working, job and job.id, used > 0, nil)
        if name == "leave" then
            memory.working, memory.pileId = true, nil
            name, step = self:nextHaul(true, nil, true, nil)
        end
        if name == "park" then
            self:parkBySpawn()
        elseif step then
            local _, acted = Hive.act(creep, step.action, step.target)
            done = acted
        end
    end
    if done and memory.job then
        self:lookAhead(memory.job)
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
        self.memory.targetRoom = RemoteRooms.assign(rmem, homeRoom, "remoteHauler", self.creep)
    elseif not self.memory.targetRoom and rmem then
        self.memory.targetRoom = RemoteRooms.assign(rmem, homeRoom, "remoteHauler", self.creep)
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

        -- 4. Nothing left to gather: head home with most of a load, or with any when it is not
        -- worth waiting for more, as with no harvester here or little time to live.
        local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
        ---@type Creep[]
        local harvesters = {}
        for _, c in ipairs(myCreeps) do
            if c.memory and c.memory.role == "remoteHarvester" then
                table.insert(harvesters, c)
            end
        end
        local used = CreepAgent.getUsedEnergy(creep.store)
        local load = used + CreepAgent.getFreeEnergy(creep.store)
        if used >= FULL_ENOUGH * load
            or used >= 50 and (#harvesters == 0 or (creep.ticksToLive or 1500) < HOMEWARD_TICKS) then
            self.memory.working = true
            return
        end
        -- Otherwise stage near a remoteHarvester or source waiting for drops.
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
