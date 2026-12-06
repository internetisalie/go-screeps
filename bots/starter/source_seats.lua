-- The tiles around a source a creep can stand on to harvest it. Terrain never
-- changes, so the count is kept for the life of the VM, by source id.
local seats = {}

---@param room Room
---@param source Source
---@return integer
return function(room, source)
    local n = seats[source.id]
    if n then return n end
    local terrain = room and room.getTerrain and room:getTerrain()
    local pos = source.pos
    if not terrain or not pos then return 1 end
    n = 0
    for x = pos.x - 1, pos.x + 1 do
        for y = pos.y - 1, pos.y + 1 do
            if (x ~= pos.x or y ~= pos.y) and x >= 0 and x <= 49 and y >= 0 and y <= 49
                and terrain:get(x, y) ~= 1 then
                n = n + 1
            end
        end
    end
    n = math.max(1, n)
    seats[source.id] = n
    return n
end
