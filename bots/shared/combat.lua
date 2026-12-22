-- combat.lua: Object-oriented CombatAgent for home defense, tower control,
-- cross-room scouting, and synchronized raiding squads.
-- Roles: defender, scout, brawler, skirmisher, medic.

local screeps <const> = require("screeps")

---@type table<integer, FindConstant>
local EXIT_DIRS <const> = {
    [1] = screeps.FIND.EXIT_TOP,
    [3] = screeps.FIND.EXIT_RIGHT,
    [5] = screeps.FIND.EXIT_BOTTOM,
    [7] = screeps.FIND.EXIT_LEFT,
}

---@class AdjacentRoomEntry
---@field dir FindConstant
---@field roomName string|nil

---@class CombatAgent
---@field creep Creep
---@field room Room
---@field memory table<string, any>
local CombatAgent = {}
CombatAgent.__index = CombatAgent

--- --- Static Utilities ---

---@param store Store|nil
---@return integer
function CombatAgent.getUsedEnergy(store)
    if not store or not store.getUsedCapacity then
        return 0
    end
    return store:getUsedCapacity(screeps.RESOURCE.ENERGY) or 0
end

---@param creep Creep|nil
---@param partType BodyPartType
---@return boolean
function CombatAgent.hasPart(creep, partType)
    if not creep or not creep.body then
        return false
    end
    for _, p in ipairs(creep.body) do
        local pt = (type(p) == "table" and p.type) or p
        local hits = (type(p) == "table" and p.hits) or 100
        if pt == partType and hits > 0 then
            return true
        end
    end
    return false
end

---@param creep Creep|nil
---@param partType BodyPartType
---@return integer
function CombatAgent.countPart(creep, partType)
    if not creep or not creep.body then
        return 0
    end
    local n = 0
    for _, p in ipairs(creep.body) do
        local pt = (type(p) == "table" and p.type) or p
        local hits = (type(p) == "table" and p.hits) or 100
        if pt == partType and hits > 0 then
            n = n + 1
        end
    end
    return n
end

---@param pos RoomPosition|nil
---@return boolean
function CombatAgent.isOnEdge(pos)
    if not pos then
        return false
    end
    return pos.x <= 0 or pos.x >= 49 or pos.y <= 0 or pos.y >= 49
end

--- --- Body Builders ---

---@param budget integer
---@return BodyPartType[]|nil
function CombatAgent.buildDefenderBody(budget)
    if budget < 190 then
        return nil
    end
    if budget >= 550 then
        return {
            screeps.PART.TOUGH, screeps.PART.TOUGH,
            screeps.PART.ATTACK, screeps.PART.ATTACK,
            screeps.PART.RANGED_ATTACK,
            screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE,
        } -- 530
    elseif budget >= 300 then
        return {
            screeps.PART.TOUGH, screeps.PART.TOUGH,
            screeps.PART.ATTACK, screeps.PART.ATTACK,
            screeps.PART.MOVE, screeps.PART.MOVE,
        } -- 280
    end
    return { screeps.PART.TOUGH, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE } -- 190
end

