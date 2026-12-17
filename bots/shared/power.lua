-- power.lua: a colony's power at RCL 8. The hub creep keeps the power spawn stocked with power and
-- energy, the power spawn processes power into GPL while the colony has energy to spare, and an
-- operator power creep, spawned at the power spawn, generates ops into the storage and operates the
-- factory (factory.lua) when it has a levelled recipe to make.

local screeps <const> = require("screeps")
local structuresOf <const> = require("structures")
local Factory <const> = require("factory")

local Power = {}

-- The power spawn is stocked with energy only while the storage and terminal hold this much:
-- processing spends 50 energy a unit, more than the room's sources bring in.
Power.ENERGY_FLOOR = 50000
-- The hub tops the power spawn up once it falls to half of what it holds.
local POWER_TOP_UP <const> = 50
local ENERGY_TOP_UP <const> = 2500
-- An operator renews below this much life, and takes its ops to the storage at this much.
local RENEW_BELOW <const> = 1000
local OPS_DELIVER <const> = 10
-- Ops an operator that knows OPERATE_FACTORY keeps for it: one use at level 1.
local OPS_KEEP <const> = 100
local MOVE <const> = { range = 1, reusePath = 20 }

---The colony's own power spawn, or nil.
---@param room Room
---@return StructurePowerSpawn|nil
function Power.spawnOf(room)
    for _, s in ipairs(structuresOf(room, screeps.STRUCTURE.POWER_SPAWN)) do
        if s.my then
            return s --[[@as StructurePowerSpawn]]
        end
    end
    return nil
end

---A hub job stocking the power spawn: power from the terminal or storage once it holds 50 or
---less, and energy from the fuller of them once it holds 2,500 or less while the room holds
---ENERGY_FLOOR. Nil when it needs nothing.
---@param room Room
---@param capacity integer the hub's carry capacity
---@return { from: Structure, to: Structure, res: string, amount: integer }|nil
function Power.hubJob(room, capacity)
    local ps = Power.spawnOf(room)
    if not ps or not room.storage then
        return nil
    end
    local P, E = screeps.RESOURCE.POWER, screeps.RESOURCE.ENERGY
    local have = ps.store[P] or 0
    if have <= POWER_TOP_UP then
        for _, src in ipairs({ room.terminal, room.storage }) do
            local n = (src and src.my ~= false and src.store[P]) or 0
            if n > 0 then
                local space = (ps.powerCapacity or 100) - have
                return { from = src, to = ps, res = P, amount = math.min(capacity, space, n) }
            end
        end
    end
    local energy = ps.store[E] or 0
    if energy <= ENERGY_TOP_UP and Factory.energyHeld(room) >= Power.ENERGY_FLOOR then
        local src = Factory.energyFrom(room)
        local space = (ps.energyCapacity or 5000) - energy
        if src then
            return { from = src, to = ps, res = E, amount = math.min(capacity, space, src.store[E] or 0) }
        end
    end
    return nil
end

---Process a unit of power when the power spawn holds one and the energy for it.
---@param room Room
function Power.run(room)
    local ps = Power.spawnOf(room)
    if ps and (ps.store[screeps.RESOURCE.POWER] or 0) >= 1
        and (ps.store[screeps.RESOURCE.ENERGY] or 0) >= screeps.POWER_SPAWN.ENERGY_RATIO then
        ps:processPower()
    end
end

-- Operators ------------------------------------------------------------------------------------

---The colony's operator's name.
---@param home string
---@return string
function Power.operatorName(home)
    return "operator_" .. home
end

---GPL levels not yet spent on power creeps: each takes one to create and one a level.
---@return integer
function Power.freeLevels()
    local used = 0
    for _, pc in pairs(screeps.Game.powerCreeps or {}) do
        used = used + (pc.level or 0) + 1
    end
    return ((screeps.Game.gpl and screeps.Game.gpl.level) or 0) - used
end

