---@meta
--- Creep and body part definitions for go-screeps.

---@class BodyPart
---@field type BodyPartType
---@field hits integer
---@field boost? string

---@class MoveToOpts
---@field reusePath? integer Reuse a route for this many ticks (5 by default as in Screeps, 0 disables). The route is kept in creep.memory._move.
---@field serializeMemory? boolean Keep memory._move's path as a serialized string (true by default) rather than a list of steps.
---@field range? integer
---@field ignoreCreeps? boolean
---@field ignoreRoads? boolean
---@field maxOps? integer
---@field plainCost? integer
---@field swampCost? integer
---@field visualizePathStyle? VisualStyle

---@class Creep : RoomObject
---@field name string
---@field hits integer
---@field hitsMax integer
---@field my boolean
---@field fatigue integer
---@field spawning boolean
---@field ticksToLive? integer
---@field body BodyPart[]
---@field store Store
---@field memory table<string, any>
local Creep = {}

---Move 1 tile in the given direction (TOP..TOP_LEFT), or onto an adjacent creep's tile (how a
---pulled creep follows its puller).
---@param direction ScreepsDirection|Creep
---@return ScreepsReturnCode
function Creep:move(direction) end

---Pathfind and step toward a target object, RoomPosition, or (x, y) coordinates.
---@overload fun(self: Creep, x: integer, y: integer, opts?: MoveToOpts): ScreepsReturnCode
---@param target RoomObject|RoomPosition|PosLike
---@param opts? MoveToOpts
---@return ScreepsReturnCode
function Creep:moveTo(target, opts) end

---Harvest energy from a Source, mineral from a Mineral or a commodity from a Deposit
---(ERR_TIRED while the deposit cools down).
---@param target Source|Mineral|Deposit
---@return ScreepsReturnCode
function Creep:harvest(target) end

---Transfer resources to another creep or structure.
---@param target Creep|Structure
---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function Creep:transfer(target, resourceType, amount) end

---Withdraw resources from a structure or tombstone.
---@param target Structure|Tombstone
---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function Creep:withdraw(target, resourceType, amount) end

---Pick up a dropped resource pile.
---@param target Resource
---@return ScreepsReturnCode
function Creep:pickup(target) end

---Drop resources onto the ground.
---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function Creep:drop(resourceType, amount) end

---Build a construction site.
---@param target ConstructionSite
---@return ScreepsReturnCode
function Creep:build(target) end

---Repair a damaged structure.
---@param target Structure
---@return ScreepsReturnCode
function Creep:repair(target) end

---Upgrade a room controller.
---@param target StructureController
---@return ScreepsReturnCode
function Creep:upgradeController(target) end

---Claim a neutral room controller (requires CLAIM part and available GCL).
---@param target StructureController
---@return ScreepsReturnCode
function Creep:claimController(target) end

---Reserve a neutral room controller (requires CLAIM part).
---@param target StructureController
---@return ScreepsReturnCode
function Creep:reserveController(target) end

---Attack a hostile or reserved room controller (requires CLAIM part).
---@param target StructureController
---@return ScreepsReturnCode
function Creep:attackController(target) end

---Melee attack a hostile creep or structure.
---@param target Creep|Structure
---@return ScreepsReturnCode
function Creep:attack(target) end

---Ranged attack a hostile creep or structure (range <= 3).
---@param target Creep|Structure
---@return ScreepsReturnCode
function Creep:rangedAttack(target) end

---Ranged mass attack all hostile creeps and structures within range 3 (10/4/1 dmg per RANGED_ATTACK part).
---@return ScreepsReturnCode
function Creep:rangedMassAttack() end

---Heal an adjacent creep (or self).
---@param target Creep
---@return ScreepsReturnCode
function Creep:heal(target) end

---Heal a creep within range 3.
---@param target Creep
---@return ScreepsReturnCode
function Creep:rangedHeal(target) end

---Dismantle a structure.
---@param target Structure
---@return ScreepsReturnCode
function Creep:dismantle(target) end

---Display a short speech bubble above the creep.
---@param message string
---@param public? boolean
---@return ScreepsReturnCode
function Creep:say(message, public) end

---Tow an adjacent creep this tick: it follows with target:move(this creep), even without MOVE
---parts or while tired, and its fatigue goes to this creep.
---@param target Creep
---@return ScreepsReturnCode
function Creep:pull(target) end

---Kill the creep at once, leaving a tombstone.
---@return ScreepsReturnCode
function Creep:suicide() end

---Remove an intent queued this tick ("move", "harvest", "say", ...).
---@param methodName string
---@return ScreepsReturnCode
function Creep:cancelOrder(methodName) end

---Move one step along a findPath result, its serialized string, or a list of positions.
---@param path PathStep[]|string|RoomPosition[]
---@return ScreepsReturnCode
function Creep:moveByPath(path) end

---Number of body parts of the type that still have hits.
---@param partType string
---@return integer
function Creep:getActiveBodyparts(partType) end
