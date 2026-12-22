-- planner.lua: Object-oriented RCL 1-8 automated room planner for Screeps.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local LabStamp <const> = require("lab_stamp")

---@class PlanCoord
---@field x integer
---@field y integer

---@class PerimeterSlot
---@field x integer
---@field y integer
---@field stype StructureType

---@class RoomPlan
---@field spawnX integer
---@field spawnY integer
---@field storage? PlanCoord
---@field extractor? PlanCoord
---@field mineralContainer? PlanCoord
---@field bays PlanCoord[]
---@field containers PlanCoord[]
---@field extensions PlanCoord[]
---@field towers PlanCoord[]
---@field links PlanCoord[]
---@field roads PlanCoord[]
---@field ramparts PlanCoord[]
---@field perimeter PerimeterSlot[]
---@field perimeterPlanned? boolean Exit walls planned (at RCL 4, RoomPlanner.planPerimeter)
---@field labs? PlanCoord[] The lab stamp's labs, inputs first (at RCL 6, RoomPlanner.planLabs)
---@field labRoads? PlanCoord[] The road through the lab stamp
---@field lastTick integer
---@field rcl integer

---@class RoomScanState
---@field solid table<integer, StructureType|boolean>
---@field hasRoad table<integer, boolean>
---@field hasRampart table<integer, boolean>
---@field counts table<StructureType, integer>
---@field containers PlanCoord[]
---@field links PlanCoord[]
---@field keyStructures PlanCoord[]
---@field storagePos? PlanCoord

---@class RoomPlanner
---@field room Room
---@field terrain RoomTerrain|nil
---@field spawn StructureSpawn|nil
---@field state RoomScanState|nil
---@field memory table<string, any>|nil
---@field EXTENSION_LIMITS table<integer, integer>
---@field TOWER_LIMITS table<integer, integer>
---@field LINK_LIMITS table<integer, integer>
local RoomPlanner = {}
RoomPlanner.__index = RoomPlanner

local MAX_EXT_SITES_PER_RUN <const> = 5
local MAX_ROAD_SITES_PER_RUN <const> = 6
local MAX_RAMPART_SITES_PER_RUN <const> = 2
local MAX_PERIMETER_SITES_PER_RUN <const> = 2
local MAX_REMOTE_SITES <const> = 10

RoomPlanner.EXTENSION_LIMITS = {
    [1] = 0,
    [2] = 5,
    [3] = 10,
    [4] = 20,
    [5] = 30,
    [6] = 40,
    [7] = 50,
    [8] = 60,
}

RoomPlanner.TOWER_LIMITS = {
    [1] = 0,
    [2] = 0,
    [3] = 1,
    [4] = 1,
    [5] = 2,
    [6] = 2,
    [7] = 3,
    [8] = 6,
}

RoomPlanner.LINK_LIMITS = {
    [1] = 0,
    [2] = 0,
    [3] = 0,
    [4] = 0,
    [5] = 2,
    [6] = 3,
    [7] = 4,
    [8] = 6,
}

---@param x integer
---@param y integer
---@return integer
function RoomPlanner.tileKey(x, y)
    return x * 50 + y
end

---@param x integer
---@param y integer
---@return boolean
function RoomPlanner.inBuildBounds(x, y)
    return x >= 2 and x <= 47 and y >= 2 and y <= 47
end

---@param x1 integer
---@param y1 integer
---@param x2 integer
---@param y2 integer
---@return integer
function RoomPlanner.chebyshev(x1, y1, x2, y2)
    return math.max(math.abs(x1 - x2), math.abs(y1 - y2))
end

---Upgraders work from up to 3 tiles from the controller, and the haulers bringing them energy
---come and go through the same ground: an extension or tower there narrows it to a lane they
---stand in. In a dead-end pocket round the controller the haulers filling the pocket's
---extensions then cannot get by (seed 4, W9N6).
RoomPlanner.UPGRADE_RANGE = 3

---Whether (x, y) is within upgrade range of the room's controller, where nothing is built
---but the controller's own container and link.
---@param room? Room
---@param x integer
---@param y integer
---@return boolean
function RoomPlanner.inUpgradeRange(room, x, y)
    local ctrl = room and room.controller
    return ctrl ~= nil and ctrl.pos ~= nil
        and RoomPlanner.chebyshev(x, y, ctrl.pos.x, ctrl.pos.y) <= RoomPlanner.UPGRADE_RANGE
end

---@param room? Room
---@return table<string, any>|nil
function RoomPlanner.getRoomMemory(room)
    if not room then
        return nil
    end
    if screeps.Memory and room.name then
        if not screeps.Memory.rooms then
            screeps.Memory.rooms = {}
        end
        if not screeps.Memory.rooms[room.name] then
            screeps.Memory.rooms[room.name] = room.memory or {}
        end
        return screeps.Memory.rooms[room.name]
    end
    return room.memory
end

---Return the room's primary owned Spawn (preferring Spawn1 if present), if any.
---@param room Room
---@return StructureSpawn|nil
function RoomPlanner.getPrimarySpawn(room)
    local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
    if not spawns or #spawns == 0 then
        return nil
    end
    for _, sp in ipairs(spawns) do
        if sp.name == "Spawn1" then
            return sp
        end
    end
    return spawns[1]
end

---@param posList PlanCoord[]
---@param targetPos PlanCoord|RoomPosition
---@param maxRange integer
---@return boolean
function RoomPlanner.hasPosNear(posList, targetPos, maxRange)
    for _, p in ipairs(posList) do
        if RoomPlanner.chebyshev(p.x, p.y, targetPos.x, targetPos.y) <= maxRange then
            return true
        end
    end
    return false
end

---Construct a RoomPlanner bound to an owned Room.
---@param room Room
---@return RoomPlanner
function RoomPlanner.new(room)
    return setmetatable({
        room = room,
        terrain = room and room:getTerrain() or nil,
        spawn = room and RoomPlanner.getPrimarySpawn(room) or nil,
        state = nil,
        memory = RoomPlanner.getRoomMemory(room),
    }, RoomPlanner)
end

---Build occupancy maps and structure/site counts for the room.
---@return RoomScanState
function RoomPlanner:scanRoomState()
    local solid = {}
    local hasRoad = {}
    local hasRampart = {}
    local counts = {}
    local containers = {}
    local links = {}
    local keyStructures = {}
    local storagePos = nil

    ---@param pos? RoomPosition
    ---@param stype? StructureType
    local function record(pos, stype)
        if not pos or not stype then
            return
        end
        local key = RoomPlanner.tileKey(pos.x, pos.y)
        counts[stype] = (counts[stype] or 0) + 1

        if stype == screeps.STRUCTURE.ROAD then
            hasRoad[key] = true
        elseif stype == screeps.STRUCTURE.RAMPART then
            hasRampart[key] = true
        else
            solid[key] = stype
        end

        if stype == screeps.STRUCTURE.CONTAINER then
            table.insert(containers, pos)
        elseif stype == screeps.STRUCTURE.LINK then
            table.insert(links, pos)
        elseif stype == screeps.STRUCTURE.STORAGE then
            storagePos = pos
            table.insert(keyStructures, pos)
        elseif stype == screeps.STRUCTURE.SPAWN or stype == screeps.STRUCTURE.TOWER then
            table.insert(keyStructures, pos)
        end
    end

    local structs = scanRoom(self.room, screeps.FIND.STRUCTURES) ---@type Structure[]
    for _, s in ipairs(structs) do
        record(s.pos, s.structureType)
    end

    local sites = scanRoom(self.room, screeps.FIND.CONSTRUCTION_SITES) ---@type ConstructionSite[]
    for _, s in ipairs(sites) do
        record(s.pos, s.structureType)
    end

    ---@type RoomScanState
    local state = {
        solid = solid,
        hasRoad = hasRoad,
        hasRampart = hasRampart,
        counts = counts,
        containers = containers,
        links = links,
        keyStructures = keyStructures,
        storagePos = storagePos,
    }
    self.state = state
    return state
end

---Find the best open walkable tile within [minRange, maxRange] of targetPos, closest to towardsPos.
---@param state { solid: table<integer, any> }
---@param targetPos PlanCoord|RoomPosition
---@param towardsPos? PlanCoord|RoomPosition
---@param minRange integer
---@param maxRange integer
---@return integer|nil x
---@return integer|nil y
function RoomPlanner:findBestTileNear(state, targetPos, towardsPos, minRange, maxRange)
    local terrain = self.terrain
    if not terrain then
        return nil, nil
    end

    local bestX, bestY = nil, nil
    local bestScore = math.maxinteger

    for dx = -maxRange, maxRange do
        for dy = -maxRange, maxRange do
            local dist = math.max(math.abs(dx), math.abs(dy))
            if dist >= minRange and dist <= maxRange then
                local x = targetPos.x + dx
                local y = targetPos.y + dy
                if RoomPlanner.inBuildBounds(x, y) then
                    local key = RoomPlanner.tileKey(x, y)
                    if not state.solid[key] and terrain:get(x, y) ~= 1 then
                        local score = dist * 10
                        if towardsPos then
                            score = score + RoomPlanner.chebyshev(x, y, towardsPos.x, towardsPos.y)
                        end
                        if terrain:get(x, y) == 2 then
                            score = score + 1
                        end
                        if score < bestScore then
                            bestScore = score
                            bestX = x
                            bestY = y
                        end
                    end
                end
            end
        end
    end

    return bestX, bestY