---Create the colony's operator when a GPL level is free, and spend free levels on its powers:
---GENERATE_OPS first, OPERATE_FACTORY second, then GENERATE_OPS again. OPERATE_FACTORY stays at
---level 1: a factory keeps the level the first operation gives it, so a higher one would only fail.
---@param home string
---@return PowerCreep|nil the operator
local function keepOperator(home)
    local name = Power.operatorName(home)
    local pc = screeps.Game.powerCreeps and screeps.Game.powerCreeps[name]
    local free = Power.freeLevels()
    if not pc then
        if free >= 1 and screeps.PowerCreep.create(name, screeps.POWER_CLASS.OPERATOR) == screeps.OK then
            local mem = screeps.Memory
            mem.powerCreeps = mem.powerCreeps or {}
            mem.powerCreeps[name] = { room = home }
        end
        return nil
    end
    if free >= 1 then
        local powers = pc.powers or {}
        if powers[screeps.PWR.GENERATE_OPS] and not powers[screeps.PWR.OPERATE_FACTORY] then
            pc:upgrade(screeps.PWR.OPERATE_FACTORY)
        else
            pc:upgrade(screeps.PWR.GENERATE_OPS)
        end
    end
    return pc
end

---Operate the factory when it wants it (Factory.wantsOperating) and the power is ready: with
---OPS_KEEP ops in hand, else after taking them from the storage or terminal. False when there is
---nothing to do, or no ops to do it with.
---@param pc PowerCreep
---@param room Room
---@return boolean
local function operateFactory(pc, room)
    local pw = pc.powers and pc.powers[screeps.PWR.OPERATE_FACTORY]
    local factory = Factory.of(room)
    if not pw or (pw.cooldown or 0) > 0 or not factory or not Factory.wantsOperating(room, factory) then
        return false
    end
    local OPS = screeps.RESOURCE.OPS
    local ops = (pc.store and pc.store[OPS]) or 0
    if ops >= OPS_KEEP then
        if pc:usePower(screeps.PWR.OPERATE_FACTORY, factory) == screeps.ERR.NOT_IN_RANGE then
            pc:moveTo(factory, { range = 3, reusePath = 20 })
        end
        return true
    end
    for _, src in ipairs({ room.storage, room.terminal }) do
        if src and src.my ~= false and (src.store[OPS] or 0) >= OPS_KEEP - ops then
            if pc:withdraw(src, OPS, OPS_KEEP - ops) == screeps.ERR.NOT_IN_RANGE then
                pc:moveTo(src, MOVE)
            end
            return true
        end
    end
    return false
end

---One tick of an operator in the world: enable powers in its room, renew at the power spawn when
---its life runs low, generate ops, operate the factory, and take the ops beyond what it keeps for
---that to the storage.
---@param pc PowerCreep
---@param room Room its home
---@param ps StructurePowerSpawn
function Power.runOperator(pc, room, ps)
    if pc.room == nil or pc.room.name ~= room.name then
        pc:moveTo(ps, MOVE)
        return
    end
    local ctrl = room.controller
    if ctrl and not ctrl.isPowerEnabled then
        if pc:enableRoom(ctrl) == screeps.ERR.NOT_IN_RANGE then
            pc:moveTo(ctrl, MOVE)
        end
        return
    end
    local gen = pc.powers and pc.powers[screeps.PWR.GENERATE_OPS]
    if gen and (gen.cooldown or 0) == 0 then
        pc:usePower(screeps.PWR.GENERATE_OPS)
    end
    if (pc.ticksToLive or 0) < RENEW_BELOW then
        if pc:renew(ps) == screeps.ERR.NOT_IN_RANGE then
            pc:moveTo(ps, MOVE)
        end
        return
    end
    if operateFactory(pc, room) then
        return
    end
    local keep = (pc.powers and pc.powers[screeps.PWR.OPERATE_FACTORY]) and OPS_KEEP or 0
    local spare = (pc.store and pc.store[screeps.RESOURCE.OPS] or 0) - keep
    if spare >= OPS_DELIVER or (pc.store and (pc.store:getFreeCapacity() or 0) == 0 and spare > 0) then
        if pc:transfer(room.storage, screeps.RESOURCE.OPS, spare) == screeps.ERR.NOT_IN_RANGE then
            pc:moveTo(room.storage, MOVE)
        end
        return
    end
    if not pc.pos:isNearTo(ps) then
        pc:moveTo(ps, MOVE)
    end
end

---The colony's operator: created and upgraded with free GPL levels, spawned at the power spawn
---when it is not in the world, and run (runOperator) when it is.
---@param room Room
function Power.operate(room)
    local ps = Power.spawnOf(room)
    if not ps or not room.storage then
        return
    end
    local pc = keepOperator(room.name)
    if not pc then
        return
    end
    if not pc.pos then
        if (pc.level or 0) >= 1 then
            pc:spawn(ps)
        end
        return
    end
    Power.runOperator(pc, room, ps)
end

return Power
