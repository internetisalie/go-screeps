-- roles.lua: Object-oriented colony creep role behaviors for Screeps.
-- Roles: harvester, miner, hauler, upgrader, builder, defender, scout, remoteHarvester, remoteHauler, remoteBuilder, mineralHarvester, assault, dismantler, healer.

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local runBuilderOrder <const> = require("builder_orders")
local RoomPlanner <const> = require("planner")
local energyPlan <const> = require("energy_plan")
local sourceSeats <const> = require("source_seats")
local Hub <const> = require("hub")
local Labs <const> = require("labs")
local travelOpts <const> = { reusePath = 5 } -- Short routes to worker and hauler targets.
-- A miner with this many ticks to live or fewer is being replaced (PRESPAWN_TTL.miner in colony.lua).
local MINER_HANDOVER <const> = 80
local NO_PATH_BACKOFF <const> = 20 -- ticks before retrying an unreachable exit
local RECYCLE_AFTER <const> = 100 -- ticks an assault creep waits for a new target before recycling

---@param cm CostMatrix
---@param exit {x: integer, y: integer}
local function blockExit(cm, exit, x, y)
    if x ~= exit.x or y ~= exit.y then
        cm:set(x, y, 255)
    end
end

---moveTo options for the way to exit: a long, static route, with no other exit tile of its
---room on it. A path that runs along the edge, as through a corridor beside it, steps onto an
---exit and out of the room.
---@param exit {room: string, x: integer, y: integer}
---@return table
local function exitOpts(exit)
    return {
        range = 0,
        reusePath = 20,
        costCallback = function(roomName, cm)
            if roomName == exit.room then
                for i = 0, 49 do
                    blockExit(cm, exit, i, 0)
                    blockExit(cm, exit, i, 49)
                    blockExit(cm, exit, 0, i)
                    blockExit(cm, exit, 49, i)
                end
            end
            return cm
        end,
    }
end

---@class RoomIntelEntry
---@field owner? string
---@field sources integer
---@field hostiles integer
---@field exits? table<string, string>
---@field lastSeen integer

---@class DeliveryOptions
---@field includeControllerContainer? boolean
---@field includeStorage? boolean
---@field includeContainers? boolean

---@class CreepAgent
---@field creep Creep
---@field room Room
---@field memory table<string, any>
local CreepAgent = {}
CreepAgent.__index = CreepAgent

---@type table<integer, FindConstant>
local EXIT_DIRS <const> = {
    [1] = screeps.FIND.EXIT_TOP,
    [3] = screeps.FIND.EXIT_RIGHT,
    [5] = screeps.FIND.EXIT_BOTTOM,
    [7] = screeps.FIND.EXIT_LEFT,
}

-- Room-wide answers that every creep in a room would otherwise recompute, held
-- on the room table, which lives for one tick.
local roomTickKey <const> = {}

---@param room Room
---@param key any
---@param compute fun(): any
local function perRoomTick(room, key, compute)
    local memo = room[roomTickKey]
    if not memo then
        memo = {}
        room[roomTickKey] = memo
    end
    local v = memo[key]
    if v == nil then
        v = compute()
        memo[key] = v
    end
    return v
end

---@class RoomEnergyNeeds
---@field fill Structure[] spawns and extensions with free capacity
---@field towers Structure[] towers with more than 50 free
---@field critical boolean fill is non-empty or a tower has more than 100 free
---@field storage StructureStorage|false

