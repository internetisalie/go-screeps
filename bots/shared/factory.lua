-- factory.lua: a colony's factory (RCL 7). It plans a commodity chain: of the commodities of the
-- factory's level and the deposit resources' first commodities, the one the market pays most for
-- over its components that the colony can make from what it holds, and makes the first piece of
-- it the colony lacks, down to bars from their minerals. With nothing to plan it compresses the
-- room's own mineral beyond Trade.MINERAL_KEEP into its bar while the market pays more for the
-- bar. The hub creep (hub.lua) stocks the factory for the product chosen and takes everything else
-- out to the terminal, from which trade.lua sells the products.

local screeps <const> = require("screeps")
local Trade <const> = require("trade")
local hubLoad <const> = require("hub_load")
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

-- What trade sells out of the terminal, and how much of each it keeps: the first commodities and
-- every levelled one, and the bars beyond BAR_KEEP.
Factory.PRODUCTS = {}
for _, f in pairs(Factory.FIRST) do
    Factory.PRODUCTS[f.product] = 0
end
for product, recipe in pairs(screeps.COMMODITIES or {}) do
    if (recipe.level or 0) > 0 then
        Factory.PRODUCTS[product] = 0
    end
end
for _, bar in pairs(Factory.BAR) do
    Factory.PRODUCTS[bar] = Factory.BAR_KEEP
end
-- How deep a chain the planner follows: device, the deepest, is five levels over its bars.
local MAX_DEPTH <const> = 8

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

---How much of res the colony holds in its storage, terminal and factory and on its hub (hub_load.lua).
---@param room Room
---@param factory StructureFactory
---@param res string
---@return integer
function Factory.held(room, factory, res)
    local n = (factory.store[res] or 0) + (hubLoad(room)[res] or 0)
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