end

---Place up to `needed` structures in a checkerboard pattern around `origin`.
---@param origin PlanCoord|RoomPosition
---@param structureType StructureType
---@param needed integer
---@param minRadius integer
---@param maxRadius integer
---@param checkerboardOnly boolean
---@return integer
function RoomPlanner:placeCheckerboardNear(origin, structureType, needed, minRadius, maxRadius, checkerboardOnly)
    local placed = 0
    local terrain = self.terrain
    local state = self.state
    if needed <= 0 or not terrain or not state then
        return 0
    end

    for r = minRadius, maxRadius do
        for dx = -r, r do
            for dy = -r, r do
                if math.max(math.abs(dx), math.abs(dy)) == r then
                    local okPattern = (not checkerboardOnly) or ((math.abs(dx + dy) % 2) == 0)
                    if okPattern then
                        local x = origin.x + dx
                        local y = origin.y + dy
                        if RoomPlanner.inBuildBounds(x, y) then
                            local key = RoomPlanner.tileKey(x, y)
                            if not state.solid[key] and terrain:get(x, y) ~= 1
                                and not RoomPlanner.inUpgradeRange(self.room, x, y) then
                                if self.room:createConstructionSite(x, y, structureType) == screeps.OK then
                                    state.solid[key] = structureType
                                    state.counts[structureType] = (state.counts[structureType] or 0) + 1
                                    placed = placed + 1
                                    if placed >= needed then
                                        return placed
                                    end
                                end
                            end
                        end
                    end
                end
            end
        end
    end

    return placed
end

---Shortest road path from startPos to adjacent of endPos (uses native PathFinder.search when available).
---@param startPos PlanCoord|RoomPosition
---@param endPos PlanCoord|RoomPosition
---@return PlanCoord[]
function RoomPlanner:findRoadPath(startPos, endPos)
    if screeps.PathFinder and screeps.PathFinder.search and startPos and endPos then
        -- PathFinder takes RoomPositions; plan coordinates are in this room.
        local roomName = self.room and self.room.name
        local function at(p)
            return p.roomName and p or screeps.RoomPosition(p.x, p.y, roomName)
        end
        local res = screeps.PathFinder.search(at(startPos), { pos = at(endPos), range = 1 }, {
            plainCost = 2,
            swampCost = 4,
            maxOps = 2000,
            roomCallback = require('hive').structureCosts,
        })
        if res and res.path and #res.path > 0 then
            ---@type PlanCoord[]
            local path = {}
            for i = 1, #res.path do
                local step = res.path[i]
                if step and step.x and step.y then
                    table.insert(path, { x = step.x, y = step.y })
                end
            end
            return path
        end
    end

    local terrain = self.terrain
    if not terrain then
        return {}
    end

    local sx, sy = startPos.x, startPos.y
    local tx, ty = endPos.x, endPos.y

    local startKey = RoomPlanner.tileKey(sx, sy)
    local queue = { startKey }
    local head = 1
    local parent = {}
    parent[startKey] = -1

    local goalKey = nil
    local dirs <const> = {
        { 0, -1 }, { 1, 0 }, { 0, 1 }, { -1, 0 },
        { 1, -1 }, { 1, 1 }, { -1, 1 }, { -1, -1 },
    }

    while head <= #queue do
        local curr = queue[head]
        head = head + 1

        local cx = curr // 50
        local cy = curr - cx * 50

        if RoomPlanner.chebyshev(cx, cy, tx, ty) <= 1 then
            goalKey = curr
            break
        end

        for _, d in ipairs(dirs) do
            local nx = cx + d[1]
            local ny = cy + d[2]
            if nx >= 1 and nx <= 48 and ny >= 1 and ny <= 48 then
                local nk = RoomPlanner.tileKey(nx, ny)
                if parent[nk] == nil and terrain:get(nx, ny) ~= 1 then
                    parent[nk] = curr
                    table.insert(queue, nk)
                end
            end
        end
    end

    if not goalKey then
        return {}
    end

    ---@type PlanCoord[]
    local rev = {}
    local k = goalKey
    while k ~= -1 and k ~= startKey do
        local px = k // 50
        local py = k - px * 50
        table.insert(rev, { x = px, y = py })
        k = parent[k]
    end

    ---@type PlanCoord[]
    local path = {}
    for i = #rev, 1, -1 do
        table.insert(path, rev[i])
    end
    return path
end

---Plan source containers and controller container (RCL >= 2).
---@param sources Source[]
function RoomPlanner:planContainers(sources)
    local state = self.state
    local spawn = self.spawn
    if not state or not spawn or not spawn.pos then
        return
    end

    for _, src in ipairs(sources) do
        if src.pos and not RoomPlanner.hasPosNear(state.containers, src.pos, 1) then
            local cx, cy = self:findBestTileNear(state, src.pos, spawn.pos, 1, 1)
            if cx and cy then
                if self.room:createConstructionSite(cx, cy, screeps.STRUCTURE.CONTAINER) == screeps.OK then
                    local key = RoomPlanner.tileKey(cx, cy)
                    state.solid[key] = screeps.STRUCTURE.CONTAINER
                    table.insert(state.containers, { x = cx, y = cy })
                end
            end
        end
    end

    if self.room.controller and self.room.controller.pos then
        if not RoomPlanner.hasPosNear(state.containers, self.room.controller.pos, 2) then
            local cx, cy = self:findBestTileNear(state, self.room.controller.pos, spawn.pos, 1, 2)
            if cx and cy then
                if self.room:createConstructionSite(cx, cy, screeps.STRUCTURE.CONTAINER) == screeps.OK then
                    local key = RoomPlanner.tileKey(cx, cy)
                    state.solid[key] = screeps.STRUCTURE.CONTAINER
                    table.insert(state.containers, { x = cx, y = cy })
                end
            end
        end
    end
end

---Plan Storage at RCL >= 4 near Spawn1.
function RoomPlanner:planStorage()
    local state = self.state
    local spawn = self.spawn
    if not state or not spawn or not spawn.pos then
        return
    end
    if (state.counts[screeps.STRUCTURE.STORAGE] or 0) >= 1 then
        return
    end
    local towards = (self.room.controller and self.room.controller.pos) or nil
    local sx, sy = self:findBestTileNear(state, spawn.pos, towards, 2, 4)
    if sx and sy then
        if self.room:createConstructionSite(sx, sy, screeps.STRUCTURE.STORAGE) == screeps.OK then
            local key = RoomPlanner.tileKey(sx, sy)
            state.solid[key] = screeps.STRUCTURE.STORAGE
            state.counts[screeps.STRUCTURE.STORAGE] = 1
            state.storagePos = { x = sx, y = sy }
            table.insert(state.keyStructures, state.storagePos)
        end
    end
end

---Place a structure of type near the storage while the room has fewer than limit (1 if not
---given): the open tile within each of rings (a list of {min, max} ranges from the storage,
---tried in order) nearest the spawn, off roads and links built or planned. With roomy, only a
---tile with at least 4 open tiles round it, where a spawn has room to put out its creeps.
---@param plan? table
---@param type string
---@param rings integer[][]
---@param limit? integer
---@param roomy? boolean
function RoomPlanner:planNearStorage(plan, type, rings, limit, roomy)
    local state, spawn = self.state, self.spawn
    if not state or not state.storagePos or not spawn or (state.counts[type] or 0) >= (limit or 1) then
        return
    end
    local avoid = { solid = {} }
    for key, v in pairs(state.solid) do
        avoid.solid[key] = v
    end
    for key in pairs(state.hasRoad) do
        avoid.solid[key] = true
    end
    for _, pt in ipairs((plan and plan.roads) or {}) do
        avoid.solid[RoomPlanner.tileKey(pt.x, pt.y)] = true
    end
    -- Nor a planned link's tile: a colony raised several levels at once places this before them.
    for _, pt in ipairs((plan and plan.links) or {}) do
        avoid.solid[RoomPlanner.tileKey(pt.x, pt.y)] = true
    end
    local terrain, sp = self.terrain, state.storagePos
    if roomy and terrain and sp then
        for dy = -5, 5 do
            for dx = -5, 5 do
                local tx, ty, open = sp.x + dx, sp.y + dy, 0
                for ny = ty - 1, ty + 1 do
                    for nx = tx - 1, tx + 1 do
                        if (nx ~= tx or ny ~= ty) and terrain:get(nx, ny) ~= 1
                            and not state.solid[RoomPlanner.tileKey(nx, ny)] then
                            open = open + 1
                        end
                    end
                end
                if open < 4 then
                    avoid.solid[RoomPlanner.tileKey(tx, ty)] = true
                end
            end
        end
    end
    local x, y
    for _, ring in ipairs(rings) do
        x, y = self:findBestTileNear(avoid, state.storagePos, spawn.pos, ring[1], ring[2])
        if x then break end
    end
    if x and y and self.room:createConstructionSite(x, y, type) == screeps.OK then
        state.solid[RoomPlanner.tileKey(x, y)] = type
        state.counts[type] = (state.counts[type] or 0) + 1
    end
