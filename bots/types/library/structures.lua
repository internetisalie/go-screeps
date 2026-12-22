---@meta
--- Structure, Source, Mineral, Deposit, Resource, Tombstone, and ConstructionSite definitions.

---@class Structure : RoomObject
---@field structureType StructureType
---@field hits? integer
---@field hitsMax? integer
---@field ticksToDecay? integer
local Structure = {}

---False for an owned structure beyond its controller's allowance (after a downgrade, the
---ones farthest from the controller), or in a room its owner does not control.
---@return boolean
function Structure:isActive() end

---Destroy the structure at once, leaving a ruin. ERR_NOT_OWNER unless you own the room's
---controller; ERR_BUSY while a hostile creep is in the room.
---@return ScreepsReturnCode
function Structure:destroy() end

---@class SpawningInfo
---@field name string
---@field needTime integer
---@field remainingTime integer
---@field directions? ScreepsDirection[]
---@field spawn Structure the spawn, or the invader core
local SpawningInfo = {}

---Sets the directions the creep may leave in.
---@param directions ScreepsDirection[]
---@return ScreepsReturnCode
function SpawningInfo:setDirections(directions) end

---Stops the spawning; the energy spent is lost.
---@return ScreepsReturnCode
function SpawningInfo:cancel() end

---@class SpawnCreepOpts
---@field memory? table<string, any>
---@field directions? ScreepsDirection[]
---@field dryRun? boolean
---@field energyStructures? Structure[] spawns and extensions to take the energy from, in this order

---@class StructureSpawn : Structure
---@field name string
---@field store Store
---@field spawning? SpawningInfo
local StructureSpawn = {}

---Spawn a new creep with the specified body parts and name.
---@param body BodyPartType[]
---@param name string
---@param opts? SpawnCreepOpts
---@return ScreepsReturnCode
function StructureSpawn:spawnCreep(body, name, opts) end

---Kill an adjacent creep of yours and drop part of its body's cost as energy.
---@param target Creep
---@return ScreepsReturnCode
function StructureSpawn:recycleCreep(target) end

---Adds to an adjacent creep's life, for energy.
---@param target Creep
---@return ScreepsReturnCode
function StructureSpawn:renewCreep(target) end

---@class ControllerReservation
---@field username string
---@field ticksToEnd integer

---@class StructureController : Structure
---@field level integer
---@field progress integer
---@field progressTotal integer
---@field safeMode? integer
---@field safeModeAvailable integer
---@field safeModeCooldown? integer
---@field isPowerEnabled boolean whether power creeps may use powers in the room (enableRoom)
---@field ticksToDowngrade? integer
---@field reservation? ControllerReservation
---@field upgradeBlocked? integer
local StructureController = {}

---Activate Safe Mode on this controller if available and off cooldown.
---@return ScreepsReturnCode
function StructureController:activateSafeMode() end

---@class StructureTower : Structure
---@field store Store
local StructureTower = {}

---@param target Creep|Structure
---@return ScreepsReturnCode
function StructureTower:attack(target) end

---@param target Creep
---@return ScreepsReturnCode
function StructureTower:heal(target) end

---@param target Structure
---@return ScreepsReturnCode
function StructureTower:repair(target) end

---@class StructureLink : Structure
---@field store Store
---@field cooldown integer
local StructureLink = {}

---@param target StructureLink
---@param amount? integer
---@return ScreepsReturnCode
function StructureLink:transferEnergy(target, amount) end

---@class StructureStorage : Structure
---@field store Store

---Holds 2,000 energy and 3,000 of one mineral; 3, 6 and 10 a room at RCL 6, 7 and 8.
---@class StructureLab : Structure
---@field store Store
---@field cooldown integer ticks until it can react again
---@field mineralType? ResourceType the mineral it holds, nil for none
---@field mineralAmount integer
---@field mineralCapacity integer
---@field energy integer
---@field energyCapacity integer
local StructureLab = {}

---Makes lab1's and lab2's minerals into their compound here: LAB.REACTION_AMOUNT of each, both
---within range 2; cools down for REACTION_TIME of the product.
---@param lab1 StructureLab
---@param lab2 StructureLab
---@return integer
function StructureLab:runReaction(lab1, lab2) end

---Splits LAB.REACTION_AMOUNT of this lab's compound into its reagents, into lab1 and lab2.
---@param lab1 StructureLab
---@param lab2 StructureLab
---@return integer
function StructureLab:reverseReaction(lab1, lab2) end

---Boosts an adjacent creep's parts with this lab's compound: LAB.BOOST_MINERAL and
---LAB.BOOST_ENERGY a part, all it can or bodyPartsCount parts.
---@param creep Creep
---@param bodyPartsCount? integer
---@return integer
function StructureLab:boostCreep(creep, bodyPartsCount) end

---Takes every boost off an adjacent creep of yours, dropping LAB.UNBOOST_MINERAL of each
---compound a part; the lab cools down for the reactions they took.
---@param creep Creep
---@return integer
function StructureLab:unboostCreep(creep) end

---Turns resources into commodities (RCL 7). level stays nil until a power creep's
---PWR_OPERATE_FACTORY sets it.
---@class StructureFactory : Structure
---@field store Store
---@field cooldown integer ticks until it can produce again
---@field level? integer
local StructureFactory = {}