---Frontline melee brawler: TOUGH + ATTACK + 1:1 MOVE for relentless pursuit.
---@param budget integer
---@return BodyPartType[]|nil
function CombatAgent.buildBrawlerBody(budget)
    if budget < 260 then
        return nil
    end
    if budget < 400 then
        if budget >= 280 then
            return {
                screeps.PART.TOUGH, screeps.PART.TOUGH,
                screeps.PART.ATTACK, screeps.PART.ATTACK,
                screeps.PART.MOVE, screeps.PART.MOVE,
            } -- 280
        end
        return { screeps.PART.ATTACK, screeps.PART.ATTACK, screeps.PART.MOVE, screeps.PART.MOVE } -- 260
    end

    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    -- Front-load TOUGH armor (up to 4).
    local toughCount = math.min(4, budget // 250)
    for _ = 1, toughCount do
        if cost + 60 <= budget then
            table.insert(body, screeps.PART.TOUGH)
            cost = cost + 10
        end
    end

    local attackCount = 0
    while cost + 130 <= budget and (#body + attackCount + 2) <= 24 do
        table.insert(body, screeps.PART.ATTACK)
        cost = cost + 80
        attackCount = attackCount + 1
        -- Reserve 50 for paired MOVE.
        cost = cost + 50
    end
    -- Reclaim reserved move budget and append MOVE parts.
    cost = cost - (attackCount * 50)
    local moveCount = math.min(24 - #body, math.max(attackCount, (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

---Ranged skirmisher: RANGED_ATTACK + fast MOVE for kiting.
---@param budget integer
---@return BodyPartType[]|nil
function CombatAgent.buildSkirmisherBody(budget)
    if budget < 250 then
        return nil
    end
    if budget < 400 then
        if budget >= 260 then
            return { screeps.PART.TOUGH, screeps.PART.RANGED_ATTACK, screeps.PART.MOVE, screeps.PART.MOVE } -- 260
        end
        return { screeps.PART.RANGED_ATTACK, screeps.PART.MOVE, screeps.PART.MOVE } -- 250
    end

    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    local rangedCount = 0
    while cost + 200 <= budget and (#body + rangedCount + 2) <= 22 do
        table.insert(body, screeps.PART.RANGED_ATTACK)
        cost = cost + 150
        rangedCount = rangedCount + 1
        cost = cost + 50 -- reserve paired MOVE
    end
    cost = cost - (rangedCount * 50)
    if cost + (rangedCount * 50) + 60 <= budget and #body + rangedCount + 2 <= 22 then
        table.insert(body, 1, screeps.PART.TOUGH)
        cost = cost + 10
    end
    local moveCount = math.min(22 - #body, math.max(rangedCount, (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

---Combat medic: HEAL + MOVE (scales up to 6+ HEAL parts at RCL 4+ to out-heal tower fire).
---@param budget integer
---@return BodyPartType[]|nil
function CombatAgent.buildMedicBody(budget)
    if budget < 300 then
        return nil
    end
    ---@type BodyPartType[]
    local body = {}
    local cost = 0
    local healCount = 0
    while cost + 300 <= budget and (#body + healCount + 2) <= 20 do
        table.insert(body, screeps.PART.HEAL)
        cost = cost + 250
        healCount = healCount + 1
        cost = cost + 50 -- reserve paired MOVE
    end
    cost = cost - (healCount * 50)
    if healCount == 0 then
        return { screeps.PART.HEAL, screeps.PART.MOVE }
    end
    local moveCount = math.min(20 - #body, math.max(healCount, (budget - cost) // 50))
    for _ = 1, moveCount do
        if cost + 50 <= budget then
            table.insert(body, screeps.PART.MOVE)
            cost = cost + 50
        end
    end
    return body
end

--- --- Threat Assessment & Home Towers ---

---@param room Room
---@return integer, Creep[]
function CombatAgent.assessThreat(room)
    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    local threatLevel = 0
    for _, h in ipairs(hostiles) do
        threatLevel = threatLevel + 1
        threatLevel = threatLevel + CombatAgent.countPart(h, screeps.PART.ATTACK) * 2
        threatLevel = threatLevel + CombatAgent.countPart(h, screeps.PART.RANGED_ATTACK) * 2
        threatLevel = threatLevel + CombatAgent.countPart(h, screeps.PART.HEAL) * 3
    end
    if room.memory then
        room.memory.threat = {
            level = threatLevel,
            count = #hostiles,
            tick = screeps.Game.time or 0,
        }
    end
    return threatLevel, hostiles
end

-- A tower repair scan walks every structure in the room. Towers in a room share
-- one scan, and its result stands for REPAIR_SCAN_TICKS: rescanning per tower
-- per tick cost about 1 CPU of a 2 CPU turn in a six-room colony. The cache
-- lives on the heap, so a reload only costs one fresh scan.
local REPAIR_SCAN_TICKS <const> = 10
local repairScans = {} ---@type table<string, {id: string|nil, rescan: integer}>

---@param s Structure|nil
---@return boolean
local function needsTowerRepair(s)
    if not (s and s.hits and s.hitsMax and s.hitsMax > 0) then
        return false
    end
    if s.structureType == screeps.STRUCTURE.RAMPART then
        return s.hits < 3000
    end
    if s.structureType == screeps.STRUCTURE.CONTAINER or s.structureType == screeps.STRUCTURE.ROAD then
        return s.hits < s.hitsMax * 0.5
    end
    return false
end

---The most damaged rampart under 3000 hits, or container or road under half hits.
---@param room Room
---@return Structure|nil
local function towerRepairTarget(room)
    local now = screeps.Game.time or 0
    local scan = repairScans[room.name]
    if scan and now < scan.rescan then
        if not scan.id then
            return nil
        end
        local cached = screeps.Game.getObjectById(scan.id) --[[@as Structure|nil]]
        if needsTowerRepair(cached) then
            return cached
        end
    end
    ---@type Structure|nil
    local best = nil
    local bestHits = math.maxinteger
    for _, s in ipairs(room:find(screeps.FIND.STRUCTURES) or {}) do
        if s.hits and s.hits < bestHits and needsTowerRepair(s) then
            bestHits = s.hits
            best = s
        end
    end
    repairScans[room.name] = { id = best and best.id, rescan = now + REPAIR_SCAN_TICKS }
    return best
end

-- Tower ids per room, from a MY_STRUCTURES scan every TOWER_SCAN_TICKS (or
-- sooner when a known tower is gone), instead of a full scan every tick.
local TOWER_SCAN_TICKS <const> = 50
local towerScans = {} ---@type table<string, {ids: string[], rescan: integer}>

---@param room Room
---@return StructureTower[]
local function roomTowers(room)
    local now = screeps.Game.time or 0
    local scan = towerScans[room.name] ---@type {ids: string[], rescan: integer}|nil
    if scan and now < scan.rescan then
        local towers = {} ---@type StructureTower[]
        for _, id in ipairs(scan.ids) do
            local t = screeps.Game.getObjectById(id) --[[@as StructureTower|nil]]
            if not t then
                scan = nil
                break
            end
            towers[#towers + 1] = t
        end
        if scan then
            return towers
        end
    end
    local towers, ids = {}, {} ---@type StructureTower[], string[]
    for _, s in ipairs(room:find(screeps.FIND.MY_STRUCTURES) or {}) do
        if s.structureType == screeps.STRUCTURE.TOWER then
            towers[#towers + 1] = s
            ids[#ids + 1] = s.id
        end
    end
    towerScans[room.name] = { ids = ids, rescan = now + TOWER_SCAN_TICKS }
    return towers
end

---@param room Room
---@param hostiles Creep[]|nil
function CombatAgent.runTowers(room, hostiles)
    ---@type StructureTower[]
    local towers = {}
    for _, t in ipairs(roomTowers(room)) do
        if CombatAgent.getUsedEnergy(t.store) >= 10 then
            towers[#towers + 1] = t
        end
    end
    if #towers == 0 then
        return
    end

    local hostileList = hostiles or room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    local myCreeps = room:find(screeps.FIND.MY_CREEPS) or {} ---@type Creep[]
    ---@type Creep|nil
    local wounded = nil
    local lowestRatio = 1.0
    for _, c in ipairs(myCreeps) do
        if c.hits and c.hitsMax and c.hitsMax > 0 and c.hits < c.hitsMax then
            local ratio = c.hits / c.hitsMax
            if ratio < lowestRatio then
                lowestRatio = ratio
                wounded = c
            end
        end
    end

    local repairTarget, repairLooked = nil, false ---@type Structure|nil, boolean
    for _, tower in ipairs(towers) do
        if #hostileList > 0 then
            -- Focus-fire closest hostile (preferring healers if close).
            local target = tower.pos:findClosestByRange(hostileList) or hostileList[1]
            tower:attack(target)
        elseif wounded then
            tower:heal(wounded)
        elseif CombatAgent.getUsedEnergy(tower.store) > 500 then
            -- Maintain critical ramparts and structures when energy is plentiful.
            if not repairLooked then
                repairTarget, repairLooked = towerRepairTarget(room), true
            end
            if repairTarget then
                tower:repair(repairTarget)
            end
        end
    end
end

--- --- Map & Cross-Room Helpers ---

---Returns list of `{ dir = exitConst, roomName = name }` for rooms connected to `room`.
---@param room Room|nil
---@return AdjacentRoomEntry[]
function CombatAgent.getAdjacentRooms(room)
    ---@type AdjacentRoomEntry[]
    local result = {}
    if not room or not room.name then
        return result
    end

    if screeps.Game.map and screeps.Game.map.describeExits then
        local exits = screeps.Game.map.describeExits(room.name)
        if type(exits) == "table" then
            for k, adjName in pairs(exits) do
                local dirNum = tonumber(k)
                if dirNum and EXIT_DIRS[dirNum] and type(adjName) == "string" and adjName ~= "" then
                    table.insert(result, { dir = EXIT_DIRS[dirNum], roomName = adjName })
                end
            end
        end
        if #result > 0 then
            table.sort(result, function(a, b) return a.roomName < b.roomName end)
            return result
        end
    end

    -- Fallback when Game.map.describeExits is unavailable: check which exit directions have tiles.
    local orderedDirs <const> = {
        screeps.FIND.EXIT_TOP or 1,
        screeps.FIND.EXIT_RIGHT or 3,
        screeps.FIND.EXIT_BOTTOM or 5,
        screeps.FIND.EXIT_LEFT or 7,
    }
    for _, dir in ipairs(orderedDirs) do
        local tiles = room:find(dir)
        if tiles and #tiles > 0 then
            table.insert(result, { dir = dir, roomName = nil })
        end
    end
    return result
end

---Resolve exit direction from `room` toward `targetRoom`.
---@param room Room|nil
---@param targetRoom string|nil
---@return FindConstant|nil
function CombatAgent.resolveExitDir(room, targetRoom)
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

---Pick a rally point 4 tiles inward from the midpoint of an exit.
---@param room Room
---@param exitDir FindConstant
---@return integer, integer
function CombatAgent.getRallyPoint(room, exitDir)
    local tiles = room:find(exitDir) or {} ---@type RoomPosition[]
    if #tiles == 0 then
        return 25, 25
    end
    local mid = tiles[math.max(1, (#tiles + 1) // 2)]
    local rx, ry = mid.x, mid.y
    if rx <= 1 then
        rx = 5
    elseif rx >= 48 then
        rx = 44
    end
    if ry <= 1 then
        ry = 5
    elseif ry >= 48 then
        ry = 44
    end
    return rx, ry
end

---Scan a non-home room and record hostile intel in Memory.scoutedRooms / Memory.raidTarget.
---@param room Room|nil
function CombatAgent.updateIntel(room)
    if not room or not room.name then
        return
    end
    local isMyRoom = (room.controller and room.controller.my)
        or (#(room:find(screeps.FIND.MY_SPAWNS) or {}) > 0)
    if isMyRoom then
        if screeps.Memory.scoutedRooms then
            screeps.Memory.scoutedRooms[room.name] = nil
        end
        if screeps.Memory.raidTarget == room.name then
            screeps.Memory.raidTarget = nil
        end
        return
    end
    if not screeps.Memory.scoutedRooms then
        screeps.Memory.scoutedRooms = {}
    end

    local hostileSpawns = room:find(screeps.FIND.HOSTILE_SPAWNS) or {} ---@type StructureSpawn[]
    local hostileCreeps = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    local hostileStructs = room:find(screeps.FIND.HOSTILE_STRUCTURES) or {} ---@type Structure[]
    local ctrl = room.controller

    local hostileCtrl = false
    local ownerName = ""
    if ctrl and ctrl.owner and not ctrl.my then
        hostileCtrl = true
        ownerName = ctrl.owner.username or "enemy"
    end

    local score = (#hostileSpawns * 100) + (#hostileCreeps * 20) + (#hostileStructs * 10)
    if hostileCtrl then
        score = score + 50
    end

    local safeMode = hostileCtrl and ctrl and ctrl.safeMode or 0
    screeps.Memory.scoutedRooms[room.name] = {
        lastSeen = screeps.Game.time or 0,
        score = score,
        hasSpawn = (#hostileSpawns > 0),
        hasHostiles = (score > 0),
        hostileCreeps = #hostileCreeps,
        owner = ownerName,
        -- The tick another player's safe mode ends: no attack lands in the room before then.
        safeModeUntil = safeMode > 0 and (screeps.Game.time or 0) + safeMode or nil,
    }

    -- Select the highest-priority discovered enemy room not in safe mode as Memory.raidTarget.
    local now = screeps.Game.time or 0
    local bestRoom = nil
    local bestScore = 0
    for rName, info in pairs(screeps.Memory.scoutedRooms) do
        local visRoom = screeps.Game.rooms and screeps.Game.rooms[rName]
        local owned = visRoom and ((visRoom.controller and visRoom.controller.my)
            or (#(visRoom:find(screeps.FIND.MY_SPAWNS) or {}) > 0))
        if not owned and info and info.hasHostiles and (info.score or 0) > bestScore
            and (info.safeModeUntil or 0) <= now then
            bestScore = info.score
            bestRoom = rName
        end
    end

    if bestRoom then
        screeps.Memory.raidTarget = bestRoom
    else
        local target = screeps.Memory.raidTarget
        local info = target and screeps.Memory.scoutedRooms[target]
        if (target == room.name and score == 0) or (info and (info.safeModeUntil or 0) > now) then
            screeps.Memory.raidTarget = nil
        end
    end
end

---Choose which adjacent room a scout should explore next.
---@param homeRoom Room|nil
---@return string|nil, FindConstant|nil
function CombatAgent.pickNextScoutTarget(homeRoom)
    if not homeRoom then
        return nil, nil
    end
    local adj = CombatAgent.getAdjacentRooms(homeRoom)
    if #adj == 0 then
        return nil, nil
    end
    if not screeps.Memory.scoutedRooms then
        screeps.Memory.scoutedRooms = {}
    end

    ---@type AdjacentRoomEntry|nil
    local best = nil
    local oldestTick = (screeps.Game.time or 0) + 1
    for _, entry in ipairs(adj) do
        if entry.roomName then
            local info = screeps.Memory.scoutedRooms[entry.roomName]
            local seen = (info and info.lastSeen) or -9999
            -- A room with no reachable exit toward it counts as seen when that was found.
            local blocked = screeps.Memory.scoutBlocked and screeps.Memory.scoutBlocked[entry.roomName]
            if blocked and blocked > seen then
                seen = blocked
            end
            if seen < oldestTick then
                oldestTick = seen
                best = entry
            end
        elseif not best then
            best = entry
        end
    end

    if best then
        return best.roomName, best.dir
    end
    return nil, nil
end

---Count raiders currently rallying in `room` (and whether a medic is present).
---@param room Room
---@return Creep[], boolean
function CombatAgent.inspectStagingSquad(room)
    ---@type Creep[]
    local staged = {}
    local hasMedic = false
    local myCreeps = room:find(screeps.FIND.MY_CREEPS) or {} ---@type Creep[]
    for _, c in ipairs(myCreeps) do
        if not c.spawning and c.memory then
            local r = c.memory.role
            if (r == "brawler" or r == "skirmisher" or r == "medic") and c.memory.state ~= "raid" then
                table.insert(staged, c)
                if r == "medic" then
                    hasMedic = true
                end
            end
        end
    end
    return staged, hasMedic
end

--- --- Constructor & Instance Methods ---

---Construct a CombatAgent bound to a Creep.
---@param creep Creep
---@return CombatAgent
function CombatAgent.new(creep)
    return setmetatable({
        creep = creep,
        room = creep.room,
        memory = creep.memory,
    }, CombatAgent)
end

---Step 1 tile inward off room border to avoid bouncing back across exits.
---@return boolean
function CombatAgent:stepOffEdge()
    local creep = self.creep
    if not creep or not creep.pos then
        return false
    end
    local x, y = creep.pos.x, creep.pos.y
    if x <= 0 then
        creep:moveTo(2, math.max(2, math.min(47, y)))
        return true
    elseif x >= 49 then
        creep:moveTo(47, math.max(2, math.min(47, y)))
        return true
    elseif y <= 0 then
        creep:moveTo(math.max(2, math.min(47, x)), 2)
        return true
    elseif y >= 49 then
        creep:moveTo(math.max(2, math.min(47, x)), 47)
        return true
    end
    return false
end

---Step away from a threat position (for kiting / retreating).
---@param threatPos RoomPosition|nil
function CombatAgent:stepAwayFrom(threatPos)
    local creep = self.creep
    if not creep or not creep.pos or not threatPos then
        return
    end
    local terrain = self.room:getTerrain()
    local bestX, bestY = nil, nil
    local bestDist = creep.pos:getRangeTo(threatPos)
    for dx = -1, 1 do
        for dy = -1, 1 do
            if not (dx == 0 and dy == 0) then
                local nx = creep.pos.x + dx
                local ny = creep.pos.y + dy
                if nx >= 2 and nx <= 47 and ny >= 2 and ny <= 47 then
                    local walkable = true
                    if terrain and terrain.get then
                        walkable = (terrain:get(nx, ny) ~= (screeps.TERRAIN.WALL or 1))
                    end
                    if walkable then
                        local d = math.max(math.abs(nx - threatPos.x), math.abs(ny - threatPos.y))
                        if d > bestDist then
                            bestDist = d
                            bestX = nx
                            bestY = ny
                        end
                    end
                end
            end
        end
    end
    if bestX and bestY then
        creep:moveTo(bestX, bestY)
    else
        creep:moveTo(25, 25)
    end
end

---Move creep across a room exit toward `targetRoom` (or fallback `fallbackDir`).
---@param targetRoom string|nil
---@param fallbackDir FindConstant|nil
---@return boolean
function CombatAgent:moveAcrossExit(targetRoom, fallbackDir)
    local creep = self.creep
    local room = self.room
    local exitDir = nil
    if targetRoom then
        exitDir = CombatAgent.resolveExitDir(room, targetRoom)
    end
    if not exitDir then
        exitDir = fallbackDir
    end
    if not exitDir then
        return false
    end

    -- The exit tile is chosen by path, once per room and direction: the nearest by range can
    -- sit behind walls, and a creep sent at it dithers in front of them.
    local mem = self.memory
    local cached = mem.exitTile
    if not (cached and cached.room == room.name and cached.dir == exitDir) then
        local exitTiles = room:find(exitDir) or {} ---@type RoomPosition[]
        local exitPos = #exitTiles > 0 and creep.pos:findClosestByPath(exitTiles) or nil
        if not exitPos then
            mem.exitTile = nil
            return false
        end
        cached = { room = room.name, dir = exitDir, x = exitPos.x, y = exitPos.y }
        mem.exitTile = cached
    end
    creep:moveTo(screeps.RoomPosition(cached.x, cached.y, room.name), { range = 0 })
    return true
end

---Choose a shared squad focus-fire target in a raid room (computed once per tick so all raiders focus-fire!).
---@return RoomObject|nil, string|nil
function CombatAgent:selectRaidTarget()
    local creep = self.creep
    local room = self.room
    local now = screeps.Game.time or 0

    -- Reuse shared squad focus target if still alive in this room on the same tick.
    if screeps.Memory.raidFocusTick == now and screeps.Memory.raidFocusRoom == room.name and screeps.Memory.raidFocusId then
        local cached = screeps.Game.getObjectById and screeps.Game.getObjectById(screeps.Memory.raidFocusId)
        if cached and cached.room and cached.room.name == room.name then
            return cached, screeps.Memory.raidFocusKind or "creep"
        end
    end

    ---@type RoomObject|nil
    local chosen = nil
    ---@type string|nil
    local kind = nil

    -- 1. Hostile combat creeps & healers first (kill enemy healers & defenders together!).
    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    if #hostiles > 0 then
        ---@type Creep|nil
        local best = nil
        local bestScore = math.mininteger
        for _, h in ipairs(hostiles) do
            local d = creep.pos:getRangeTo(h)
            local hpFrac = (h.hits and h.hitsMax and h.hitsMax > 0) and (h.hits / h.hitsMax) or 1
            local s = 100 - (d * 2) + (1 - hpFrac) * 45
            if CombatAgent.hasPart(h, screeps.PART.HEAL) then
                s = s + 65
            elseif CombatAgent.hasPart(h, screeps.PART.ATTACK) or CombatAgent.hasPart(h, screeps.PART.RANGED_ATTACK) then
                s = s + 40
            end
            if s > bestScore then
                bestScore = s
                best = h
            end
        end
        if best then
            chosen, kind = best, "creep"
        end
    end

    -- 2. Hostile towers (disable room defense!), then spawns, then other structures.
    if not chosen then
        local hStructs = room:find(screeps.FIND.HOSTILE_STRUCTURES) or {} ---@type Structure[]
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
            chosen, kind = creep.pos:findClosestByRange(towers) or towers[1], "structure"
        elseif #spawns > 0 then
            chosen, kind = creep.pos:findClosestByRange(spawns) or spawns[1], "structure"
        elseif #others > 0 then
            chosen, kind = creep.pos:findClosestByRange(others) or others[1], "structure"
        end
    end

    -- 3. Hostile construction sites (stomp them!).
    if not chosen and screeps.FIND.HOSTILE_CONSTRUCTION_SITES then
        local hSites = room:find(screeps.FIND.HOSTILE_CONSTRUCTION_SITES) or {} ---@type ConstructionSite[]
        if #hSites > 0 then
            chosen, kind = creep.pos:findClosestByRange(hSites) or hSites[1], "site"
        end
    end

    if chosen and chosen.id then
        screeps.Memory.raidFocusTick = now
        screeps.Memory.raidFocusRoom = room.name
        screeps.Memory.raidFocusId = chosen.id
        screeps.Memory.raidFocusKind = kind
    end
    return chosen, kind
end

---Shared synchronized wave rally & cross-room transit logic for raiders (brawler, skirmisher, medic).
---Prevents 1-by-1 trickling by holding newly spawned raiders at the exit until a full wave launches together!
---@return boolean
function CombatAgent:handleRaidTransit()
    local creep = self.creep
    local room = self.room
    local mem = self.memory
    local homeRoom = mem.homeRoom or room.name
    mem.homeRoom = homeRoom

    local targetRoom = screeps.Memory.raidTarget
    if not targetRoom then
        mem.targetRoom = nil
        if room.name ~= homeRoom then
            self:moveAcrossExit(homeRoom, nil)
            return false
        end
        local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
        if #hostiles > 0 then
            return true
        end
        local spawns = room:find(screeps.FIND.MY_SPAWNS) or {} ---@type StructureSpawn[]
        if #spawns > 0 and creep.pos:getRangeTo(spawns[1]) > 5 then
            creep:moveTo(spawns[1], { range = 4 })
        end
        return false
    end

    mem.targetRoom = targetRoom

    -- If already inside the target room, step off edge and fight!
    if room.name == targetRoom then
        mem.state = "raid"
        if CombatAgent.isOnEdge(creep.pos) then
            self:stepOffEdge()
            return false
        end
        return true
    end

    -- In home room: fight intruders immediately if home is under attack!
    if room.name == homeRoom then
        local homeHostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
        if #homeHostiles > 0 then
            return true
        end

        local exitDir = CombatAgent.resolveExitDir(room, targetRoom)
        if not exitDir then
            return false
        end

        -- Synchronized wave staging: hold at rally point until full wave is ready, then launch ALL together!
        if mem.state ~= "raid" then
            local rx, ry = CombatAgent.getRallyPoint(room, exitDir)
            local staged, hasMedic = CombatAgent.inspectStagingSquad(room)
            local energyCap = room.energyCapacityAvailable or 300
            local needMedic = (energyCap >= 550)
            local waveTarget = (energyCap >= 800) and 5 or ((energyCap >= 550) and 4 or 3)
            local rm = screeps.Memory.rooms and screeps.Memory.rooms[homeRoom]
            local op = rm and rm.raidOperation
            if not screeps.Memory.legacyRaid and op and op.target == targetRoom then
                waveTarget, needMedic = op.size, op.medic > 0
            end

            if screeps.Memory.raidGatherStart == nil or #staged == 0 then
                screeps.Memory.raidGatherStart = screeps.Game.time or 0
            end
            local waited = (screeps.Game.time or 0) - (screeps.Memory.raidGatherStart or (screeps.Game.time or 0))


            local waveReady = (#staged >= waveTarget and (not needMedic or hasMedic))
                or (waited >= 220 and #staged >= 2)
            if not screeps.Memory.legacyRaid then
                waveReady = false
                if rm and rm.raidPlanActive and op and op.target == targetRoom then
                    local present = {brawler=0, skirmisher=0, medic=0}
                    for _, member in ipairs(staged) do
                        local role = member.memory.role
                        present[role] = present[role] + 1
                    end
                    waveReady = present.brawler >= op.brawler and present.skirmisher >= op.skirmisher and present.medic >= op.medic
                end
            end
            if waveReady then
                if rm then rm.waveLaunches = (rm.waveLaunches or 0) + 1 end
                for _, member in ipairs(staged) do
                    member.memory.state = "raid"
                end
                screeps.Memory.raidGatherStart = nil
            else
                if creep.pos:getRangeTo(rx, ry) > 2 then
                    creep:moveTo(rx, ry)
                end
                return false
            end
        end

        self:moveAcrossExit(targetRoom, exitDir)
        return false
    end

    -- In an intermediate room: keep moving toward targetRoom.
    if CombatAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return false
    end
    self:moveAcrossExit(targetRoom, nil)
    return false
end

---Retreat/kite behavior when HP < 25%.
---@return boolean
function CombatAgent:handleLowHP()
    local creep = self.creep
    if not creep.hits or not creep.hitsMax or creep.hitsMax <= 0 then
        return false
    end
    if creep.hits >= creep.hitsMax * 0.25 then
        return false
    end

    local room = self.room
    -- If a friendly medic is in the room, pull back toward the medic!
    local myCreeps = room:find(screeps.FIND.MY_CREEPS) or {} ---@type Creep[]
    ---@type Creep|nil
    local medic = nil
    for _, c in ipairs(myCreeps) do
        if c.id ~= creep.id and c.memory and c.memory.role == "medic" then
            medic = c
            break
        end
    end

    -- Skirmishers still fire while retreating.
    if CombatAgent.hasPart(creep, screeps.PART.RANGED_ATTACK) then
        local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
        if #hostiles > 0 then
            local nearest = creep.pos:findClosestByRange(hostiles)
            if nearest and creep.pos:getRangeTo(nearest) <= 3 then
                creep:rangedAttack(nearest)
            end
        end
    end

    if medic and medic.pos then
        creep:moveTo(medic)
        return true
    end

    local homeRoom = self.memory.homeRoom
    if homeRoom and room.name ~= homeRoom then
        if self:moveAcrossExit(homeRoom, nil) then
            -- Home, it rejoins the rally for the next wave; still in the raid, it would cross
            -- straight back and bounce on the border.
            self.memory.state = "rally"
            return true
        end
    end

    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    if #hostiles > 0 then
        local nearest = creep.pos:findClosestByRange(hostiles)
        if nearest and nearest.pos then
            self:stepAwayFrom(nearest.pos)
            return true
        end
    end

    return false
end

--- --- Combat Roles ---

---Role: Home Defender.
function CombatAgent:runDefender()
    local creep = self.creep
    local room = self.room
    local homeRoom = self.memory.homeRoom or room.name
    if room.name ~= homeRoom then
        self:moveAcrossExit(homeRoom, nil)
        return
    end
    if CombatAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    if #hostiles > 0 then
        local target = creep.pos:findClosestByRange(hostiles) or hostiles[1]
        local dist = creep.pos:getRangeTo(target)
        local hasMelee = CombatAgent.hasPart(creep, screeps.PART.ATTACK)
        local hasRanged = CombatAgent.hasPart(creep, screeps.PART.RANGED_ATTACK)
        local chaseX = target.pos and math.max(1, math.min(48, target.pos.x)) or 25
        local chaseY = target.pos and math.max(1, math.min(48, target.pos.y)) or 25

        if hasRanged and dist <= 3 then
            creep:rangedAttack(target)
        end
        if hasMelee then
            if creep:attack(target) == screeps.ERR.NOT_IN_RANGE then
                if target.pos and CombatAgent.isOnEdge(target.pos) then
                    creep:moveTo(chaseX, chaseY)
                else
                    creep:moveTo(target)
                end
            end
        elseif hasRanged then
            if dist <= 2 then
                self:stepAwayFrom(target.pos)
            elseif dist > 3 then
                if target.pos and CombatAgent.isOnEdge(target.pos) then
                    creep:moveTo(chaseX, chaseY)
                else
                    creep:moveTo(target)
                end
            end
        end
        return
    end

    -- Patrol near raid exit or spawn when peaceful.
    if screeps.Memory.raidTarget then
        local exitDir = CombatAgent.resolveExitDir(room, screeps.Memory.raidTarget)
        if exitDir then
            local rx, ry = CombatAgent.getRallyPoint(room, exitDir)
            if creep.pos:getRangeTo(rx, ry) > 2 then
                creep:moveTo(rx, ry)
            end
            return
        end
    end

    local spawns = room:find(screeps.FIND.MY_SPAWNS) or {} ---@type StructureSpawn[]
    if #spawns > 0 and creep.pos:getRangeTo(spawns[1]) > 4 then
        creep:moveTo(spawns[1], { range = 3 })
    end
end

---Role: Fast Cheap Scout ({ MOVE }).
function CombatAgent:runScout()
    local creep = self.creep
    local room = self.room
    local mem = self.memory
    local homeRoom = mem.homeRoom or room.name
    mem.homeRoom = homeRoom

    if room.name == homeRoom then
        mem.exploreTicks = 0
        -- Pick next room to scout.
        if not mem.targetRoom and not mem.targetDir then
            local tRoom, tDir = CombatAgent.pickNextScoutTarget(room)
            mem.targetRoom = tRoom
            mem.targetDir = tDir
        end
        if (mem.targetRoom or mem.targetDir) and not self:moveAcrossExit(mem.targetRoom, mem.targetDir) then
            -- No way out on that side: the next pick is another room.
            if mem.targetRoom then
                screeps.Memory.scoutBlocked = screeps.Memory.scoutBlocked or {}
                screeps.Memory.scoutBlocked[mem.targetRoom] = screeps.Game.time or 0
            end
            mem.targetRoom, mem.targetDir = nil, nil
        end
        return
    end

    -- Inside a remote room: step off edge, update intel, avoid hostiles, then cycle back.
    CombatAgent.updateIntel(room)

    if CombatAgent.isOnEdge(creep.pos) then
        self:stepOffEdge()
        return
    end

    -- Fleeing counts toward the visit, and the way home ignores hostiles: a scout that steps
    -- away from one on its way to the exit only walks back past it the next tick.
    mem.exploreTicks = (mem.exploreTicks or 0) + 1
    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    if #hostiles > 0 and mem.exploreTicks < 12 then
        local nearest = creep.pos:findClosestByRange(hostiles)
        if nearest and creep.pos:getRangeTo(nearest) <= 5 then
            self:stepAwayFrom(nearest.pos)
            return
        end
    end

    if mem.exploreTicks < 12 then
        if creep.pos:getRangeTo(25, 25) > 6 then
            creep:moveTo(25, 25)
        end
    else
        -- Done scouting this room; return home to pick next adjacent room.
        mem.targetRoom = nil
        mem.targetDir = nil
        self:moveAcrossExit(homeRoom, nil)
    end
end

---Role: Frontline Brawler (melee).
function CombatAgent:runBrawler()
    local creep = self.creep
    if not self:handleRaidTransit() then
        return
    end
    if self:handleLowHP() then
        return
    end

    local target, kind = self:selectRaidTarget()
    if not target then
        -- Room cleared! Patrol center.
        if creep.pos:getRangeTo(25, 25) > 5 then
            creep:moveTo(25, 25)
        end
        return
    end

    if kind == "site" then
        creep:moveTo(target, { range = 0 })
        return
    end
    ---@cast target Creep|Structure

    if creep:attack(target) == screeps.ERR.NOT_IN_RANGE then
        creep:moveTo(target)
    end
end

---Role: Ranged Skirmisher (kiter).
function CombatAgent:runSkirmisher()
    local creep = self.creep
    if not self:handleRaidTransit() then
        return
    end
    if self:handleLowHP() then
        return
    end

    local target, kind = self:selectRaidTarget()
    if not target then
        if creep.pos:getRangeTo(25, 25) > 5 then
            creep:moveTo(25, 25)
        end
        return
    end

    if kind == "site" then
        creep:moveTo(target, { range = 0 })
        return
    end
    ---@cast target Creep|Structure

    local dist = creep.pos:getRangeTo(target)
    if dist <= 3 then
        creep:rangedAttack(target)
    end

    -- Kite melee hostiles at range 3!
    if kind == "creep" and CombatAgent.hasPart(target --[[@as Creep]], screeps.PART.ATTACK) and dist <= 2 then
        self:stepAwayFrom(target.pos)
    elseif dist > 3 then
        creep:moveTo(target)
    elseif kind == "structure" and dist > 2 then
        creep:moveTo(target)
    end
end

---Role: Squad Medic (healer).
function CombatAgent:runMedic()
    local creep = self.creep
    -- Self-heal if damaged.
    if creep.hits and creep.hitsMax and creep.hits < creep.hitsMax then
        creep:heal(creep)
    end

    if not self:handleRaidTransit() then
        return
    end

    local room = self.room
    local myCreeps = room:find(screeps.FIND.MY_CREEPS) or {} ---@type Creep[]

    -- Find most wounded friendly creep in the room.
    ---@type Creep|nil
    local wounded = nil
    local lowestRatio = 1.0
    ---@type Creep[]
    local fighters = {}
    for _, ally in ipairs(myCreeps) do
        if ally.id ~= creep.id then
            if ally.hits and ally.hitsMax and ally.hitsMax > 0 and ally.hits < ally.hitsMax then
                local ratio = ally.hits / ally.hitsMax
                if ratio < lowestRatio then
                    lowestRatio = ratio
                    wounded = ally
                end
            end
            if ally.memory and (ally.memory.role == "brawler" or ally.memory.role == "skirmisher") then
                table.insert(fighters, ally)
            end
        end
    end

    if wounded then
        local dist = creep.pos:getRangeTo(wounded)
        if dist <= 1 then
            creep:heal(wounded)
        elseif dist <= 3 then
            creep:rangedHeal(wounded)
            creep:moveTo(wounded)
        else
            creep:moveTo(wounded)
        end
        return
    end

    -- Follow closest fighter at range 2 so we stay safe and ready to heal.
    if #fighters > 0 then
        local lead = creep.pos:findClosestByRange(fighters) or fighters[1]
        if creep.pos:getRangeTo(lead) > 2 then
            creep:moveTo(lead)
        end
        return
    end

    -- Stay clear of hostiles if solo.
    local hostiles = room:find(screeps.FIND.HOSTILE_CREEPS) or {} ---@type Creep[]
    if #hostiles > 0 then
        local nearest = creep.pos:findClosestByRange(hostiles)
        if nearest and creep.pos:getRangeTo(nearest) <= 4 then
            self:stepAwayFrom(nearest.pos)
            return
        end
    end

    if creep.pos:getRangeTo(25, 25) > 5 then
        creep:moveTo(25, 25)
    end
end

---Dispatch this combat creep to its assigned role behavior.
function CombatAgent:execute()
    local role = self.memory.role
    if role == "defender" then
        self:runDefender()
    elseif role == "scout" then
        self:runScout()
    elseif role == "brawler" then
        self:runBrawler()
    elseif role == "skirmisher" then
        self:runSkirmisher()
    elseif role == "medic" then
        self:runMedic()
    end
end

---Static convenience entry point to run a combat creep for one tick.
---@param creep Creep|nil
function CombatAgent.run(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    CombatAgent.new(creep):execute()
end

return CombatAgent
