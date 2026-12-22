-- powerbanks.lua: power banks for the starter. Intel on the banks any creep or observer sees,
-- the choice of one a colony can crack before it decays and that pays for its party, and the
-- party's roles: attackers, the healers that keep them alive against the damage the bank
-- returns, and the haulers that bring the power home.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local CreepAgent <const> = require("roles")
local Hive <const> = require("hive")
local Deposits <const> = require("deposits")

local PowerBanks = {}

-- A colony after banks looks at the highway rooms near it this often: a bank lasts 5,000 ticks,
-- and one seen late leaves too little time to crack it.
PowerBanks.SCOUT_TTL = 1000
-- A unit of power is worth the 50 energy a power spawn spends with it, for weighing a bank
-- against the energy its party costs.
PowerBanks.POWER_VALUE = 50
-- Banks this many rooms away by route at most, as for deposits.
local MAX_ROUTE_ROOMS <const> = 10
-- At most this many attacker and healer pairs go to one bank, and no more than the bank has open
-- tiles beside it for the attackers.
local MAX_DUOS <const> = 3
local MAX_HAULERS <const> = 6
-- A healer needs this many HEAL parts at least: below it the attacker it keeps alive is too
-- small to crack a bank.
local MIN_HEAL <const> = 10
-- The plan's cracking time is padded by this much for detours and crowding at the bank.
local MARGIN <const> = 1.2
-- Haulers set off this many ticks, besides their trip and spawning, before the bank breaks.
local HAULER_LEAD <const> = 50
local CREEP_LIFE <const> = 1500
-- Another colony may take a bank whose claim has not been renewed for this long; armed hostiles
-- seen in a bank's room keep colonies away this long.
local CLAIM_TICKS <const> = 100
-- Within this many ticks of the bank decaying, the attackers stop holding the last blow and take
-- what the haulers there can carry.
local HOLD_UNTIL <const> = 20
local HOSTILE_TICKS <const> = 300
local RANGE1 <const> = { range = 1, reusePath = 20 }
local RANGE3 <const> = { range = 3, reusePath = 20 }
local PART_COST <const> = { move = 50, attack = 80, heal = 250, carry = 50 }

