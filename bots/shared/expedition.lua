-- expedition.lua: what a colony's expeditions to the highways share, for deposits (deposits.lua) and
-- power banks (powerbanks.lua): which highway rooms to look at, the way there around keepers and other
-- players, the claim on what it works there, and the trip out, home and back to a spawn.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local CreepAgent <const> = require("roles")
local Hive <const> = require("hive")

local Expedition = {}

-- A colony works a highway room at most this many rooms away by route, and scouts those that close.
Expedition.MAX_ROUTE_ROOMS = 10
local MAX_ROUTE_ROOMS <const> = Expedition.MAX_ROUTE_ROOMS
-- A highway room is looked at again after this long: a deposit lasts 50,000 ticks unworked, and a
-- sector gets a new one at most every 300. A colony after power banks looks sooner (powerbanks.lua).
Expedition.HIGHWAY_TTL = 5000
local HIGHWAY_TTL <const> = Expedition.HIGHWAY_TTL
-- An observer reaches rooms this far away.
local OBSERVER_RANGE <const> = 10
-- Route searches one scouting choice may start, to bound its CPU.
local ROUTES_PER_PICK <const> = 3
-- Ticks a creep takes to cross a room, for the trip's length.
Expedition.ROOM_TICKS = 50
local ROOM_TICKS <const> = Expedition.ROOM_TICKS
local CREEP_LIFE <const> = 1500
-- Another colony may take what a colony works once its claim has not been renewed for this long.
local CLAIM_TICKS <const> = 100
-- Hostiles seen in a room keep colonies away this long.
local HOSTILE_TICKS <const> = 300
-- moveTo options, one table for good: Hive.moveTo keeps its variants by the table.
local RANGE1 <const> = { range = 1, reusePath = 20 }

---Whether a room lies on a highway: a coordinate that is a multiple of 10.
---@param name string
---@return boolean
function Expedition.isHighway(name)
    local _, x, _, y = string.match(name or "", "^([WE])(%d+)([NS])(%d+)$")
    return x ~= nil and (tonumber(x) % 10 == 0 or tonumber(y) % 10 == 0)
end

