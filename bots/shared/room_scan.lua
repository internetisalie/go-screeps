-- Room objects are rebuilt each tick. Share read-only scans across the colony,
-- planner, and creep roles for the lifetime of that room snapshot.
--
-- Sources and minerals never move, so their ids are kept on the Lua heap
-- (Screeps' global) after the first find and resolved with getObjectById,
-- which skips the find call entirely on later ticks.
local screeps <const> = require("screeps")

local cacheKey <const> = {}
local static <const> = {
    [screeps.FIND.SOURCES] = {},
    [screeps.FIND.MINERALS] = {},
}

---@param room Room
---@param kind integer
local function find(room, kind)
    local byRoom = static[kind]
    if not byRoom then
        return room:find(kind) or {}
    end
    local ids = byRoom[room.name]
    if not ids then
        local objects = room:find(kind) or {}
        ids = {}
        for i, obj in ipairs(objects) do
            ids[i] = obj.id
        end
        byRoom[room.name] = ids
        return objects
    end
    local objects = {}
    for _, id in ipairs(ids) do
        local obj = screeps.Game.getObjectById(id)
        if obj then
            objects[#objects + 1] = obj
        end
    end
    return objects
end

return function(room, kind)
    local cache = room[cacheKey]
    if not cache then
        cache = {}
        room[cacheKey] = cache
    end
    local objects = cache[kind]
    if not objects then
        objects = find(room, kind)
        cache[kind] = objects
    end
    return objects
end
