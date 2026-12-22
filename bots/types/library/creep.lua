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
---@field maxRooms? integer
---@field costCallback? fun(roomName: string, costMatrix: CostMatrix): CostMatrix?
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

---@class PowerCreepPower
---@field level integer
---@field cooldown integer ticks until it can be used again

---A power creep: yours, in the world or not (then with no pos or room). One GPL level makes one,
---and each further level gives one of them a level.
---@class PowerCreep : RoomObject
---@field id string
---@field name string
---@field my boolean
---@field className string POWER_CLASS.OPERATOR
---@field level integer
---@field hits? integer
---@field hitsMax integer 1,000 a level, from 1,000
---@field carryCapacity integer 100 a level, from 100
---@field store? Store
---@field ticksToLive? integer
---@field powers table<integer, PowerCreepPower> by PWR number
---@field spawnCooldownTime? integer the tick it may spawn again, while it cannot
---@field deleteTime? integer the tick its deletion takes effect
---@field memory table<string, any> Memory.powerCreeps[name]
local PowerCreep = {}

---@class PowerCreepStatics
local PowerCreepStatics = {}

---Makes a power creep, at level 0 and out of the world, the next tick. ERR_INVALID_ARGS for a
---name that is empty or over 100 characters or a class that is not POWER_CLASS's,
---ERR_NOT_ENOUGH_RESOURCES with no free GPL level, ERR_NAME_EXISTS.
---@param name string
---@param className string
---@return ScreepsReturnCode
function PowerCreepStatics.create(name, className) end

---Puts it on an active power spawn of yours, with 5,000 ticks to live. ERR_BUSY in the world,
---ERR_TIRED during the cooldown after a death.
---@param powerSpawn StructurePowerSpawn
---@return ScreepsReturnCode
function PowerCreep:spawn(powerSpawn) end

---A level, and a level of power: ERR_NOT_ENOUGH_RESOURCES with no free GPL level, ERR_FULL at
---level 25 or when power is at level 5 or needs a higher creep level, ERR_INVALID_ARGS for
---another class's power.
---@param power integer a PWR number
---@return ScreepsReturnCode
function PowerCreep:upgrade(power) end

---Full life again from an adjacent power bank or active power spawn.
---@param target StructurePowerBank|StructurePowerSpawn
---@return ScreepsReturnCode
function PowerCreep:renew(target) end

---Uses a power, spending its ops: GENERATE_OPS (makes ops, dropping what will not fit) and
---OPERATE_FACTORY (sets a factory's level, if it has none, and lets it make that level's
---commodities for 1,000 ticks) work; the others give ERR_INVALID_ARGS. ERR_INVALID_ARGS also in a
---room whose controller has not been enabled or is under another player's safe mode,
---ERR_NO_BODYPART for a power it has not learnt, ERR_TIRED during its cooldown,
---ERR_NOT_ENOUGH_RESOURCES short of ops, ERR_FULL when the target has the effect at a higher level.
---@param power integer a PWR number
---@param target? RoomObject for a power with a range
---@return ScreepsReturnCode
function PowerCreep:usePower(power, target) end

---Lets powers be used in an adjacent controller's room, for good. ERR_INVALID_TARGET for
---anything but a controller, or one under another player's safe mode.
---@param controller StructureController
---@return ScreepsReturnCode
function PowerCreep:enableRoom(controller) end

---Leaves the world, leaving a tombstone for 500 ticks; it may spawn again after the cooldown.
---@return ScreepsReturnCode
function PowerCreep:suicide() end

---Deletes it after POWER_CREEP.DELETE_COOLDOWN ticks, taking power from your total; with
---cancel, stops a pending deletion. ERR_BUSY in the world.
---@param cancel? boolean
---@return ScreepsReturnCode
function PowerCreep:delete(cancel) end

---ERR_BUSY in the world, ERR_NAME_EXISTS.
---@param name string
---@return ScreepsReturnCode
function PowerCreep:rename(name) end

---As Creep's; ERR_BUSY out of the world. A power creep has no fatigue.
---@param direction ScreepsDirection
---@return ScreepsReturnCode
function PowerCreep:move(direction) end

---@overload fun(self: PowerCreep, x: integer, y: integer, opts?: MoveToOpts): ScreepsReturnCode
---@param target RoomObject|RoomPosition|PosLike
---@param opts? MoveToOpts
---@return ScreepsReturnCode
function PowerCreep:moveTo(target, opts) end

---@param path PathStep[]|RoomPosition[]|string
---@return ScreepsReturnCode
function PowerCreep:moveByPath(path) end

---@param target Creep|PowerCreep|Structure
---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function PowerCreep:transfer(target, resourceType, amount) end

---@param target Structure|Tombstone|Ruin
---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function PowerCreep:withdraw(target, resourceType, amount) end

---@param resourceType ResourceType
---@param amount? integer
---@return ScreepsReturnCode
function PowerCreep:drop(resourceType, amount) end

---@param target Resource
---@return ScreepsReturnCode
function PowerCreep:pickup(target) end

---@param message string
---@param public? boolean
---@return ScreepsReturnCode
function PowerCreep:say(message, public) end

---@param name string
---@return ScreepsReturnCode
function PowerCreep:cancelOrder(name) end

---@param enabled boolean
---@return ScreepsReturnCode
function PowerCreep:notifyWhenAttacked(enabled) end
