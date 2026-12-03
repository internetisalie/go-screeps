-- main.lua: Object-oriented Screeps autonomous colony AI entry point.
-- Modules: colony.lua, defense.lua, planner.lua, roles.lua.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")

local Colony <const> = require("colony")
local Hive <const> = require("hive")
local CreepAgent <const> = require("roles")
local CpuBudget <const> = require("cpu_budget")
local SiteSweep <const> = require("site_sweep")

-- Screeps' bucket idiom. A full bucket pays for turns above Game.cpu.limit;
-- as it drains, work that can wait is shed so turns fall back under the limit
-- before the engine starts interrupting them:
--   * below BUCKET_SAVE, background room planning does not run;
--   * below BUCKET_CRITICAL, creeps whose work can wait also skip their turn.
-- The engine's bucket holds at most 1,000 (Screeps' 10,000 scaled to its
-- 2-CPU limit), so these are a tenth of the usual Screeps thresholds.
local BUCKET_SAVE <const> = 200
local BUCKET_CRITICAL <const> = 50
local DEFERRABLE_ROLES <const> = {
    scout = true,
    claimer = true,
    pioneer = true,
    reserver = true,
    remoteBuilder = true,
    mineralHarvester = true,
}

---@class Hivemind
---@field game Game
---@field memory Memory
local Hivemind = {}
Hivemind.__index = Hivemind

---Construct a Hivemind tick coordinator bound to Game and Memory.
---@param game Game
---@param memory Memory
---@return Hivemind
function Hivemind.new(game, memory)
    return setmetatable({
        game = game,
        memory = memory,
    }, Hivemind)
end

---Remove stale Memory.creeps entries and initialize top-level Memory tables.
function Hivemind:cleanupMemory()
    local memory = self.memory
    if not memory.creeps then
        memory.creeps = {}
    else
        for name, _ in pairs(memory.creeps) do
            if not self.game.creeps[name] then
                memory.creeps[name] = nil
            end
        end
    end
    if not memory.rooms then
        memory.rooms = {}
    end
    if not memory.roomIntel then
        memory.roomIntel = {}
    end
end

---Adopt any owned creep missing creep.memory.role (e.g. migrated from another bot).
function Hivemind:adoptUnassignedCreeps()
    if not self.game.creeps then
        return
    end
    for _, creep in pairs(self.game.creeps) do
        if creep.memory and creep.memory.role == nil then
            local attack, ranged, heal, work, carry, move = 0, 0, 0, 0, 0, 0
            if creep.body then
                for _, part in ipairs(creep.body) do
                    local ptype = (type(part) == "table" and part.type) or part
                    if ptype == screeps.PART.ATTACK then
                        attack = attack + 1
                    elseif ptype == screeps.PART.RANGED_ATTACK then
                        ranged = ranged + 1
                    elseif ptype == screeps.PART.HEAL then
                        heal = heal + 1
                    elseif ptype == screeps.PART.WORK then
                        work = work + 1
                    elseif ptype == screeps.PART.CARRY then
                        carry = carry + 1
                    elseif ptype == screeps.PART.MOVE then
                        move = move + 1
                    end
                end
            end

            local role = "harvester"
            if heal > 0 then
                role = "healer"
            elseif attack > 0 or ranged > 0 then
                role = "defender"
            elseif work == 0 and carry > 0 then
                role = "hauler"
            elseif work >= 3 and move <= 2 then
                role = "miner"
            elseif creep.name and string.sub(creep.name, 1, 2) == "B_" then
                role = "builder"
            end

            creep.memory.role = role
            if creep.memory.room == nil and creep.room then
                creep.memory.room = creep.room.name
            end
            if creep.memory.working == nil then
                creep.memory.working = false
            end
        end
    end
end

---Execute one full tick across all owned colonies and creeps.
function Hivemind:run()
    self:cleanupMemory()
    self:adoptUnassignedCreeps()

    local colonies={}
    if self.game.rooms then
        for _, room in pairs(self.game.rooms) do
            CreepAgent.recordRoomIntel(room)
            local isMyRoom = (room.controller and room.controller.my)
                or (#(scanRoom(room, screeps.FIND.MY_SPAWNS)) > 0)
            if isMyRoom then
                local colony=Colony.new(room)
                colony:run()
                colonies[#colonies+1]=colony
            end
        end
    end

    local bucket = (self.game.cpu and self.game.cpu.bucket) or math.huge
    if self.game.creeps then
        local critical = bucket < BUCKET_CRITICAL
        for _, creep in pairs(self.game.creeps) do
            if not (critical and creep.memory and DEFERRABLE_ROLES[creep.memory.role]) then
                CreepAgent.run(creep)
            end
        end
    end
    if bucket >= BUCKET_SAVE then
        Hive.maintain(self.memory,self.game,colonies,Colony.plan,25)
        SiteSweep.run(self.memory, self.game)
    end
    if self.game.cpu then
        local state = (bucket < BUCKET_CRITICAL and "critical") or (bucket < BUCKET_SAVE and "saving") or nil
        local msg = "CPU bucket recovered: all work resumed"
        if state == "critical" then
            msg = string.format("WARN: CPU bucket %d below %d: scouts, claimers and remote creeps skip their turns", bucket, BUCKET_CRITICAL)
        elseif state == "saving" then
            msg = string.format("WARN: CPU bucket %d below %d: background room planning paused", bucket, BUCKET_SAVE)
        end
        Hive.notice(self.memory, "bucket", state, msg)
    end
end

---Main tick entry point invoked every tick by the Screeps Lua engine.
---@param game Game
---@param memory Memory
function Hivemind.loop(game, memory)
    Hivemind.new(game, memory):run()
    if game.cpu and game.cpu.getUsed then
        CpuBudget.record(memory, game.cpu.getUsed())
    end
end

return {
    loop = Hivemind.loop,
}
