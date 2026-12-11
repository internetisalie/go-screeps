-- main.lua: the raider bot, a composition of strategy modules (docs/strategy.md).
-- The modules are in mod/; compose.lua (bots/shared) runs them.

local screeps <const> = require("screeps")
local Compose <const> = require("compose")
local Hive <const> = require("hive")
local RaiderColony <const> = require("colony")
local RaiderPlanner <const> = require("planner")
local CombatAgent <const> = require("combat")

---Wave roles count for the colony that spawned them, wherever they are; the rest for the
---room they are in.
local WAVE <const> = { brawler = true, skirmisher = true, medic = true }

local function owned(room)
    return (room.controller and room.controller.my) or (#(room:find(screeps.FIND.MY_SPAWNS) or {}) > 0)
end

return Compose.bot {
    modules = {
        require("mod.defense"),
        require("mod.economy"),
        require("mod.raid"),
        require("mod.scouting"),
    },
    defaultRole = "harvester",
    newRoom = RaiderColony.new,
    arbiter = "scoring", -- needs before wants (docs/strategy.md)
    primarySpawn = RaiderPlanner.getPrimarySpawn,
    namePrefix = "R_",
    adoptUnknown = true,
    homeOf = function(creep)
        local mem = creep.memory
        if mem and WAVE[mem.role] then return mem.homeRoom end
        return creep.room and creep.room.name
    end,
    isOwned = owned,
    everyRoom = function(room)
        screeps.Memory.scoutedRooms = screeps.Memory.scoutedRooms or {}
        if not owned(room) then CombatAgent.updateIntel(room) end
    end,
    plan = function(c) return c:plan() end,
    planPeriod = 20,
    afterTick = function(_, memory)
        local target = memory.raidTarget
        Hive.notice(memory, "raidTarget", target, target and ("Raid target: " .. target) or "Raid target cleared")
    end,
}