end

-- Beside the storage, where the hub creep reaches it, else two steps out.
local BESIDE_STORAGE <const> = { { 1, 1 }, { 2, 2 } }
-- Clear of the tiles beside the storage the hub needs; an observer is never visited.
local NEAR_STORAGE <const> = { { 3, 3 }, { 4, 5 } }
-- Spawns beyond the first: near the storage, where the haulers refill them, clear of the hub.
local SPAWN_RINGS <const> = { { 2, 3 }, { 4, 5 } }
-- Spawns the planner builds at RCL 8, all CONTROLLER_STRUCTURES allows.
local SPAWN_LIMIT <const> = 3

---Place the terminal beside the storage at RCL 6, where the hub creep can reach both.
---@param plan? table
function RoomPlanner:planTerminal(plan)
    self:planNearStorage(plan, screeps.STRUCTURE.TERMINAL, BESIDE_STORAGE)
end

---Place the factory beside the storage at RCL 7, where the hub creep fills and empties it.
---@param plan? table
function RoomPlanner:planFactory(plan)
    self:planNearStorage(plan, screeps.STRUCTURE.FACTORY, BESIDE_STORAGE)
end

---Place the second and third spawns at RCL 8 near the storage, each with room round it to put out
---its creeps.
---@param plan? table
function RoomPlanner:planSpawns(plan)
    self:planNearStorage(plan, screeps.STRUCTURE.SPAWN, SPAWN_RINGS, SPAWN_LIMIT, true)
end

---Place the power spawn beside the storage and the observer near it at RCL 8: the hub creep fills
---the power spawn.
---@param plan? table
function RoomPlanner:planPower(plan)
    self:planNearStorage(plan, screeps.STRUCTURE.POWER_SPAWN, BESIDE_STORAGE)
    self:planNearStorage(plan, screeps.STRUCTURE.OBSERVER, NEAR_STORAGE)
end

---Plan Links at RCL >= 5 (hub link near storage/spawn, controller link, source links).
---@param sources Source[]
---@param rcl integer
function RoomPlanner:planLinks(sources, rcl)
    local state = self.state
    local spawn = self.spawn
    if not state or not spawn or not spawn.pos then
        return
    end
    local limit = RoomPlanner.LINK_LIMITS[rcl] or 0
    local current = state.counts[screeps.STRUCTURE.LINK] or 0
    if current >= limit then
        return
    end

    ---@param anchorPos? PlanCoord|RoomPosition
    ---@param towardsPos? PlanCoord|RoomPosition
    ---@param maxRange integer
    local function placeLinkNear(anchorPos, towardsPos, maxRange)
        if current >= limit or not anchorPos then
            return
        end
        if RoomPlanner.hasPosNear(state.links, anchorPos, maxRange) then
            return
        end
        local lx, ly = self:findBestTileNear(state, anchorPos, towardsPos, 1, maxRange)
        if lx and ly then
            if self.room:createConstructionSite(lx, ly, screeps.STRUCTURE.LINK) == screeps.OK then
                local key = RoomPlanner.tileKey(lx, ly)
                state.solid[key] = screeps.STRUCTURE.LINK
                current = current + 1
                state.counts[screeps.STRUCTURE.LINK] = current
                table.insert(state.links, { x = lx, y = ly })
            end
        end
    end

    -- 1. Hub link near storage (or spawn).
    local hubAnchor = state.storagePos or spawn.pos
    placeLinkNear(hubAnchor, spawn.pos, 2)

    -- 2. Controller link.
    if self.room.controller and self.room.controller.pos then
        placeLinkNear(self.room.controller.pos, hubAnchor, 2)
    end

    -- 3. Source links.
    for _, src in ipairs(sources) do
        if src.pos then
            placeLinkNear(src.pos, hubAnchor, 2)
        end
    end
end

---Plan Ramparts protecting Spawn, Storage, and Towers (RCL >= 2).
function RoomPlanner:planRamparts()
    local state = self.state
    if not state then
        return
    end
    local placed = 0
    for _, pos in ipairs(state.keyStructures) do
        if placed >= MAX_RAMPART_SITES_PER_RUN then
            break
        end
        local key = RoomPlanner.tileKey(pos.x, pos.y)
        if not state.hasRampart[key] then
            if self.room:createConstructionSite(pos.x, pos.y, screeps.STRUCTURE.RAMPART) == screeps.OK then
                state.hasRampart[key] = true
                placed = placed + 1
            end
        end
    end
end

---Plan BFS-routed roads connecting Spawn to Sources, Controller, and Storage.
---@param sources Source[]
function RoomPlanner:planRoads(sources)
    local state = self.state
    local spawn = self.spawn
    local terrain = self.terrain
    if not state or not spawn or not spawn.pos or not terrain then
        return
    end

    ---@type (PlanCoord|RoomPosition)[]
    local targets = {}
    for _, src in ipairs(sources) do
        if src.pos then
            table.insert(targets, src.pos)
        end
    end
    if self.room.controller and self.room.controller.pos then
        table.insert(targets, self.room.controller.pos)
    end
    if state.storagePos then
        table.insert(targets, state.storagePos)
    end

    local roadsPlaced = 0
    for _, targetPos in ipairs(targets) do
        if roadsPlaced >= MAX_ROAD_SITES_PER_RUN then
            break
        end
        local path = self:findRoadPath(spawn.pos, targetPos)
        for _, step in ipairs(path) do
            if roadsPlaced >= MAX_ROAD_SITES_PER_RUN then
                break
            end
            local key = RoomPlanner.tileKey(step.x, step.y)
            if not state.hasRoad[key] and not state.solid[key] and terrain:get(step.x, step.y) ~= 1 then
                if self.room:createConstructionSite(step.x, step.y, screeps.STRUCTURE.ROAD) == screeps.OK then
                    state.hasRoad[key] = true
                    roadsPlaced = roadsPlaced + 1
                end
            end
        end
    end
end

-- Room plans are stored in Memory with each position list packed into one
-- string ("x,y[,stype];..."), since every Memory value is paid for on every
-- turn. The decoded plan is kept on the Lua heap, keyed by the Memory table.
local planCache = setmetatable({}, { __mode = "k" }) ---@type table<table, RoomPlan>

---@param t table
---@return integer
local function count(t)
    local n = 0
    for _ in pairs(t) do
        n = n + 1
    end
    return n
end

-- A list packs only if every element is a position: x, y and optional stype.
---@param list table[]
---@return string|nil
local function packPositions(list)
    local parts = {}
    for i, p in ipairs(list) do
        for k in pairs(p) do
            if k ~= "x" and k ~= "y" and k ~= "stype" then
                return nil
            end
        end
        parts[i] = p.stype and (p.x .. "," .. p.y .. "," .. p.stype) or (p.x .. "," .. p.y)
    end
    return table.concat(parts, ";")
end

