-- main.lua: the raider bot, a composition of strategy modules (docs/strategy.md): the
-- starter's economy and defence with raid and scouting. The modules and the files they use
-- are the shared library (bots/shared); compose.lua runs them.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local Compose <const> = require("compose")
local Hive <const> = require("hive")
local Colony <const> = require("colony")
local RoomPlanner <const> = require("planner")
local CombatAgent <const> = require("combat")
local CpuBudget <const> = require("cpu_budget")
local SiteSweep <const> = require("site_sweep")
local runProcess <const> = require("process")

---Wave roles count for the colony that spawned them, wherever they are; the rest for the
---room they are in.
local WAVE <const> = { brawler = true, skirmisher = true, medic = true }

local function owned(room)
    return (room.controller and room.controller.my) or #(scanRoom(room, screeps.FIND.MY_SPAWNS)) > 0
end

return Compose.bot {
    modules = {
        require("mod.defense"),
        require("mod.economy"),
        require("mod.raid"),
        require("mod.scouting"),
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
    namePrefix = "R_",
    adoptUnknown = true,
    homeOf = function(creep)
        local mem = creep.memory
        if mem and WAVE[mem.role] then return mem.homeRoom end
        return creep.room and creep.room.name
    end,
    isOwned = owned,
    roster = function(memory, room, urgent, work)
        runProcess(memory, room, "roster", 10, urgent, screeps.Game, work)
    end,
    -- Rooms it does not own are scouted for a raid target.
    everyRoom = function(room)
        screeps.Memory.scoutedRooms = screeps.Memory.scoutedRooms or {}
        if not owned(room) then CombatAgent.updateIntel(room) end
    end,
    ---@param c Colony
    plan = function(c) return c:plan() end,
    planPeriod = 25,
    background = SiteSweep.run,
    -- The starter's bucket thresholds (bots/starter/main.lua).
    bucketSave = 200,
    bucketCritical = 50,
    afterTick = function(game, memory)
        if game.cpu and game.cpu.getUsed then
            CpuBudget.record(memory, game.cpu.getUsed())
        end
        local target = memory.raidTarget
        Hive.notice(memory, "raidTarget", target, target and ("Raid target: " .. target) or "Raid target cleared")
    end,
}
