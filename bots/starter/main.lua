-- main.lua: the starter bot, a composition of strategy modules (docs/strategy.md).
-- The modules are in mod/; compose.lua (bots/shared) runs them.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local Compose <const> = require("compose")
local Colony <const> = require("colony")
local RoomPlanner <const> = require("planner")
local CreepAgent <const> = require("roles")
local CpuBudget <const> = require("cpu_budget")
local SiteSweep <const> = require("site_sweep")
local runProcess <const> = require("process")
local Deposits <const> = require("deposits")
local PowerBanks <const> = require("powerbanks")

return Compose.bot {
    modules = {
        require("mod.defense"),
        require("mod.economy"),
        require("mod.scouting"),
        require("mod.remotes"),
        require("mod.expansion"),
        require("mod.industry"),
        require("mod.deposits"),
        require("mod.powerbanks"),
        require("mod.assault"),
    },
    defaultRole = "harvester",
    newRoom = Colony.new,
    arbiter = "scoring", -- needs before wants (docs/strategy.md)
    primarySpawn = RoomPlanner.getPrimarySpawn,
    -- Every spawn in the room, the primary first.
    spawns = function(room)
        local primary, out = RoomPlanner.getPrimarySpawn(room), {}
        if primary then out[1] = primary end
        for _, s in ipairs(scanRoom(room, screeps.FIND.MY_SPAWNS)) do
            if s ~= primary then out[#out + 1] = s end
        end
        return out
    end,
    isOwned = function(room)
        return (room.controller and room.controller.my) or #(scanRoom(room, screeps.FIND.MY_SPAWNS)) > 0
    end,
    -- Goals are reviewed and the roster refreshed every 10 ticks, or at once when the room's level,
    -- capacity or threat changes.
    roster = function(memory, room, urgent, work)
        runProcess(memory, room, "roster", 10, urgent, screeps.Game, work)
    end,
    everyRoom = function(room)
        CreepAgent.recordRoomIntel(room)
        Deposits.record(room)
        PowerBanks.record(room)
    end,
    ---@param c Colony
    plan = function(c) return c:plan() end,
    planPeriod = 25,
    background = SiteSweep.run,
    -- Screeps' bucket idiom. A full bucket pays for turns above Game.cpu.limit;
    -- as it drains, work that can wait is shed so turns fall back under the limit
    -- before the engine starts interrupting them. The engine's bucket holds at
    -- most 1,000 (Screeps' 10,000 scaled to its 2-CPU limit), so these are a
    -- tenth of the usual Screeps thresholds.
    bucketSave = 200,
    bucketCritical = 50,
    afterTick = function(game, memory)
        if game.cpu and game.cpu.getUsed then
            CpuBudget.record(memory, game.cpu.getUsed())
        end
    end,
}
