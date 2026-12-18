-- Market: the merchant's edge (docs/strategy.md). Its colonies hold sell orders under every other
-- seller's (market.lua), claim rooms for minerals they do not have yet (Colony:updateExpandRoom),
-- and work deposits beside a rival's unarmed harvesters (Deposits.choose), through the facts
-- it sets: claimMinerals, contestDeposits, and reserve, the stock its orders hold, which the
-- industry module's deals leave alone.
local screeps <const> = require("screeps")
local runProcess <const> = require("process")
local Market <const> = require("market")
local Factory <const> = require("factory")

-- Ticks between order updates in a room.
local PERIOD <const> = 50

---@type StrategyModule
local M = {
    name = "market",
    provides = { "claimMinerals", "contestDeposits", "reserve" },
    roles = {},
}

function M.sense(c)
    c.facts.claimMinerals = true
    c.facts.contestDeposits = true
end

---Orders every PERIOD ticks, then the stock they hold (c.facts.reserve), which the industry
---module's deals leave alone: market runs before industry.
function M.run(c)
    local room = c.room
    if room.terminal and room.terminal.my then
        runProcess(c.memory, room.name, "market", PERIOD, false, screeps.Game, function()
            Market.run(room, c.memory, Factory.sellable(c.memory))
        end)
    end
    c.facts.reserve = Market.reserved(room, c.memory, Factory.sellable(c.memory))
end

return M