---HEAL parts in a healer built from budget: one HEAL and one MOVE for every 300, up to 25; 0
---below MIN_HEAL.
---@param budget integer
---@return integer
function PowerBanks.healParts(budget)
    local n = math.min(25, budget // 300)
    return n >= MIN_HEAL and n or 0
end

---ATTACK parts in an attacker for budget: as many as its healer (healParts) keeps up with, the
---bank returning 15 a part a tick and a HEAL part healing 12, up to 20; 0 when there is no healer.
---@param budget integer
---@return integer
function PowerBanks.attackParts(budget)
    local heal = PowerBanks.healParts(budget)
    return math.min(20, 12 * heal // 15, budget // 130)
end

local function pairs2(n, a, b)
    local body = {} ---@type BodyPartType[]
    for _ = 1, n do body[#body + 1] = a end
    for _ = 1, n do body[#body + 1] = b end
    return body
end

---A bank healer's body: healParts HEAL and as many MOVE; nil when too small.
---@param budget integer
---@return BodyPartType[]|nil
function PowerBanks.healerBody(budget)
    local n = PowerBanks.healParts(budget)
    return n > 0 and pairs2(n, screeps.PART.HEAL, screeps.PART.MOVE) or nil
end

---A bank attacker's body: attackParts ATTACK and as many MOVE; nil when too small.
---@param budget integer
---@return BodyPartType[]|nil
function PowerBanks.attackerBody(budget)
    local n = PowerBanks.attackParts(budget)
    return n > 0 and pairs2(n, screeps.PART.ATTACK, screeps.PART.MOVE) or nil
end

---The energy body costs.
---@param body BodyPartType[]
---@return integer
function PowerBanks.cost(body)
    local n = 0
    for _, p in ipairs(body or {}) do n = n + (PART_COST[p] or 0) end
    return n
end

---The party for a bank of hits holding power, ticksLeft before it decays, travel ticks away,
---with free open tiles beside it, from a colony of energyCap with spawns spawns: the fewest
---attacker and healer pairs that crack it in time with MARGIN to spare, while its power is worth
---more than their bodies (replaced as they die) and the haulers' cost. Nil when none does.
---@return { duos: integer, haulers: integer, crack: number, dps: integer, cost: integer, travel?: integer }|nil
function PowerBanks.plan(hits, power, ticksLeft, travel, free, energyCap, spawns)
    local healer, attacker = PowerBanks.healerBody(energyCap), PowerBanks.attackerBody(energyCap)
    local hauler = Deposits.haulerBody(energyCap)
    if not healer or not attacker or not hauler then
        return nil
    end
    local dps = 30 * PowerBanks.attackParts(energyCap)
    local duoTicks, duoCost = 3 * (#healer + #attacker), PowerBanks.cost(healer) + PowerBanks.cost(attacker)
    local carry = 50 * (#hauler // 2)
    local haulers = math.max(1, math.min(MAX_HAULERS, math.ceil(power / carry)))
    for n = 1, math.min(MAX_DUOS, free or 0) do
        local spawnTime = math.ceil(n / math.max(1, spawns)) * duoTicks
        local crack = hits / (n * dps)
        if crack * MARGIN <= ticksLeft - travel - spawnTime then
            local gens = math.ceil((spawnTime + travel + crack) / CREEP_LIFE)
            local cost = gens * n * duoCost + haulers * PowerBanks.cost(hauler)
            if power * PowerBanks.POWER_VALUE >= cost then
                return { duos = n, haulers = haulers, crack = crack, dps = dps, cost = cost }
            end
        end
    end
    return nil
end

-- Intel ------------------------------------------------------------------------------------

---Open tiles beside (x, y) in room.
local function freeTiles(room, x, y)
    local terrain, n = room:getTerrain(), 0
    for dy = -1, 1 do
        for dx = -1, 1 do
            local tx, ty = x + dx, y + dy
            if (dx ~= 0 or dy ~= 0) and tx > 0 and tx < 49 and ty > 0 and ty < 49
                and terrain:get(tx, ty) ~= screeps.TERRAIN.WALL then
                n = n + 1
            end
        end
    end
    return n
end

---Power lying in room: in ruins and on the ground.
---@param room Room
---@return integer
function PowerBanks.loot(room)
    local n = 0
    for _, r in ipairs(scanRoom(room, screeps.FIND.RUINS)) do
        n = n + (r.store and r.store[screeps.RESOURCE.POWER] or 0)
    end
    for _, r in ipairs(scanRoom(room, screeps.FIND.DROPPED_RESOURCES)) do
        if r.resourceType == screeps.RESOURCE.POWER then n = n + (r.amount or 0) end
    end
    return n
end

---Record the power banks in a visible highway room in Memory.powerBanks, by id: room, x, y,
---power, hits, the tick it decays, the tick it was seen and its open tiles. A bank that is gone
---with power lying in its room is broken, with that loot, until the power is gone; one gone with
---none is forgotten.
---@param room Room
function PowerBanks.record(room)
    if not room or not Deposits.isHighway(room.name) then
        return
    end
    local now, known, present = screeps.Game.time or 0, screeps.Memory.powerBanks or {}, {}
    for _, s in ipairs(scanRoom(room, screeps.FIND.STRUCTURES)) do
        if s.structureType == screeps.STRUCTURE.POWER_BANK then ---@cast s StructurePowerBank
            local e = known[s.id] or {}
            e.room, e.x, e.y, e.power, e.hits = room.name, s.pos.x, s.pos.y, s.power or 0, s.hits or 0
            e.decays, e.seen = now + (s.ticksToDecay or 0), now
            e.free = e.free or freeTiles(room, s.pos.x, s.pos.y)
            known[s.id], present[s.id] = e, true
        end
    end
    for id, e in pairs(known) do
        if e.room == room.name and not present[id] then
            local loot = PowerBanks.loot(room)
            if loot > 0 then
                e.broken, e.loot, e.seen = true, loot, now
            else
                known[id] = nil
            end
        end
    end
    if next(known) ~= nil or screeps.Memory.powerBanks then
        screeps.Memory.powerBanks = known
    end
end

-- The colony's choice ------------------------------------------------------------------------

---Whether a colony may go after banks: RCL 8, with the spawns to keep a party going, a storage,
---no threat, and the energy for a healer of MIN_HEAL.
---@param c table
---@return boolean
function PowerBanks.ready(c)
    return c.rcl >= 8 and c.room.storage ~= nil and (c.facts.threatLevel or 0) == 0
        and PowerBanks.healParts(c.room.energyCapacityAvailable or 0) > 0
end

local function armedRecently(room, now)
    local info = screeps.Memory.roomIntel and screeps.Memory.roomIntel[room]
    return info ~= nil and (info.armed or 0) > 0 and now - (info.lastSeen or 0) < HOSTILE_TICKS
end

local function spawnsOf(c)
    return #scanRoom(c.room, screeps.FIND.MY_SPAWNS)
end

---The plan for bank entry e from colony c, or nil.
local function planFor(c, e, now)
    local rooms = Deposits.routeRooms(e, c.room.name, e.room)
    if not rooms or rooms > MAX_ROUTE_ROOMS then
        return nil
    end
    local travel = Deposits.travelTicks(e, c.room.name, rooms)
    local plan = PowerBanks.plan(e.hits or 0, e.power or 0, (e.decays or 0) - now, travel, e.free,
        c.room.energyCapacityAvailable or 0, spawnsOf(c))
    if plan then plan.travel = travel end
    return plan
end

---Whether colony c keeps going after the bank it chose: the bank is broken with power left, or
---the party it planned would still crack it before it decays, with no armed hostiles seen there
---lately. A threat at home, which keeps a colony from starting on a bank (ready), does not make it
---give up one under way.
local function keep(c, e, now)
    if not e or not c.room.storage or armedRecently(e.room, now) then
        return false
    end
    if e.broken then
        return (e.loot or 0) > 0
    end
    local dps = (c.memory.powerBankDuos or 0) * 30 * PowerBanks.attackParts(c.room.energyCapacityAvailable or 0)
    return dps > 0 and (e.hits or 0) / dps <= (e.decays or 0) - now
end

local function setChoice(mem, id, plan)
    mem.powerBank, mem.powerBankDuos, mem.powerBankHaulers = id, plan.duos, plan.haulers
    mem.powerBankTravel, mem.powerBankValue = plan.travel, plan.value
end

---The colony's bank: the one it chose while it keeps (keep), else the known bank with the most
---power that a party it can build cracks in time and that pays (plan), not claimed by another
---colony nor with armed hostiles seen there lately. Sets c.memory.powerBank (its id),
---powerBankDuos, powerBankHaulers, powerBankTravel and powerBankValue (the power's worth over the
---party's cost), and claims it; clears them when there is none. Forgets banks that have decayed.
---@param c table the colony
---@return string|nil id
function PowerBanks.choose(c)
    local mem, home, now = c.memory, c.room.name, screeps.Game.time or 0
    local banks = screeps.Memory.powerBanks or {}
    for id, e in pairs(banks) do
        if not e.broken and (e.decays or 0) <= now then banks[id] = nil end
    end
    local id = mem.powerBank
    if id and keep(c, banks[id], now) then
        banks[id].colony, banks[id].claimed = home, now
        return id
    end
    mem.powerBank, mem.powerBankDuos, mem.powerBankHaulers, mem.powerBankTravel, mem.powerBankValue = nil, nil, nil, nil, nil
    if not PowerBanks.ready(c) then
        return nil
    end
    local best, bestPlan
    for bid, e in pairs(banks) do
        local claimed = e.colony and e.colony ~= home and now - (e.claimed or 0) < CLAIM_TICKS
        if not e.broken and not claimed and not armedRecently(e.room, now) then
            local plan = planFor(c, e, now)
            if plan and (not best or (e.power or 0) > (banks[best].power or 0)
                    or (e.power == banks[best].power and bid < best)) then
                best, bestPlan = bid, plan
            end
        end
    end
    if not best then
        return nil
    end
    bestPlan.value = (banks[best].power or 0) * PowerBanks.POWER_VALUE / math.max(1, bestPlan.cost)
    setChoice(mem, best, bestPlan)
    banks[best].colony, banks[best].claimed = home, now
    return best
end

---The ticks until the colony's haulers must be spawned to reach its bank as it breaks, or as it
---decays if that is sooner: 0 once it is broken, nil with no bank or no attacker out.
---@param c table
---@return integer|nil
function PowerBanks.haulersDueIn(c)
    local mem = c.memory
    local e = mem.powerBank and (screeps.Memory.powerBanks or {})[mem.powerBank]
    if not e then
        return nil
    end
    if e.broken then
        return 0
    end
    if (c.counts.bankAttacker or 0) == 0 then
        return nil
    end
    local cap = c.room.energyCapacityAvailable or 0
    local dps = (mem.powerBankDuos or 0) * 30 * PowerBanks.attackParts(cap)
    local hauler = Deposits.haulerBody(cap) or {}
    local lead = (mem.powerBankTravel or 0) + 3 * #hauler + HAULER_LEAD
    local left = math.ceil((e.hits or 0) / math.max(1, dps))
    if e.decays then
        left = math.min(left, e.decays - (screeps.Game.time or 0))
    end
    return math.max(0, left - lead)
end

---How many of each party role the colony wants now: the pairs while the bank stands, until the
---haulers are due; the haulers once an attacker is out, so the arbiter saves for them ahead
---(PowerBanks.haulersDueIn), or once it is broken.
---@param c table
---@return integer duos, integer haulers
function PowerBanks.party(c)
    local mem = c.memory
    local e = mem.powerBank and (screeps.Memory.powerBanks or {})[mem.powerBank]
    if not e then
        return 0, 0
    end
    local due = PowerBanks.haulersDueIn(c)
    if due == nil then
        return mem.powerBankDuos or 0, 0
    end
    if due == 0 then
        -- The pairs there finish it: no more of them, only haulers.
        return 0, mem.powerBankHaulers or 0
    end
    return mem.powerBankDuos or 0, mem.powerBankHaulers or 0
end

---What the colony's party makes of its bank a tick once the bank has been hit: the power's worth
---at POWER_VALUE times the share of the hits left its pairs take a tick (all of it once the bank
---is broken). Nil before the first blow, or with no bank.
---@param c table
---@return number|nil
function PowerBanks.loss(c)
    local mem = c.memory
    local e = mem.powerBank and (screeps.Memory.powerBanks or {})[mem.powerBank]
    if not e or not e.broken and (e.hits or 0) >= screeps.POWER_BANK.HITS then
        return nil
    end
    local worth = (e.broken and e.loot or e.power or 0) * PowerBanks.POWER_VALUE
    if e.broken then
        return worth
    end
    local dps = (mem.powerBankDuos or 0) * 30 * PowerBanks.attackParts(c.room.energyCapacityAvailable or 0)
    return worth * math.min(1, dps / math.max(1, e.hits or 0))
end

-- Roles --------------------------------------------------------------------------------------

---Whether the creep's colony still goes after the bank it was sent to.
local function stillWorked(creep)
    local home = creep.memory.room
    local rmem = home and screeps.Memory.rooms and screeps.Memory.rooms[home]
    return rmem ~= nil and rmem.powerBank ~= nil and rmem.powerBank == creep.memory.bank
end

local function bankOf(creep)
    return (screeps.Memory.powerBanks or {})[creep.memory.bank or ""]
end

---Travel to the bank's room; true while still on the way. With flee, armed hostiles send the
---creep home.
local function reachBankRoom(agent, e, flee)
    local creep, room, home = agent.creep, agent.room, agent.memory.room
    if room.name == e.room and not agent.memory.outbound and creep.ticksToLive then
        Deposits.arrived(e, agent.memory, creep.ticksToLive)
    end
    if flee and room.name ~= home and Deposits.armed(scanRoom(room, screeps.FIND.HOSTILE_CREEPS)) then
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

---The party's creeps of role at the creep's bank in room.
local function partyIn(room, role, bank)
    local out = {}
    for _, c in ipairs(scanRoom(room, screeps.FIND.MY_CREEPS)) do
        if c.memory and c.memory.role == role and c.memory.bank == bank then out[#out + 1] = c end
    end
    return out
end

local function liveParts(creep, part)
    local n = 0
    for _, p in ipairs(creep.body or {}) do
        if p.type == part and (p.hits or 0) > 0 then n = n + 1 end
    end
    return n
end

---Whether the attackers at bank in room would break it this tick before the haulers waiting
---within 3 of it can carry its power: they hold the last blow until enough have come, since the ruin it leaves
---lasts 10 ticks and power on the ground decays; but not once the bank is about to decay with
---some hauler there, which takes what it can.
---@param room Room
---@param bank StructurePowerBank
---@return boolean
function PowerBanks.hold(room, bank)
    local dps, space = 0, 0
    for _, a in ipairs(partyIn(room, "bankAttacker", bank.id)) do
        dps = dps + 30 * liveParts(a, screeps.PART.ATTACK)
    end
    for _, h in ipairs(partyIn(room, "bankHauler", bank.id)) do
        if not h.pos or h.pos:getRangeTo(bank) <= 3 then
            space = space + (h.store and h.store:getFreeCapacity() or 0)
        end
    end
    if space > 0 and bank.ticksToDecay and bank.ticksToDecay <= HOLD_UNTIL then return false end
    return (bank.hits or 0) <= dps and space < (bank.power or 0)
end

---bankAttacker: goes to its colony's bank and attacks it while its healer stands beside it and
---it has half its hits, holding the last blow until the haulers are there; goes home to be recycled
---once the bank is broken or the colony gives it up.
---@param creep Creep
function PowerBanks.runAttacker(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, mem, e = CreepAgent.new(creep), creep.memory, bankOf(creep)
    if not e or e.broken or not stillWorked(creep) then
        Deposits.recycle(agent)
        return
    end
    if reachBankRoom(agent, e, false) then
        return
    end
    local bank = screeps.Game.getObjectById(mem.bank) --[[@as StructurePowerBank|nil]]
    if not bank then
        return
    end
    if creep.pos:getRangeTo(bank) > 1 then
        Hive.moveTo(creep, bank, RANGE1)
        return
    end
    local healer = mem.partner and screeps.Game.creeps[mem.partner]
    if not healer or healer.pos.roomName ~= creep.pos.roomName or healer.pos:getRangeTo(creep) > 1
        or creep.hits < creep.hitsMax / 2 or PowerBanks.hold(agent.room, bank) then
        return
    end
    creep:attack(bank)
end

---The attacker a healer keeps: the one it has, while alive, else one of its bank's attackers
---from its colony with no live healer; links them both ways in memory.
local function partner(creep)
    local mem = creep.memory
    local a = mem.partner and screeps.Game.creeps[mem.partner]
    if a and a.memory and a.memory.partner == creep.name then
        return a
    end
    mem.partner = nil
    for _, c in pairs(screeps.Game.creeps) do
        local m = c.memory
        if m and m.role == "bankAttacker" and m.bank == mem.bank and m.room == mem.room
            and not (m.partner and screeps.Game.creeps[m.partner]) then
            m.partner, mem.partner = creep.name, c.name
            return c
        end
    end
    return nil
end

---bankHealer: keeps beside its attacker and heals it, or itself when it is hurt and the attacker
---is not; waits within 3 of the bank while it has none; goes home to be recycled once the bank
---is broken or the colony gives it up.
---@param creep Creep
function PowerBanks.runHealer(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, e = CreepAgent.new(creep), bankOf(creep)
    if not e or e.broken or not stillWorked(creep) then
        Deposits.recycle(agent)
        return
    end
    local a = partner(creep)
    if a and a.pos.roomName == creep.pos.roomName and agent.room.name == e.room then
        local range = creep.pos:getRangeTo(a)
        if range > 1 then
            Hive.moveTo(creep, a, RANGE1)
        end
        if creep.hits < creep.hitsMax and a.hits >= a.hitsMax then
            creep:heal(creep)
        elseif range <= 1 then
            creep:heal(a)
        elseif range <= 3 then
            creep:rangedHeal(a)
        end
        return
    end
    if reachBankRoom(agent, e, false) then
        return
    end
    local bank = screeps.Game.getObjectById(creep.memory.bank)
    if bank and creep.pos:getRangeTo(bank) > 3 then
        Hive.moveTo(creep, bank, RANGE3)
    elseif creep.hits < creep.hitsMax then
        creep:heal(creep)
    end
end

---Take power from a ruin or the ground in the creep's room; true when there was some.
local function collect(creep)
    for _, r in ipairs(scanRoom(creep.room, screeps.FIND.RUINS)) do
        if r.store and (r.store[screeps.RESOURCE.POWER] or 0) > 0 then
            if creep:withdraw(r, screeps.RESOURCE.POWER) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, r, RANGE1)
            end
            return true
        end
    end
    for _, r in ipairs(scanRoom(creep.room, screeps.FIND.DROPPED_RESOURCES)) do
        if r.resourceType == screeps.RESOURCE.POWER then
            if creep:pickup(r) == screeps.ERR.NOT_IN_RANGE then
                Hive.moveTo(creep, r, RANGE1)
            end
            return true
        end
    end
    return false
end

---bankHauler: waits within 3 of its colony's bank, takes the power once it breaks, and carries
---it home; heads home when full, when there is no power left to take, or with just the life for
---the trip; is recycled once the colony is done with the bank.
---@param creep Creep
function PowerBanks.runHauler(creep)
    if not creep or creep.spawning or not creep.memory then
        return
    end
    local agent, mem, e = CreepAgent.new(creep), creep.memory, bankOf(creep)
    local homeBound = Deposits.homeBound(mem, creep.ticksToLive or CREEP_LIFE)
    if (creep.store:getFreeCapacity() or 0) == 0 or homeBound then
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
    if reachBankRoom(agent, e, true) then
        return
    end
    if collect(creep) then
        return
    end
    if e.broken then
        -- Nothing left here: take home what it holds.
        mem.working = (creep.store:getUsedCapacity() or 0) > 0
        return
    end
    local bank = screeps.Game.getObjectById(mem.bank)
    if bank and creep.pos:getRangeTo(bank) > 3 then
        Hive.moveTo(creep, bank, RANGE3)
    end
end

return PowerBanks