---A deposit hauler's body for budget: CARRY and MOVE pairs, 4 to 16.
---@param budget integer
---@return BodyPartType[]|nil
function Expedition.haulerBody(budget)
    local n = math.min(16, budget // 100)
    if n < 4 then
        return nil
    end
    local body = {} ---@type BodyPartType[]
    for _ = 1, n do body[#body + 1] = screeps.PART.CARRY end
    for _ = 1, n do body[#body + 1] = screeps.PART.MOVE end
    return body
end

---Whether a room is a source keeper room: 4 to 6 in both coordinates of its sector, but not
---the centre.
---@param name string
---@return boolean
function Expedition.isKeeperRoom(name)
    local x, y = string.match(name, "^[WE](%d+)[NS](%d+)$")
    if not x then return false end
    x, y = tonumber(x) % 10, tonumber(y) % 10
    return x >= 4 and x <= 6 and y >= 4 and y <= 6 and not (x == 5 and y == 5)
end

---Whether a room is another player's, as last seen (Memory.roomIntel).
local function foreign(name)
    local info = screeps.Memory.roomIntel and screeps.Memory.roomIntel[name]
    if not info or not info.owner then return false end
    local room = screeps.Game.rooms[name]
    return not (room and room.controller and room.controller.my)
end

-- Deposit creeps go around source keeper rooms and other players' rooms: keepers and towers
-- kill a creep passing through.
local AROUND_KEEPERS = {
    routeCallback = function(room)
        return (Expedition.isKeeperRoom(room) or foreign(room)) and math.huge or 1
    end,
}


---Rooms from one room to another around keeper rooms, in order, the destination last; nil when
---there is no such route.
---@param from string
---@param to string
---@return string[]|nil
function Expedition.route(from, to)
    local route = screeps.Game.map.findRoute(from, to, AROUND_KEEPERS)
    if type(route) ~= "table" then return nil end
    local rooms = {}
    for i, step in ipairs(route) do
        rooms[i] = step.room
    end
    return rooms
end

---Ticks from home to a deposit rooms away by route: what the colony's last creep there took on
---its way out, else ROOM_TICKS a room.
---@param e table the deposit's entry in Memory.deposits
---@param home string
---@param rooms integer
---@return integer
function Expedition.travelTicks(e, home, rooms)
    return (e.travel and e.travel[home]) or rooms * ROOM_TICKS
end

---A creep from home has reached the deposit's room for the first time with ticksToLive left: the
---life it spent is its trip out (mem.outbound), and the colony's travel time from now on.
---@param e table the deposit's entry
---@param mem table the creep's memory
---@param ticksToLive integer
function Expedition.arrived(e, mem, ticksToLive)
    local out = CREEP_LIFE - ticksToLive
    mem.outbound = out
    e.travel = e.travel or {}
    e.travel[mem.room] = out
end

---Whether a hauler must set off home now to arrive alive: the way out as it measured it, or as
---the colony knew it when it was spawned, plus ROOM_TICKS.
---@param mem table the hauler's memory
---@param ticksToLive integer
---@return boolean
function Expedition.homeBound(mem, ticksToLive)
    return ticksToLive < math.max(mem.outbound or 0, mem.travel or 0) + ROOM_TICKS
end

---Rooms from home to room around keeper rooms, kept on the entry (a deposit's or a power
---bank's); nil when there is no route.
---@param e table
---@param home string
---@param room string
---@return integer|nil
function Expedition.routeRooms(e, home, room)
    e.routes = e.routes or {}
    local n = e.routes[home]
    if n == nil then
        local rooms = Expedition.route(home, room)
        n = rooms and #rooms or -1
        e.routes[home] = n
    end
    return n >= 0 and n or nil
end

---Move toward room along Expedition.route, kept in creep memory (_route) while the creep stays
---on it; false when there is no way there.
---@param agent table CreepAgent
---@param room string
---@return boolean
function Expedition.travel(agent, room)
    local mem, here = agent.memory, agent.room.name
    local r = mem._route
    local hop = nil
    if r and r.to == room then
        for i, name in ipairs(r.rooms) do
            if name == here then
                hop = r.rooms[i + 1]
                break
            end
        end
        if not hop and r.from == here then
            hop = r.rooms[1]
        end
    end
    if not hop then
        local rooms = Expedition.route(here, room)
        if not rooms then
            mem._route = nil
            return false
        end
        mem._route = { from = here, to = room, rooms = rooms }
        hop = rooms[1]
    end
    return agent:moveAcrossExit(hop, nil) and true or false
end

-- Highway rooms near each home, nearest first by linear distance: { name, rooms (route, once
-- searched; false for none) }. Kept on the Lua heap.
local nearHighways = {}

local function roomName(x, y)
    local we = x < 0 and ("W" .. (-x - 1)) or ("E" .. x)
    local ns = y < 0 and ("N" .. (-y - 1)) or ("S" .. y)
    return we .. ns
end

local function roomXY(name)
    local we, x, ns, y = string.match(name, "^([WE])(%d+)([NS])(%d+)$")
    if not we then return nil end
    x, y = tonumber(x), tonumber(y)
    return we == "W" and -x - 1 or x, ns == "N" and -y - 1 or y
end

local function highwaysNear(home)
    local list = nearHighways[home]
    if list then return list end
    list = {}
    local hx, hy = roomXY(home)
    if hx then
        local map = screeps.Game.map
        for dy = -MAX_ROUTE_ROOMS, MAX_ROUTE_ROOMS do
            for dx = -MAX_ROUTE_ROOMS, MAX_ROUTE_ROOMS do
                local name = roomName(hx + dx, hy + dy)
                if Expedition.isHighway(name) and type(map.describeExits(name)) == "table" then
                    list[#list + 1] = { name = name, dist = math.max(math.abs(dx), math.abs(dy)) }
                end
            end
        end
        table.sort(list, function(a, b)
            if a.dist ~= b.dist then return a.dist < b.dist end
            return a.name < b.name
        end)
    end
    nearHighways[home] = list
    return list
end

---The highway room within MAX_ROUTE_ROOMS of home by route last looked at
---over ttl (HIGHWAY_TTL by default) ago, nearest to from (home by default), for a highway scout;
---nil when every one is fresh.
---@param home string
---@param from? string the room the scout is in
---@param ttl? integer
---@return string|nil
function Expedition.scoutTarget(home, from, ttl)
    ttl = ttl or HIGHWAY_TTL
    local now, seen, searched = screeps.Game.time or 0, screeps.Memory.highways or {}, 0
    local fx, fy = roomXY(from or home)
    local stale = {}
    for _, h in ipairs(highwaysNear(home)) do
        if now - (seen[h.name] or -ttl - 1) > ttl and h.rooms ~= false then
            local x, y = roomXY(h.name)
            stale[#stale + 1] = { h = h, d = math.max(math.abs(x - fx), math.abs(y - fy)) }
        end
    end
    table.sort(stale, function(a, b)
        if a.d ~= b.d then return a.d < b.d end
        return a.h.name < b.h.name
    end)
    for _, s in ipairs(stale) do
        local h = s.h
        if h.rooms == nil then
            if searched >= ROUTES_PER_PICK then return nil end
            searched = searched + 1
            local rooms = Expedition.route(home, h.name)
            h.rooms = rooms and #rooms or false
        end
        if h.rooms and h.rooms <= MAX_ROUTE_ROOMS then
            return h.name
        end
    end
    return nil
end

---The highway room in an observer's range of home looked at longest ago, and over ttl ago, other
---than skip (the room observed last tick, which is seen only now); nil when every one is fresh.
---@param home string
---@param ttl integer
---@param skip? string
---@return string|nil
function Expedition.observeTarget(home, ttl, skip)
    local now, seen = screeps.Game.time or 0, screeps.Memory.highways or {}
    local best, bestSeen = nil, now - ttl
    for _, h in ipairs(highwaysNear(home)) do
        local at = seen[h.name] or -math.huge
        if h.dist <= OBSERVER_RANGE and h.name ~= skip and at < bestSeen then
            best, bestSeen = h.name, at
        end
    end
    return best
end

---Whether room had creeps of the intel field kind ("hostiles", or only the "armed" ones) when last
---seen, HOSTILE_TICKS ago at most: colonies keep away.
---@param room string
---@param now integer
---@param kind "hostiles"|"armed"
---@return boolean
function Expedition.hostileRecently(room, now, kind)
    local info = screeps.Memory.roomIntel and screeps.Memory.roomIntel[room]
    return info ~= nil and (info[kind] or 0) > 0 and now - (info.lastSeen or 0) < HOSTILE_TICKS
end

---Whether another colony of ours works the entry e (a deposit's or a power bank's).
---@param e table
---@param home string
---@param now integer
---@return boolean
function Expedition.claimed(e, home, now)
    return e.colony ~= nil and e.colony ~= home and now - (e.claimed or 0) < CLAIM_TICKS
end

---Claim the entry e for colony home, until CLAIM_TICKS after the last time.
---@param e table
---@param home string
---@param now integer
function Expedition.claim(e, home, now)
    e.colony, e.claimed = home, now
end

---Record that a highway room is seen now: Memory.highways[room] is the tick.
---@param room string
function Expedition.saw(room)
    screeps.Memory.highways = screeps.Memory.highways or {}
    screeps.Memory.highways[room] = screeps.Game.time or 0
end

---Go home and give the body back at a spawn.
function Expedition.recycle(agent)
    local creep, home = agent.creep, agent.memory.room
    if agent.room.name ~= home then
        Expedition.travel(agent, home)
        return
    end
    local spawn = scanRoom(agent.room, screeps.FIND.MY_SPAWNS)[1] ---@type StructureSpawn|nil
    if spawn and spawn:recycleCreep(creep) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, spawn)
    end
end

---Travel to the room of the entry e (a deposit's or a power bank's); true while still on the way.
---With flee, armed hostiles send the creep home.
---@param agent table CreepAgent
---@param e table
---@param flee boolean
---@return boolean
function Expedition.reach(agent, e, flee)
    local creep, room, home = agent.creep, agent.room, agent.memory.room
    if room.name == e.room and not agent.memory.outbound and creep.ticksToLive then
        Expedition.arrived(e, agent.memory, creep.ticksToLive)
    end
    if flee and room.name ~= home and CreepAgent.armed(scanRoom(room, screeps.FIND.HOSTILE_CREEPS)) then
        Expedition.travel(agent, home)
        return true
    end
    if room.name ~= e.room then
        if room.name ~= home and CreepAgent.isOnEdge(creep.pos) then
            agent:stepOffEdge()
        else
            Expedition.travel(agent, e.room)
        end
        return true
    end
    if CreepAgent.isOnEdge(creep.pos) then
        agent:stepOffEdge()
        return true
    end
    return false
end

---Carry everything held to the home storage, or the terminal when the storage is full; true
---while it has anything to deliver.
function Expedition.deliver(agent)
    local creep, home = agent.creep, agent.memory.room
    if (creep.store:getUsedCapacity() or 0) == 0 then
        return false
    end
    if agent.room.name ~= home then
        Expedition.travel(agent, home)
        return true
    end
    local target = agent.room.storage
    if not target or (target.store:getFreeCapacity() or 0) == 0 then
        target = agent.room.terminal or target
    end
    if not target then
        return true
    end
    for res, amount in pairs(creep.store) do
        if type(amount) == "number" and amount > 0 then
            if creep:transfer(target, res) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, target, RANGE1)
            end
            return true
        end
    end
    return true
end

---A hauler's turn while it has a load to take home, or no more to fetch: it heads home when full or
---with just the life for the trip, delivers, and is recycled once the colony has given the work up.
---False when it is free to go and load.
---@param agent table CreepAgent
---@param worked boolean the colony still works what it hauls from
---@return boolean
function Expedition.haulHome(agent, worked)
    local creep, mem = agent.creep, agent.memory
    local homeBound = Expedition.homeBound(mem, creep.ticksToLive or CREEP_LIFE)
    if (creep.store:getFreeCapacity() or 0) == 0 or homeBound then
        mem.working = true
    end
    if mem.working then
        if Expedition.deliver(agent) then
            return true
        end
        mem.working = false
    end
    if not worked or homeBound then
        if not Expedition.deliver(agent) then
            Expedition.recycle(agent)
        end
        return true
    end
    return false
end

---depositScout: visits the highway rooms near home not looked at for its memory's ttl (or
---HIGHWAY_TTL), the nearest first; parks at home when every one is fresh.
---@param creep Creep
function Expedition.runScout(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, mem = CreepAgent.new(creep), creep.memory
    local seen = (screeps.Memory.highways or {})[mem.targetRoom or ""]
    if not mem.targetRoom or (seen and (screeps.Game.time or 0) - seen <= (mem.ttl or HIGHWAY_TTL)) then
        mem.targetRoom = Expedition.scoutTarget(mem.room, agent.room.name, mem.ttl)
    end
    if not mem.targetRoom then
        if agent.room.name ~= mem.room then
            Expedition.travel(agent, mem.room)
        else
            agent:parkBySpawn()
        end
        return
    end
    if CreepAgent.isOnEdge(creep.pos) and agent.room.name ~= mem.room then
        agent:stepOffEdge()
        return
    end
    if not Expedition.travel(agent, mem.targetRoom) then
        -- No way there for now: count it as seen so the scout tries the next.
        Expedition.saw(mem.targetRoom)
        mem.targetRoom = nil
    end
end

return Expedition
