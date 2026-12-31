-- colony.lua: Object-oriented Colony manager for an owned Screeps room.
-- A room's context for the strategy modules (mod/): body builders, links, the
-- choice of remote, expansion and attack rooms, and background planning.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local energyPlan <const> = require("energy_plan")

local RoomPlanner <const> = require("planner")
local DefenseManager <const> = require("defense")

local CpuBudget <const> = require("cpu_budget")
local Strategic <const> = require("strategic")
local RemoteRooms <const> = require("remote_rooms")
local SCOUT_INTEL_TTL <const> = 1500
local HOSTILE_INTEL_TTL <const> = 250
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

---@class Colony: RoomContext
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
    if budget >= RemoteRooms.FULL_MINER then -- drains a reserved source: 10 energy a tick
        return { screeps.PART.WORK, screeps.PART.WORK, screeps.PART.WORK, screeps.PART.WORK, screeps.PART.WORK, screeps.PART.CARRY,
            screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE, screeps.PART.MOVE }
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
    local pairsCount = RemoteRooms.haulerPairs(budget)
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
        counts = {}, -- by role, set by compose.lua
        facts = {},
    }, Colony)
    return self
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

-- The controller level a colony mines more than one room from.
local MORE_REMOTES_LEVEL <const> = 2

---Whether a neighbour may be mined, as last seen.
local function mineable(info)
    return info and (info.owner == nil or info.owner == "") and (info.hostiles or 0) == 0 and (info.sources or 0) > 0
end

---The room for the colony's remote goal number i: the neighbour with the most sources that it does
---not mine yet, and past the first that no other colony of ours mines or is claiming. The one it
---has is kept while it stays fit, unless fresh and another has more sources. A room is taken on only
---when the CPU leaves room for it, but a colony that has mined one may always mine another.
---@param i integer
---@param fresh boolean
---@return string|nil
function Colony:chooseRemoteRoom(i, fresh)
    if i > 1 and self.rcl < MORE_REMOTES_LEVEL then
        return nil
    end
    local home, intel = self.room.name, screeps.Memory.roomIntel or {}
    local taken = {}
    if i > 1 then
        taken = Strategic.taken(home, RemoteRooms.GOALS)
        for room in pairs(Strategic.taken(nil, { "expand" })) do taken[room] = true end
    end
    for j = 1, i - 1 do
        local mined = Strategic.target(home, RemoteRooms.GOALS[j])
        if not mined then return nil end
        taken[mined] = true
    end
    local cur = Strategic.target(home, RemoteRooms.GOALS[i])
    local best, bestSources = nil, 0
    if cur and not taken[cur] and mineable(intel[cur]) then
        if not fresh then return cur end
        best, bestSources = cur, intel[cur].sources
    end
    for _, name in ipairs(Colony.getAdjacentRoomNames(home)) do
        local info = intel[name]
        if not taken[name] and mineable(info) and info.sources > bestSources then
            best, bestSources = name, info.sources
        end
    end
    local established = cur or i == 1 and self.memory.remoteEstablished
    if not best or not (established or CpuBudget.canGrowNow()) then
        return nil
    end
    if i == 1 then self.memory.remoteEstablished = true end
    return best
end

---The mineral types of the rooms we own.
---@return table<string, boolean>
local function ownedMinerals()
    local out = {}
    for _, r in pairs(screeps.Game.rooms or {}) do
        if r.controller and r.controller.my then
            local m = r:find(screeps.FIND.MINERALS)[1]
            if m then
                out[m.mineralType] = true
            end
        end
    end
    return out
end

---An adjacent room we own that has no spawn and no hostiles, and that no other colony is to claim
---or build in: one whose spawns were destroyed, or claimed under a goal that lapsed.
---@return string|nil
function Colony:spawnlessNeighbour()
    local building = Strategic.taken(self.room.name, { "expand" })
    for _, name in ipairs(Colony.getAdjacentRoomNames(self.room.name)) do
        local room = screeps.Game.rooms and screeps.Game.rooms[name]
        if room and room.controller and room.controller.my and not building[name]
            and #room:find(screeps.FIND.MY_SPAWNS) == 0
            and #room:find(screeps.FIND.HOSTILE_CREEPS) == 0 then
            return name
        end
    end
end

-- The controller level and energy capacity a colony sends claimers from.
Colony.CLAIM_LEVEL = 3
Colony.CLAIM_CAPACITY = 650

