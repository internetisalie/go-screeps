-- trade.lua: a colony's terminal stock and market trading.
-- The hub creep (hub.lua) keeps the terminal's energy near TERMINAL_ENERGY and moves minerals into
-- it from the storage. Trade.run sells the room's mineral beyond MINERAL_KEEP to the best buy
-- order (unless the factory compresses it), then the factory's products beyond what it keeps of
-- each, and buys base minerals the colony holds less than BASE_STOCK of, at most one deal per
-- terminal cooldown. A deal spends only the terminal's energy above ENERGY_FLOOR, so the hub
-- always has time to refill it before the next one.

local screeps <const> = require("screeps")

local Trade = {}

-- Energy the hub keeps in the terminal, and the band around it it leaves alone.
Trade.TERMINAL_ENERGY = 20000
Trade.ENERGY_BAND = 5000
-- Terminal energy no deal spends.
Trade.ENERGY_FLOOR = 5000
-- Storage energy below which the hub stops feeding the terminal.
Trade.STORAGE_FLOOR = 20000
-- Non-energy resources the hub moves into the terminal, in total.
Trade.TERMINAL_MINERALS = 60000
-- The room's own mineral kept back from sale, and each other base mineral bought up to.
Trade.MINERAL_KEEP = 3000
Trade.BASE_STOCK = 1000
-- Credits no purchase spends.
Trade.CREDIT_RESERVE = 2000
-- Smallest deal worth a terminal cooldown: DEAL_MIN units, or fewer paying DEAL_CREDITS.
Trade.DEAL_MIN = 100
Trade.DEAL_CREDITS = 1000
-- Credits an energy unit is worth when weighing an order's transfer cost against its price.
Trade.ENERGY_VALUE = 0.05

local BASE_MINERALS <const> = { "H", "O", "U", "L", "K", "Z", "X" }

---Energy a terminal pays to send amount over distance rooms (TERMINAL_SEND_COST curve).
---@param amount integer
---@param distance integer
---@return integer
local function sendCost(amount, distance)
    return math.ceil(amount * (1 - math.exp(-distance / 30)))
end

---The largest amount whose send cost over distance fits budget.
---@param budget integer
---@param distance integer
---@return integer
function Trade.affordable(budget, distance)
    local rate = 1 - math.exp(-distance / 30)
    if rate <= 0 then
        return math.maxinteger
    end
    -- amount × rate ≤ budget, and budget is whole, so the rounded-up cost fits too.
    return math.floor(budget / rate)
end

---The order to deal with for up to want of a resource from room: the best price net of the
---energy each unit costs to move, and the amount to deal, within budget energy and, when
---buying, credits; a deal of DEAL_MIN units or of DEAL_CREDITS.
---@param orders MarketOrder[]
---@param room string
---@param want integer
---@param budget integer
---@param buying boolean
---@param credits number
---@return MarketOrder|nil, integer
function Trade.pick(orders, room, want, budget, buying, credits)
    local best, bestAmount, bestValue = nil, 0, nil
    local map = screeps.Game.map
    for _, o in ipairs(orders) do
        local distance = map.getRoomLinearDistance(room, o.roomName) --[[@as integer]]
        local amount = math.min(want, o.amount, Trade.affordable(budget, distance))
        if buying then
            amount = math.min(amount, math.floor(credits / o.price))
        end
        if amount >= Trade.DEAL_MIN or amount * o.price >= Trade.DEAL_CREDITS then
            local perUnit = sendCost(amount, distance) / amount * Trade.ENERGY_VALUE
            local value = buying and -(o.price + perUnit) or (o.price - perUnit)
            if not bestValue or value > bestValue then
                best, bestAmount, bestValue = o, amount, value
            end
        end
    end
    return best, bestAmount
end

---Sell up to amount of res from room to the best buy order, within budget energy. Returns the
---deal's code, or nil for no order worth it. Under DEAL_MIN units the market is asked only about a
---levelled commodity, which a factory makes a few at a time and which may pay DEAL_CREDITS.
local function sell(market, room, res, amount, budget)
    local recipe = screeps.COMMODITIES and screeps.COMMODITIES[res]
    if amount <= 0 or amount < Trade.DEAL_MIN and not (recipe and (recipe.level or 0) > 0) then
        return nil
    end
    local orders = market.getAllOrders({ type = screeps.ORDER.BUY, resourceType = res })
    local o, n = Trade.pick(orders, room.name, amount, budget, false, 0)
    if o then
        return market.deal(o.id, n, room.name)
    end
    return nil
