-- deposits.lua: highway deposits for the starter. Intel on the deposits any creep sees, the
-- choice of one worth the trip for a colony, and its depositHarvester and depositHauler roles.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local CreepAgent <const> = require("roles")
local Hive <const> = require("hive")
local Goals <const> = require("goals")

local Deposits = {}

-- A colony works a deposit at most this many rooms away by route, and scouts the highway rooms
-- that close; whether one that far pays is the yield rule's call.
local MAX_ROUTE_ROOMS <const> = 10
-- A highway room's deposits are looked at again after this long: a deposit lasts 50,000 ticks
-- unworked, and a sector gets a new one at most every 300. A colony after power banks looks
-- sooner (powerbanks.lua).
Deposits.HIGHWAY_TTL = 5000
local HIGHWAY_TTL <const> = Deposits.HIGHWAY_TTL
-- An observer reaches rooms this far away.
local OBSERVER_RANGE <const> = 10
-- Route searches one scouting choice may start, to bound its CPU.
local ROUTES_PER_PICK <const> = 3
-- Ticks a creep takes to cross a room, for the trip's length.
local ROOM_TICKS <const> = 50
local CREEP_LIFE <const> = 1500
-- A deposit is worth the trip while a harvester would bring home at least this much over its
-- life: two of the largest hauler loads, about the energy the harvester and a hauler cost at
-- the NPC price of 5 a unit.
Deposits.MIN_YIELD = 1000
-- A deposit already worked is kept while a harvester would bring home this much: its creeps and
-- the trip are paid for.
Deposits.KEEP_YIELD = 500
-- Another colony may take a deposit whose claim has not been renewed for this long.
local CLAIM_TICKS <const> = 100
-- Hostiles seen in a deposit room keep colonies away this long.
local HOSTILE_TICKS <const> = 300
local MAX_HAULERS <const> = 3
-- moveTo options, one table for good: Hive.moveTo keeps its variants by the table.
local RANGE1 <const> = { range = 1, reusePath = 20 }

---Whether a room lies on a highway: a coordinate that is a multiple of 10.
---@param name string
---@return boolean
function Deposits.isHighway(name)
    local _, x, _, y = string.match(name or "", "^([WE])(%d+)([NS])(%d+)$")
    return x ~= nil and (tonumber(x) % 10 == 0 or tonumber(y) % 10 == 0)
end

---Record the deposits in a visible highway room in Memory.deposits, by id: room, x, y, type,
---lastCooldown, the tick it decays and the tick it was seen. One that is gone is forgotten.
---Memory.highways[room] is the tick the room was last seen.
---@param room Room
function Deposits.record(room)
    if not room or not Deposits.isHighway(room.name) then
        return
    end
    local now = screeps.Game.time or 0
    screeps.Memory.highways = screeps.Memory.highways or {}
    screeps.Memory.highways[room.name] = now
    local known = screeps.Memory.deposits or {}
    local present = {}
    for _, d in ipairs(scanRoom(room, screeps.FIND.DEPOSITS)) do ---@cast d Deposit
        local e = known[d.id] or {}
        e.room, e.x, e.y, e.type = room.name, d.pos.x, d.pos.y, d.depositType
        e.lastCooldown, e.decays, e.seen = d.lastCooldown or 0, now + (d.ticksToDecay or 0), now
        known[d.id], present[d.id] = e, true
    end
    for id, e in pairs(known) do
        if e.room == room.name and not present[id] then
            known[id] = nil
        end
    end
    if next(known) ~= nil or screeps.Memory.deposits then
        screeps.Memory.deposits = known
    end
end

