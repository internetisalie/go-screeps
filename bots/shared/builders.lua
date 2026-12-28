-- builders.lua: the roles that build and repair: builder, within the colony's room, whose choice
-- of work is builder_orders.lua's, and remoteBuilder, in the room it mines remotely.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local RemoteRooms <const> = require("remote_rooms")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local runBuilderOrder <const> = require("builder_orders")
local RoomPlanner <const> = require("planner")

---@class CreepAgent
local CreepAgent = require("agent")

-- A remote builder sent home by an idle or hostile remote stays home this long.
local REMOTE_REST_TICKS <const> = 50

---5. Builder: builds prioritized sites and repairs damaged structures & ramparts.
function CreepAgent:builder()
    self:updateWorkingState()
    runBuilderOrder(self, CreepAgent.sitePriority)
end

---12. Remote Builder: plans and builds containers and roads in the assigned remote mining room.
function CreepAgent:remoteBuilder()
    local creep = self.creep
    local room = self.room
    local homeRoom = self.memory.homeRoom or room.name
    self.memory.homeRoom = homeRoom
    local rmem = screeps.Memory and screeps.Memory.rooms and screeps.Memory.rooms[homeRoom]
    local now = screeps.Game.time or 0
    if room.name == homeRoom then
        self.memory.targetRoom = RemoteRooms.assign(rmem, homeRoom, "remoteBuilder", self.creep)
    end
    local targetRoom = self.memory.targetRoom
    -- Sent home by an idle or hostile remote: help here for a while, or it is straight back
    -- across the exit and home again, tick after tick.
    if not targetRoom or (room.name == homeRoom and now < (self.memory.remoteRest or 0)) then
        self:builder()
        return
    end

    if room.name ~= targetRoom then
        self:moveAcrossExit(targetRoom, nil)
        return
    end
    if self:stepOffEdge() then
        return
    end

    -- Evacuate if hostiles appear in the remote room.
    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    if #hostiles > 0 then
        self.memory.remoteRest = now + REMOTE_REST_TICKS
        self:moveAcrossExit(homeRoom, nil)
        return
    end

    -- Periodically lay down remote source containers and roads back toward homeRoom.
    if now >= (room.memory.nextRoadReview or 0) then
        room.memory.nextRoadReview=now+25
        RoomPlanner.planRemoteRoom(room, homeRoom)
    end

    self:updateWorkingState()
    if self.memory.working then
        local sites = scanRoom(room, screeps.FIND.MY_CONSTRUCTION_SITES) ---@type ConstructionSite[]
        if #sites > 0 then
            local target = CreepAgent.findClosest(creep.pos, sites)
            if target then
                Hive.act(creep, "build", target)
                return
            end
        end
        -- Maintain remote containers and roads.
        local structs = structuresOf.damaged(room)
        local damaged = nil ---@type Structure|nil
        local lowestRatio = 0.85
        for _, s in ipairs(structs) do
            if (s.structureType == screeps.STRUCTURE.CONTAINER or s.structureType == screeps.STRUCTURE.ROAD)
                and s.hits and s.hitsMax and s.hitsMax > 0 then
                local ratio = s.hits / s.hitsMax
                if ratio < lowestRatio then
                    lowestRatio = ratio
                    damaged = s
                end
            end
        end
        if damaged then
            Hive.act(creep, "repair", damaged)
            return
        end
        -- Nothing to build/repair: return home to help build locally.
        self.memory.remoteRest = now + REMOTE_REST_TICKS
        self:moveAcrossExit(homeRoom, nil)
    else
        -- Harvest or withdraw locally in the remote room.
        local dropped = self:findDroppedEnergy(true)
        if dropped then
            Hive.act(creep, "pickup", dropped)
            return
        end
        local src = self:findNearestSource()
        if src then
            Hive.act(creep, "harvest", src)
        end
    end
end

return CreepAgent