---The sources a room would add as remote rooms once claimed: those of its best neighbours that
---nobody owns and no colony of ours mines yet, as many rooms as a colony mines. One not seen yet
---counts as one source.
---@param room string
---@param mined table<string, boolean>
---@return integer
local function openSources(room, mined)
    local intel, found = screeps.Memory.roomIntel or {}, {}
    for _, name in ipairs(Colony.getAdjacentRoomNames(room)) do
        local info = intel[name]
        if not mined[name] and (info == nil or (info.owner or "") == "") then
            found[#found + 1] = info and info.sources or 1
        end
    end
    table.sort(found, function(a, b) return a > b end)
    local sum = 0
    for i = 1, math.min(#found, #RemoteRooms.GOALS) do sum = sum + found[i] end
    return sum
end

---How good a room is to claim, 0 when it is not fit: its own sources count double, and those it
---opens to remote mining once.
---@param minerals? boolean a mineral we do not own yet comes first
---@return fun(room: string): integer
local function claimScorer(minerals)
    local have = minerals and ownedMinerals() or {}
    local mined = Strategic.taken(nil, RemoteRooms.GOALS)
    local intel = screeps.Memory.roomIntel or {}
    return function(room)
        local info = intel[room]
        local new = minerals and info and info.mineral ~= nil and not have[info.mineral]
        if mineable(info) and (info.sources >= 2 or new) then
            return 2 * info.sources + openSources(room, mined) + (new and 100 or 0)
        end
        return 0
    end
end

---Whether a colony is grown enough to send a claimer.
---@param room Room
---@return boolean
local function canClaim(room)
    return room.controller.level >= Colony.CLAIM_LEVEL
        and (room.energyCapacityAvailable or 0) >= Colony.CLAIM_CAPACITY
        and #room:find(screeps.FIND.MY_SPAWNS) > 0
end

---The score of the worst room to claim now: with slots claims left, the best that many rooms next to
---any of our colonies that can send a claimer.
---@param score fun(room: string): integer
---@param slots integer
---@return integer
local function worthClaiming(score, slots)
    local seen, scores = {}, {}
    for home, room in pairs(screeps.Game.rooms or {}) do
        if room.controller and room.controller.my and canClaim(room) then
            for _, name in ipairs(Colony.getAdjacentRoomNames(home)) do
                if not seen[name] then
                    seen[name], scores[#scores + 1] = true, score(name)
                end
            end
        end
    end
    table.sort(scores, function(a, b) return a > b end)
    return scores[math.min(slots, #scores)] or 0
end

---The room to claim next, when GCL permits and CPU leaves room for it; a target already chosen
---is kept while it stays fit, unless fresh: an unowned adjacent room with no hostiles and at least
---2 sources, the one with the most sources in it and open around it, and only one of the bot's best
---for the claims GCL has left; with minerals (c.facts.claimMinerals), one whose mineral we do not own yet comes
---first, and needs only 1 source. With none to claim, a neighbour already ours that lacks a spawn:
---most lost theirs to an enemy next door, who comes back, so a fresh room is the better bet.
---@param minerals? boolean
---@param fresh? boolean
---@return string|nil
function Colony:chooseExpandRoom(minerals, fresh)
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
    local cur = Strategic.target(self.room.name, "expand")
    if cur and screeps.Game.rooms and screeps.Game.rooms[cur] then
        local expRoom = screeps.Game.rooms[cur]
        if expRoom.controller and expRoom.controller.my then
            local sp = expRoom:find(screeps.FIND.MY_SPAWNS) or {}
            if #sp > 0 then
                return nil
            end
            return cur
        end
    end
    if ownedCount >= gclLevel or not (cur or CpuBudget.canGrowNow()) then
        return self:spawnlessNeighbour()
    end
    local score = claimScorer(minerals)
    local best, bestScore = nil, 0
    if cur and score(cur) > 0 then
        if not fresh then return cur end
        best, bestScore = cur, score(cur)
    end
    for _, name in ipairs(Colony.getAdjacentRoomNames(self.room.name)) do
        local s = score(name)
        if s > bestScore then
            best, bestScore = name, s
        end
    end
    if best and bestScore < worthClaiming(score, gclLevel - ownedCount) then
        return nil
    end
    return best or self:spawnlessNeighbour()
end

---The adjacent hostile-owned room to send waves at: the one already chosen while it stays fit, unless
---fresh, else the first that is.
---@param waveHeal? integer the hits a tick the room's wave can heal; nil: towers are not weighed
---@param fresh? boolean
---@return string|nil
function Colony:chooseAttackTarget(waveHeal, fresh)
    local myOwner = (self.room.controller and self.room.controller.owner and self.room.controller.owner.username) or nil
    local intelMap = (screeps.Memory and screeps.Memory.roomIntel) or {}
    local now = (screeps.Game and screeps.Game.time) or 0
    local function fit(name)
        local info = intelMap[name]
        if not info or (info.owner or "") == "" or info.owner == myOwner then
            return false
        end
        -- A room left with only its controller is no target: waves would stand in it with
        -- nothing to hit until the controller downgrades, thousands of ticks later.
        local worthIt = info.structures == nil or info.structures > 0 or (info.hostiles or 0) > 0
        -- Nor is a room in safe mode, where nothing can be hurt, or one whose towers hit the wave
        -- harder, even at their weakest, than its healers can heal: the wave would die there.
        return worthIt and (info.safeUntil or 0) <= now
            and (waveHeal == nil or (info.towers or 0) * DefenseManager.TOWER_MIN_DAMAGE <= waveHeal)
    end
    local cur = Strategic.target(self.room.name, "attack")
    if cur and not fresh and fit(cur) then
        return cur
    end
    for _, name in ipairs(Colony.getAdjacentRoomNames(self.room.name)) do
        if fit(name) then return name end
    end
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

function Colony:plan()
    RoomPlanner.planRoom(self.room, self.rcl)
    return not self.memory.layoutDraft
end

return Colony