---Makes COMMODITIES[resourceType].amount of resourceType from its components, then cools down
---for its cooldown. ERR_TIRED while cooling, ERR_INVALID_ARGS for no such commodity,
---ERR_INVALID_TARGET for one of another level, ERR_RCL_NOT_ENOUGH, ERR_BUSY for a level one
---not operated, ERR_NOT_ENOUGH_RESOURCES, ERR_FULL.
---@param resourceType ResourceType
---@return ScreepsReturnCode
function StructureFactory:produce(resourceType) end

---Holds 300,000 of any resources from RCL 6.
---@class StructureTerminal : Structure
---@field store Store
---@field cooldown integer ticks until it can send again
local StructureTerminal = {}

---Sends resources to the terminal in another room; it lands at the end of the tick. Costs
---ceil(amount * (1 - exp(-distance / 30))) energy, distance in rooms, and cools down for
---TERMINAL_COOLDOWN ticks. A receiving terminal takes only what it has room for.
---@param resourceType ResourceType
---@param amount integer
---@param destination string room name, e.g. "W1N1"
---@param description? string at most 100 characters
---@return ScreepsReturnCode
function StructureTerminal:send(resourceType, amount, destination, description) end

---@class StructureContainer : Structure
---@field store Store

---@class StructureExtension : Structure
---@field store Store

---@class StructureRampart : Structure
---@field isPublic boolean
local StructureRampart = {}

---Let other players' creeps pass (true) or not (false), from this tick.
---@param isPublic boolean
---@return ScreepsReturnCode
function StructureRampart:setPublic(isPublic) end

---@class StructureWall : Structure
---@class StructureRoad : Structure

---@class Source : RoomObject
---@field energy integer
---@field energyCapacity integer
---@field ticksToRegeneration? integer

---@class Mineral : RoomObject
---@field mineralType ResourceType
---@field mineralAmount integer
---@field density integer DENSITY_*: 1 low, 2 moderate, 3 high, 4 ultra
---@field ticksToRegeneration? integer set once the mineral is empty

---A highway room's commodity source: harvesting gives 1 of depositType a WORK part, and each
---harvest leaves a longer cooldown. It goes DEPOSIT.DECAY_TIME ticks after its last harvest.
---@class Deposit : RoomObject
---@field depositType ResourceType silicon, metal, biomass or mist
---@field cooldown integer ticks until it can be harvested again
---@field lastCooldown integer the cooldown its harvests so far make: the last one left this, or 1 if this is under 2
---@field ticksToDecay? integer

---Gives vision of one room within OBSERVER.RANGE rooms on the turn after observeRoom. One at RCL 8.
---@class StructureObserver : Structure
local StructureObserver = {}

---Shows roomName in Game.rooms next turn; the last call in a turn wins. ERR_NOT_OWNER,
---ERR_INVALID_ARGS for a name that is not a room, ERR_RCL_NOT_ENOUGH, ERR_NOT_IN_RANGE.
---@param roomName string
---@return ScreepsReturnCode
function StructureObserver:observeRoom(roomName) end

---Turns power into GPL: processPower takes 1 power and POWER_SPAWN.ENERGY_RATIO energy. One at RCL 8.
---@class StructurePowerSpawn : Structure
---@field store Store
---@field energy integer
---@field energyCapacity integer
---@field power integer
---@field powerCapacity integer
local StructurePowerSpawn = {}

---Adds 1 to the owner's power total for 1 power and POWER_SPAWN.ENERGY_RATIO energy.
---ERR_NOT_OWNER, ERR_RCL_NOT_ENOUGH, ERR_NOT_ENOUGH_RESOURCES.
---@return ScreepsReturnCode
function StructurePowerSpawn:processPower() end

---A highway room's power: no one owns it, and whatever damages it takes POWER_BANK.HIT_BACK of
---that damage back. Its power cannot be withdrawn; destroyed, it leaves a ruin holding it.
---@class StructurePowerBank : Structure
---@field power integer
---@field ticksToDecay integer

---Harvesting a mineral needs one; it rests EXTRACTOR_COOLDOWN ticks after each harvest.
---@class StructureExtractor : Structure
---@field cooldown integer

---@class Resource : RoomObject
---@field resourceType ResourceType
---@field amount integer

---@class Tombstone : RoomObject
---@field store Store
---@field creep? TombstoneCreep
---@field creepId string
---@field deathTime integer
---@field ticksToDecay? integer

---The creep that died.
---@class TombstoneCreep
---@field id string
---@field name string
---@field spawning? boolean false; nil for a power creep
---@field my boolean
---@field owner? Owner

---What a destroyed structure leaves; it has no my or owner of its own.
---@class Ruin : RoomObject
---@field store Store
---@field structure? RuinStructure
---@field destroyTime integer
---@field ticksToDecay integer

---The structure a ruin was.
---@class RuinStructure
---@field id string
---@field structureType StructureType
---@field hits integer 0
---@field hitsMax integer
---@field my? boolean
---@field owner? Owner

---@class StructureKeeperLair : Structure
---@field ticksToSpawn? integer nil while no keeper is due

---@class StructureInvaderCore : Structure
---@field level integer
---@field ticksToDeploy? integer nil once deployed
---@field spawning? SpawningInfo

---@class ConstructionSite : RoomObject
---@field structureType StructureType
---@field progress integer
---@field progressTotal integer
---@field name? string Set on a spawn site: the name the built spawn takes.
local ConstructionSite = {}

---Remove the site; one with progress over 1 leaves half of it as energy. ERR_NOT_OWNER
---unless the site is yours or stands in a room you own.
---@return ScreepsReturnCode
function ConstructionSite:remove() end
