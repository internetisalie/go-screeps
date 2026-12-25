-- agent.lua: CreepAgent, what every creep role shares: finding energy and where it is needed,
-- moving between rooms, parking and what a room's intel records. The roles add their methods to it
-- (roles.lua, haulers.lua, builders.lua).

local screeps <const> = require("screeps")
local Hive <const> = require("hive")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local BuildPlan <const> = require("build_plan")
local Plans <const> = require("plans")
local Claims <const> = require("claims")
local NO_PATH_BACKOFF <const> = 20 -- ticks before retrying an unreachable exit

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

---@class DeliveryOptions
---@field includeControllerContainer? boolean
---@field includeStorage? boolean
---@field includeContainers? boolean
---@field except? string a store to pass over, by id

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

---Record visible room intelligence (owner, source count, hostiles, tick) into Memory.roomIntel.
---@param room? Room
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
        self:notePlan(nil)
    elseif (not self.memory.working) and free == 0 then
        self.memory.working = true
        self.memory.pileId = nil
        self:notePlan(nil)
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
---@param claims? EnergyClaims what other creeps will take: a pile with too little left is passed over
---@return Resource|nil
function CreepAgent:findDroppedEnergy(allowSmall, claims)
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
    if claims then
        list = claims:unclaimed(list, allowSmall and 1 or 25)
    end
    local pile = CreepAgent.findClosest(self.creep.pos, list)
    self.memory.pileId = pile and pile.id or nil
    return pile
end

---@param claims? EnergyClaims
---@return Tombstone|nil
function CreepAgent:findEnergyTombstone(claims)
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
    if claims then
        rich = claims:unclaimed(rich, 1)
    end
    return CreepAgent.findClosest(self.creep.pos, rich)
end

---@param claims? EnergyClaims what other creeps will take
---@return StructureContainer|nil
function CreepAgent:findAnyEnergyContainer(claims)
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

    if claims then
        rich, any = claims:unclaimed(rich, 50), claims:unclaimed(any, 1)
    end
    if #rich > 0 then
        return CreepAgent.findClosest(self.creep.pos, rich)
    end
    return CreepAgent.findClosest(self.creep.pos, any)
end

---The objects of list but the one with id.
---@generic T
---@param list T[]
---@param id string
---@return T[]
function CreepAgent.without(list, id)
    local out = {}
    for _, o in ipairs(list) do
        if o.id ~= id then
            out[#out + 1] = o
        end
    end
    return out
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
    local except = opts.except
    if except then
        spawnOrExt, towers = CreepAgent.without(spawnOrExt, except), CreepAgent.without(towers, except)
        storage = storage and storage.id ~= except and storage or nil
    end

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
            if c.id ~= except and CreepAgent.getFreeEnergy(c.store) >= 50 then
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

---Generic energy acquisition for workers: upgraders at the controller first, then as planned
---(fetchEnergy).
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

    return self:fetchEnergy()
end

---The energy a worker could fetch, by the step of its trip that would (build_plan.lua). Looking for
---a pile writes memory.pileId, the pile the creep keeps to: each step has the value it leaves.
---@param claims EnergyClaims what other creeps will take
---@return table<string, { action: string, target: table, pileId?: string }>
function CreepAgent:fetchable(claims)
    local memory = self.memory
    local before = memory.pileId
    local storage = CreepAgent.findRoomStorage(self.room)
    local pile = self:findDroppedEnergy(false, claims)
    local afterPile = memory.pileId
    local container = self:findAnyEnergyContainer(claims)
    local scraps = self:findDroppedEnergy(true, claims)
    local afterScraps = memory.pileId
    memory.pileId = before
    local steps = {}
    local function offer(name, action, target, pileId)
        if target then
            steps[name] = { action = action, target = target, pileId = pileId }
        end
    end
    offer("storage", "withdraw", storage and CreepAgent.getUsedEnergy(storage.store) >= 100 and storage, before)
    offer("pile", "pickup", pile, afterPile)
    offer("container", "withdraw", container, afterPile)
    offer("scraps", "pickup", scraps, afterScraps)
    offer("spare", "withdraw", self:findSpareSpawnEnergy(), afterScraps)
    offer("source", "harvest", self:findNearestSource(), afterScraps)
    return steps
end

---Carries out the first step of a worker's trip: fetch energy. One refused, as by a way that is
---blocked, is planned round. It is asked when the job before it ends or is due for review
---(hive.lua); a plan counts when the step or its target changes.
---@return boolean
function CreepAgent:fetchEnergy()
    local creep, memory = self.creep, self.memory
    local role = memory.role or "worker"
    local was = memory.step
    local steps = self:fetchable(Claims.of(creep, was and was.id))
    local facts = {}
    for name in pairs(steps) do
        facts[name] = 1
    end
    while true do
        local name, why = Plans.first(BuildPlan.TRIP, facts)
        local step = name and steps[name]
        if not name or not step then
            if why == "budget" then Plans.made(role, why) end
            return false
        end
        memory.pileId = step.pileId
        if Hive.act(creep, step.action, step.target) then
            self:notePlan(name, step.target.id)
            return true
        end
        facts[name] = 0
    end
end

---Notes the step a worker carries out now, in memory.step, and counts the plan it belongs to when it
---is not the one before; nil when it carries out none.
---@param name string|nil
---@param id? string its target
function CreepAgent:notePlan(name, id)
    local memory = self.memory
    local was = memory.step
    if was and was.name == name and was.id == id then
        return
    end
    local role = memory.role or "worker"
    if was then
        local why = Plans.reason({ action = was.action, id = was.id, review = math.huge }, memory.working == true)
        Plans.ended(role, why == "refused" and "changed" or why)
    end
    memory.step = name and { name = name, id = id, action = memory.job and memory.job.action } or nil
    if name then Plans.made(role, name) end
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

return CreepAgent
