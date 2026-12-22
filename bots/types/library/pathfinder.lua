---@meta
--- PathFinder and PathFinder.CostMatrix definitions for go-screeps.

---@class CostMatrix
local CostMatrix = {}

---Set movement cost (0..255; 255 = impassable) at tile (x, y).
---@param x integer
---@param y integer
---@param cost integer
function CostMatrix:set(x, y, cost) end

---Get movement cost at tile (x, y).
---@param x integer
---@param y integer
---@return integer
function CostMatrix:get(x, y) end

---Create a copy of this CostMatrix.
---@return CostMatrix
function CostMatrix:clone() end

---The costs as 625 integers (the bytes in x*50+y order, four to a little-endian uint32), for
---keeping in Memory; PathFinder.CostMatrix.deserialize takes them back.
---@return integer[]
function CostMatrix:serialize() end

---@class PathFinderGoal
---@field pos RoomPosition|PosLike
---@field range? integer

---@class PathFinderOpts
---@field plainCost? integer
---@field swampCost? integer
---@field flee? boolean
---@field maxOps? integer
---@field maxRooms? integer
---@field heuristicWeight? number
---@field roomCallback? fun(roomName: string): CostMatrix|boolean|nil

---@class PathFinderResult
---@field path RoomPosition[]
---@field ops integer
---@field cost integer
---@field incomplete boolean

---@class PathFinder
---@field CostMatrix { new: fun(): CostMatrix, deserialize: fun(data: integer[]): CostMatrix }|fun(): CostMatrix
local PathFinder = {}

---Compute an optimal path from origin to goal (or list of goals). Only terrain counts (plain 1,
---swamp 5 by default) unless roomCallback returns a CostMatrix with roads, structures or creeps.
---@param origin RoomPosition|PosLike
---@param goal PathFinderGoal|PathFinderGoal[]|RoomPosition|PosLike
---@param opts? PathFinderOpts
---@return PathFinderResult
function PathFinder.search(origin, goal, opts) end
