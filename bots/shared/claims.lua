-- claims.lua: the energy the creeps of a room are on their way to take, so that a hauler or worker does not
-- set out for a load another will have collected. A claim is the creep's own job (hive.lua,
-- memory.job): it needs no upkeep, and ends with the job.

local screeps <const> = require("screeps")
local scanRoom <const> = require("room_scan")
local ENERGY <const> = screeps.RESOURCE.ENERGY

---@class EnergyClaims
---@field taking table<string, integer> energy others will take, by the target's id
---@field held? string the target the creep itself is on its way to
local Claims = {}
Claims.__index = Claims

---The claims in creep's room of every creep but itself. They are read afresh at each decision, as
---the creeps that ran earlier in the tick have changed theirs.
---@param creep Creep
---@param held? string the target the creep itself is on its way to
---@return EnergyClaims
function Claims.of(creep, held)
    local taking = {}
    local room = creep.room.name
    for _, c in ipairs(scanRoom(creep.room, screeps.FIND.MY_CREEPS)) do
        local job = c.name ~= creep.name and c.memory and c.memory.job
        if job and job.room == room and (job.action == "pickup" or job.action == "withdraw") then
            taking[job.id] = (taking[job.id] or 0) + (c.store:getFreeCapacity(ENERGY) or 0)
        end
    end
    return setmetatable({ taking = taking, held = held }, Claims)
end

---The piles and stores of list that hold at least least energy beyond what others will take. The
---one the creep is on its way to comes alone while it holds that much at all: giving it up to a
---later claim, or for a nearer one just let go, turns a hauler back and forth between two.
---@generic T
---@param list T[]
---@param least integer
---@return T[]
function Claims:unclaimed(list, least)
    local out = {}
    for _, o in ipairs(list) do
        local energy = o.amount or (o.store and o.store:getUsedCapacity(ENERGY)) or 0
        if o.id == self.held and energy >= least then
            return { o }
        end
        if energy - (self.taking[o.id] or 0) >= least then
            out[#out + 1] = o
        end
    end
    return out
end

return Claims
