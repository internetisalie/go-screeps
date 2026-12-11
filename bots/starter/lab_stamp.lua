-- lab_stamp.lua: where a colony's ten labs go. The stamp is a 4x4 block: two input labs on one
-- diagonal of its centre, a road along the other diagonal, and eight output labs round them,
-- every one within range 2 of both inputs (runReaction's reach) and beside the road, so one
-- creep on the road can load the inputs and empty every output. The two corners off the road
-- stay free.
--
--     . O O R        I input lab, O output lab, R road, . free
--     O I R O
--     O R I O
--     R O O .

local screeps <const> = require("screeps")

local LabStamp = {}

-- Offsets in the block, inputs first: the order labs are built in as the RCL allows them.
local LABS <const> = {
    { 1, 1 }, { 2, 2 },
    { 1, 0 }, { 2, 0 }, { 0, 1 }, { 3, 1 }, { 0, 2 }, { 3, 2 }, { 1, 3 }, { 2, 3 },
}
local ROADS <const> = { { 3, 0 }, { 2, 1 }, { 1, 2 }, { 0, 3 } }

LabStamp.SIZE = 4
LabStamp.INPUTS = 2

---The stamp's labs (inputs first) and roads at origin (ox, oy), mirrored left to right when
---flip is set, so the road runs along the other diagonal.
---@param ox integer
---@param oy integer
---@param flip boolean
---@return PlanCoord[] labs
---@return PlanCoord[] roads
function LabStamp.at(ox, oy, flip)
    local function place(list)
        local out = {}
        for i, d in ipairs(list) do
            local dx = flip and (LabStamp.SIZE - 1 - d[1]) or d[1]
            out[i] = { x = ox + dx, y = oy + d[2] }
        end
        return out
    end
    return place(LABS), place(ROADS)
end

---How many labs the controller allows at rcl.
---@param rcl integer
---@return integer
function LabStamp.limit(rcl)
    local cs = screeps.CONTROLLER_STRUCTURES
    local byLevel = cs and cs[screeps.STRUCTURE.LAB]
    return (byLevel and byLevel[rcl]) or 0
end

---The best stamp near anchor. labOK(x, y) says whether a lab may stand on a tile and whether
---one already does; roadOK(x, y) whether a road may; keepsOpen(labs) whether the labs leave the
---ground round them connected. A stamp over the most labs already built wins, so a colony
---that lost its memory finds the stamp it built; then the one nearest anchor.
---@param anchor PlanCoord
---@param labOK fun(x: integer, y: integer): boolean, boolean
---@param roadOK fun(x: integer, y: integer): boolean
---@param keepsOpen fun(labs: PlanCoord[]): boolean
---@param maxRange integer
---@return PlanCoord[]|nil labs
---@return PlanCoord[]|nil roads
function LabStamp.find(anchor, labOK, roadOK, keepsOpen, maxRange)
    local candidates = {}
    for ox = anchor.x - maxRange - 2, anchor.x + maxRange - 1 do
        for oy = anchor.y - maxRange - 2, anchor.y + maxRange - 1 do
            for _, flip in ipairs({ false, true }) do
                local labs, roads = LabStamp.at(ox, oy, flip)
                local fits, built = true, 0
                for _, p in ipairs(labs) do
                    local ok, has = labOK(p.x, p.y)
                    if not ok then
                        fits = false
                        break
                    end
                    if has then
                        built = built + 1
                    end
                end
                if fits then
                    for _, p in ipairs(roads) do
                        if not roadOK(p.x, p.y) then
                            fits = false
                            break
                        end
                    end
                end
                if fits then
                    -- Twice the distance from the anchor to the block's centre, to stay whole.
                    local d = math.max(math.abs(2 * ox + 3 - 2 * anchor.x), math.abs(2 * oy + 3 - 2 * anchor.y))
                    candidates[#candidates + 1] = { labs = labs, roads = roads, built = built, d = d, ox = ox, oy = oy, flip = flip }
                end
            end
        end
    end
    table.sort(candidates, function(a, b)
        if a.built ~= b.built then return a.built > b.built end
        if a.d ~= b.d then return a.d < b.d end
        if a.oy ~= b.oy then return a.oy < b.oy end
        if a.ox ~= b.ox then return a.ox < b.ox end
        return (not a.flip) and b.flip
    end)
    for _, c in ipairs(candidates) do
        if keepsOpen(c.labs) then
            return c.labs, c.roads
        end
    end
    return nil, nil
end

return LabStamp