---@param packed string
---@return table[]
local function unpackPositions(packed)
    local list = {}
    for item in string.gmatch(packed, "[^;]+") do
        local x, y, stype = string.match(item, "^(%d+),(%d+),?(.*)$")
        list[#list + 1] = { x = tonumber(x), y = tonumber(y), stype = stype ~= "" and stype or nil }
    end
    return list
end

---@param plan RoomPlan
---@return table
function RoomPlanner.packPlan(plan)
    local packed, lists = {}, {}
    for k, v in pairs(plan) do
        local str = type(v) == "table" and #v == count(v) and packPositions(v)
        if str then
            packed[k] = str
            lists[#lists + 1] = k
        else
            packed[k] = v
        end
    end
    table.sort(lists)
    packed.packedLists = table.concat(lists, ",")
    return packed
end

---@param packed table
---@return RoomPlan
function RoomPlanner.unpackPlan(packed)
    local plan = {}
    for k, v in pairs(packed) do
        if k ~= "packedLists" then
            plan[k] = v
        end
    end
    for k in string.gmatch(packed.packedLists, "[^,]+") do
        plan[k] = unpackPositions(packed[k])
    end
    return plan
end

---Return the stored plan, packing a freshly published one into Memory.
---@param rmem table
---@return RoomPlan|nil
local function storedPlan(rmem)
    local stored = rmem.plan
    if type(stored) ~= "table" then
        return nil
    end
    if not stored.packedLists then
        local plan = stored
        stored = RoomPlanner.packPlan(plan)
        rmem.plan = stored
        planCache[stored] = plan
        return plan
    end
    local plan = planCache[stored]
    if not plan then
        plan = RoomPlanner.unpackPlan(stored)
        planCache[stored] = plan
    end
    return plan
end

-- Labs keep this far from the storage and terminal, leaving the hub room to work.
local LAB_HUB_CLEARANCE <const> = 2
-- How far from the storage the lab stamp's centre may be.
local LAB_MAX_RANGE <const> = 10

---Choose the lab stamp (lab_stamp.lua) near the storage: on open ground, clear of the hub,
---of the controller's upgrade range, of sources and the mineral, of every structure built or
---planned (a road may run through its road), leaving the ground round it connected.
---@param plan RoomPlan
---@param anchor PlanCoord
---@return PlanCoord[]|nil labs
---@return PlanCoord[]|nil roads
function RoomPlanner:chooseLabStamp(plan, anchor)
    local state, room, terrain = self.state, self.room, self.terrain
    if not state or not terrain then
        return nil, nil
    end
    local taken, roads = {}, {}
    for _, list in ipairs({ plan.extensions, plan.towers, plan.links, plan.containers, plan.perimeter, plan.bays }) do
        for _, pt in ipairs(list or {}) do
            taken[RoomPlanner.tileKey(pt.x, pt.y)] = true
        end
    end
    for _, pt in ipairs({ plan.storage, plan.extractor, plan.mineralContainer }) do
        taken[RoomPlanner.tileKey(pt.x, pt.y)] = true
    end
    for _, pt in ipairs(plan.roads or {}) do
        roads[RoomPlanner.tileKey(pt.x, pt.y)] = true
    end
    local clear = { anchor }
    for k, st in pairs(state.solid) do
        if st == screeps.STRUCTURE.TERMINAL then
            clear[#clear + 1] = { x = k // 50, y = k % 50 }
        end
    end
    local near = {}
    for _, o in ipairs(scanRoom(room, screeps.FIND.SOURCES)) do
        near[#near + 1] = o.pos
    end
    for _, o in ipairs(scanRoom(room, screeps.FIND.MINERALS)) do
        near[#near + 1] = o.pos
    end

    local ctrl = room.controller and room.controller.pos
    ctrl = ctrl and { x = ctrl.x, y = ctrl.y }
    local function ground(x, y)
        return RoomPlanner.inBuildBounds(x, y) and terrain:get(x, y) ~= 1
    end
    local function labOK(x, y)
        if not ground(x, y) or (ctrl and RoomPlanner.chebyshev(x, y, ctrl.x, ctrl.y) <= RoomPlanner.UPGRADE_RANGE) then
            return false, false
        end
        local k = RoomPlanner.tileKey(x, y)
        local s = state.solid[k]
        if s == screeps.STRUCTURE.LAB then
            return true, true
        end
        if s or taken[k] or roads[k] or state.hasRoad[k] then
            return false, false
        end
        for _, p in ipairs(clear) do
            if RoomPlanner.chebyshev(x, y, p.x, p.y) < LAB_HUB_CLEARANCE then
                return false, false
            end
        end
        for _, p in ipairs(near) do
            if RoomPlanner.chebyshev(x, y, p.x, p.y) <= 1 then
                return false, false
            end
        end
        return true, false
    end
    local function roadOK(x, y)
        local k = RoomPlanner.tileKey(x, y)
        return ground(x, y) and not state.solid[k] and not taken[k]
    end
    -- The search tries each tile for many placements; work each out once.
    local labSeen, roadSeen = {}, {}
    local function labCached(x, y)
        local k = RoomPlanner.tileKey(x, y)
        local v = labSeen[k]
        if v == nil then
            local ok, has = labOK(x, y)
            v = ok and (has and 2 or 1) or 0
            labSeen[k] = v
        end
        return v > 0, v == 2
    end
    local function roadCached(x, y)
        local k = RoomPlanner.tileKey(x, y)
        local v = roadSeen[k]
        if v == nil then
            v = roadOK(x, y) and true or false
            roadSeen[k] = v
        end
        return v
    end
    ---Whether the open ground round labs stays one piece, searched within 3 tiles of them.
    local function keepsOpen(labs)
        local blocked, minX, minY, maxX, maxY = {}, 49, 49, 0, 0
        for _, p in ipairs(labs) do
            blocked[RoomPlanner.tileKey(p.x, p.y)] = true
            minX, minY, maxX, maxY = math.min(minX, p.x), math.min(minY, p.y), math.max(maxX, p.x), math.max(maxY, p.y)
        end
        local function open(x, y)
            if x < 0 or x > 49 or y < 0 or y > 49 or x < minX - 3 or x > maxX + 3 or y < minY - 3 or y > maxY + 3 then
                return false
            end
            local k = RoomPlanner.tileKey(x, y)
            local s = state.solid[k]
            return terrain:get(x, y) ~= 1 and not blocked[k] and not taken[k]
                and (not s or s == screeps.STRUCTURE.CONTAINER)
        end
        local around, want, start = {}, 0, nil
        for _, p in ipairs(labs) do
            for dx = -1, 1 do
                for dy = -1, 1 do
                    local x, y = p.x + dx, p.y + dy
                    local k = RoomPlanner.tileKey(x, y)
                    if not around[k] and open(x, y) then
                        around[k] = true
                        want = want + 1
                        start = start or k
                    end
                end
            end
        end
        if want <= 1 then
            return true
        end
        local seen, queue, head, found = { [start] = true }, { start }, 1, 1
        while head <= #queue do
            local k = queue[head]
            head = head + 1
            local x, y = k // 50, k % 50
            for dx = -1, 1 do
                for dy = -1, 1 do
                    local nx, ny = x + dx, y + dy
                    local nk = RoomPlanner.tileKey(nx, ny)
                    if not seen[nk] and open(nx, ny) then
                        seen[nk] = true
                        queue[#queue + 1] = nk
                        if around[nk] then
                            found = found + 1
                            if found == want then
                                return true
                            end
                        end
                    end
                end
            end
        end
        return false
    end
    return LabStamp.find(anchor, labCached, roadCached, keepsOpen, LAB_MAX_RANGE)
end

---Keep the lab stamp's tiles from the rest of the plan until its labs are built: other
---structures placed by the checkerboard would take them.
---@param plan? RoomPlan
function RoomPlanner:reserveLabStamp(plan)
    local state = self.state
    if not state or not plan or not plan.labs then
        return
    end
    for _, list in ipairs({ plan.labs, plan.labRoads or {} }) do
        for _, pt in ipairs(list) do
            local k = RoomPlanner.tileKey(pt.x, pt.y)
            if not state.solid[k] then
                state.solid[k] = "labStamp"
            end
        end
    end
end

---Place the labs the RCL allows on the lab stamp, inputs first, and the road through it. The
---stamp is chosen at RCL 6 and kept in the plan; a colony whose memory is lost finds the
---stamp its built labs stand on.
---@param plan? RoomPlan
---@param rcl integer
function RoomPlanner:planLabs(plan, rcl)
    local state = self.state
    local limit = LabStamp.limit(rcl)
    if not state or not plan or limit <= 0 then
        return
    end
    if not plan.labs then
        local anchor = state.storagePos or plan.storage
        if not anchor then
            return
        end
        local labs, roads = self:chooseLabStamp(plan, anchor)
        if not labs or not roads then
            return
        end
        plan.labs, plan.labRoads = labs, roads
        local stored = self.memory and self.memory.plan
        if type(stored) == "table" and stored.packedLists then
            stored.labs, stored.labRoads = packPositions(labs), packPositions(roads)
            stored.packedLists = stored.packedLists .. ",labRoads,labs"
        end
        self:reserveLabStamp(plan)
    end
    local built = state.counts[screeps.STRUCTURE.LAB] or 0
    for _, pt in ipairs(plan.labs) do
        if built >= limit then
            break
        end
        local k = RoomPlanner.tileKey(pt.x, pt.y)
        if state.solid[k] == "labStamp"
            and self.room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.LAB) == screeps.OK then
            state.solid[k] = screeps.STRUCTURE.LAB
            built = built + 1
            state.counts[screeps.STRUCTURE.LAB] = built
        end
    end
    for _, pt in ipairs(plan.labRoads or {}) do
        local k = RoomPlanner.tileKey(pt.x, pt.y)
        if state.solid[k] == "labStamp" and not state.hasRoad[k]
            and self.room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.ROAD) == screeps.OK then
            state.hasRoad[k] = true
        end
    end
end

---Build and cache the full RCL 1-8 room blueprint in room.memory.plan.
---@return RoomPlan|nil
function RoomPlanner:ensurePlan()
    local rmem = self.memory
    local spawn = self.spawn
    local terrain = self.terrain
    if not rmem or not spawn or not spawn.pos or not terrain then
        return nil
    end

    if rmem.layoutDraft then
        local plan=require('hive').advanceRoads(rmem,'plan',spawn,function(pt)return self:findRoadPath(spawn.pos,pt) end)
        if rmem.layoutDraft then return plan end
    end
    local existing = storedPlan(rmem)
    if existing and existing.spawnX == spawn.pos.x and existing.spawnY == spawn.pos.y
        and type(existing.extensions) == "table" and type(existing.bays) == "table" then
        return existing
    end

    local sx, sy = spawn.pos.x, spawn.pos.y
    local sources = scanRoom(self.room, screeps.FIND.SOURCES) ---@type Source[]
    local minerals = scanRoom(self.room, screeps.FIND.MINERALS) ---@type Mineral[]
    local ctrlPos = self.room.controller and self.room.controller.pos or nil

    ---@type RoomPlan
    local plan = {
        spawnX = sx,
        spawnY = sy,
        bays = {},
        containers = {},
        extensions = {},
        towers = {},
        storage = nil,
        extractor = nil,
        mineralContainer = nil,
        links = {},
        ramparts = {},
        perimeter = {},
        roads = {},
        lastTick = screeps.Game.time or 0,
        rcl = (self.room.controller and self.room.controller.level) or 1,
    }

    local reserved = {}
    reserved[RoomPlanner.tileKey(sx, sy)] = screeps.STRUCTURE.SPAWN
    local vState = { solid = reserved }

    -- Sources, the controller and the mineral block movement like structures do.
    local fixed = {} ---@type table<integer, boolean>
    for _, o in ipairs(sources) do
        fixed[RoomPlanner.tileKey(o.pos.x, o.pos.y)] = true
    end
    for _, o in ipairs(minerals) do
        fixed[RoomPlanner.tileKey(o.pos.x, o.pos.y)] = true
    end
    if ctrlPos then
        fixed[RoomPlanner.tileKey(ctrlPos.x, ctrlPos.y)] = true
    end

    -- Open ground before anything is built, each tile read once when first asked about:
    -- terrain:get crosses into the engine.
    local ground = setmetatable({}, {
        __index = function(t, k)
            local open = terrain:get(k // 50, k % 50) ~= 1 and not fixed[k]
            rawset(t, k, open)
            return open
        end,
    }) ---@type table<integer, boolean>

    ---Whether creeps can stand on (x, y) once the plan and the tiles in extra are built.
    ---@param extra table<integer, boolean>
    local function walkable(x, y, extra)
        if x < 0 or x > 49 or y < 0 or y > 49 then
            return false
        end
        local k = RoomPlanner.tileKey(x, y)
        if not ground[k] or extra[k] then
            return false
        end
        local r = reserved[k]
        return r == nil or r == screeps.STRUCTURE.CONTAINER or r == screeps.STRUCTURE.RAMPART
    end

    ---Whether building on the tiles in extra leaves the open ground around them connected:
    ---a layout that splits it seals off sources, extensions or whole parts of the room, and
    ---the creeps sent there wait out their lives. Only the ground within 2 tiles is searched,
    ---to keep planning inside one tick's CPU; ground joined only by a longer way round counts
    ---as split, so the tiles stay free.
    ---@param extra table<integer, boolean>
    ---@return boolean
    local function keepsConnected(extra)
        local around, minX, minY, maxX, maxY = {}, 49, 49, 0, 0
        for k in pairs(extra) do
            local x, y = k // 50, k % 50
            minX, minY, maxX, maxY = math.min(minX, x), math.min(minY, y), math.max(maxX, x), math.max(maxY, y)
            for dx = -1, 1 do
                for dy = -1, 1 do
                    local nx, ny = x + dx, y + dy
                    if walkable(nx, ny, extra) then
                        around[RoomPlanner.tileKey(nx, ny)] = true
                    end
                end
            end
        end
        local want = 0
        local start
        for k in pairs(around) do
            want = want + 1
            start = start or k
        end
        if want <= 1 then
            return true
        end
        local pad = 2
        local seen, queue, head, found = { [start] = true }, { start }, 1, 1
        while head <= #queue do
            local k = queue[head]
            head = head + 1
            local x, y = k // 50, k % 50
            for dx = -1, 1 do
                for dy = -1, 1 do
                    local nx, ny = x + dx, y + dy
                    local nk = RoomPlanner.tileKey(nx, ny)
                    if not seen[nk] and nx >= minX - pad and nx <= maxX + pad and ny >= minY - pad
                        and ny <= maxY + pad and walkable(nx, ny, extra) then
                        seen[nk] = true
                        queue[#queue + 1] = nk
                        if around[nk] then
                            found = found + 1
                            if found == want then
                                return true
                            end
                        end
                    end
                end
            end
        end
        return false
    end

    -- 1. Source containers + controller container.
    for _, src in ipairs(sources) do
        if src.pos then
            local cx, cy = self:findBestTileNear(vState, src.pos, spawn.pos, 1, 1)
            if cx and cy then
                reserved[RoomPlanner.tileKey(cx, cy)] = screeps.STRUCTURE.CONTAINER
                table.insert(plan.containers, { x = cx, y = cy })
            end
        end
    end
    if ctrlPos then
        local cx, cy = self:findBestTileNear(vState, ctrlPos, spawn.pos, 1, 2)
        if cx and cy then
            reserved[RoomPlanner.tileKey(cx, cy)] = screeps.STRUCTURE.CONTAINER
            table.insert(plan.containers, { x = cx, y = cy })
        end
    end

    -- 2. Storage near spawn towards controller.
    local stx, sty = self:findBestTileNear(vState, spawn.pos, ctrlPos, 2, 4)
    if stx and sty then
        reserved[RoomPlanner.tileKey(stx, sty)] = screeps.STRUCTURE.STORAGE
        plan.storage = { x = stx, y = sty }
    end

    -- 3. Up to 6 towers near spawn (checkerboard first, fallback open tiles).
    ---@param list PlanCoord[]
    ---@param maxCount integer
    ---@param minR integer
    ---@param maxR integer
    ---@param checkerOnly boolean
    ---@param avoidAnchors boolean
    local function collectCheckerboard(list, maxCount, minR, maxR, checkerOnly, avoidAnchors)
        for r = minR, maxR do
            for dx = -r, r do
                for dy = -r, r do
                    if #list >= maxCount then
                        return
                    end
                    if math.max(math.abs(dx), math.abs(dy)) == r then
                        local okPattern = (not checkerOnly) or ((math.abs(dx + dy) % 2) == 0)
                        if okPattern then
                            local x = sx + dx
                            local y = sy + dy
                            if RoomPlanner.inBuildBounds(x, y) then
                                local key = RoomPlanner.tileKey(x, y)
                                if not reserved[key] and terrain:get(x, y) ~= 1 then
                                    local blocked = false
                                    if avoidAnchors then
                                        if ctrlPos and RoomPlanner.chebyshev(x, y, ctrlPos.x, ctrlPos.y) <= RoomPlanner.UPGRADE_RANGE then
                                            blocked = true
                                        end
                                        if not blocked then
                                            for _, src in ipairs(sources) do
                                                if src.pos and RoomPlanner.chebyshev(x, y, src.pos.x, src.pos.y) <= 1 then
                                                    blocked = true
                                                    break
                                                end
                                            end
                                        end
                                    end
                                    if not blocked and keepsConnected({ [key] = true }) then
                                        reserved[key] = true
                                        table.insert(list, { x = x, y = y })
                                    end
                                end
                            end
                        end
                    end
                end
            end
        end
    end

    collectCheckerboard(plan.towers, 6, 2, 6, true, true)
    if #plan.towers < 6 then
        collectCheckerboard(plan.towers, 6, 2, 7, false, true)
    end

    -- 4. Links: hub link near storage/spawn, controller link, source links.
    local hubAnchor = plan.storage or spawn.pos
    ---@param anchorPos? PlanCoord|RoomPosition
    ---@param towardsPos? PlanCoord|RoomPosition
    ---@param maxRange integer
    local function addPlannedLink(anchorPos, towardsPos, maxRange)
        if #plan.links >= 6 or not anchorPos then
            return
        end
        local lx, ly = self:findBestTileNear(vState, anchorPos, towardsPos, 1, maxRange)
        if lx and ly then
            reserved[RoomPlanner.tileKey(lx, ly)] = screeps.STRUCTURE.LINK
            table.insert(plan.links, { x = lx, y = ly })
        end
    end
    addPlannedLink(hubAnchor, spawn.pos, 2)
    if ctrlPos then
        addPlannedLink(ctrlPos, hubAnchor, 2)
    end
    for _, src in ipairs(sources) do
        if src.pos then
            addPlannedLink(src.pos, hubAnchor, 2)
        end
    end

    -- 4b. Mineral extractor + container (built at RCL >= 6).
    local mineral = minerals[1]
    if mineral and mineral.pos then
        plan.extractor = { x = mineral.pos.x, y = mineral.pos.y }
        reserved[RoomPlanner.tileKey(mineral.pos.x, mineral.pos.y)] = screeps.STRUCTURE.EXTRACTOR
        local mcx, mcy = self:findBestTileNear(vState, mineral.pos, hubAnchor, 1, 1)
        if mcx and mcy then
            plan.mineralContainer = { x = mcx, y = mcy }
            reserved[RoomPlanner.tileKey(mcx, mcy)] = screeps.STRUCTURE.CONTAINER
        end
    end

    -- 5. HiveMind 3x3 Extension Bays around spawn (hauler stands at center, fills up to 7 extensions),
    --    falling back to checkerboard extensions for any remaining slots up to 60.
    local bayRoadTiles = {} ---@type table<integer, boolean>
    local function isAnchorNear(x, y)
        -- A bay is its centre and the ring round it.
        if ctrlPos and RoomPlanner.chebyshev(x, y, ctrlPos.x, ctrlPos.y) <= RoomPlanner.UPGRADE_RANGE + 1 then
            return true
        end
        for _, src in ipairs(sources) do
            if src.pos and RoomPlanner.chebyshev(x, y, src.pos.x, src.pos.y) <= 1 then
                return true
            end
        end
        if mineral and mineral.pos and RoomPlanner.chebyshev(x, y, mineral.pos.x, mineral.pos.y) <= 1 then
            return true
        end
        return false
    end

    for r = 3, 12 do
        if #plan.extensions >= 60 then
            break
        end
        for dx = -r, r do
            for dy = -r, r do
                if #plan.extensions >= 60 then
                    break
                end
                if math.max(math.abs(dx), math.abs(dy)) == r and (dx % 3 == 0) and (dy % 3 == 0) then
                    local bx, by = sx + dx, sy + dy
                    if bx >= 5 and bx <= 44 and by >= 5 and by <= 44 then
                        local cKey = RoomPlanner.tileKey(bx, by)
                        if not reserved[cKey] and not bayRoadTiles[cKey] and terrain:get(bx, by) ~= 1 and not isAnchorNear(bx, by) then
                            local freeNeighbors = {} ---@type PlanCoord[]
                            local bestEntryIdx = nil
                            local bestEntryDist = math.maxinteger
                            for ndx = -1, 1 do
                                for ndy = -1, 1 do
                                    if ndx ~= 0 or ndy ~= 0 then
                                        local nx, ny = bx + ndx, by + ndy
                                        local nKey = RoomPlanner.tileKey(nx, ny)
                                        if RoomPlanner.inBuildBounds(nx, ny) and not reserved[nKey] and not bayRoadTiles[nKey]
                                            and terrain:get(nx, ny) ~= 1 and not isAnchorNear(nx, ny) then
                                            table.insert(freeNeighbors, { x = nx, y = ny })
                                            local d = RoomPlanner.chebyshev(nx, ny, sx, sy)
                                            if d < bestEntryDist then
                                                bestEntryDist = d
                                                bestEntryIdx = #freeNeighbors
                                            end
                                        end
                                    end
                                end
                            end
                            local bayTiles = {} ---@type table<integer, boolean>
                            for idx, nb in ipairs(freeNeighbors) do
                                if idx ~= bestEntryIdx then
                                    bayTiles[RoomPlanner.tileKey(nb.x, nb.y)] = true
                                end
                            end
                            if #freeNeighbors >= 6 and bestEntryIdx and keepsConnected(bayTiles) then
                                bayRoadTiles[cKey] = true
                                table.insert(plan.bays, { x = bx, y = by })
                                local entry = freeNeighbors[bestEntryIdx]
                                bayRoadTiles[RoomPlanner.tileKey(entry.x, entry.y)] = true
                                for idx, nb in ipairs(freeNeighbors) do
                                    if idx ~= bestEntryIdx and #plan.extensions < 60 then
                                        reserved[RoomPlanner.tileKey(nb.x, nb.y)] = screeps.STRUCTURE.EXTENSION
                                        table.insert(plan.extensions, nb)
                                    end
                                end
                            end
                        end
                    end
                end
            end
        end
    end
    if #plan.extensions < 60 then
        collectCheckerboard(plan.extensions, 60, 2, 12, true, true)
    end

    -- 6. Ramparts over Spawn, Storage, and planned Towers.
    table.insert(plan.ramparts, { x = sx, y = sy })
    if plan.storage then
        table.insert(plan.ramparts, { x = plan.storage.x, y = plan.storage.y })
    end
    for _, pt in ipairs(plan.towers) do
        table.insert(plan.ramparts, { x = pt.x, y = pt.y })
    end

    -- 6b. Exit walls are planned when they are built, at RCL 4: RoomPlanner.planPerimeter.

    -- 7. BFS-routed roads connecting Spawn to Sources, Controller, Storage, Mineral, and Extension Bays.
    local roadSeen = {}
    for k in pairs(bayRoadTiles) do
        local rx, ry = k // 50, k % 50
        if not roadSeen[k] and not reserved[k] and terrain:get(rx, ry) ~= 1 then
            roadSeen[k] = true
            table.insert(plan.roads, { x = rx, y = ry })
        end
    end
    ---@type (PlanCoord|RoomPosition)[]
    local targets = {}
    for _, src in ipairs(sources) do
        if src.pos then
            table.insert(targets, src.pos)
        end
    end
    if ctrlPos then
        table.insert(targets, ctrlPos)
    end
    if plan.storage then
        table.insert(targets, plan.storage)
    end
    if plan.mineralContainer then
        table.insert(targets, plan.mineralContainer)
    end
    for _, bay in ipairs(plan.bays) do
        table.insert(targets, bay)
    end

    local draft={plan=plan,goals={},cursor=1,used={}}
    for k in pairs(reserved) do draft.used[(k//50)..':'..(k%50)]=true end
    for _,p in ipairs(plan.roads) do draft.used[p.x..':'..p.y]=true end
    for _,p in ipairs(targets) do draft.goals[#draft.goals+1]={x=p.x,y=p.y,roomName=self.room.name} end
    rmem.layoutDraft=draft
    return existing
end

---The exit walls for plan: a line of walls two tiles in from each stretch of exit, with a
---rampart gate where there is open ground on both sides. Planned on its own, when the room
---reaches RCL 4, because the check that the walls cut nothing off searches the whole room,
---too much to add to the tick that plans the rest.
---@param room Room
---@param terrain RoomTerrain
---@param plan RoomPlan
---@return PerimeterSlot[]
function RoomPlanner.planPerimeter(room, terrain, plan)
    local WALL, RAMPART, ROAD = screeps.STRUCTURE.WALL, screeps.STRUCTURE.RAMPART, screeps.STRUCTURE.ROAD
    local perimeter = {} ---@type PerimeterSlot[]

    -- Tiles the plan builds on: true where creeps cannot pass, ROAD where they can.
    local reserved = {} ---@type table<integer, boolean|string>
    local function mark(list, value)
        for _, pt in ipairs(list or {}) do
            reserved[RoomPlanner.tileKey(pt.x, pt.y)] = value
        end
    end
    mark(plan.extensions, true)
    mark(plan.towers, true)
    mark(plan.links, true)
    mark({ plan.storage }, true)
    mark({ { x = plan.spawnX, y = plan.spawnY } }, true)
    for _, find in ipairs({ screeps.FIND.SOURCES, screeps.FIND.MINERALS }) do
        for _, o in ipairs(scanRoom(room, find)) do
            reserved[RoomPlanner.tileKey(o.pos.x, o.pos.y)] = true
        end
    end
    if room.controller then
        reserved[RoomPlanner.tileKey(room.controller.pos.x, room.controller.pos.y)] = true
    end
    mark(plan.roads, ROAD)
    mark(plan.containers, ROAD)
    mark({ plan.mineralContainer }, ROAD)

    local ground = {} ---@type table<integer, boolean>
    for x = 0, 49 do
        for y = 0, 49 do
            ground[RoomPlanner.tileKey(x, y)] = terrain:get(x, y) ~= 1
        end
    end
    local function passableAt(k)
        local r = reserved[k]
        return ground[k] and (r == nil or r == ROAD or r == RAMPART)
    end

    ---Open ground reachable from the spawn with the plan and the walls so far built.
    ---@return table<integer, boolean>
    local function reachable()
        local k0 = RoomPlanner.tileKey(plan.spawnX, plan.spawnY)
        local seen, queue, n, head = { [k0] = true }, { k0 }, 1, 1
        while head <= n do
            local k = queue[head]
            head = head + 1
            local x, y = k // 50, k % 50
            for dx = -1, 1 do
                local nx = x + dx
                if nx >= 0 and nx <= 49 then
                    for dy = -1, 1 do
                        local ny = y + dy
                        local nk = nx * 50 + ny
                        if ny >= 0 and ny <= 49 and not seen[nk] and passableAt(nk) then
                            seen[nk] = true
                            n = n + 1
                            queue[n] = nk
                        end
                    end
                end
            end
        end
        seen[k0] = nil
        return seen
    end

    local perimSeen = {} ---@type table<integer, boolean>
    local function addPerim(x, y, stype)
        if not RoomPlanner.inBuildBounds(x, y) then
            return
        end
        local k = RoomPlanner.tileKey(x, y)
        if perimSeen[k] or not ground[k] or reserved[k] == true then
            return
        end
        -- A wall would cut a planned road; a rampart keeps it.
        if reserved[k] == ROAD then
            stype = RAMPART
        end
        perimSeen[k] = true
        reserved[k] = stype
        table.insert(perimeter, { x = x, y = y, stype = stype })
    end
    -- A gate tile must have open ground beside it both inward and outward, or the gate opens
    -- onto rock and the wall seals the exit.
    local function openAt(isHorizontal, p, line)
        local x, y = isHorizontal and p or line, isHorizontal and line or p
        return x >= 0 and x <= 49 and y >= 0 and y <= 49 and terrain:get(x, y) ~= 1
    end
    local function passable(isHorizontal, p, innerCoord, inward)
        if not openAt(isHorizontal, p, innerCoord) then
            return false
        end
        local into, out = false, false
        for q = p - 1, p + 1 do
            into = into or openAt(isHorizontal, q, innerCoord + inward)
            out = out or openAt(isHorizontal, q, innerCoord - inward)
        end
        return into and out
    end
    local function fortifyEdge(isHorizontal, edgeCoord, innerCoord)
        local inward = edgeCoord == 0 and 1 or -1
        local runStart = nil
        for i = 1, 48 do
            local ex, ey = isHorizontal and i or edgeCoord, isHorizontal and edgeCoord or i
            local open = terrain:get(ex, ey) ~= 1
            if open and not runStart then
                runStart = i
            elseif (not open or i == 48) and runStart then
                local runEnd = open and i or (i - 1)
                local mid = (runStart + runEnd) // 2
                local lo = math.max(2, runStart - 2)
                local hi = math.min(47, runEnd + 2)
                local gate = mid
                for p = lo, hi do
                    if passable(isHorizontal, p, innerCoord, inward)
                        and (not passable(isHorizontal, gate, innerCoord, inward) or math.abs(p - mid) < math.abs(gate - mid)) then
                        gate = p
                    end
                end
                for p = lo, hi do
                    local px = isHorizontal and p or innerCoord
                    local py = isHorizontal and innerCoord or p
                    local stype = (math.abs(p - gate) <= 1) and screeps.STRUCTURE.RAMPART or screeps.STRUCTURE.WALL
                    addPerim(px, py, stype)
                end
                runStart = nil
            end
        end
    end
    local before = reachable()
    fortifyEdge(true, 0, 2)
    fortifyEdge(true, 49, 47)
    fortifyEdge(false, 0, 2)
    fortifyEdge(false, 49, 47)
    -- Walls that cut off ground the spawn reached before become ramparts, which our creeps
    -- cross: those between the ground cut off and the ground still reached.
    for _ = 1, 10 do
        local now = reachable()
        local opened = false
        for _, slot in ipairs(perimeter) do
            if slot.stype == WALL then
                local lost, kept = false, false
                for dx = -1, 1 do
                    for dy = -1, 1 do
                        local nk = RoomPlanner.tileKey(slot.x + dx, slot.y + dy)
                        if now[nk] then
                            kept = true
                        elseif before[nk] and passableAt(nk) then
                            lost = true
                        end
                    end
                end
                if lost and kept then
                    slot.stype = RAMPART
                    reserved[RoomPlanner.tileKey(slot.x, slot.y)] = RAMPART
                    opened = true
                end
            end
        end
        if not opened then
            break
        end
    end
    return perimeter
end

---Plan structures and place construction sites for this room at the given RCL.
---@param rcl integer
function RoomPlanner:plan(rcl)
    local room = self.room
    local spawn = self.spawn
    local terrain = self.terrain
    if not room or not spawn or not spawn.pos or not terrain then
        return
    end

    local plan = self:ensurePlan()
    if not plan and self.memory.layoutDraft then return end
    if plan then
        plan.lastTick = screeps.Game.time or 0
        plan.rcl = rcl
        local stored = self.memory.plan
        if type(stored) == "table" then
            stored.lastTick, stored.rcl = plan.lastTick, rcl
        end
    end

    if rcl < 2 then
        return
    end

    local state = self:scanRoomState()
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    self:reserveLabStamp(plan)

    -- 1. Source and controller containers (RCL >= 2).
    if plan and plan.containers and #plan.containers > 0 then
        for _, pt in ipairs(plan.containers) do
            local key = RoomPlanner.tileKey(pt.x, pt.y)
            if not state.solid[key] then
                if room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.CONTAINER) == screeps.OK then
                    state.solid[key] = screeps.STRUCTURE.CONTAINER
                    table.insert(state.containers, { x = pt.x, y = pt.y })
                end
            end
        end
    else
        self:planContainers(sources)
    end

    -- 2. Checkerboard extensions scaling RCL 2-8.
    local maxExt = RoomPlanner.EXTENSION_LIMITS[rcl] or 0
    local curExt = state.counts[screeps.STRUCTURE.EXTENSION] or 0
    if curExt < maxExt then
        local toPlace = math.min(MAX_EXT_SITES_PER_RUN, maxExt - curExt)
        local placed = 0
        if plan and plan.extensions then
            for _, pt in ipairs(plan.extensions) do
                if placed >= toPlace then
                    break
                end
                local key = RoomPlanner.tileKey(pt.x, pt.y)
                -- Plans made before upgrade range was kept clear still hold tiles in it.
                if not state.solid[key] and terrain:get(pt.x, pt.y) ~= 1 and not RoomPlanner.inUpgradeRange(room, pt.x, pt.y) then
                    if room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.EXTENSION) == screeps.OK then
                        state.solid[key] = screeps.STRUCTURE.EXTENSION
                        state.counts[screeps.STRUCTURE.EXTENSION] = (state.counts[screeps.STRUCTURE.EXTENSION] or 0) + 1
                        placed = placed + 1
                    end
                end
            end
        end
        if placed < toPlace then
            self:placeCheckerboardNear(spawn.pos, screeps.STRUCTURE.EXTENSION, toPlace - placed, 2, 12, true)
        end
    end

    -- 3. Towers scaling RCL 3-8.
    local maxTowers = RoomPlanner.TOWER_LIMITS[rcl] or 0
    local curTowers = state.counts[screeps.STRUCTURE.TOWER] or 0
    if curTowers < maxTowers then
        local needed = maxTowers - curTowers
        local placed = 0
        if plan and plan.towers then
            for _, pt in ipairs(plan.towers) do
                if placed >= needed then
                    break
                end
                local key = RoomPlanner.tileKey(pt.x, pt.y)
                if not state.solid[key] and terrain:get(pt.x, pt.y) ~= 1 and not RoomPlanner.inUpgradeRange(room, pt.x, pt.y) then
                    if room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.TOWER) == screeps.OK then
                        state.solid[key] = screeps.STRUCTURE.TOWER
                        state.counts[screeps.STRUCTURE.TOWER] = (state.counts[screeps.STRUCTURE.TOWER] or 0) + 1
                        table.insert(state.keyStructures, { x = pt.x, y = pt.y })
                        placed = placed + 1
                    end
                end
            end
        end
        if placed < needed then
            local extra = self:placeCheckerboardNear(spawn.pos, screeps.STRUCTURE.TOWER, needed - placed, 2, 6, true)
            placed = placed + extra
            if placed < needed then
                self:placeCheckerboardNear(spawn.pos, screeps.STRUCTURE.TOWER, needed - placed, 2, 7, false)
            end
        end
    end

    -- 4. Storage at RCL >= 4.
    if rcl >= 4 then
        if plan and plan.storage and (state.counts[screeps.STRUCTURE.STORAGE] or 0) < 1 then
            local key = RoomPlanner.tileKey(plan.storage.x, plan.storage.y)
            if not state.solid[key] then
                if room:createConstructionSite(plan.storage.x, plan.storage.y, screeps.STRUCTURE.STORAGE) == screeps.OK then
                    state.solid[key] = screeps.STRUCTURE.STORAGE
                    state.counts[screeps.STRUCTURE.STORAGE] = 1
                    state.storagePos = { x = plan.storage.x, y = plan.storage.y }
                    table.insert(state.keyStructures, state.storagePos)
                end
            end
        else
            self:planStorage()
        end
    end

    -- 4b. Terminal beside the storage at RCL >= 6.
    if rcl >= 6 then
        self:planTerminal(plan)
    end

    -- 4b'. Factory beside the storage at RCL >= 7.
    if rcl >= 7 then
        self:planFactory(plan)
    end

    -- 4b''. The second and third spawns near the storage at RCL 8.
    if rcl >= 8 then
        self:planSpawns(plan)
    end

    -- 4b'''. Power spawn beside the storage and observer near it at RCL 8.
    if rcl >= 8 then
        self:planPower(plan)
    end

    -- 4c. Labs on the lab stamp at RCL >= 6.
    if rcl >= 6 then
        self:planLabs(plan, rcl)
    end

    -- 5. Links at RCL >= 5.
    if rcl >= 5 then
        local linkLimit = RoomPlanner.LINK_LIMITS[rcl] or 0
        local curLinks = state.counts[screeps.STRUCTURE.LINK] or 0
        if plan and plan.links and curLinks < linkLimit then
            for _, pt in ipairs(plan.links) do
                if curLinks >= linkLimit then
                    break
                end
                local key = RoomPlanner.tileKey(pt.x, pt.y)
                if not state.solid[key] then
                    if room:createConstructionSite(pt.x, pt.y, screeps.STRUCTURE.LINK) == screeps.OK then
                        state.solid[key] = screeps.STRUCTURE.LINK
                        curLinks = curLinks + 1
                        state.counts[screeps.STRUCTURE.LINK] = curLinks
                        table.insert(state.links, { x = pt.x, y = pt.y })
                    end
                end
            end
        else
            self:planLinks(sources, rcl)
        end
    end

    -- 5b. Mineral Extractor & container at RCL >= 6.
    if rcl >= 6 and plan then
        if plan.extractor and (state.counts[screeps.STRUCTURE.EXTRACTOR] or 0) < 1 then
            local key = RoomPlanner.tileKey(plan.extractor.x, plan.extractor.y)
            if state.solid[key] ~= screeps.STRUCTURE.EXTRACTOR then
                if room:createConstructionSite(plan.extractor.x, plan.extractor.y, screeps.STRUCTURE.EXTRACTOR) == screeps.OK then
                    state.solid[key] = screeps.STRUCTURE.EXTRACTOR
                    state.counts[screeps.STRUCTURE.EXTRACTOR] = 1
                end
            end
        end
        if plan.mineralContainer then
            local key = RoomPlanner.tileKey(plan.mineralContainer.x, plan.mineralContainer.y)
            if not state.solid[key] then
                if room:createConstructionSite(plan.mineralContainer.x, plan.mineralContainer.y, screeps.STRUCTURE.CONTAINER) == screeps.OK then
                    state.solid[key] = screeps.STRUCTURE.CONTAINER
                    table.insert(state.containers, { x = plan.mineralContainer.x, y = plan.mineralContainer.y })
                end
            end
        end
    end

    -- 6. Ramparts over key structures at RCL >= 2 (protects Spawn1 from early raids).
    if rcl >= 2 then
        self:planRamparts()
    end

    -- 6b. Exit-chokepoint perimeter fortifications at RCL >= 4.
    if rcl >= 4 and plan and not plan.perimeterPlanned then
        plan.perimeter = RoomPlanner.planPerimeter(room, terrain, plan)
        plan.perimeterPlanned = true
        local stored = self.memory.plan
        if type(stored) == "table" then
            stored.perimeter = packPositions(plan.perimeter)
            stored.perimeterPlanned = true
        end
    end
    if rcl >= 4 and plan and plan.perimeter and #plan.perimeter > 0 then
        local perimPlaced = 0
        for _, slot in ipairs(plan.perimeter) do
            if perimPlaced >= MAX_PERIMETER_SITES_PER_RUN then
                break
            end
            local key = RoomPlanner.tileKey(slot.x, slot.y)
            local already = (slot.stype == screeps.STRUCTURE.RAMPART and state.hasRampart[key])
                or (slot.stype == screeps.STRUCTURE.WALL and state.solid[key])
            if not already and terrain:get(slot.x, slot.y) ~= 1 then
                if room:createConstructionSite(slot.x, slot.y, slot.stype) == screeps.OK then
                    if slot.stype == screeps.STRUCTURE.RAMPART then
                        state.hasRampart[key] = true
                    else
                        state.solid[key] = slot.stype
                    end
                    perimPlaced = perimPlaced + 1
                end
            end
        end
    end

    -- 7. BFS-routed roads connecting Spawn, Sources, Controller, Storage.
    if plan and plan.roads and #plan.roads > 0 then
        local roadsPlaced = 0
        for _, step in ipairs(plan.roads) do
            if roadsPlaced >= MAX_ROAD_SITES_PER_RUN then
                break
            end
            local key = RoomPlanner.tileKey(step.x, step.y)
            if not state.hasRoad[key] and not state.solid[key] and terrain:get(step.x, step.y) ~= 1 then
                if room:createConstructionSite(step.x, step.y, screeps.STRUCTURE.ROAD) == screeps.OK then
                    state.hasRoad[key] = true
                    roadsPlaced = roadsPlaced + 1
                end
            end
        end
    else
        self:planRoads(sources)
    end
end


-- Room wrappers last one tick. A queued site is not visible to the next pioneer yet.
local spawnChecked <const> = {}

---Place an initial Spawn construction site in a newly claimed room that has no Spawn yet.
---@param room Room
function RoomPlanner.placeInitialSpawn(room)
    if not room or not room.controller or not room.controller.my or room[spawnChecked] then
        return
    end
    room[spawnChecked] = true
    local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
    if #spawns > 0 then
        return
    end
    local sites = scanRoom(room, screeps.FIND.CONSTRUCTION_SITES) ---@type ConstructionSite[]
    local blocked = {}
    local function block(pos)
        blocked[RoomPlanner.tileKey(pos.x, pos.y)] = true
    end
    for _, s in ipairs(sites) do
        if s.my and s.structureType == screeps.STRUCTURE.SPAWN then
            return
        end
        block(s.pos)
    end
    local terrain = room:getTerrain()
    if not terrain then
        return
    end
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    local ctrlPos = room.controller.pos
    block(ctrlPos)
    for _, src in ipairs(sources) do block(src.pos) end
    for _, mineral in ipairs(scanRoom(room, screeps.FIND.MINERALS)) do block(mineral.pos) end
    for _, structure in ipairs(scanRoom(room, screeps.FIND.STRUCTURES)) do
        if structure.structureType ~= screeps.STRUCTURE.RAMPART then block(structure.pos) end
    end
    local bestX, bestY = nil, nil
    local bestScore = math.maxinteger
    for x = 8, 41 do
        for y = 8, 41 do
            if not blocked[RoomPlanner.tileKey(x, y)] and terrain:get(x, y) == 0 then
                -- Ensure a 3x3 open neighborhood around the spawn.
                local openNeighbors = 0
                for dx = -1, 1 do
                    for dy = -1, 1 do
                        if (dx ~= 0 or dy ~= 0) and terrain:get(x + dx, y + dy) ~= 1 then
                            openNeighbors = openNeighbors + 1
                        end
                    end
                end
                if openNeighbors >= 7 then
                    local score = 0
                    if ctrlPos then
                        local cd = RoomPlanner.chebyshev(x, y, ctrlPos.x, ctrlPos.y)
                        if cd < 3 then
                            score = score + 50
                        end
                        score = score + cd
                    end
                    for _, src in ipairs(sources) do
                        if src.pos then
                            local sd = RoomPlanner.chebyshev(x, y, src.pos.x, src.pos.y)
                            if sd < 3 then
                                score = score + 50
                            end
                            score = score + sd
                        end
                    end
                    if score < bestScore then
                        bestScore = score
                        bestX, bestY = x, y
                    end
                end
            end
        end
    end
    if bestX and bestY then
        room:createConstructionSite(bestX, bestY, screeps.STRUCTURE.SPAWN)
    end
end

---Plan containers and roads inside an unowned remote mining room toward homeRoomName.
---@param room Room
---@param homeRoomName string
function RoomPlanner.planRemoteRoom(room, homeRoomName)
    if not room or not homeRoomName then
        return
    end
    local terrain = room:getTerrain()
    if not terrain then
        return
    end
    local sites = scanRoom(room, screeps.FIND.MY_CONSTRUCTION_SITES) ---@type ConstructionSite[]
    if #sites >= MAX_REMOTE_SITES then
        return
    end

    local planner = RoomPlanner.new(room)
    local state = planner:scanRoomState()
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    if #sources == 0 then
        return
    end

    -- Locate the closest exit tile back toward homeRoomName as the road anchor.
    local exitDir = room:findExitTo(homeRoomName)
    local exitAnchor = { x = 25, y = 25 } ---@type PlanCoord
    if type(exitDir) == "number" and exitDir > 0 then
        local exits = scanRoom(room, exitDir) ---@type RoomPosition[]
        if #exits > 0 then
            local mid = exits[(#exits + 1) // 2]
            exitAnchor = { x = mid.x, y = mid.y }
        end
    end

    local placed = 0
    local containerAnchors = {} ---@type PlanCoord[]
    for _, src in ipairs(sources) do
        if src.pos then
            if RoomPlanner.hasPosNear(state.containers, src.pos, 1) then
                table.insert(containerAnchors, { x = src.pos.x, y = src.pos.y })
            else
                local cx, cy = planner:findBestTileNear(state, src.pos, exitAnchor, 1, 1)
                if cx and cy and (#sites + placed) < MAX_REMOTE_SITES then
                    if room:createConstructionSite(cx, cy, screeps.STRUCTURE.CONTAINER) == screeps.OK then
                        state.solid[RoomPlanner.tileKey(cx, cy)] = screeps.STRUCTURE.CONTAINER
                        table.insert(state.containers, { x = cx, y = cy })
                        table.insert(containerAnchors, { x = cx, y = cy })
                        placed = placed + 1
                    end
                end
            end
        end
    end

    -- Route roads from each remote source container to the home exit.
    local roadsPlaced = 0
    for _, anchor in ipairs(containerAnchors) do
        if roadsPlaced >= 4 or (#sites + placed) >= MAX_REMOTE_SITES then
            break
        end
        local path = planner:findRoadPath(anchor, exitAnchor)
        for _, step in ipairs(path) do
            if roadsPlaced >= 4 or (#sites + placed) >= MAX_REMOTE_SITES then
                break
            end
            local key = RoomPlanner.tileKey(step.x, step.y)
            if RoomPlanner.inBuildBounds(step.x, step.y) and not state.hasRoad[key] and not state.solid[key] and terrain:get(step.x, step.y) ~= 1 then
                if room:createConstructionSite(step.x, step.y, screeps.STRUCTURE.ROAD) == screeps.OK then
                    state.hasRoad[key] = true
                    roadsPlaced = roadsPlaced + 1
                    placed = placed + 1
                end
            end
        end
    end
end

---Static convenience entry point: plan structures for a room at the given RCL.
---@param room Room
---@param rcl integer
function RoomPlanner.planRoom(room, rcl)
    if not room then
        return
    end
    RoomPlanner.new(room):plan(rcl)
end


return RoomPlanner
