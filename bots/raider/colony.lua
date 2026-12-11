-- colony.lua: RaiderColony, an owned Raider room's context for the composition's modules
-- (mod/), and its background layout planning.

local screeps <const> = require("screeps")

local RaiderPlanner <const> = require("planner")

---@class RaiderColony
---@field room Room
---@field rcl integer
---@field memory table<string, any>
---@field counts table<string, integer> -- by role, from compose.lua
---@field facts table                    -- what the modules' sense hooks found
---@field threatLevel integer            -- set by mod/defense.lua
---@field hostiles Creep[]
local RaiderColony = {}
RaiderColony.__index = RaiderColony

---Compute total energy cost of a creep body array.
---@param body BodyPartType[]
---@return integer
function RaiderColony.bodyCost(body)
    local total = 0
    for _, part in ipairs(body) do
        total = total + (screeps.COST[part] or 0)
    end
    return total
end

---The context of an owned Room for this tick.
---@param room Room
---@return RaiderColony
function RaiderColony.new(room)
    if not screeps.Memory.rooms then
        screeps.Memory.rooms = {}
    end
    if not screeps.Memory.rooms[room.name] then
        screeps.Memory.rooms[room.name] = room.memory or {}
    end
    return setmetatable({
        room = room,
        rcl = (room.controller and room.controller.level) or 0,
        memory = screeps.Memory.rooms[room.name],
        threatLevel = 0,
        hostiles = {},
    }, RaiderColony)
end

---One slice of the room's layout planning; true when the layout is done.
function RaiderColony:plan()
    RaiderPlanner.planRoom(self.room, self.rcl)
    return not self.memory.layoutDraft
end

return RaiderColony