---@param room Room
---@return RoomEnergyNeeds
local function roomEnergyNeeds(room)
    return perRoomTick(room, "energyNeeds", function()
        local needs = { fill = {}, towers = {}, critical = false, storage = false }
        for _, s in ipairs(scanRoom(room, screeps.FIND.MY_STRUCTURES)) do
            local stype = s.structureType
            if stype == screeps.STRUCTURE.SPAWN or stype == screeps.STRUCTURE.EXTENSION then
                if s.store and (s.store:getFreeCapacity(screeps.RESOURCE.ENERGY) or 0) > 0 then
                    needs.fill[#needs.fill + 1] = s
                    needs.critical = true
                end
            elseif stype == screeps.STRUCTURE.TOWER then
                local free = s.store and s.store:getFreeCapacity(screeps.RESOURCE.ENERGY) or 0
                if free > 50 then
                    needs.towers[#needs.towers + 1] = s
                end
                if free > 100 then
                    needs.critical = true
                end
            elseif stype == screeps.STRUCTURE.STORAGE then
                needs.storage = s --[[@as StructureStorage]]
            end
        end
        return needs
    end)
end

local SCOUT_INTEL_TTL <const> = 1500
local HOSTILE_INTEL_TTL <const> = 250
-- A remote builder sent home by an idle or hostile remote stays home this long.
local REMOTE_REST_TICKS <const> = 50
-- A defender stays where it is this long after the last hostile leaves its room.
local DEFENDER_HOLD_TICKS <const> = 15

---Construct a CreepAgent bound to a specific owned Creep.
---@param creep Creep
---@return CreepAgent
function CreepAgent.new(creep)
    return setmetatable({
        creep = creep,
        room = creep.room,
        memory = creep.memory,
    }, CreepAgent)
end

---Return true if the creep has at least one active (hits > 0) body part of `partType`.
---@param creep? Creep
---@param partType BodyPartType
---@return boolean
function CreepAgent.hasActivePart(creep, partType)
    if not creep or not creep.body then
        return false
    end
    for _, part in ipairs(creep.body) do
        local pt = (type(part) == "table" and part.type) or part
        local hits = (type(part) == "table" and part.hits) or nil
        if pt == partType and (hits == nil or hits > 0) then
            return true
        end
    end
    return false
end

---@param val number
---@param lo number
---@param hi number
---@return number
function CreepAgent.clamp(val, lo, hi)
    if val < lo then
        return lo
    end
    if val > hi then
        return hi
    end
    return val
end

---@param pos? RoomPosition
---@return boolean
function CreepAgent.isOnEdge(pos)
    if not pos then
        return false
    end
    return pos.x <= 0 or pos.x >= 49 or pos.y <= 0 or pos.y >= 49
end

---@param room? Room
---@param targetRoom? string
---@return FindConstant|nil
function CreepAgent.resolveExitDir(room, targetRoom)
    if not room or not targetRoom or room.name == targetRoom then
        return nil
    end
    if room.findExitTo then
        local dir = room:findExitTo(targetRoom)
        if type(dir) == "number" and dir > 0 then
            return dir
        end
    end
    if screeps.Game.map and screeps.Game.map.describeExits then
        local exits = screeps.Game.map.describeExits(room.name)
        if type(exits) == "table" then
            for k, adjName in pairs(exits) do
                if adjName == targetRoom then
                    local dirNum = tonumber(k)
                    if dirNum and EXIT_DIRS[dirNum] then
                        return EXIT_DIRS[dirNum]
                    end
                end
            end
        end
    end
    return nil
end

---Record visible room intelligence (owner, source count, hostiles, tick) into Memory.roomIntel.
---@param room? Room
---Whether any creep in the list has a live ATTACK or RANGED_ATTACK part.
---@param creeps Creep[]
---@return boolean
function CreepAgent.armed(creeps)
    for _, c in ipairs(creeps) do
        for _, p in ipairs(c.body or {}) do
            if (p.type == screeps.PART.ATTACK or p.type == screeps.PART.RANGED_ATTACK) and (p.hits or 0) > 0 then
                return true
            end
        end
    end
    return false
end

function CreepAgent.recordRoomIntel(room)
    if not room or not room.name or not screeps.Memory then
        return
    end
    if not screeps.Memory.roomIntel then
        screeps.Memory.roomIntel = {}
    end
    local now = screeps.Game.time or 0
    local existing = screeps.Memory.roomIntel[room.name]
    if existing and existing.lastSeen == now then
        return
    end

    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    local owner = nil
    local ctrl = room.controller
    if ctrl then
        if ctrl.owner and ctrl.owner.username then
            owner = ctrl.owner.username
        elseif ctrl.owner and type(ctrl.owner) == "string" then
            owner = ctrl.owner
        elseif ctrl.my then
            owner = "self"
        end
    end

    local exits = nil
    if screeps.Game.map and screeps.Game.map.describeExits then
        local rawExits = screeps.Game.map.describeExits(room.name)
        if type(rawExits) == "table" then
            exits = rawExits
        end
    end

    -- What an assault can destroy: hostile structures other than the controller.
    local structures = 0
    for _, st in ipairs(scanRoom(room, screeps.FIND.HOSTILE_STRUCTURES)) do
        if st.structureType ~= screeps.STRUCTURE.CONTROLLER then
            structures = structures + 1
        end
    end

    -- What an assault would face: towers, and safe mode, while which nothing in the room can be hurt.
    local towers = 0
    for _, st in ipairs(scanRoom(room, screeps.FIND.HOSTILE_STRUCTURES)) do
        if st.structureType == screeps.STRUCTURE.TOWER then
            towers = towers + 1
        end
    end
    local safeUntil = nil
    if ctrl and owner and owner ~= "self" and (ctrl.safeMode or 0) > 0 then
        safeUntil = now + ctrl.safeMode
    end

    local armed = 0
    for _, h in ipairs(hostiles) do
        if CreepAgent.armed({ h }) then
            armed = armed + 1
        end
    end
    local minerals = scanRoom(room, screeps.FIND.MINERALS) ---@type Mineral[]

    screeps.Memory.roomIntel[room.name] = {
        sources = #sources,
        owner = owner,
        hostiles = #hostiles,
        armed = armed,
        mineral = minerals[1] and minerals[1].mineralType,
        structures = structures,
        towers = towers,
        safeUntil = safeUntil,
        exits = exits,
        lastSeen = now,
    }
end

---@param store? Store
---@return integer
function CreepAgent.getUsedEnergy(store)
    if not store then
        return 0
    end
    return store:getUsedCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@param store? Store
---@return integer
function CreepAgent.getFreeEnergy(store)
    if not store then
        return 0
    end
    return store:getFreeCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@generic T
---@param pos RoomPosition
---@param list? T[]
---@return T|nil
function CreepAgent.findClosest(pos, list)
    if not list or #list == 0 then
        return nil
    end
    return pos:findClosestByRange(list)
end

---@param room Room
---@return StructureStorage|nil
function CreepAgent.findRoomStorage(room)
    return roomEnergyNeeds(room).storage or nil
end

---@param room Room
---@param anchorPos? RoomPosition
---@param maxRange integer
---@param minEnergy? integer
---@return StructureContainer[]
function CreepAgent.findContainersNear(room, anchorPos, maxRange, minEnergy)
    if not anchorPos then
        return {}
    end
    local structs = structuresOf(room, screeps.STRUCTURE.CONTAINER)
    ---@type StructureContainer[]
    local matches = {}
    for _, s in ipairs(structs) do
        if s.structureType == screeps.STRUCTURE.CONTAINER and s.pos then
            if anchorPos:getRangeTo(s) <= maxRange then
                if minEnergy == nil or CreepAgent.getUsedEnergy(s.store) >= minEnergy then
                    table.insert(matches, s --[[@as StructureContainer]])
                end
            end
        end
    end
    return matches
end

---@param room Room
---@param minEnergy? integer
---@return StructureContainer[]
function CreepAgent.findSourceContainers(room, minEnergy)
    return perRoomTick(room, "sourceContainers:" .. tostring(minEnergy), function()
        return CreepAgent.scanSourceContainers(room, minEnergy)
    end)
end

---@param room Room
---@param minEnergy? integer
---@return StructureContainer[]
function CreepAgent.scanSourceContainers(room, minEnergy)
    local sources = scanRoom(room, screeps.FIND.SOURCES) ---@type Source[]
    local structs = structuresOf(room, screeps.STRUCTURE.CONTAINER)
    ---@type StructureContainer[]
    local matches = {}

    for _, s in ipairs(structs) do
        if s.structureType == screeps.STRUCTURE.CONTAINER and s.pos then
            if minEnergy == nil or CreepAgent.getUsedEnergy(s.store) >= minEnergy then
                for _, src in ipairs(sources) do
                    if src.pos and src.pos:getRangeTo(s) <= 2 then
                        table.insert(matches, s --[[@as StructureContainer]])
                        break
                    end
                end
            end
        end
    end
    return matches
end

---@param room Room
---@return boolean
function CreepAgent.roomNeedsCriticalEnergy(room)
    return roomEnergyNeeds(room).critical
end

---Construction site priority (lower number = higher priority).
---@param stype StructureType
---@return integer
function CreepAgent.sitePriority(stype)
    if stype == screeps.STRUCTURE.SPAWN or stype == screeps.STRUCTURE.EXTENSION or stype == screeps.STRUCTURE.TOWER then
        return 1
    elseif stype == screeps.STRUCTURE.CONTAINER or stype == screeps.STRUCTURE.STORAGE or stype == screeps.STRUCTURE.LINK then
        return 2
    elseif stype == screeps.STRUCTURE.ROAD then
        return 3
    elseif stype == screeps.STRUCTURE.RAMPART then
        return 4
    end
    return 5
end

---Pick the next adjacent connected room of `homeRoomName` needing intel refresh.
---@param homeRoomName? string
---@return string|nil
function CreepAgent.pickNextScoutRoom(homeRoomName)
    if not homeRoomName or not screeps.Game.map or not screeps.Game.map.describeExits then
        return nil
    end
    local exits = screeps.Game.map.describeExits(homeRoomName)
    if type(exits) ~= "table" then
        return nil
    end
    ---@type string[]
    local candidates = {}
    for _, adjName in pairs(exits) do
        if type(adjName) == "string" and adjName ~= "" then
            table.insert(candidates, adjName)
        end
    end
    table.sort(candidates)

    local now = screeps.Game.time or 0
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local bestRoom = nil
    local oldestSeen = now + 1
    -- Prioritize 1-hop neighbors first.
    for _, rName in ipairs(candidates) do
        local info = intelMap[rName]
        local seen = (info and info.lastSeen) or -9999
        local ttl = (info and (info.hostiles or 0) > 0) and HOSTILE_INTEL_TTL or SCOUT_INTEL_TTL
        if (not info) or (now - seen > ttl) then
            if seen < oldestSeen then
                oldestSeen = seen
                bestRoom = rName
            end
        end
    end
    if bestRoom then
        return bestRoom
    end

    -- Multi-hop (2-hop) scouting: check neighbors of known 1-hop rooms. Skip those behind a
    -- neighbor with recent hostiles: the scout retreats from that room as soon as it steps in,
    -- and picking the same room again sends it straight back across the exit.
    local hop2Seen = { [homeRoomName] = true } ---@type table<string, boolean>
    for _, rName in ipairs(candidates) do
        hop2Seen[rName] = true
    end
    local hop2Candidates = {} ---@type string[]
    for _, rName in ipairs(candidates) do
        local info = intelMap[rName]
        local hostileVia = info and (info.hostiles or 0) > 0 and info.lastSeen
            and (now - info.lastSeen) <= HOSTILE_INTEL_TTL
        if info and not hostileVia and type(info.exits) == "table" then
            for _, nextName in pairs(info.exits) do
                if type(nextName) == "string" and nextName ~= "" and not hop2Seen[nextName] then
                    hop2Seen[nextName] = true
                    table.insert(hop2Candidates, nextName)
                end
            end
        end
    end
    table.sort(hop2Candidates)
    for _, rName in ipairs(hop2Candidates) do
        local info = intelMap[rName]
        local seen = (info and info.lastSeen) or -9999
        local ttl = (info and (info.hostiles or 0) > 0) and HOSTILE_INTEL_TTL or SCOUT_INTEL_TTL
        if (not info) or (now - seen > ttl) then
            if seen < oldestSeen then
                oldestSeen = seen
                bestRoom = rName
            end
        end
    end
    return bestRoom
end

---The neighbour of homeRoomName a scout crosses into on its way to targetRoom: targetRoom itself
---when adjacent, otherwise a neighbour bordering it without recent hostiles (a scout turns back
---on sight of them), or nil when there is none. Left to findExitTo, the route to a 2-hop room
---can run through the hostile neighbour that pickNextScoutRoom meant to avoid.
---@param homeRoomName string
---@param targetRoom string
---@return string|nil
function CreepAgent.scoutVia(homeRoomName, targetRoom)
    local map = screeps.Game.map
    if not map or not map.describeExits then
        return targetRoom
    end
    local exits = map.describeExits(homeRoomName)
    if type(exits) ~= "table" then
        return targetRoom
    end
    local now = screeps.Game.time or 0
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local neighbours = {} ---@type string[]
    for _, adjName in pairs(exits) do
        if adjName == targetRoom then
            return targetRoom
        end
        if type(adjName) == "string" and adjName ~= "" then
            table.insert(neighbours, adjName)
        end
    end
    table.sort(neighbours)
    for _, adjName in ipairs(neighbours) do
        local info = intelMap[adjName]
        local hostile = info and (info.hostiles or 0) > 0 and info.lastSeen
            and (now - info.lastSeen) <= HOSTILE_INTEL_TTL
        local beyond = info and info.exits or map.describeExits(adjName)
        if not hostile and type(beyond) == "table" then
            for _, nextName in pairs(beyond) do
                if nextName == targetRoom then
                    return adjName
                end
            end
        end
    end
    return nil
end

---Inspect staging assault wave in homeRoom and return (stagedList, hasHealer, hasAttacker).
---@param room Room
---@return Creep[] staged
---@return boolean hasHealer
---@return boolean hasAttacker an assault or dismantler creep
function CreepAgent.inspectAssaultWave(room)
    ---@type Creep[]
    local staged = {}
    local hasHealer, hasAttacker = false, false
    local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    for _, c in ipairs(myCreeps) do
        if not c.spawning and c.memory then
            local r = c.memory.role
            if (r == "assault" or r == "dismantler" or r == "healer") and c.memory.state ~= "assault" then
                table.insert(staged, c)
                if r == "healer" then
                    hasHealer = true
                else
                    hasAttacker = true
                end
            end
        end
    end
    return staged, hasHealer, hasAttacker
end

---Whether homeRoom has an assault or dismantler creep out on an assault: healers without
---one have nothing to keep alive in the enemy room.
---@param homeRoom string
---@return boolean
function CreepAgent.waveHasAttacker(homeRoom)
    for _, c in pairs(screeps.Game.creeps or {}) do
        local m = c.memory
        if m and m.room == homeRoom and m.state == "assault" and (m.role == "assault" or m.role == "dismantler") then
            return true
        end
    end
    return false
end

---@return boolean
function CreepAgent:stepOffEdge()
    local creep = self.creep
    if not creep or not creep.pos then
        return false
    end
    local x, y = creep.pos.x, creep.pos.y
    if x <= 0 then
        Hive.moveTo(creep, 2, CreepAgent.clamp(y, 2, 47))
        return true
    elseif x >= 49 then
        Hive.moveTo(creep, 47, CreepAgent.clamp(y, 2, 47))
        return true
    elseif y <= 0 then
        Hive.moveTo(creep, CreepAgent.clamp(x, 2, 47), 2)
        return true
    elseif y >= 49 then
        Hive.moveTo(creep, CreepAgent.clamp(x, 2, 47), 47)
        return true
    end
    return false
end

-- Nothing a creep must stand by, walk round or fill: structures, sites, sources, minerals.
local function parkBlockers(room)
    local blocked = {}
    for _, find in ipairs({ screeps.FIND.STRUCTURES, screeps.FIND.CONSTRUCTION_SITES,
        screeps.FIND.SOURCES, screeps.FIND.MINERALS }) do
        for _, o in ipairs(scanRoom(room, find) or {}) do
            if o.pos then blocked[o.pos.x * 50 + o.pos.y] = true end
        end
    end
    return blocked
end

---A tile to wait on that blocks nobody: no structure, site or road on it, and open ground with
---none on all eight sides. Every way past it goes round it, so a creep standing there never
---closes a corridor, a gate or the way out of the spawn's ring of extensions, as the tiles
---beside a spawn can.
---@param anchor RoomPosition
---@return integer|nil, integer|nil
function CreepAgent:findParkSpot(anchor)
    local room = self.room
    local terrain = room and room.getTerrain and room:getTerrain()
    if not terrain or not anchor then return nil end
    local blocked = parkBlockers(room)
    local creeps = {}
    for _, c in ipairs(scanRoom(room, screeps.FIND.CREEPS) or {}) do
        if c.name ~= self.creep.name and c.pos then creeps[c.pos.x * 50 + c.pos.y] = true end
    end
    local function open(x, y)
        return terrain:get(x, y) ~= 1 and not blocked[x * 50 + y]
    end
    for r = 3, 12 do
        for dx = -r, r do
            for dy = -r, r do
                local x, y = anchor.x + dx, anchor.y + dy
                if (math.abs(dx) == r or math.abs(dy) == r) and x >= 3 and x <= 46 and y >= 3 and y <= 46 then
                    local ok = true
                    for nx = x - 1, x + 1 do
                        for ny = y - 1, y + 1 do
                            if not open(nx, ny) or creeps[nx * 50 + ny] then ok = false end
                        end
                    end
                    if ok then return x, y end
                end
            end
        end
    end
    return nil
end

---Wait near anchor without standing in anyone's way (CreepAgent:findParkSpot).
---@param anchor RoomPosition
function CreepAgent:park(anchor)
    local creep, mem, room = self.creep, self.memory, self.room
    local spot = mem.park
    if spot and (spot.room ~= room.name or (spot.anchorX ~= anchor.x or spot.anchorY ~= anchor.y)) then
        spot = nil
    end
    if spot and creep.pos.x == spot.x and creep.pos.y == spot.y then return end
    if spot then
        -- Re-pick when something was built there or another creep took it.
        local taken = parkBlockers(room)[spot.x * 50 + spot.y]
        for _, c in ipairs(scanRoom(room, screeps.FIND.CREEPS) or {}) do
            if c.name ~= creep.name and c.pos and c.pos.x == spot.x and c.pos.y == spot.y then taken = true end
        end
        if taken then spot = nil end
    end
    if not spot then
        local x, y = self:findParkSpot(anchor)
        if not x then mem.park = nil; return end
        spot = { room = room.name, x = x, y = y, anchorX = anchor.x, anchorY = anchor.y }
        mem.park = spot
    end
    Hive.moveTo(creep, spot.x, spot.y, { range = 0, reusePath = 10 })
end

---Wait near the closest spawn of this room (CreepAgent:park), or where it is when there is none.
function CreepAgent:parkBySpawn()
    local spawn = CreepAgent.findClosest(self.creep.pos, scanRoom(self.room, screeps.FIND.MY_SPAWNS))
    if spawn and spawn.pos then
        self:park(spawn.pos)
    end
end

---@param targetRoom? string
---@param fallbackDir? FindConstant
---@return boolean
function CreepAgent:moveAcrossExit(targetRoom, fallbackDir)
    local creep = self.creep
    local room = self.room
    if not room then
        return false
    end
    local exitDir = nil
    if targetRoom then
        exitDir = CreepAgent.resolveExitDir(room, targetRoom)
    end
    if not exitDir then
        exitDir = fallbackDir
    end
    if not exitDir then
        return false
    end
    -- Keep the chosen exit tile while crossing this room: re-picking it each
    -- tick breaks ties differently and defeats path reuse. An unreachable
    -- exit floods the path search, so back off before trying again. The
    -- nearest exit tile by range can sit in a pocket no path reaches; after
    -- one has failed, the next is picked by path.
    local mem = self.memory
    local now = screeps.Game.time or 0
    local exit = mem.exitTile
    local byPath = false
    if exit and exit.retry then
        if exit.room == room.name and exit.dir == exitDir and now < exit.retry then
            return false
        end
        byPath = exit.room == room.name and exit.dir == exitDir
        exit = nil
    end
    -- A creep that starts its turn on the exit tile it chose was sent back: it crossed, found
    -- every tile beside its landing taken, and stood on the edge until the move across returned
    -- it. Crossing there again would repeat that every tick, so take an exit tile two or more
    -- along instead.
    local pos = creep.pos
    if exit and exit.room == room.name and exit.dir == exitDir and pos.x == exit.x and pos.y == exit.y then
        local best, bestRange = nil, nil
        for _, t in ipairs(scanRoom(room, exitDir)) do
            local r = math.max(math.abs(t.x - pos.x), math.abs(t.y - pos.y))
            if r >= 2 and (not best or r < bestRange) then
                best, bestRange = t, r
            end
        end
        if best then
            exit = { room = room.name, dir = exitDir, x = best.x, y = best.y }
            mem.exitTile = exit
        end
    end
    if not exit or exit.room ~= room.name or exit.dir ~= exitDir then
        local exitTiles = scanRoom(room, exitDir)
        if #exitTiles == 0 then
            return false
        end
        local exitPos
        if byPath then
            exitPos = creep.pos:findClosestByPath(exitTiles)
            if not exitPos then
                mem.exitTile = { room = room.name, dir = exitDir, retry = now + NO_PATH_BACKOFF }
                return false
            end
        else
            exitPos = creep.pos:findClosestByRange(exitTiles) or exitTiles[1]
        end
        exit = { room = room.name, dir = exitDir, x = exitPos.x, y = exitPos.y }
        mem.exitTile = exit
    end
    if Hive.moveTo(creep, exit.x, exit.y, exitOpts(exit)) == screeps.ERR.NO_PATH then
        exit.retry = now + NO_PATH_BACKOFF
        return false
    end
    return true
end

function CreepAgent:updateWorkingState()
    local used = CreepAgent.getUsedEnergy(self.creep.store)
    local free = CreepAgent.getFreeEnergy(self.creep.store)

    if self.memory.working and used == 0 then
        self.memory.working = false
        self.memory.fromStorage = false
    elseif (not self.memory.working) and free == 0 then
        self.memory.working = true
        self.memory.pileId = nil
    end
end

---@return Source|nil
function CreepAgent:findNearestSource()
    local sources = scanRoom(self.room, screeps.FIND.SOURCES) ---@type Source[]
    if not sources or #sources == 0 then
        return nil
    end

    ---@type Source[]
    local active = {}
    for _, src in ipairs(sources) do
        if src.energy == nil or src.energy > 0 then
            table.insert(active, src)
        end
    end

    if #active > 0 then
        return CreepAgent.findClosest(self.creep.pos, active)
    end
    return CreepAgent.findClosest(self.creep.pos, sources)
end

---@return Resource|nil
---Closest dropped energy pile of at least 25. Smaller piles are returned only with
---allowSmall, and only when no larger pile exists: a trickle spilling off a full container
---refills every tick, and creeps that chase it starve beside the container.
---The pile chosen on this trip is kept while it lasts, until the creep is full: closeness is
---by range, and a creep on a long road to a far pile, reviewing its job every 15 ticks, turned
---back each time a pile nearer as the crow flies refilled past 25, and lost it to another
---creep by the time it got there (seed 2, W8N7: 400 ticks to and fro on one road).
---@param allowSmall boolean|nil
---@return Resource|nil
function CreepAgent:findDroppedEnergy(allowSmall)
    local room = self.room
    local piles = perRoomTick(room, "droppedEnergy", function()
        ---@type Resource[]
        local big = {}
        ---@type Resource[]
        local small = {}
        for _, res in ipairs(scanRoom(room, screeps.FIND.DROPPED_RESOURCES)) do
            if res.resourceType == nil or res.resourceType == screeps.RESOURCE.ENERGY then
                if res.amount == nil or res.amount >= 25 then
                    big[#big + 1] = res
                else
                    small[#small + 1] = res
                end
            end
        end
        return { big = big, small = small }
    end)
    local list = piles.big
    if #list == 0 and allowSmall then
        list = piles.small
    end
    local keep = self.memory.pileId
    if keep then
        for _, res in ipairs(list) do
            if res.id == keep then
                return res
            end
        end
    end
    local pile = CreepAgent.findClosest(self.creep.pos, list)
    self.memory.pileId = pile and pile.id or nil
    return pile
end

---@return Tombstone|nil
function CreepAgent:findEnergyTombstone()
    if not screeps.FIND.TOMBSTONES then
        return nil
    end
    local room = self.room
    local rich = perRoomTick(room, "energyTombs", function()
        ---@type Tombstone[]
        local list = {}
        for _, t in ipairs(scanRoom(room, screeps.FIND.TOMBSTONES)) do
            if CreepAgent.getUsedEnergy(t.store) > 0 then
                list[#list + 1] = t
            end
        end
        return list
    end)
    return CreepAgent.findClosest(self.creep.pos, rich)
end

---@return StructureContainer|nil
function CreepAgent:findAnyEnergyContainer()
    local structures = structuresOf(self.room, screeps.STRUCTURE.CONTAINER)
    if not structures or #structures == 0 then
        return nil
    end

    ---@type StructureContainer[]
    local rich = {}
    ---@type StructureContainer[]
    local any = {}
    for _, s in ipairs(structures) do
        if s.structureType == screeps.STRUCTURE.CONTAINER then
            local energy = CreepAgent.getUsedEnergy(s.store)
            if energy >= 50 then
                table.insert(rich, s --[[@as StructureContainer]])
            elseif energy > 0 then
                table.insert(any, s --[[@as StructureContainer]])
            end
        end
    end

    if #rich > 0 then
        return CreepAgent.findClosest(self.creep.pos, rich)
    end
    return CreepAgent.findClosest(self.creep.pos, any)
end

---Find highest-priority structure needing energy (spawns/extensions -> towers -> optional storage/containers).
---@param opts? DeliveryOptions
---@return Structure|nil
function CreepAgent:findEnergyDeliveryTarget(opts)
    opts = opts or {}
    local creep = self.creep
    local room = self.room
    local needs = roomEnergyNeeds(room)
    local spawnOrExt, towers, storage = needs.fill, needs.towers, needs.storage or nil

    if #spawnOrExt > 0 then
        return CreepAgent.findClosest(creep.pos, spawnOrExt)
    end
    if #towers > 0 then
        return CreepAgent.findClosest(creep.pos, towers)
    end

    if opts.includeControllerContainer and room.controller and room.controller.pos then
        local ctrlContainers = CreepAgent.findContainersNear(room, room.controller.pos, 3, nil)
        ---@type StructureContainer[]
        local needyCtrl = {}
        for _, c in ipairs(ctrlContainers) do
            if CreepAgent.getFreeEnergy(c.store) >= 50 then
                table.insert(needyCtrl, c)
            end
        end
        if #needyCtrl > 0 then
            return CreepAgent.findClosest(creep.pos, needyCtrl)
        end
    end

    if opts.includeStorage and storage and (not self.memory.fromStorage) and CreepAgent.getFreeEnergy(storage.store) > 0 then
        return storage
    end

    if opts.includeContainers then
        local structures = structuresOf(room, screeps.STRUCTURE.CONTAINER)
        ---@type StructureContainer[]
        local containers = {}
        for _, s in ipairs(structures) do
            if s.structureType == screeps.STRUCTURE.CONTAINER and CreepAgent.getFreeEnergy(s.store) > 0 then
                table.insert(containers, s --[[@as StructureContainer]])
            end
        end
        if #containers > 0 then
            return CreepAgent.findClosest(creep.pos, containers)
        end
    end

    return nil
end

---@return boolean
function CreepAgent:upgradeRoomController()
    local ctrl = self.room.controller
    if not ctrl then
        return false
    end
    Hive.act(self.creep, "upgradeController", ctrl)
    return true
end

---Generic energy acquisition for workers (dropped -> storage -> container -> source).
---@param preferControllerSupply boolean
---@return boolean
function CreepAgent:acquireWorkerEnergy(preferControllerSupply)
    local creep = self.creep
    local room = self.room
    local ctrl = room.controller

    -- Upgraders prefer controller link or controller container first.
    if preferControllerSupply and ctrl and ctrl.pos then
        local myStructs = scanRoom(room, screeps.FIND.MY_STRUCTURES) ---@type Structure[]
        for _, s in ipairs(myStructs) do
            if s.structureType == screeps.STRUCTURE.LINK and s.pos and ctrl.pos:getRangeTo(s) <= 3 then
                if CreepAgent.getUsedEnergy(s.store) > 0 then
                    if Hive.act(creep, "withdraw", s) then
                        return true
                    end
                end
            end
        end

        local ctrlContainers = CreepAgent.findContainersNear(room, ctrl.pos, 3, 1)
        local c = CreepAgent.findClosest(creep.pos, ctrlContainers)
        if c then
            if Hive.act(creep, "withdraw", c) then
                return true
            end
        end
    end

    local storage = CreepAgent.findRoomStorage(room)
    if storage and CreepAgent.getUsedEnergy(storage.store) >= 100 then
        if Hive.act(creep, "withdraw", storage) then
            return true
        end
    end

    local dropped = self:findDroppedEnergy()
    if dropped then
        if Hive.act(creep, "pickup", dropped) then
            return true
        end
    end

    local container = self:findAnyEnergyContainer()
    if container then
        if Hive.act(creep, "withdraw", container) then
            return true
        end
    end

    local scraps = self:findDroppedEnergy(true)
    if scraps then
        if Hive.act(creep, "pickup", scraps) then
            return true
        end
    end

    local spare = self:findSpareSpawnEnergy()
    if spare then
        if Hive.act(creep, "withdraw", spare) then
            return true
        end
    end

    local source = self:findNearestSource()
    if source then
        if Hive.act(creep, "harvest", source) then
            return true
        end
    end

    return false
end

---A spawn or extension to draw from when the room's spawn energy is full and the colony
---has nothing to spawn: energy that would otherwise sit there while workers walk to a source.
---@return Structure|nil
function CreepAgent:findSpareSpawnEnergy()
    local room = self.room
    local cap = room.energyCapacityAvailable or 0
    if cap == 0 or (room.energyAvailable or 0) < cap then
        return nil
    end
    local rmem = screeps.Memory and screeps.Memory.rooms and screeps.Memory.rooms[room.name]
    local plan = rmem and rmem.nextSpawn
    if type(plan) ~= "string" or plan:sub(1, 4) ~= "idle" then
        return nil
    end
    local stores = {}
    for _, s in ipairs(scanRoom(room, screeps.FIND.MY_STRUCTURES)) do ---@cast s Structure
        if (s.structureType == screeps.STRUCTURE.SPAWN or s.structureType == screeps.STRUCTURE.EXTENSION)
            and CreepAgent.getUsedEnergy(s.store) > 0 then
            stores[#stores + 1] = s
        end
    end
    return CreepAgent.findClosest(self.creep.pos, stores)
end

---1. Harvester: bootstrap / fallback mobile harvester.
function CreepAgent:harvester()
    self:updateWorkingState()

    if not self.memory.working then
        local source = self:findNearestSource()
        if source then
            Hive.act(self.creep, "harvest", source)
        end
        return
    end

    local target = self:findEnergyDeliveryTarget({
        includeStorage = true,
        includeContainers = true,
    })
    if target then
        Hive.act(self.creep, "transfer", target)
        return
    end

    self:upgradeRoomController()
end

---Assign a miner to the source in its room with the fewest assigned miners.
---@return Source|nil
function CreepAgent:resolveMinerSource()
    if self.memory.sourceId and screeps.Game.getObjectById then
        local existing = screeps.Game.getObjectById(self.memory.sourceId) --[[@as Source|nil]]
        if existing then
            return existing
        end
        self.memory.sourceId = nil
    end

    local sources = scanRoom(self.room, screeps.FIND.SOURCES) ---@type Source[]
    if #sources == 0 then
        return nil
    end

    ---@type table<string, integer>
    local assignedCounts = {}
    for _, src in ipairs(sources) do
        assignedCounts[src.id] = 0
    end

    local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    for _, c in ipairs(myCreeps) do
        -- A miner about to expire is the one this creep replaces (colony.lua spawns the
        -- replacement MINER_HANDOVER ticks ahead): counting it sends the replacement to the
        -- other source, to wait a lifetime behind a healthy miner while this one goes unworked.
        local expiring = c.ticksToLive and c.ticksToLive <= MINER_HANDOVER
        if c.id ~= self.creep.id and c.memory and c.memory.role == "miner" and c.memory.sourceId and not expiring then
            if assignedCounts[c.memory.sourceId] ~= nil then
                assignedCounts[c.memory.sourceId] = assignedCounts[c.memory.sourceId] + 1
            end
        end
    end

    -- The source with the most room for another miner: the fewest assigned, against the
    -- number energy_plan staffs it with for the room's capacity.
    local capacity = self.room.energyCapacityAvailable or 300
    local chosen, bestFree = sources[1], -math.huge
    for _, src in ipairs(sources) do
        local free = energyPlan.minersPerSource(sourceSeats(self.room, src), capacity) - (assignedCounts[src.id] or 0)
        if free > bestFree then
            chosen, bestFree = src, free
        end
    end

    self.memory.sourceId = chosen.id
    self.memory.containerId, self.memory.containerScan = nil, nil
    self.memory.linkId, self.memory.linkScan = nil, nil
    return chosen
end

---Return the object whose id is cached in creep memory under `key`, finding
---it with `scan` when the id is missing or stale. A failed scan is retried
---after `period` ticks rather than every tick.
---@param key string
---@param period integer
---@param scan fun(): RoomObject|nil
---@return RoomObject|nil
function CreepAgent:cachedObject(key, period, scan)
    local mem = self.memory
    local id = mem[key]
    if id then
        local obj = screeps.Game.getObjectById(id)
        if obj then
            return obj
        end
        mem[key] = nil
    end
    local now = screeps.Game.time or 0
    local scanKey = key .. "Scan"
    if mem[scanKey] and now < mem[scanKey] then
        return nil
    end
    local obj = scan()
    if obj then
        mem[key], mem[scanKey] = obj.id, nil
    else
        mem[scanKey] = now + period
    end
    return obj
end

---2. Miner: high-WORK static source miner that sits on a source container and harvests continuously.
function CreepAgent:miner()
    local creep = self.creep
    local source = self:resolveMinerSource()
    if not source then
        return
    end

    -- The container adjacent to the assigned source, cached by id.
    local container = self:cachedObject("containerId", 50, function()
        return CreepAgent.findContainersNear(self.room, source.pos, 1, nil)[1]
    end) --[[@as StructureContainer|nil]]

    -- The container tile is one seat: a second miner on the source harvests beside it,
    -- and its overflow drops for haulers.
    if container and container.pos and (creep.pos.x ~= container.pos.x or creep.pos.y ~= container.pos.y) then
        local seated = false
        for _, c in ipairs(scanRoom(self.room, screeps.FIND.CREEPS)) do
            if c.pos and c.pos.x == container.pos.x and c.pos.y == container.pos.y then
                seated = true
                break
            end
        end
        if not seated then
            Hive.moveTo(creep, container, travelOpts)
            return
        end
    end

    -- If carrying energy and an adjacent source link has free capacity, dump into the link.
    if CreepAgent.getUsedEnergy(creep.store) > 0 then
        local link = self:cachedObject("linkId", 50, function()
            for _, s in ipairs(scanRoom(self.room, screeps.FIND.MY_STRUCTURES)) do
                if s.structureType == screeps.STRUCTURE.LINK and s.pos and creep.pos:getRangeTo(s) <= 1 then
                    return s
                end
            end
        end) --[[@as StructureLink|nil]]
        if link and CreepAgent.getFreeEnergy(link.store) > 0 then
            creep:transfer(link, screeps.RESOURCE.ENERGY)
        end
    end

    Hive.act(creep, "harvest", source)
end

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
    if Hive.resume(creep, self.memory.working == true) then return end

    if not self.memory.working then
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
        local dropped = self:findDroppedEnergy()
        if dropped then
            Hive.act(creep, "pickup", dropped)
            return
        end

        -- 2a. Tombstones with energy.
        local tomb = self:findEnergyTombstone()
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
        local srcContainers = CreepAgent.findSourceContainers(room, 50)
        if #srcContainers == 0 then
            srcContainers = CreepAgent.findSourceContainers(room, 1)
        end
        local srcContainer = CreepAgent.findClosest(creep.pos, srcContainers)
        if srcContainer then
            Hive.act(creep, "withdraw", srcContainer)
            return
        end

        -- 3a. Small piles, once no container has energy.
        local scraps = self:findDroppedEnergy(true)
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

---4. Upgrader: withdraws from controller link/container/storage or harvests, upgrades controller.
function CreepAgent:upgrader()
    self:updateWorkingState()

    if not self.memory.working then
        self:acquireWorkerEnergy(true)
        return
    end

    self:upgradeRoomController()
end

---5. Builder: builds prioritized sites and repairs damaged structures & ramparts.
function CreepAgent:builder()
    self:updateWorkingState()
    runBuilderOrder(self, CreepAgent.sitePriority)
end

---Find a friendly rampart near the defender that can still engage `target` without stepping on border exits.
---@param target? RoomObject
---@param maxEngageRange integer
---@return Structure|nil
function CreepAgent:findCombatRampart(target, maxEngageRange)
    if not target or not target.pos then
        return nil
    end
    local myStructs = scanRoom(self.room, screeps.FIND.MY_STRUCTURES) ---@type Structure[]
    local best = nil
    local bestDist = math.maxinteger
    for _, s in ipairs(myStructs) do
        if s.structureType == screeps.STRUCTURE.RAMPART and s.pos and not CreepAgent.isOnEdge(s.pos) then
            local distToTarget = s.pos:getRangeTo(target)
            if distToTarget <= maxEngageRange then
                local distToCreep = self.creep.pos:getRangeTo(s)
                if distToCreep <= 3 and distToCreep < bestDist then
                    bestDist = distToCreep
                    best = s
                end
            end
        end
    end
    return best
end

---6. Defender: home-bound, border-safe, rampart-aware combat defender.
function CreepAgent:defender()
    local creep = self.creep
    local room = self.room
    local homeRoom = (self.memory and self.memory.room) or (room and room.name)
    if self.memory and not self.memory.room and homeRoom then
        self.memory.room = homeRoom
    end

    -- Never abandon home room: immediately return if pushed across an exit.
    if homeRoom and room and room.name ~= homeRoom then
        self:moveAcrossExit(homeRoom, nil)
        return
    end

    -- Step off border exit tiles immediately so we never bounce out of homeRoom.
    if CreepAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    local now = screeps.Game.time or 0
    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    if #hostiles == 0 and now < (self.memory.holdUntil or 0) then
        -- A hostile just left, most often back across the exit it came in by: hold here. Walking
        -- off to patrol only frees the way for it to step in again, and it bounces in and out
        -- with nobody ever in reach.
        return
    end
    if #hostiles > 0 then
        self.memory.holdUntil = now + DEFENDER_HOLD_TICKS
        -- Prefer interior hostiles (not standing on exit border tiles) when available.
        ---@type Creep[]
        local interiorHostiles = {}
        for _, h in ipairs(hostiles) do
            if h.pos and not CreepAgent.isOnEdge(h.pos) then
                table.insert(interiorHostiles, h)
            end
        end
        local target = CreepAgent.findClosest(creep.pos, (#interiorHostiles > 0 and interiorHostiles) or hostiles)
        if target then
            local range = creep.pos:getRangeTo(target)
            local hasMelee = CreepAgent.hasActivePart(creep, screeps.PART.ATTACK)
            local hasRanged = CreepAgent.hasActivePart(creep, screeps.PART.RANGED_ATTACK)

            if hasRanged and range <= 3 then
                local inRangeCount = 0
                for _, h in ipairs(hostiles) do
                    if h.pos and creep.pos:getRangeTo(h) <= 3 then
                        inRangeCount = inRangeCount + 1
                    end
                end
                if range <= 1 or inRangeCount >= 2 then
                    creep:rangedMassAttack()
                else
                    creep:rangedAttack(target)
                end
            end

            -- Rampart-aware positioning: hold or step onto a nearby rampart in weapon range.
            local engageRange = (hasMelee and 1) or 3
            local rampart = self:findCombatRampart(target, engageRange)
            if rampart and rampart.pos then
                if creep.pos.x ~= rampart.pos.x or creep.pos.y ~= rampart.pos.y then
                    Hive.moveTo(creep, rampart)
                end
                if hasMelee and range <= 1 then
                    creep:attack(target)
                end
                return
            end

            -- A ranged defender keeps out of melee reach, as a kiter does: standing to trade with a
            -- brawler loses, stepping back costs nothing while it still shoots.
            if hasRanged and not hasMelee then
                local melee = {}
                for _, h in ipairs(hostiles) do
                    if h.pos and creep.pos:getRangeTo(h) <= 2 and CreepAgent.hasActivePart(h, screeps.PART.ATTACK) then
                        melee[#melee + 1] = h
                    end
                end
                if #melee > 0 and self:stepAwayFrom(melee) then
                    return
                end
            end

            -- Compute border-safe chase coordinate (never step onto x==0, x==49, y==0, y==49).
            local chaseX = CreepAgent.clamp(target.pos.x, 1, 48)
            local chaseY = CreepAgent.clamp(target.pos.y, 1, 48)

            if hasMelee then
                if creep:attack(target) == screeps.ERR.NOT_IN_RANGE then
                    if CreepAgent.isOnEdge(target.pos) then
                        Hive.moveTo(creep, chaseX, chaseY)
                    else
                        Hive.moveTo(creep, target)
                    end
                end
            elseif hasRanged and range > 3 then
                if CreepAgent.isOnEdge(target.pos) then
                    Hive.moveTo(creep, chaseX, chaseY)
                else
                    Hive.moveTo(creep, target)
                end
            end
            return
        end
    end

    -- Wait near the primary spawn, off the ways in and out of it.
    local spawns = scanRoom(room, screeps.FIND.MY_SPAWNS) ---@type StructureSpawn[]
    local spawn = CreepAgent.findClosest(creep.pos, spawns)
    if spawn and spawn.pos then
        self:park(spawn.pos)
    else
        local px = CreepAgent.clamp(creep.pos.x, 2, 47)
        local py = CreepAgent.clamp(creep.pos.y, 2, 47)
        if creep.pos.x ~= px or creep.pos.y ~= py then
            Hive.moveTo(creep, px, py)
        end
    end
end

---Step to the walkable neighbouring tile farthest from the nearest of threats, inside the room's
---border; false when no tile is farther than where the creep stands.
---@param threats Creep[]
---@return boolean
function CreepAgent:stepAwayFrom(threats)
    local creep = self.creep
    local terrain = self.room.getTerrain and self.room:getTerrain()
    local function nearest(x, y)
        local d = math.huge
        for _, h in ipairs(threats) do
            d = math.min(d, math.max(math.abs(x - h.pos.x), math.abs(y - h.pos.y)))
        end
        return d
    end
    local x, y = creep.pos.x, creep.pos.y
    local bestX, bestY, best = nil, nil, nearest(x, y)
    for dx = -1, 1 do
        for dy = -1, 1 do
            local nx, ny = x + dx, y + dy
            if (dx ~= 0 or dy ~= 0) and nx >= 2 and nx <= 47 and ny >= 2 and ny <= 47
                and not (terrain and terrain:get(nx, ny) == screeps.TERRAIN.WALL) then
                local d = nearest(nx, ny)
                if d > best then
                    bestX, bestY, best = nx, ny, d
                end
            end
        end
    end
    if not bestX then
        return false
    end
    Hive.moveTo(creep, bestX, bestY)
    return true
end

---7. Scout: fast 1-MOVE room intel explorer visiting adjacent connected rooms.
function CreepAgent:scout()
    local creep = self.creep
    local room = self.room
    local homeRoom = (self.memory and self.memory.room) or (room and room.name)
    if self.memory and not self.memory.room and homeRoom then
        self.memory.room = homeRoom
    end

    if room.name == homeRoom then
        self.memory.scoutTicks = 0
        local targetRoom = self.memory.targetRoom
        if targetRoom then
            local info = screeps.Memory and screeps.Memory.roomIntel and screeps.Memory.roomIntel[targetRoom]
            local now = screeps.Game.time or 0
            local ttl = (info and (info.hostiles or 0) > 0) and HOSTILE_INTEL_TTL or SCOUT_INTEL_TTL
            if info and info.lastSeen and (now - info.lastSeen) <= ttl then
                targetRoom = nil
            end
        end
        if not targetRoom then
            targetRoom = CreepAgent.pickNextScoutRoom(homeRoom)
            self.memory.targetRoom = targetRoom
    self.memory.noTargetSince = nil
        end

        local via = targetRoom and CreepAgent.scoutVia(homeRoom, targetRoom)
        if targetRoom and not via then
            -- Beyond a room with hostiles only: the scout would turn back there and pick it again.
            self.memory.targetRoom = nil
            targetRoom = nil
        end
        if targetRoom then
            if not self:moveAcrossExit(via, nil) then
                -- Unreachable for now: choose again next tick.
                self.memory.targetRoom = nil
            end
            return
        end

        -- All adjacent rooms recently scouted: hold near spawn inside safe interior.
        if CreepAgent.isOnEdge(creep.pos) then
            self:stepOffEdge()
            return
        end
        self:parkBySpawn()
        return
    end

    -- Inside an adjacent room: intel is already recorded by CreepAgent.run.
    if CreepAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    if #hostiles > 0 then
        -- Hostiles spotted: intel recorded, retreat back home immediately.
        self.memory.targetRoom = nil
        self:moveAcrossExit(homeRoom, nil)
        return
    end

    -- A 2-hop target lies beyond this room: keep going rather than turning back here, which
    -- would only pick the same target again at home.
    local targetRoom = self.memory.targetRoom
    if targetRoom and room.name ~= targetRoom then
        if self:moveAcrossExit(targetRoom, nil) then
            return
        end
        self.memory.targetRoom = nil
    end

    self.memory.scoutTicks = (self.memory.scoutTicks or 0) + 1
    if self.memory.scoutTicks < 4 then
        if creep.pos:getRangeTo(25, 25) > 8 then
            Hive.moveTo(creep, 25, 25)
        end
    else
        self.memory.targetRoom = nil
        self:moveAcrossExit(homeRoom, nil)
    end
end

---Assign a remoteHarvester to the remote source with the fewest assigned remoteHarvesters.
---@return Source|nil
function CreepAgent:resolveRemoteSource()
    if self.memory.sourceId and screeps.Game.getObjectById then
        local existing = screeps.Game.getObjectById(self.memory.sourceId) --[[@as Source|nil]]
        if existing and existing.room and existing.room.name == self.room.name then
            return existing
        end
        self.memory.sourceId = nil
    end

    local sources = scanRoom(self.room, screeps.FIND.SOURCES) ---@type Source[]
    if #sources == 0 then
        return nil
    end

    ---@type table<string, integer>
    local assignedCounts = {}
    for _, src in ipairs(sources) do
        assignedCounts[src.id] = 0
    end

    local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    for _, c in ipairs(myCreeps) do
        if c.id ~= self.creep.id and c.memory and c.memory.role == "remoteHarvester" and c.memory.sourceId then
            if assignedCounts[c.memory.sourceId] ~= nil then
                assignedCounts[c.memory.sourceId] = assignedCounts[c.memory.sourceId] + 1
            end
        end
    end

    -- The source with the most room for another miner: the fewest assigned, against the
    -- number energy_plan staffs it with for the room's capacity.
    local capacity = self.room.energyCapacityAvailable or 300
    local chosen, bestFree = sources[1], -math.huge
    for _, src in ipairs(sources) do
        local free = energyPlan.minersPerSource(sourceSeats(self.room, src), capacity) - (assignedCounts[src.id] or 0)
        if free > bestFree then
            chosen, bestFree = src, free
        end
    end

    self.memory.sourceId = chosen.id
    return chosen
end

---8. Remote Harvester: travels to targetRoom, harvests source, drops/transfers energy, flees if hostiles appear.
function CreepAgent:remoteHarvester()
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

    -- Flee back home if hostiles appear in any non-home room.
    if room.name ~= homeRoom then
        local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
        if #hostiles > 0 then
            self:moveAcrossExit(homeRoom, nil)
            return
        end
    end

    -- No remote room, as when the colony claims it to expand: harvest at home rather than wait
    -- out a lifetime by the spawn.
    if not targetRoom then
        if room.name ~= homeRoom then
            self:moveAcrossExit(homeRoom, nil)
        else
            self:harvester()
        end
        return
    end

    -- Transit to targetRoom (stay home if remote room is currently known to have hostiles).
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

    -- Inside targetRoom: step off edge and harvest.
    if CreepAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    local source = self:resolveRemoteSource()
    if not source then
        return
    end

    if creep:harvest(source) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, source)
        return
    end

    -- Offload energy to adjacent container, adjacent remoteHauler, or drop when full.
    local used = CreepAgent.getUsedEnergy(creep.store)
    local free = CreepAgent.getFreeEnergy(creep.store)
    if used > 0 then
        local containers = CreepAgent.findContainersNear(room, creep.pos, 1, nil)
        for _, c in ipairs(containers) do
            if CreepAgent.getFreeEnergy(c.store) > 0 then
                creep:transfer(c, screeps.RESOURCE.ENERGY)
                return
            end
        end

        local myCreeps = scanRoom(room, screeps.FIND.MY_CREEPS) ---@type Creep[]
        for _, c in ipairs(myCreeps) do
            if c.id ~= creep.id and c.memory and c.memory.role == "remoteHauler" and c.pos then
                if creep.pos:getRangeTo(c) <= 1 and CreepAgent.getFreeEnergy(c.store) > 0 then
                    creep:transfer(c, screeps.RESOURCE.ENERGY)
                    return
                end
            end
        end

        if free == 0 and creep.drop then
            creep:drop(screeps.RESOURCE.ENERGY)
        end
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

---Shared border-rally & cross-room assault transit for Hivemind counter-raids.
---@return boolean readyToEngage
function CreepAgent:handleAssaultTransit()
    local creep = self.creep
    local room = self.room
    local homeRoom = (self.memory and self.memory.room) or (room and room.name)
    local rmem = homeRoom and screeps.Memory and screeps.Memory.rooms and screeps.Memory.rooms[homeRoom]
    local targetRoom = rmem and rmem.attackTarget

    local now = screeps.Game.time
    if not targetRoom then
        local mem = self.memory or {}
        mem.targetRoom = nil
        mem.noTargetSince = mem.noTargetSince or now
        if homeRoom and room and room.name ~= homeRoom then
            self:moveAcrossExit(homeRoom, nil)
            return false
        end
        -- A wave whose target is gone would wait out its life at home: give the body back.
        local spawn = room and scanRoom(room, screeps.FIND.MY_SPAWNS)[1] ---@type StructureSpawn|nil
        if spawn and now - mem.noTargetSince >= RECYCLE_AFTER then
            if spawn:recycleCreep(creep) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, spawn)
            end
            return false
        end
        -- Back home from a called-off assault: left on the exit, the engine would carry it
        -- straight back across. Off it, it clears the exit too, so the next creep home has
        -- somewhere to step.
        if CreepAgent.isOnEdge(creep.pos) then
            self:stepOffEdge()
        elseif room and math.min(creep.pos.x, creep.pos.y, 49 - creep.pos.x, 49 - creep.pos.y) <= 3 then
            if spawn then
                Hive.moveTo(creep, spawn, { range = 4 })
            end
        end
        return false
    end
    self.memory.targetRoom = targetRoom

    if room.name == targetRoom then
        self.memory.state = "assault"
        if CreepAgent.isOnEdge(creep.pos) then
            self:stepOffEdge()
            return false
        end
        return true
    end

    if room.name == homeRoom then
        -- Defend home immediately if enemy raiders are inside!
        local homeHostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
        if #homeHostiles > 0 then
            return true
        end

        local exitDir = room.findExitTo and room:findExitTo(targetRoom)
        if type(exitDir) ~= "number" or exitDir <= 0 then
            return false
        end

        -- Rally near border exit until full wave (2 bruisers + 1-2 healers) is ready!
        if self.memory.state ~= "assault" then
            local rx, ry = 25, 25
            if exitDir == 1 then
                rx, ry = 25, 4
            elseif exitDir == 3 then
                rx, ry = 45, 25
            elseif exitDir == 5 then
                rx, ry = 25, 45
            elseif exitDir == 7 then
                rx, ry = 4, 25
            end
            local staged, hasHealer, hasAttacker = CreepAgent.inspectAssaultWave(room)
            local energyCap = room.energyCapacityAvailable or 300
            local waveSize = (energyCap >= 800) and 4 or 3
            if rmem then
                if rmem.assaultGatherStart == nil or #staged == 0 then
                    rmem.assaultGatherStart = screeps.Game.time or 0
                end
            end
            local waited = (screeps.Game.time or 0) - ((rmem and rmem.assaultGatherStart) or (screeps.Game.time or 0))


            -- A wave needs something to hit with: healers alone heal each other in the enemy
            -- room for ever, and tie its defenders up with them.
            if hasAttacker and ((#staged >= waveSize and hasHealer) or (waited >= 220 and #staged >= 2)) then
                for _, m in ipairs(staged) do
                    m.memory.state = "assault"
                end
                if rmem then
                    rmem.assaultGatherStart = nil
                end
            else
                if creep.pos:getRangeTo(rx, ry) > 2 then
                    Hive.moveTo(creep, rx, ry)
                end
                return false
            end
        end

        self:moveAcrossExit(targetRoom, exitDir)
        return false
    end

    if CreepAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return false
    end
    self:moveAcrossExit(targetRoom, nil)
    return false
end

---Shared focus-fire target selection for Hivemind assault waves.
---@return Creep|Structure|nil
function CreepAgent:selectAssaultTarget()
    local creep = self.creep
    local room = self.room
    local now = screeps.Game.time or 0
    if screeps.Memory and screeps.Memory.assaultFocusTick == now and screeps.Memory.assaultFocusRoom == room.name and screeps.Memory.assaultFocusId then
        local cached = screeps.Game.getObjectById and screeps.Game.getObjectById(screeps.Memory.assaultFocusId) --[[@as Creep|Structure|nil]]
        if cached and cached.room and cached.room.name == room.name then
            return cached
        end
    end

    local chosen = nil
    local hostiles = scanRoom(room, screeps.FIND.HOSTILE_CREEPS) ---@type Creep[]
    if #hostiles > 0 then
        local bestScore = math.mininteger
        for _, h in ipairs(hostiles) do
            local d = creep.pos:getRangeTo(h)
            local hpFrac = (h.hits and h.hitsMax and h.hitsMax > 0) and (h.hits / h.hitsMax) or 1
            local s = 100 - d * 2 + (1 - hpFrac) * 45
            if h.body then
                for _, p in ipairs(h.body) do
                    local pt = (type(p) == "table" and p.type) or p
                    if pt == screeps.PART.HEAL then
                        s = s + 60
                        break
                    elseif pt == screeps.PART.ATTACK or pt == screeps.PART.RANGED_ATTACK then
                        s = s + 35
                        break
                    end
                end
            end
            if s > bestScore then
                bestScore = s
                chosen = h
            end
        end
    end

    if not chosen then
        local hStructs = scanRoom(room, screeps.FIND.HOSTILE_STRUCTURES) ---@type Structure[]
        ---@type Structure[]
        local towers = {}
        ---@type Structure[]
        local spawns = {}
        ---@type Structure[]
        local others = {}
        for _, s in ipairs(hStructs) do
            if s.structureType == screeps.STRUCTURE.TOWER then
                table.insert(towers, s)
            elseif s.structureType == screeps.STRUCTURE.SPAWN then
                table.insert(spawns, s)
            elseif s.structureType ~= screeps.STRUCTURE.CONTROLLER then
                table.insert(others, s)
            end
        end
        if #towers > 0 then
            chosen = CreepAgent.findClosest(creep.pos, towers)
        elseif #spawns > 0 then
            chosen = CreepAgent.findClosest(creep.pos, spawns)
        elseif #others > 0 then
            chosen = CreepAgent.findClosest(creep.pos, others)
        end
    end

    if chosen and chosen.id and screeps.Memory then
        screeps.Memory.assaultFocusTick = now
        screeps.Memory.assaultFocusRoom = room.name
        screeps.Memory.assaultFocusId = chosen.id
    end
    return chosen
end

---10. Assault Bruiser: coordinated counter-raid frontline attacker.
function CreepAgent:assault()
    local creep = self.creep
    if not self:handleAssaultTransit() then
        return
    end
    -- Pull back to friendly healer if critically low HP (< 25%).
    if creep.hits and creep.hitsMax and creep.hits < creep.hitsMax * 0.25 then
        local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
        for _, ally in ipairs(myCreeps) do
            if ally.id ~= creep.id and ally.memory and ally.memory.role == "healer" then
                Hive.moveTo(creep, ally)
                return
            end
        end
    end
    local target = self:selectAssaultTarget()
    if not target then
        if creep.pos:getRangeTo(25, 25) > 5 then
            Hive.moveTo(creep, 25, 25)
        end
        return
    end
    if creep:attack(target) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, target)
    end
end

---11. Siege Dismantler: breaches enemy towers, spawns, extensions, and ramparts (50 dmg/WORK).
function CreepAgent:dismantler()
    local creep = self.creep
    if not self:handleAssaultTransit() then
        return
    end
    -- Pull back toward a friendly healer when critically damaged (< 30% HP).
    if creep.hits and creep.hitsMax and creep.hits < creep.hitsMax * 0.30 then
        local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
        for _, ally in ipairs(myCreeps) do
            if ally.id ~= creep.id and ally.memory and ally.memory.role == "healer" then
                Hive.moveTo(creep, ally)
                return
            end
        end
    end

    -- Prioritize hostile structures: Tower -> Spawn -> Extension -> Storage -> Rampart -> other.
    local structs = scanRoom(self.room, screeps.FIND.HOSTILE_STRUCTURES) ---@type Structure[]
    local best = nil ---@type Structure|nil
    local bestScore = -1
    for _, s in ipairs(structs) do
        if s.structureType ~= screeps.STRUCTURE.CONTROLLER and s.hits and s.hits > 0 then
            local prio = 20
            if s.structureType == screeps.STRUCTURE.TOWER then
                prio = 100
            elseif s.structureType == screeps.STRUCTURE.SPAWN then
                prio = 90
            elseif s.structureType == screeps.STRUCTURE.EXTENSION then
                prio = 65
            elseif s.structureType == screeps.STRUCTURE.STORAGE then
                prio = 55
            elseif s.structureType == screeps.STRUCTURE.RAMPART then
                prio = 40
            end
            local d = creep.pos:getRangeTo(s)
            local score = prio * 10 - d
            if score > bestScore then
                bestScore = score
                best = s
            end
        end
    end

    if not best then
        if creep.pos:getRangeTo(25, 25) > 5 then
            Hive.moveTo(creep, 25, 25)
        end
        return
    end
    if creep:dismantle(best) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, best)
    end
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
        self.memory.targetRoom = rmem and rmem.remoteRoom or nil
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

---13. Mineral Harvester: harvests room minerals at RCL 6+ (with Extractor) and deposits into Storage.
---Where a mineralHarvester takes res: the nearer of the storage and the terminal with room for
---it (the hub moves minerals between them), so one hemmed-in store does not stall it.
---@param creep Creep
---@param storage StructureStorage
---@param res string
---@return Structure
local function mineralDropOff(creep, storage, res)
    local terminal = creep.room.terminal
    if not terminal or not terminal.my or (terminal.store:getFreeCapacity(res) or 0) <= 0 then
        return storage
    end
    if (storage.store:getFreeCapacity(res) or 0) <= 0
        or creep.pos:getRangeTo(terminal) < creep.pos:getRangeTo(storage) then
        return terminal
    end
    return storage
end

function CreepAgent:mineralHarvester()
    local creep = self.creep
    local room = self.room
    local minerals = scanRoom(room, screeps.FIND.MINERALS) ---@type Mineral[]
    local mineral = minerals[1]
    local storage = CreepAgent.findRoomStorage(room)
    if not mineral or not storage then
        return
    end
    local resType = mineral.mineralType
    local carried = (creep.store and resType and creep.store:getUsedCapacity(resType)) or 0
    local free = (creep.store and creep.store:getFreeCapacity()) or 0

    local deliverTo = mineralDropOff(creep, storage, resType)
    if carried > 0 and (free == 0 or (mineral.mineralAmount or 0) <= 0) then
        if creep:transfer(deliverTo, resType) == screeps.ERR.NOT_IN_RANGE then
            Hive.moveTo(creep, deliverTo)
        end
        return
    end

    if (mineral.mineralAmount or 0) > 0 then
        Hive.act(creep, "harvest", mineral)
    elseif carried > 0 then
        if creep:transfer(deliverTo, resType) == screeps.ERR.NOT_IN_RANGE then
            Hive.moveTo(creep, deliverTo)
        end
    else
        -- The mineral takes 50,000 ticks to refill: rather than wait out its life beside it,
        -- the creep gives its body back.
        local spawn = scanRoom(room, screeps.FIND.MY_SPAWNS)[1] ---@type StructureSpawn|nil
        if spawn and spawn:recycleCreep(creep) == screeps.ERR.NOT_IN_RANGE then
            Hive.moveTo(creep, spawn)
        end
    end
end

---14. Combat Healer: hugs frontline assault/dismantler creeps and sustains the wave under tower fire.
function CreepAgent:healer()
    local creep = self.creep
    if creep.hits and creep.hitsMax and creep.hits < creep.hitsMax then
        creep:heal(creep)
    end
    -- The wave's attackers are gone: go home and wait for the next wave.
    local homeRoom = self.memory.room
    if self.memory.state == "assault" and homeRoom and not CreepAgent.waveHasAttacker(homeRoom) then
        self.memory.state, self.memory.retreating = nil, true
    end
    if self.memory.retreating then
        if self.room.name ~= homeRoom then
            self:moveAcrossExit(homeRoom, nil)
            return
        end
        self.memory.retreating = nil
    end
    if not self:handleAssaultTransit() then
        return
    end
    local myCreeps = scanRoom(self.room, screeps.FIND.MY_CREEPS) ---@type Creep[]
    local wounded = nil
    local lowestRatio = 1.0
    ---@type Creep[]
    local frontline = {}
    for _, ally in ipairs(myCreeps) do
        if ally.id ~= creep.id then
            if ally.hits and ally.hitsMax and ally.hitsMax > 0 and ally.hits < ally.hitsMax then
                local r = ally.hits / ally.hitsMax
                if r < lowestRatio then
                    lowestRatio = r
                    wounded = ally
                end
            end
            if ally.memory and (ally.memory.role == "dismantler" or ally.memory.role == "assault") then
                table.insert(frontline, ally)
            end
        end
    end
    if wounded then
        local d = creep.pos:getRangeTo(wounded)
        if d <= 1 then
            creep:heal(wounded)
        elseif d <= 3 then
            creep:rangedHeal(wounded)
            Hive.moveTo(creep, wounded)
        else
            Hive.moveTo(creep, wounded)
        end
        return
    end
    if #frontline > 0 then
        local lead = CreepAgent.findClosest(creep.pos, frontline)
        if lead then
            if creep.pos:getRangeTo(lead) <= 1 then
                creep:heal(lead) -- pre-heal frontline siege/assault creep
            else
                Hive.moveTo(creep, lead)
            end
        end
        return
    end
    if creep.pos:getRangeTo(25, 25) > 5 then
        Hive.moveTo(creep, 25, 25)
    end
end

---15. Reserver: reserves the assigned remote mining room's controller for 2x source energy capacity (3000).
function CreepAgent:reserver()
    local creep = self.creep
    local room = self.room
    local homeRoom = self.memory.homeRoom or self.memory.room or room.name
    self.memory.homeRoom = homeRoom
    local rmem = screeps.Memory and screeps.Memory.rooms and screeps.Memory.rooms[homeRoom]
    if room.name == homeRoom then
        self.memory.targetRoom = rmem and rmem.remoteRoom or nil
    end
    local targetRoom = self.memory.targetRoom
    if not targetRoom then
        return
    end
    if room.name ~= targetRoom then
        self:moveAcrossExit(targetRoom, nil)
        return
    end
    if self:stepOffEdge() then
        return
    end
    local ctrl = room.controller
    if not ctrl then
        return
    end
    if ctrl.reservation and ctrl.reservation.username and ctrl.reservation.username ~= "" then
        local myRoom = screeps.Game.rooms and screeps.Game.rooms[homeRoom]
        local myOwner = myRoom and myRoom.controller and myRoom.controller.owner and myRoom.controller.owner.username
        if myOwner and ctrl.reservation.username ~= myOwner then
            if creep:attackController(ctrl) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, ctrl)
            end
            return
        end
    end
    if creep:reserveController(ctrl) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, ctrl)
    end
end

---16. Claimer: claims a neutral adjacent room controller when GCL allows expansion.
function CreepAgent:claimer()
    local creep = self.creep
    local room = self.room
    local homeRoom = self.memory.homeRoom or self.memory.room or room.name
    self.memory.homeRoom = homeRoom
    local targetRoom = self.memory.targetRoom
    if not targetRoom then
        return
    end
    if room.name ~= targetRoom then
        self:moveAcrossExit(targetRoom, nil)
        return
    end
    if self:stepOffEdge() then
        return
    end
    local ctrl = room.controller
    if not ctrl or ctrl.my then
        return
    end
    if creep:claimController(ctrl) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, ctrl)
    end
end

---17. Pioneer: bootstraps a newly claimed expansion room by placing and building its initial Spawn.
function CreepAgent:pioneer()
    local creep = self.creep
    local room = self.room
    local targetRoom = self.memory.targetRoom
    if not targetRoom then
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

    -- Ensure an initial Spawn construction site exists once the room is claimed.
    if room.controller and room.controller.my then
        RoomPlanner.placeInitialSpawn(room)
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
        if room.controller and room.controller.my then
            self:upgradeRoomController()
            return
        end
    else
        local src = self:findNearestSource()
        if src then
            Hive.act(creep, "harvest", src)
        end
    end
end

---@type table<string, fun(self: CreepAgent)>
local ROLE_HANDLERS <const> = {
    harvester = CreepAgent.harvester,
    miner = CreepAgent.miner,
    hauler = CreepAgent.hauler,
    upgrader = CreepAgent.upgrader,
    builder = CreepAgent.builder,
    defender = CreepAgent.defender,
    scout = CreepAgent.scout,
    remoteHarvester = CreepAgent.remoteHarvester,
    remoteHauler = CreepAgent.remoteHauler,
    remoteBuilder = CreepAgent.remoteBuilder,
    mineralHarvester = CreepAgent.mineralHarvester,
    reserver = CreepAgent.reserver,
    claimer = CreepAgent.claimer,
    pioneer = CreepAgent.pioneer,
    assault = CreepAgent.assault,
    dismantler = CreepAgent.dismantler,
    healer = CreepAgent.healer,
    hub = function(self) Hub.run(self.creep) end,
}

-- Roles that work only in their own room (memory.room) and do not look beyond it.
---@type table<string, boolean>
local HOME_ROLES <const> = {
    harvester = true, miner = true, hauler = true, upgrader = true, builder = true, mineralHarvester = true, hub = true,
}

---Execute this creep's role behavior for the current tick.
function CreepAgent:execute()
    local role = self.memory.role or "harvester"
    local home = self.memory.room
    if HOME_ROLES[role] and home and self.room and self.room.name ~= home then
        -- Pushed or routed out of its room: its role would stand here for good.
        self:moveAcrossExit(home, nil)
        return
    end
    local handler = ROLE_HANDLERS[role] or CreepAgent.harvester
    handler(self)
end

---A creep's turn under the named role's handler, for a strategy module's role (compose.lua):
---what CreepAgent.run does for a creep whose memory names that role.
---@param role string
---@return fun(creep: Creep)
function CreepAgent.runner(role)
    local handler = ROLE_HANDLERS[role] or CreepAgent.harvester
    local home = HOME_ROLES[role]
    return function(creep)
        if not creep or creep.spawning or not creep.memory then
            return
        end
        if creep.room then
            CreepAgent.recordRoomIntel(creep.room)
        end
        if creep.memory.role ~= "hauler" and Hive.resume(creep) then return end
        if creep.memory.boost and Labs.boostCreep(creep) then return end
        local agent = CreepAgent.new(creep)
        if home and agent.memory.room and agent.room and agent.room.name ~= agent.memory.room then
            agent:moveAcrossExit(agent.memory.room, nil)
            return
        end
        handler(agent)
    end
end

---Static dispatcher for running any creep according to creep.memory.role.
---@param creep? Creep
function CreepAgent.run(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    if creep.room then
        CreepAgent.recordRoomIntel(creep.room)
    end
    if creep.memory.role ~= "hauler" and Hive.resume(creep) then return end
    if creep.memory.boost and Labs.boostCreep(creep) then return end
    CreepAgent.new(creep):execute()
end

return CreepAgent
