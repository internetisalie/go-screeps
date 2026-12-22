-- market.lua: a colony's own sell orders, priced under every other seller's.
-- For each resource it offers (its own mineral beyond Trade.MINERAL_KEEP, the factory's products
-- beyond what it keeps), a colony holds one sell order of up to ORDER_SIZE in its room, priced a
-- step (UNDERCUT, at least 0.001) under the cheapest other sell order of that resource. It never
-- asks less than the best buy order pays: there a deal (trade.lua) does better, and the order is
-- cancelled. With no other seller there is no price to undercut, and no order. Trade.run leaves
-- the stock an open order holds (Market.reserved) alone.

local screeps <const> = require("screeps")
local Trade <const> = require("trade")

local Market = {}

-- The most an order offers, and the least worth an order.
Market.ORDER_SIZE = 2000
Market.ORDER_MIN = 100
-- How far under the cheapest other seller an order asks, as a fraction of that price.
Market.UNDERCUT = 0.01
-- Credits no order's fee spends: under Trade.CREDIT_RESERVE, so the credits deals leave are
-- there for fees.
Market.CREDIT_RESERVE = 1000

---Our open sell orders in room, by resource.
---@param room string
---@return table<string, MarketOrder>
local function ownOrders(room)
    local out = {}
    for _, o in pairs(screeps.Game.market.orders or {}) do
        if o.type == screeps.ORDER.SELL and o.roomName == room and (o.remainingAmount or 0) > 0 then
            out[o.resourceType] = o
        end
    end
    return out
end

---Stock held for room's sell orders, by resource, which no deal sells: of each resource it
---offers, up to ORDER_SIZE, unless the last Market.run found no price worth asking for it
---(rmem.marketUnpriced); at least what an open order still offers. Held before the first run
---too, so the stock waits for an order rather than going to the first deal.
---@param room Room
---@param rmem table the room's memory
---@param sell? table<string, integer>
---@return table<string, integer>
function Market.reserved(room, rmem, sell)
    local out, unpriced = {}, rmem.marketUnpriced or {}
    if not room.terminal or not room.terminal.my then
        return out
    end
    for res, offer in pairs(Market.offers(room, sell)) do
        if offer > 0 and not unpriced[res] then
            out[res] = math.min(Market.ORDER_SIZE, offer)
        end
    end
    if not screeps.Game.market then
        return out
    end
    for res, o in pairs(ownOrders(room.name)) do
        out[res] = math.max(out[res] or 0, o.remainingAmount)
    end
    return out
end

---The price to ask for res: a step under the cheapest sell order that is not ours, if that is
---above the best buy order; nil when there is none or it is not.
---@param res string
---@return number|nil
function Market.price(res)
    local market = screeps.Game.market
    local mine = market.orders or {}
    local ask, bid = nil, 0
    for _, o in ipairs(market.getAllOrders({ type = screeps.ORDER.SELL, resourceType = res })) do
        if not mine[o.id] and (not ask or o.price < ask) then
            ask = o.price
        end
    end
    for _, o in ipairs(market.getAllOrders({ type = screeps.ORDER.BUY, resourceType = res })) do
        bid = math.max(bid, o.price)
    end
    if not ask then
        return nil
    end
    local price = math.floor((ask - math.max(0.001, ask * Market.UNDERCUT)) * 1000 + 0.5) / 1000
    if price <= bid then
        return nil
    end
    return price
end

---What room offers of each resource: its mineral beyond MINERAL_KEEP and each product in sell
---beyond what is kept of it, as its terminal holds them.
---@param room Room
---@param sell? table<string, integer>
---@return table<string, integer>
function Market.offers(room, sell)
    local store, out = room.terminal.store, {}
    local mineral = room:find(screeps.FIND.MINERALS)[1]
    if mineral then
        out[mineral.mineralType] = (store[mineral.mineralType] or 0) - Trade.MINERAL_KEEP
    end
    for res, keep in pairs(sell or {}) do
        out[res] = (store[res] or 0) - keep
    end
    return out
end

---Keep one order per offered resource at its price: make it (once its fee leaves
---CREDIT_RESERVE), reprice it, or cancel it when there is no price under the other sellers worth
---asking or too little to offer. A sold-out order gives way to a new one. At most one market
---call a resource. Returns the number of calls made.
---Records in rmem.marketUnpriced the resources it found no price for, or could not pay an
---order's fee for.
---@param room Room
---@param rmem table the room's memory
---@param sell? table<string, integer> products to the amount kept back, as Trade.run takes them
---@return integer
function Market.run(room, rmem, sell)
    local market, terminal = screeps.Game.market, room.terminal
    rmem.marketUnpriced = nil
    if not market or not terminal or not terminal.my then
        return 0
    end
    local orders, calls, unpriced = ownOrders(room.name), 0, {}
    local offers = Market.offers(room, sell)
    local names = {}
    for res in pairs(offers) do
        names[#names + 1] = res
    end
    for res in pairs(orders) do
        if not offers[res] then
            names[#names + 1] = res
        end
    end
    table.sort(names)
    for _, res in ipairs(names) do
        local o, offer = orders[res], offers[res] or 0
        local price = offer >= Market.ORDER_MIN and Market.price(res) or nil
        local amount = math.min(Market.ORDER_SIZE, offer)
        if not price then
            unpriced[res] = true
            if o then
                market.cancelOrder(o.id)
                calls = calls + 1
            end
        elseif not o then
            local fee = price * amount * 0.05
            if market.credits - fee >= Market.CREDIT_RESERVE then
                market.createOrder({ type = screeps.ORDER.SELL, resourceType = res, price = price,
                    totalAmount = amount, roomName = room.name })
                calls = calls + 1
            else
                unpriced[res] = true -- no fee to pay: deals may sell it meanwhile
            end
        elseif math.abs(o.price - price) >= 0.0005 then
            market.changeOrderPrice(o.id, price)
            calls = calls + 1
        end
    end
    rmem.marketUnpriced = next(unpriced) and unpriced or nil
    return calls
end

return Market