---A deposit harvester's body for budget: two CARRY and a MOVE, then WORK and MOVE pairs, up to
---20 WORK; nil below 5.
---@param budget integer
---@return BodyPartType[]|nil
function Deposits.harvesterBody(budget)
    local n = math.min(20, (budget - 150) // 150)
    if n < 5 then
        return nil
    end
    local body = {} ---@type BodyPartType[]
    for _ = 1, n do body[#body + 1] = screeps.PART.WORK end
    body[#body + 1] = screeps.PART.CARRY
    body[#body + 1] = screeps.PART.CARRY
    for _ = 1, n + 1 do body[#body + 1] = screeps.PART.MOVE end
    return body
end

---A deposit hauler's body for budget: CARRY and MOVE pairs, 4 to 16.
---@param budget integer
---@return BodyPartType[]|nil
function Deposits.haulerBody(budget)
    local n = math.min(16, budget // 100)
    if n < 4 then
        return nil
    end
    local body = {} ---@type BodyPartType[]
    for _ = 1, n do body[#body + 1] = screeps.PART.CARRY end
    for _ = 1, n do body[#body + 1] = screeps.PART.MOVE end
    return body
end

local function countParts(body, part)
    local n = 0
    for _, p in ipairs(body or {}) do
        if p == part then n = n + 1 end
    end
    return n
end

---Units a harvester with work WORK parts brings home over its life from a deposit last cooling
---down for lastCooldown ticks, travel ticks away (a creep's measured trip out, else ROOM_TICKS a
---room of the route).
---@param work integer
---@param lastCooldown integer
---@param travel integer
---@return number
function Deposits.lifeYield(work, lastCooldown, travel)
    return work * math.max(0, CREEP_LIFE - travel) / math.max(1, lastCooldown)
end

---Whether a room is a source keeper room: 4 to 6 in both coordinates of its sector, but not
---the centre.
---@param name string
---@return boolean
function Deposits.isKeeperRoom(name)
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
        return (Deposits.isKeeperRoom(room) or foreign(room)) and math.huge or 1
    end,
}

---Whether any creep in the list has a live ATTACK or RANGED_ATTACK part.
---@type fun(creeps: Creep[]): boolean
Deposits.armed = CreepAgent.armed

---Rooms from one room to another around keeper rooms, in order, the destination last; nil when
---there is no such route.
---@param from string
---@param to string
---@return string[]|nil
function Deposits.route(from, to)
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
function Deposits.travelTicks(e, home, rooms)
    return (e.travel and e.travel[home]) or rooms * ROOM_TICKS
end

---A creep from home has reached the deposit's room for the first time with ticksToLive left: the
---life it spent is its trip out (mem.outbound), and the colony's travel time from now on.
---@param e table the deposit's entry
---@param mem table the creep's memory
---@param ticksToLive integer
function Deposits.arrived(e, mem, ticksToLive)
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
function Deposits.homeBound(mem, ticksToLive)
    return ticksToLive < math.max(mem.outbound or 0, mem.travel or 0) + ROOM_TICKS
end

---Rooms from home to room around keeper rooms, kept on the entry (a deposit's or a power
---bank's); nil when there is no route.
---@param e table
---@param home string
---@param room string
---@return integer|nil
function Deposits.routeRooms(e, home, room)
    e.routes = e.routes or {}
    local n = e.routes[home]
    if n == nil then
        local rooms = Deposits.route(home, room)
        n = rooms and #rooms or -1
        e.routes[home] = n
    end
    return n >= 0 and n or nil
end

---Move toward room along Deposits.route, kept in creep memory (_route) while the creep stays
---on it; false when there is no way there.
---@param agent table CreepAgent
---@param room string
---@return boolean
function Deposits.travel(agent, room)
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
        local rooms = Deposits.route(here, room)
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
                if Deposits.isHighway(name) and type(map.describeExits(name)) == "table" then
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

---The highway room within MAX_ROUTE_ROOMS of home by route whose deposits were last looked at
---over ttl (HIGHWAY_TTL by default) ago, nearest to from (home by default), for a highway scout;
---nil when every one is fresh.
---@param home string
---@param from? string the room the scout is in
---@param ttl? integer
---@return string|nil
function Deposits.scoutTarget(home, from, ttl)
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
            local rooms = Deposits.route(home, h.name)
            h.rooms = rooms and #rooms or false
        end
        if h.rooms and h.rooms <= MAX_ROUTE_ROOMS then
            return h.name
        end
    end
    return nil
end

---Whether the colony leaves its own mineral unmined: one with an extractor and mineral left,
---and no mineralHarvester.
local function mineralIdle(c)
    if (c.counts.mineralHarvester or 0) > 0 then return false end
    local mineral = scanRoom(c.room, screeps.FIND.MINERALS)[1] ---@type Mineral|nil
    if not mineral or (mineral.mineralAmount or 0) == 0 then return false end
    for _, s in ipairs(scanRoom(c.room, screeps.FIND.MY_STRUCTURES)) do
        if s.structureType == screeps.STRUCTURE.EXTRACTOR then return true end
    end
    return false
end

---Whether a colony may work deposits: RCL 6 with a storage and, to start, no threat and its own
---mineral mined first, which is nearer and safer. A deposit already worked is not given up for a
---raider at home or while the mineral harvester is replaced.
---@param c table
---@param working? boolean the colony works a deposit now
---@return boolean
function Deposits.ready(c, working)
    return c.rcl >= 6 and c.room.storage ~= nil
        and (working or (c.facts.threatLevel or 0) == 0 and not mineralIdle(c))
end

---Whether room had hostile creeps when last seen, HOSTILE_TICKS ago at most: any, or with
---armedOnly only armed ones.
local function hostileRecently(room, now, armedOnly)
    local info = screeps.Memory.roomIntel and screeps.Memory.roomIntel[room]
    local n = info and (armedOnly and info.armed or info.hostiles) or 0
    return n > 0 and now - (info.lastSeen or 0) < HOSTILE_TICKS
end

---The deposit for the colony's deposit goal. One it works already it keeps until the deposit is
---gone, another colony claims it, armed hostiles are seen there or a harvester would bring home
---less than KEEP_YIELD: calling its creeps home for less loses the trip they were spawned for.
---Else, unless it has worked none and has a room to claim (the expand goal), the known one within
---MAX_ROUTE_ROOMS whose harvester would bring home the most, at least MIN_YIELD, with no hostiles
---seen lately (no armed ones, when c.facts.contestDeposits) and not claimed by another colony.
---Claims it, and sets
---c.memory.depositTravel, depositHaulers and depositWork, the harvester's WORK the choice assumed;
---clears them when there is none. The harvester and haulers are sized to the room's energy
---capacity, not to what a roster run is given, which drops to the energy available while the
---economy is being rebuilt.
---@param c table the colony
---@return string|nil id
function Deposits.choose(c)
    local energyCap = c.room.energyCapacityAvailable or 0
    local mem, home, now = c.memory, c.room.name, screeps.Game.time or 0
    local current = Goals.target(mem, "deposit")
    mem.depositTravel, mem.depositHaulers, mem.depositWork = nil, nil, nil
    local body = Deposits.harvesterBody(energyCap)
    if not Deposits.ready(c, current ~= nil) or not body or not current and Goals.get(mem, "expand") then
        return nil
    end
    local contest = c.facts ~= nil and c.facts.contestDeposits
    local work, best, bestYield, bestTravel = countParts(body, screeps.PART.WORK), nil, Deposits.MIN_YIELD, 0
    mem.depositWork = work
    for id, e in pairs(screeps.Memory.deposits or {}) do
        local claimed = e.colony and e.colony ~= home and now - (e.claimed or 0) < CLAIM_TICKS
        if (e.decays or 0) > now and not claimed and not hostileRecently(e.room, now, contest or id == current) then
            local rooms = Deposits.routeRooms(e, home, e.room)
            if rooms and rooms <= MAX_ROUTE_ROOMS then
                local travel = Deposits.travelTicks(e, home, rooms)
                local yield = Deposits.lifeYield(work, e.lastCooldown or 0, travel)
                if id == current and yield >= Deposits.KEEP_YIELD then
                    yield = math.huge
                end
                if yield >= bestYield then
                    best, bestYield, bestTravel = id, yield, travel
                end
            end
        elseif (e.decays or 0) <= now then
            screeps.Memory.deposits[id] = nil
        end
    end
    if not best then
        return nil
    end
    local e = screeps.Memory.deposits[best]
    e.colony, e.claimed = home, now
    local carry = 50 * countParts(Deposits.haulerBody(energyCap), screeps.PART.CARRY)
    local perTick = work / math.max(1, e.lastCooldown or 0)
    local haulers = math.ceil(perTick * (2 * bestTravel + ROOM_TICKS) / math.max(1, carry))
    mem.depositTravel = bestTravel
    mem.depositHaulers = math.max(1, math.min(MAX_HAULERS, haulers))
    return best
end

---Units a tick the colony's deposit gives a harvester with work WORK parts.
---@param c table
---@param work integer
---@return number
function Deposits.rate(c, work)
    local id = Goals.target(c.memory, "deposit")
    local e = id and (screeps.Memory.deposits or {})[id]
    return e and work / math.max(1, e.lastCooldown or 0) or 0
end

-- Roles --------------------------------------------------------------------------------------

---Whether the creep's colony still works the deposit it was sent to.
local function stillWorked(creep)
    local home = creep.memory.room
    local rmem = home and screeps.Memory.rooms and screeps.Memory.rooms[home]
    local id = Goals.target(rmem, "deposit")
    return id ~= nil and id == creep.memory.deposit
end

---Go home and give the body back at a spawn.
function Deposits.recycle(agent)
    local creep, home = agent.creep, agent.memory.room
    if agent.room.name ~= home then
        Deposits.travel(agent, home)
        return
    end
    local spawn = scanRoom(agent.room, screeps.FIND.MY_SPAWNS)[1] ---@type StructureSpawn|nil
    if spawn and spawn:recycleCreep(creep) == screeps.ERR.NOT_IN_RANGE then
        Hive.moveTo(creep, spawn)
    end
end

---Travel to the deposit's room; true while still on the way. Armed hostiles send the creep home.
local function reachDepositRoom(agent, e)
    local creep, room, home = agent.creep, agent.room, agent.memory.room
    if room.name == e.room and not agent.memory.outbound and creep.ticksToLive then
        Deposits.arrived(e, agent.memory, creep.ticksToLive)
    end
    if room.name ~= home and Deposits.armed(scanRoom(room, screeps.FIND.HOSTILE_CREEPS)) then
        Deposits.travel(agent, home)
        return true
    end
    if room.name ~= e.room then
        if room.name ~= home and CreepAgent.isOnEdge(creep.pos) then
            agent:stepOffEdge()
        else
            Deposits.travel(agent, e.room)
        end
        return true
    end
    if CreepAgent.isOnEdge(creep.pos) then
        agent:stepOffEdge()
        return true
    end
    return false
end

---The highway room in an observer's range of home looked at longest ago, and over ttl ago, other
---than skip (the room observed last tick, which is seen only now); nil when every one is fresh.
---@param home string
---@param ttl integer
---@param skip? string
---@return string|nil
function Deposits.observeTarget(home, ttl, skip)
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

---depositScout: visits the highway rooms near home not looked at for its memory's ttl (or
---HIGHWAY_TTL), the nearest first; parks at home when every one is fresh.
---@param creep Creep
function Deposits.runScout(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, mem = CreepAgent.new(creep), creep.memory
    local seen = (screeps.Memory.highways or {})[mem.targetRoom or ""]
    if not mem.targetRoom or (seen and (screeps.Game.time or 0) - seen <= (mem.ttl or HIGHWAY_TTL)) then
        mem.targetRoom = Deposits.scoutTarget(mem.room, agent.room.name, mem.ttl)
    end
    if not mem.targetRoom then
        if agent.room.name ~= mem.room then
            Deposits.travel(agent, mem.room)
        else
            agent:parkBySpawn()
        end
        return
    end
    if CreepAgent.isOnEdge(creep.pos) and agent.room.name ~= mem.room then
        agent:stepOffEdge()
        return
    end
    if not Deposits.travel(agent, mem.targetRoom) then
        -- No way there for now: count it as seen so the scout tries the next.
        screeps.Memory.highways = screeps.Memory.highways or {}
        screeps.Memory.highways[mem.targetRoom] = screeps.Game.time or 0
        mem.targetRoom = nil
    end
end

---depositHarvester: works its colony's deposit, handing what it holds to an adjacent deposit
---hauler; goes home to be recycled once the colony stops working it.
---@param creep Creep
function Deposits.runHarvester(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent = CreepAgent.new(creep)
    local e = (screeps.Memory.deposits or {})[creep.memory.deposit or ""]
    if not e or not stillWorked(creep) then
        Deposits.recycle(agent)
        return
    end
    if reachDepositRoom(agent, e) then
        return
    end
    local deposit = screeps.Game.getObjectById(creep.memory.deposit) --[[@as Deposit|nil]]
    if not deposit then
        return
    end
    for res, amount in pairs(creep.store) do
        if type(amount) == "number" and amount > 0 then
            for _, c in ipairs(creep.pos:findInRange(screeps.FIND.MY_CREEPS, 1)) do
                if c.memory and c.memory.role == "depositHauler" and (c.store:getFreeCapacity() or 0) > 0 then
                    creep:transfer(c, res)
                    break
                end
            end
            break
        end
    end
    if creep.pos:getRangeTo(deposit) > 1 then
        Hive.moveTo(creep, deposit, RANGE1)
    elseif (deposit.cooldown or 0) == 0 and (creep.store:getFreeCapacity() or 0) > 0 then
        creep:harvest(deposit)
    end
end

---Carry everything held to the home storage, or the terminal when the storage is full; true
---while it has anything to deliver.
function Deposits.deliver(agent)
    local creep, home = agent.creep, agent.memory.room
    if (creep.store:getUsedCapacity() or 0) == 0 then
        return false
    end
    if agent.room.name ~= home then
        Deposits.travel(agent, home)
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

---depositHauler: waits beside its colony's deposit harvester until full, carries the load home
---and goes back while it has the life for another trip; delivers and is recycled once the colony
---stops working the deposit.
---@param creep Creep
function Deposits.runHauler(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, mem = CreepAgent.new(creep), creep.memory
    local e = (screeps.Memory.deposits or {})[mem.deposit or ""]
    local free = creep.store:getFreeCapacity() or 0
    local homeBound = Deposits.homeBound(mem, creep.ticksToLive or CREEP_LIFE)
    if free == 0 or homeBound then
        mem.working = true
    end
    if mem.working then
        if Deposits.deliver(agent) then
            return
        end
        mem.working = false
    end
    if not e or not stillWorked(creep) or homeBound then
        if not Deposits.deliver(agent) then
            Deposits.recycle(agent)
        end
        return
    end
    if reachDepositRoom(agent, e) then
        return
    end
    for _, r in ipairs(creep.pos:findInRange(screeps.FIND.DROPPED_RESOURCES, 3)) do
        if r.resourceType == e.type then
            if creep:pickup(r) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, r)
            end
            return
        end
    end
    local harvester
    for _, c in ipairs(scanRoom(agent.room, screeps.FIND.MY_CREEPS)) do
        if c.memory and c.memory.role == "depositHarvester" and c.memory.deposit == mem.deposit then
            harvester = c
            break
        end
    end
    local anchor = harvester or { pos = screeps.RoomPosition(e.x, e.y, e.room) }
    if creep.pos:getRangeTo(anchor.pos) > 1 then
        Hive.moveTo(creep, anchor.pos, RANGE1)
    end
end

return Deposits
