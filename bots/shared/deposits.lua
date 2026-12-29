-- deposits.lua: highway deposits for the starter. Intel on the deposits any creep sees, the
-- choice of one worth the trip for a colony, and its depositHarvester and depositHauler roles.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local CreepAgent <const> = require("roles")
local Expedition <const> = require("expedition")
local Hive <const> = require("hive")
local Goals <const> = require("goals")

local Deposits = {}

local CREEP_LIFE <const> = 1500
-- A deposit is worth the trip while a harvester would bring home at least this much over its
-- life: two of the largest hauler loads, about the energy the harvester and a hauler cost at
-- the NPC price of 5 a unit.
Deposits.MIN_YIELD = 1000
-- A deposit already worked is kept while a harvester would bring home this much: its creeps and
-- the trip are paid for.
Deposits.KEEP_YIELD = 500
local MAX_HAULERS <const> = 3
-- moveTo options, one table for good: Hive.moveTo keeps its variants by the table.
local RANGE1 <const> = { range = 1, reusePath = 20 }

---Record the deposits in a visible highway room in Memory.deposits, by id: room, x, y, type,
---lastCooldown, the tick it decays and the tick it was seen. One that is gone is forgotten.
---Memory.highways[room] is the tick the room was last seen.
---@param room Room
function Deposits.record(room)
    if not room or not Expedition.isHighway(room.name) then
        return
    end
    local now = screeps.Game.time or 0
    Expedition.saw(room.name)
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
        local claimed = Expedition.claimed(e, home, now)
        if (e.decays or 0) > now and not claimed and not Expedition.hostileRecently(e.room, now, (contest or id == current) and "armed" or "hostiles") then
            local rooms = Expedition.routeRooms(e, home, e.room)
            if rooms and rooms <= Expedition.MAX_ROUTE_ROOMS then
                local travel = Expedition.travelTicks(e, home, rooms)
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
    Expedition.claim(e, home, now)
    local carry = 50 * countParts(Expedition.haulerBody(energyCap), screeps.PART.CARRY)
    local perTick = work / math.max(1, e.lastCooldown or 0)
    local haulers = math.ceil(perTick * (2 * bestTravel + Expedition.ROOM_TICKS) / math.max(1, carry))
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
        Expedition.recycle(agent)
        return
    end
    if Expedition.reach(agent, e, true) then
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
    if Expedition.haulHome(agent, e ~= nil and stillWorked(creep)) then
        return
    end
    if Expedition.reach(agent, e, true) then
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
