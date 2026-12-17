-- factory.lua: a colony's factory (RCL 7). It turns deposit resources into their first commodity
-- with the bar that goes with it, makes that bar from its base mineral when the colony is short,
-- and compresses the room's own mineral beyond Trade.MINERAL_KEEP into its bar while the market
-- pays more for the bar. The hub creep (hub.lua) stocks the factory for the product chosen and
-- takes everything else out to the terminal, from which trade.lua sells the products.

local screeps <const> = require("screeps")
local Trade <const> = require("trade")
local structuresOf <const> = require("structures")

local Factory = {}

-- Runs' worth of components the hub stocks the factory with at a time.
Factory.BATCH = 5
-- Energy the storage and terminal keep between them, which the factory leaves alone: a run takes
-- 40 to 200, and the colony's workers often spend the storage down to nothing.
Factory.ENERGY_FLOOR = 10000
-- Bars of each kind trade keeps back from sale for the commodities.
Factory.BAR_KEEP = 200
-- How often the colony asks the market whether compressing its mineral pays.
Factory.PRICE_TICKS = 500

-- A deposit resource's first commodity and the bar it takes.
Factory.FIRST = {
    silicon = { product = "wire", bar = "utrium_bar" },
    biomass = { product = "cell", bar = "lemergium_bar" },
    metal = { product = "alloy", bar = "zynthium_bar" },
    mist = { product = "condensate", bar = "keanium_bar" },
}
local DEPOSIT_ORDER <const> = { "silicon", "biomass", "metal", "mist" }

-- A base mineral's bar.
Factory.BAR = {
    U = "utrium_bar", L = "lemergium_bar", Z = "zynthium_bar", K = "keanium_bar",
    O = "oxidant", H = "reductant", X = "purifier", G = "ghodium_melt",
}

-- What trade sells out of the terminal, and how much of each it keeps.
Factory.PRODUCTS = {}
for _, f in pairs(Factory.FIRST) do
    Factory.PRODUCTS[f.product] = 0
end
for _, bar in pairs(Factory.BAR) do
    Factory.PRODUCTS[bar] = Factory.BAR_KEEP
end

---The room's factory, if it has one of its own.
---@param room Room
---@return StructureFactory|nil
function Factory.of(room)
    for _, s in ipairs(structuresOf(room, screeps.STRUCTURE.FACTORY)) do
        if s.my then
            return s --[[@as StructureFactory]]
        end
    end
    return nil
end

---How much of res the colony holds in its storage, terminal and factory.
---@param room Room
---@param factory StructureFactory
---@param res string
---@return integer
function Factory.held(room, factory, res)
    local n = factory.store[res] or 0
    for _, s in ipairs({ room.storage, room.terminal }) do
        n = n + ((s and s.store[res]) or 0)
    end
    return n
end

---Whether the colony holds one run's components of product.
local function canMake(room, factory, product)
    for res, amount in pairs(screeps.COMMODITIES[product].components) do
        if Factory.held(room, factory, res) < amount then
            return false
        end
    end
    return true
end

-- An operator operates the factory again once its effect has fewer ticks than this left.
Factory.OPERATE_AHEAD = 50

---The level the factory's chains work at: its own, or 1 for a factory never operated, which takes
---its level from the first OPERATE_FACTORY on it.
---@param factory StructureFactory
---@return integer
function Factory.levelOf(factory)
    local level = factory.level or 0
    return level > 0 and level or 1
end

---Ticks left of the factory's OPERATE_FACTORY effect, 0 for none.
---@param factory StructureFactory
---@return integer
function Factory.operatedFor(factory)
    for _, e in ipairs(factory.effects or {}) do
        if e.effect == screeps.PWR.OPERATE_FACTORY then
            return e.ticksRemaining or 0
        end
    end
    return 0
end

---Whether the factory wants an operator: its effect has under OPERATE_AHEAD ticks left and the
---colony holds one run's components of a recipe of the factory's level.
---@param room Room
---@param factory StructureFactory
---@return boolean
function Factory.wantsOperating(room, factory)
    if Factory.operatedFor(factory) >= Factory.OPERATE_AHEAD then
        return false
    end
    local level = Factory.levelOf(factory)
    for product, recipe in pairs(screeps.COMMODITIES) do
        if recipe.level == level and canMake(room, factory, product) then
            return true
        end
    end
    return false
end

---The best price of res's buy orders, 0 for none.
local function bestBuy(res)
    local best = 0
    for _, o in ipairs(screeps.Game.market.getAllOrders({ type = screeps.ORDER.BUY, resourceType = res })) do
        if o.price > best then best = o.price end
    end
    return best
end

