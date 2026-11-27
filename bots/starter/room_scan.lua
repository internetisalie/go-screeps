-- Room objects are rebuilt each tick. Share read-only scans across the colony,
-- planner, and creep roles for the lifetime of that room snapshot.
local cacheKey <const> = {}

return function(room, kind)
    local cache = room[cacheKey]
    if not cache then
        cache = {}
        room[cacheKey] = cache
    end
    local objects = cache[kind]
    if not objects then
        objects = room:find(kind) or {}
        cache[kind] = objects
    end
    return objects
end