---A table's keys in order, so plans and the hub's jobs come out the same every run.
local function sortedKeys(t)
    local keys = {}
    for k in pairs(t) do
        keys[#keys + 1] = k
    end
    table.sort(keys)
    return keys
end

---Whether a chain at level may run product's recipe: one of no level or of that level, and not one
---turning a bar back into its mineral or a battery into energy.
---@param product string
---@param level integer
---@return boolean
function Factory.makes(product, level)
    local recipe = screeps.COMMODITIES[product]
    if not recipe or Factory.BAR[product] or product == screeps.RESOURCE.ENERGY then
        return false
    end
    local l = recipe.level or 0
    return l == 0 or l == level
end

---Whether the colony can make n of res at level from what it holds, taking what it uses from
---pool (resource to amount, filled from have(res) as it is first asked for) and leaving there
---what a run makes beyond n.
local function obtain(pool, have, res, n, level, depth)
    if pool[res] == nil then
        pool[res] = have(res)
    end
    local held = pool[res]
    if held >= n then
        pool[res] = held - n
        return true
    end
    if depth > MAX_DEPTH or not Factory.makes(res, level) then
        return false
    end
    local recipe = screeps.COMMODITIES[res]
    local runs = math.ceil((n - held) / recipe.amount)
    pool[res] = 0
    for _, c in ipairs(sortedKeys(recipe.components)) do
        if not obtain(pool, have, c, recipe.components[c] * runs, level, depth + 1) then
            return false
        end
    end
    pool[res] = pool[res] + runs * recipe.amount - (n - held)
    return true
end

---Whether the colony can make a run of product at the factory's level from what it holds, energy
---over ENERGY_FLOOR included, and what it holds of product itself not: a target with unsold stock
---and no components left would else hold the factory up for good.
---@param room Room
---@param factory StructureFactory
---@param product string
---@return boolean
function Factory.feasible(room, factory, product)
    local recipe = screeps.COMMODITIES[product]
    local level = Factory.levelOf(factory)
    local function have(res)
        if res == screeps.RESOURCE.ENERGY then
            return Factory.energyHeld(room) - Factory.ENERGY_FLOOR + (factory.store[res] or 0)
        end
        return Factory.held(room, factory, res)
    end
    return obtain({ [product] = 0 }, have, product, recipe.amount, level, 0)
end

---The mineral a deposit resource the colony holds waits for: it has a run's worth of the resource,
---but neither the bars of its first commodity's run nor the mineral for a run of them. The labs use
---up the minerals trade buys before it, so in a poor colony its turn would never come. nil for none.
---@param room Room
---@return string|nil
function Factory.awaited(room)
    local factory = Factory.of(room)
    if not factory then
        return nil
    end
    for _, res in ipairs(DEPOSIT_ORDER) do
        local first = Factory.FIRST[res]
        local needs = screeps.COMMODITIES[first.product].components
        if Factory.held(room, factory, res) >= needs[res] and Factory.held(room, factory, first.bar) < needs[first.bar] then
            for mineral, n in pairs(screeps.COMMODITIES[first.bar].components) do
                if mineral ~= screeps.RESOURCE.ENERGY and Factory.held(room, factory, mineral) < n then
                    return mineral
                end
            end
        end
    end
    return nil
end

---What a run of product is worth on the market over its components, energy at Trade.ENERGY_VALUE.
---@param product string
---@return number
function Factory.profit(product)
    local recipe = screeps.COMMODITIES[product]
    local worth = bestBuy(product) * recipe.amount
    for c, n in pairs(recipe.components) do
        worth = worth - n * (c == screeps.RESOURCE.ENERGY and Trade.ENERGY_VALUE or bestBuy(c))
    end
    return worth
end

---Whether a power creep of the colony knows OPERATE_FACTORY at level, or the factory is operated
---at it now: what a levelled recipe needs.
---@param room Room
---@param factory StructureFactory
---@param level integer
---@return boolean
function Factory.canOperate(room, factory, level)
    if Factory.operatedFor(factory) > 0 and factory.level == level then
        return true
    end
    local homes = (screeps.Memory and screeps.Memory.powerCreeps) or {}
    for name, pc in pairs(screeps.Game.powerCreeps or {}) do
        local pw = pc.powers and pc.powers[screeps.PWR.OPERATE_FACTORY]
        if pw and pw.level == level and homes[name] and homes[name].room == room.name then
            return true
        end
    end
    return false
end

---The commodity the colony's chain makes, kept in rmem.chain and planned again every PRICE_TICKS,
---once the colony can no longer make it or gains or loses the means to operate the factory, and
---every run while it has none: of the deposit resources' first commodities, and the
---commodities of the factory's level while the colony can operate it, the one with the most profit
---a run (the higher level, then the name, on a tie) that the colony can make from what it holds.
---nil for none.
---@param room Room
---@param factory StructureFactory
---@param rmem table
---@return string|nil
function Factory.target(room, factory, rmem)
    local now = screeps.Game.time or 0
    local level = Factory.levelOf(factory)
    local operable = Factory.canOperate(room, factory, level)
    local chain = rmem.chain
    if chain and chain.target and now - chain.at < Factory.PRICE_TICKS and chain.operable == operable
        and Factory.feasible(room, factory, chain.target) then
        return chain.target
    end
    local candidates = {}
    for _, res in ipairs(DEPOSIT_ORDER) do
        candidates[#candidates + 1] = Factory.FIRST[res].product
    end
    if operable then
        for _, product in ipairs(sortedKeys(screeps.COMMODITIES)) do
            if screeps.COMMODITIES[product].level == level then
                candidates[#candidates + 1] = product
            end
        end
    end
    local best, bestProfit, bestLevel
    local market = screeps.Game.market
    for _, product in ipairs(candidates) do
        if Factory.feasible(room, factory, product) then
            local profit = market and Factory.profit(product) or 0
            local l = screeps.COMMODITIES[product].level or 0
            if not best or profit > bestProfit or (profit == bestProfit and l > bestLevel) then
                best, bestProfit, bestLevel = product, profit, l
            end
        end
    end
    rmem.chain = { target = best, at = now, operable = operable }
    return best
end

---What trade may sell (Factory.PRODUCTS, resource to the amount kept back), less every product and
---bar in the recipes below the chain's target (rmem.chain), which the colony keeps all of.
---@param rmem table
---@return table<string, integer>
function Factory.sellable(rmem)
    local target = rmem.chain and rmem.chain.target
    if not target then
        return Factory.PRODUCTS
    end
    local sell = {}
    for res, keep in pairs(Factory.PRODUCTS) do
        sell[res] = keep
    end
    local function hold(product, depth)
        local recipe = screeps.COMMODITIES[product]
        if depth > MAX_DEPTH or not recipe then
            return
        end
        for c in pairs(recipe.components) do
            if sell[c] then
                sell[c] = nil
                hold(c, depth + 1)
            end
        end
    end
    hold(target, 0)
    return sell
end

---The first piece of product's chain to make: product itself once the colony holds a run's
---components, else the first component short of a run that its level may make, in name order.
local function nextStep(room, factory, product, level, depth)
    if canMake(room, factory, product) then
        return product
    end
    if depth > MAX_DEPTH then
        return nil
    end
    local components = screeps.COMMODITIES[product].components
    for _, c in ipairs(sortedKeys(components)) do
        if Factory.held(room, factory, c) < components[c] and Factory.makes(c, level) then
            local step = nextStep(room, factory, c, level, depth + 1)
            if step then
                return step
            end
        end
    end
    return nil
end

---What the factory should make next: the next step of the chain's target (Factory.target); else
---its own mineral beyond Trade.MINERAL_KEEP compressed, while that pays. nil for nothing, or while
---the storage and terminal hold under ENERGY_FLOOR energy between them.
---@param room Room
---@param factory StructureFactory
---@param rmem table
---@return string|nil
function Factory.choose(room, factory, rmem)
    if not room.storage or Factory.energyHeld(room) < Factory.ENERGY_FLOOR then
        return nil
    end
    local target = Factory.target(room, factory, rmem)
    local step = target and nextStep(room, factory, target, Factory.levelOf(factory), 0)
    if step then
        return step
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
    if (screeps.COMMODITIES[product].level or 0) > 0 and Factory.operatedFor(factory) == 0 then
        return nil -- the operator operates it once the components are in hand
    end
    for res, amount in pairs(screeps.COMMODITIES[product].components) do
        if (factory.store[res] or 0) < amount then
            return nil
        end
    end
    return factory:produce(product)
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
            local to = terminal ---@type StructureTerminal|StructureStorage|nil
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