---Whether a bar sells for more than the minerals it takes and the energy compressing them
---costs, asked of the market every PRICE_TICKS and kept in rmem.compress; false, and asked
---again next time, while neither has a buyer.
---@param rmem table
---@param mineral string
---@return boolean
function Factory.compressPays(rmem, mineral)
    local now = screeps.Game.time or 0
    local c = rmem.compress
    if c and c.mineral == mineral and now - c.at < Factory.PRICE_TICKS then
        return c.pays
    end
    local bar = Factory.BAR[mineral]
    local recipe = screeps.COMMODITIES[bar]
    if not screeps.Game.market then
        return false
    end
    local raw, compressed = bestBuy(mineral), bestBuy(bar)
    if raw == 0 and compressed == 0 then
        -- No one buys either yet (a new world's market): no verdict to keep.
        return false
    end
    local cost = raw * recipe.components[mineral] + recipe.components[screeps.RESOURCE.ENERGY] * Trade.ENERGY_VALUE
    local pays = compressed * recipe.amount > cost
    rmem.compress = { mineral = mineral, at = now, pays = pays }
    return pays
end

---Energy the room's storage and its own terminal hold between them.
---@param room Room
---@return integer
function Factory.energyHeld(room)
    local E, n = screeps.RESOURCE.ENERGY, 0
    if room.storage then
        n = n + (room.storage.store[E] or 0)
    end
    if room.terminal and room.terminal.my then
        n = n + (room.terminal.store[E] or 0)
    end
    return n
end

---Whichever of the storage and the room's own terminal holds more energy.
---@param room Room
---@return Structure|nil
function Factory.energyFrom(room)
    local E, storage, terminal = screeps.RESOURCE.ENERGY, room.storage, room.terminal
    if terminal and terminal.my and (terminal.store[E] or 0) > ((storage and storage.store[E]) or 0) then
        return terminal
    end
    return storage
end

---What the factory should make next: a deposit resource's first commodity when the colony
---holds its components; else the bar it lacks for one, when it holds the mineral; else its own
---mineral beyond Trade.MINERAL_KEEP compressed, while that pays. nil for nothing, or while the
---storage and terminal hold under ENERGY_FLOOR energy between them.
---@param room Room
---@param factory StructureFactory
---@param rmem table
---@return string|nil
function Factory.choose(room, factory, rmem)
    if not room.storage or Factory.energyHeld(room) < Factory.ENERGY_FLOOR then
        return nil
    end
    for _, res in ipairs(DEPOSIT_ORDER) do
        local first = Factory.FIRST[res]
        if Factory.held(room, factory, res) >= screeps.COMMODITIES[first.product].components[res] then
            if canMake(room, factory, first.product) then
                return first.product
            end
            if canMake(room, factory, first.bar) then
                return first.bar
            end
        end
    end
    local mineral = room:find(screeps.FIND.MINERALS)[1]
    local own = mineral and mineral.mineralType
    local bar = own and Factory.BAR[own]
    if bar and Factory.held(room, factory, own) - Trade.MINERAL_KEEP >= screeps.COMMODITIES[bar].components[own]
        and canMake(room, factory, bar) and Factory.compressPays(rmem, own) then
        return bar
    end
    return nil
end

---Choose the factory's product (rmem.factory, which the hub stocks for) and make it once the
---factory holds its components and is not cooling down. Returns produce's code, or nil.
---@param room Room
---@param rmem table
---@return integer|nil
function Factory.run(room, rmem)
    local factory = Factory.of(room)
    if not factory then
        rmem.factory = nil
        return nil
    end
    local product = Factory.choose(room, factory, rmem)
    rmem.factory = product
    if not product or (factory.cooldown or 0) > 0 then
        return nil
    end
    for res, amount in pairs(screeps.COMMODITIES[product].components) do
        if (factory.store[res] or 0) < amount then
            return nil
        end
    end
    return factory:produce(product)
end

---A table's keys in order, so the hub's jobs come in the same order every run.
local function sortedKeys(t)
    local keys = {}
    for k in pairs(t) do
        keys[#keys + 1] = k
    end
    table.sort(keys)
    return keys
end

---The hub's next factory job, as Labs.hubJob gives them: take out what the product chosen
---(rmem.factory) does not take, to the terminal (the storage when the terminal is full); else
---bring the components the factory has under a run of, up to BATCH runs, from the terminal or
---the storage; energy from whichever of the two holds more, while they hold over ENERGY_FLOOR.
---nil for none.
---@param room Room
---@param rmem table
---@param capacity integer
---@return table|nil
function Factory.hubJob(room, rmem, capacity)
    local factory = Factory.of(room)
    local terminal, storage = room.terminal, room.storage
    if not factory or not storage then
        return nil
    end
    local recipe = rmem.factory and screeps.COMMODITIES[rmem.factory]
    local needs = (recipe and recipe.components) or {}
    for _, res in ipairs(sortedKeys(factory.store)) do
        local amount = factory.store[res]
        if amount > 0 and not needs[res] then
            local to = terminal
            if not to or not to.my or (to.store:getFreeCapacity(res) or 0) <= 0 then
                to = storage
            end
            return { from = factory, to = to, res = res, amount = math.min(capacity, amount) }
        end
    end
    for _, res in ipairs(sortedKeys(needs)) do
        local amount = needs[res]
        local have = factory.store[res] or 0
        if have < amount then
            local energy = res == screeps.RESOURCE.ENERGY
            local sources = { terminal, storage }
            if energy then
                sources = { Factory.energyFrom(room) }
            end
            for _, src in ipairs(sources) do
                local n = (src and src.store[res]) or 0
                if energy then
                    n = math.min(n, Factory.energyHeld(room) - Factory.ENERGY_FLOOR)
                end
                if n > 0 then
                    return { from = src, to = factory, res = res,
                        amount = math.min(capacity, amount * Factory.BATCH - have, n) }
                end
            end
        end
    end
    return nil
end

return Factory
