-- mix.lua: a composition from a list of module names, for sim-bench's -home-bot and -rival-bot
-- and anything else that picks modules by name (docs/strategy.md, Comparing compositions).
-- The settings are the starter's; the raider's own settings come with its raid module.
--
--     return require("mix") { "economy", "defense", "raid" }

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local Compose <const> = require("compose")
local Hive <const> = require("hive")
local Colony <const> = require("colony")
local RoomPlanner <const> = require("planner")
local CreepAgent <const> = require("roles")
local CombatAgent <const> = require("combat")
local CpuBudget <const> = require("cpu_budget")
local SiteSweep <const> = require("site_sweep")
local runProcess <const> = require("process")
local Deposits <const> = require("deposits")
local PowerBanks <const> = require("powerbanks")

---Wave roles count for the colony that spawned them, wherever they are (bots/raider/main.lua).
local WAVE <const> = { brawler = true, skirmisher = true, medic = true }

local function owned(room)
    return (room.controller and room.controller.my) or #(scanRoom(room, screeps.FIND.MY_SPAWNS)) > 0
end

---@param names string[] module names, each a file in mod/
return function(names)
    local modules, has = {}, {}
    for _, n in ipairs(names) do
        if has[n] then error("module " .. n .. " listed twice") end
        has[n] = true
        modules[#modules + 1] = require("mod." .. n)
    end
    local raids = has.raid or has.scouting
    return Compose.bot {
        modules = modules,
        -- A mix without the economy has no worker role for a creep without one.
        defaultRole = has.economy and "harvester" or nil,
        newRoom = Colony.new,
        arbiter = "scoring",
        primarySpawn = RoomPlanner.getPrimarySpawn,
        spawns = function(room)
            local primary, out = RoomPlanner.getPrimarySpawn(room), {}
            if primary then out[1] = primary end
            for _, s in ipairs(scanRoom(room, screeps.FIND.MY_SPAWNS)) do
                if s ~= primary then out[#out + 1] = s end
            end
            return out
        end,
        -- Creeps of roles no module in the mix owns, from a save another composition made,
        -- are taken on again by their bodies.
        adoptUnknown = true,
        homeOf = has.raid and function(creep)
            local mem = creep.memory
            if mem and WAVE[mem.role] then return mem.homeRoom end
            return creep.room and creep.room.name
        end or nil,
        isOwned = owned,
        roster = function(memory, room, urgent, work)
            runProcess(memory, room, "roster", 10, urgent, screeps.Game, work)
        end,
        everyRoom = function(room)
            CreepAgent.recordRoomIntel(room)
            if has.deposits then Deposits.record(room) end
            if has.powerbanks then PowerBanks.record(room) end
            if raids then
                screeps.Memory.scoutedRooms = screeps.Memory.scoutedRooms or {}
                if not owned(room) then CombatAgent.updateIntel(room) end
            end
        end,
        ---@param c Colony
        plan = function(c) return c:plan() end,
        planPeriod = 25,
        background = SiteSweep.run,
        bucketSave = 200,
        bucketCritical = 50,
        afterTick = function(game, memory)
            if game.cpu and game.cpu.getUsed then
                CpuBudget.record(memory, game.cpu.getUsed())
            end
            if has.raid then
                local target = memory.raidTarget
                Hive.notice(memory, "raidTarget", target, target and ("Raid target: " .. target) or "Raid target cleared")
            end
        end,
    }
end
