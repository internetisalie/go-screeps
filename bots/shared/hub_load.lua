-- hub_load.lua: what a room's hub creeps carry. The labs and the factory choose what to make from
-- what the colony holds; without the hub's load, a product would seem out of reach while its last
-- ingredients are on their way, and the hub would take them back and forth.

local screeps <const> = require("screeps")

local last = {} ---@type { at?: integer, room?: Room, load?: table<string, integer> }

---What the room's hub creeps carry between them, by resource, looked up once a tick.
---@param room Room
---@return table<string, integer>
return function(room)
    local now = screeps.Game.time
    if last.at ~= now or last.room ~= room then
        local load = {}
        for _, c in pairs(screeps.Game.creeps or {}) do
            if c.memory and c.memory.role == "hub" and c.room and c.room.name == room.name then
                for res, n in pairs(c.store) do
                    load[res] = (load[res] or 0) + n
                end
            end
        end
        last = { at = now, room = room, load = load }
    end
    return last.load
end
