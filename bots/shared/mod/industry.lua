-- Industry: the hub creep, minerals, labs and boosts, the factory, power, and trade.
local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local structuresOf <const> = require("structures")
local runProcess <const> = require("process")
local Colony <const> = require("colony")
local CreepAgent <const> = require("roles")
local Hub <const> = require("hub")
local Labs <const> = require("labs")
local Trade <const> = require("trade")
local Factory <const> = require("factory")
local Power <const> = require("power")
local Compose <const> = require("compose")

-- Loss for the arbiter of a room without its hub: the terminal, labs and factory stand idle.
-- A need, not a want: a want worth a flat value loses to every upgrader a full room wants, and
-- waits for an idle spawn that a busy colony may never have.
local HUB_LOSS <const> = 5

---@type StrategyModule
local M = {
    name = "industry",
    needs = { "threatLevel" },
    roles = {
        hub = { priority = 200, minCost = 150, prespawn = 30, body = Hub.body, run = CreepAgent.runner("hub") },
        -- Ahead of remotes and expansion: one creep, and the only source of what the terminal sells.
        mineralHarvester = { priority = 201, minCost = 400, deferrable = true, body = Colony.buildWorkerBody,
            run = CreepAgent.runner("mineralHarvester") },
    },
}

---A mineral harvester at RCL 6+ with an extractor, a storage and mineral to mine; a hub creep
---once the storage and terminal stand.
function M.wants(c, energyCap)
    local room, want = c.room, {}
    if c.rcl >= 6 and energyCap >= 800 and c.facts.threatLevel == 0 then
        local hasExtractor = #structuresOf(room, screeps.STRUCTURE.EXTRACTOR) > 0
        local hasStorage = #structuresOf(room, screeps.STRUCTURE.STORAGE) > 0
        if hasExtractor and hasStorage then
            local minerals = scanRoom(room, screeps.FIND.MINERALS) ---@type Mineral[]
            if minerals[1] and (minerals[1].mineralAmount or 0) > 0 then
                want.mineralHarvester = 1
            end
        end
    end
    if room.storage and room.terminal and room.terminal.my then
        want.hub = 1
    end
    return want
end

function M.requests(c)
    local out = Compose.add({}, Compose.short(c, "hub"), function() return Compose.need("hub", HUB_LOSS, "no hub") end)
    local work = function(body) return Compose.parts(body, screeps.PART.WORK) end
    return Compose.add(out, Compose.short(c, "mineralHarvester"), function() return Compose.want("mineralHarvester", work, "mining minerals", { travel = 20 }) end)
end

---A boost for any creep spawned while the labs hold one for its role.
function M.decorate(c, role, body, memory)
    memory.boost = Labs.pickBoost(c.room, role, body)
end

---Reactions at RCL 6+ (labs.lua); the factory at RCL 7+ (factory.lua); power processing and an
---operator at RCL 8 (power.lua); market deals every few ticks (trade.lua), holding the room's
---mineral back while the factory compresses it.
function M.run(c)
    local room = c.room
    local level = room.controller and room.controller.level or 0
    if level >= 6 then
        Labs.run(room, c.memory)
    end
    if level >= 7 then
        Factory.run(room, c.memory)
    end
    if level >= 8 then
        Power.run(room)
        Power.operate(room)
    end
    if room.terminal and room.terminal.my then
        runProcess(c.memory, room.name, "trade", 5, false, screeps.Game, function()
            local compress = c.memory.compress
            Trade.run(room, { holdOwn = level >= 7 and compress ~= nil and compress.pays, sell = Factory.sellable(c.memory),
                reserve = c.facts.reserve, first = level >= 7 and Factory.awaited(room) or nil })
        end)
    end
end

return M