end

---Make at most one deal through room's terminal: sell the room's mineral surplus unless
---opts.holdOwn (the factory compresses it), else a product in opts.sell (resource to the amount
---kept back) beyond what is kept, else buy the first base mineral the colony is short of,
---opts.first (Factory.awaited) before the rest.
---opts.reserve (resource to amount) is stock the room's own sell orders hold, which no deal sells.
---Returns the deal's code, or nil for none.
---@param room Room
---@param opts? { holdOwn?: boolean, first?: string, sell?: table<string, integer>, reserve?: table<string, integer> }
---@return integer|nil
function Trade.run(room, opts)
    opts = opts or {}
    local terminal, storage = room.terminal, room.storage
    local market = screeps.Game.market
    if not terminal or not terminal.my or terminal.cooldown > 0 or not market then
        return nil
    end
    local budget = terminal.store[screeps.RESOURCE.ENERGY] - Trade.ENERGY_FLOOR
    if budget <= 0 then
        return nil
    end
    local reserve = opts.reserve or {}
    local minerals = room:find(screeps.FIND.MINERALS)
    local own = minerals[1] and minerals[1].mineralType
    local ORDER = screeps.ORDER
    if own and not opts.holdOwn then
        local code = sell(market, room, own, terminal.store[own] - Trade.MINERAL_KEEP - (reserve[own] or 0), budget)
        if code then
            return code
        end
    end
    local products = {}
    for res in pairs(opts.sell or {}) do
        products[#products + 1] = res
    end
    table.sort(products)
    for _, res in ipairs(products) do
        local code = sell(market, room, res, (terminal.store[res] or 0) - opts.sell[res] - (reserve[res] or 0), budget)
        if code then
            return code
        end
    end
    local credits = market.credits - Trade.CREDIT_RESERVE
    local buy = { opts.first }
    for _, res in ipairs(BASE_MINERALS) do
        if res ~= opts.first then
            buy[#buy + 1] = res
        end
    end
    for _, res in ipairs(buy) do
        local have = terminal.store[res] + (storage and storage.store[res] or 0)
        if res ~= own and have < Trade.BASE_STOCK and credits > 0 then
            local orders = market.getAllOrders({ type = ORDER.SELL, resourceType = res })
            local o, amount = Trade.pick(orders, room.name, Trade.BASE_STOCK - have, budget, true, credits)
            if o then
                return market.deal(o.id, amount, room.name)
            end
        end
    end
    return nil
end

---The hub's next move between storage and terminal: the resource, whether it goes from the
---storage to the terminal, and how much; nil when both are where they should be.
---@param storage StructureStorage
---@param terminal StructureTerminal
---@param capacity integer
---@return string|nil, boolean, integer
function Trade.hubJob(storage, terminal, capacity)
    local E = screeps.RESOURCE.ENERGY
    local tEnergy, sEnergy = terminal.store[E], storage.store[E]
    if tEnergy < Trade.TERMINAL_ENERGY - Trade.ENERGY_BAND and sEnergy > Trade.STORAGE_FLOOR then
        return E, true, math.min(capacity, Trade.TERMINAL_ENERGY - tEnergy, sEnergy - Trade.STORAGE_FLOOR)
    end
    if tEnergy > Trade.TERMINAL_ENERGY + Trade.ENERGY_BAND then
        return E, false, math.min(capacity, tEnergy - Trade.TERMINAL_ENERGY)
    end
    local room = terminal.store:getCapacity() - terminal.store:getUsedCapacity()
    local held = terminal.store:getUsedCapacity() - tEnergy
    local space = math.min(room, Trade.TERMINAL_MINERALS - held)
    if space > 0 then
        local best, most = nil, 0
        for res, amount in pairs(storage.store) do
            if res ~= E and amount > most then
                best, most = res, amount
            end
        end
        if best then
            return best, true, math.min(capacity, most, space)
        end
    end
    return nil, false, 0
end

return Trade
