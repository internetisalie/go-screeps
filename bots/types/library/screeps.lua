---@meta screeps
--- Built-in `require("screeps")` module definition for go-screeps (Lua 5.4).
--- No Screeps platform globals are injected into _G.

---@alias ScreepsReturnCode integer
---@alias ScreepsDirection 1|2|3|4|5|6|7|8
---@alias TerrainMask 0|1|2
---@alias FindConstant integer
---@alias BodyPartType "move"|"work"|"carry"|"attack"|"ranged_attack"|"tough"|"heal"|"claim"
---@alias ResourceType "energy"|"H"|"O"|"U"|"L"|"K"|"Z"|"X"|string
---@alias StructureType "spawn"|"extension"|"road"|"constructedWall"|"rampart"|"link"|"storage"|"tower"|"container"|"controller"|"extractor"|"terminal"|"lab"|"factory"|string
---@alias LookType "creep"|"energy"|"resource"|"source"|"mineral"|"structure"|"flag"|"constructionSite"|"terrain"|"tombstone"

---@class Owner
---@field username string

---Screeps CPU model. One CPU is one metered millisecond.
---@class GameCPU
---@field limit number Per-tick allowance; unused allowance accrues in the bucket.
---@field tickLimit number Hard budget this tick: min(50, limit + bucket). The turn is interrupted here and its Memory changes are discarded.
---@field bucket number Accrued allowance, at most 1,000 (Screeps' 10,000 scaled to the 2-CPU limit).
local GameCPU = {}

---Returns CPU used so far this tick, including Game preparation.
---@return number
function GameCPU.getUsed() end

---@class GameMap
local GameMap = {}

---Returns a map of exit direction strings ("1", "3", "5", "7") to adjacent room names.
---@param roomName string
---@return table<string, string>|nil
function GameMap.describeExits(roomName) end

---@class RouteStep
---@field exit FindConstant FIND_EXIT_* to leave the previous room by
---@field room string

---Finds a route of rooms to toRoom (A* over room exits). routeCallback(roomName, fromRoomName)
---returns the cost of entering a room (default 1; math.huge blocks it).
---@param fromRoom string|Room
---@param toRoom string|Room
---@param opts? { routeCallback?: fun(roomName: string, fromRoomName: string): number? }
---@return RouteStep[]|ScreepsReturnCode
function GameMap.findRoute(fromRoom, toRoom, opts) end

---The most of the column and row steps between two rooms, exits ignored; nil for a name
---that is not a room's. The world does not wrap, so continuous changes nothing.
---@param roomName1 string
---@param roomName2 string
---@param continuous? boolean
---@return integer?
function GameMap.getRoomLinearDistance(roomName1, roomName2, continuous) end

---@class GameGCL
---@field level integer
---@field progress integer
---@field progressTotal integer

---Global Power Level: power processed at power spawns. Level n needs POWER_LEVEL.MULTIPLY × n^POWER_LEVEL.POW in all.
---@class GameGPL
---@field level integer
---@field progress integer power past the current level
---@field progressTotal integer power from the current level to the next

---@class MarketOrder
---@field id string
---@field created integer tick the order was created
---@field active boolean
---@field type "sell"|"buy"
---@field resourceType ResourceType
---@field roomName string
---@field amount integer what can be dealt now
---@field remainingAmount integer
---@field totalAmount integer
---@field price number credits per unit

---@class MarketTransaction
---@field transactionId string
---@field time integer
---@field sender {username: string}?
---@field recipient {username: string}?
---@field resourceType ResourceType
---@field amount integer
---@field from string
---@field to string
---@field description string?
---@field order {id: string, type: "sell"|"buy", price: number}?

---@class MarketHistoryEntry
---@field resourceType ResourceType
---@field date string market day, "YYYY-MM-DD" (a market day is 1,500 ticks)
---@field transactions integer
---@field volume integer
---@field avgPrice number
---@field stddevPrice number

---Game.market. Call its methods with a dot: Game.market.deal(id, amount, roomName).
---@class GameMarket
---@field credits number
---@field orders table<string, MarketOrder> your orders, active or not, by ID
---@field incomingTransactions MarketTransaction[] the last 100, newest first
---@field outgoingTransactions MarketTransaction[] the last 100, newest first
local GameMarket = {}

---Energy a terminal pays to send amount between two rooms.
---@param amount integer
---@param roomName1 string
---@param roomName2 string
---@return integer
function GameMarket.calcTransactionCost(amount, roomName1, roomName2) end

---Active orders, filtered by a table of fields to match or a function. CPU grows with the
---number of orders read; a resourceType in a filter table narrows what is read.
---@param filter? table|fun(order: MarketOrder): boolean
---@return MarketOrder[]
function GameMarket.getAllOrders(filter) end

---Player sales by market day over the last 14 days.
---@param resourceType? ResourceType
---@return MarketHistoryEntry[]
function GameMarket.getHistory(resourceType) end

---@param id string
---@return MarketOrder?
function GameMarket.getOrderById(id) end

---Place an order from a room with your terminal, paying MARKET_FEE of price × totalAmount.
---Takes the arguments or one table with type, resourceType, price, totalAmount, roomName.
---@param type "sell"|"buy"|table
---@param resourceType? ResourceType
---@param price? number
---@param totalAmount? integer
---@param roomName? string
---@return ScreepsReturnCode
function GameMarket.createOrder(type, resourceType, price, totalAmount, roomName) end

---@param orderId string
---@return ScreepsReturnCode
function GameMarket.cancelOrder(orderId) end

---Trade with an order through your terminal in roomName, which pays the energy and cools down.
---@param orderId string
---@param amount integer
---@param roomName string
---@return ScreepsReturnCode
function GameMarket.deal(orderId, amount, roomName) end

---A rise pays MARKET_FEE on the difference × remainingAmount.
---@param orderId string
---@param newPrice number
---@return ScreepsReturnCode
function GameMarket.changeOrderPrice(orderId, newPrice) end

---Pays MARKET_FEE on price × addAmount.
---@param orderId string
---@param addAmount integer
---@return ScreepsReturnCode
function GameMarket.extendOrder(orderId, addAmount) end

---@class Game
---@field time integer Current simulation tick
---@field rooms table<string, Room> Visible rooms keyed by room name
---@field creeps table<string, Creep> Owned creeps keyed by creep name
---@field spawns table<string, StructureSpawn> Owned spawns keyed by spawn name
---@field structures table<string, Structure> Owned structures keyed by entity ID
---@field constructionSites table<string, ConstructionSite> Owned construction sites keyed by entity ID
---@field flags table<string, Flag> Your flags keyed by name
---@field cpu GameCPU
---@field gcl GameGCL
---@field gpl GameGPL
---@field powerCreeps table<string, PowerCreep> Your power creeps, in the world or not, keyed by name
---@field map GameMap
---@field market GameMarket
local Game = {}

---Look up any visible room object by its entity ID.
---@param id string
---@return RoomObject|nil
function Game.getObjectById(id) end

---@class Memory
---@field creeps table<string, table<string, any>>
---@field powerCreeps? table<string, table<string, any>>
---@field rooms table<string, table<string, any>>
---@field [string] any

---@class ScreepsErr
---@field NOT_OWNER ScreepsReturnCode
---@field NO_PATH ScreepsReturnCode
---@field NAME_EXISTS ScreepsReturnCode
---@field BUSY ScreepsReturnCode
---@field NOT_FOUND ScreepsReturnCode
---@field NOT_ENOUGH_ENERGY ScreepsReturnCode
---@field NOT_ENOUGH_RESOURCES ScreepsReturnCode
---@field NOT_ENOUGH_EXTENSIONS ScreepsReturnCode
---@field INVALID_TARGET ScreepsReturnCode
---@field FULL ScreepsReturnCode
---@field NOT_IN_RANGE ScreepsReturnCode
---@field INVALID_ARGS ScreepsReturnCode
---@field TIRED ScreepsReturnCode
---@field NO_BODYPART ScreepsReturnCode
---@field RCL_NOT_ENOUGH ScreepsReturnCode
---@field GCL_NOT_ENOUGH ScreepsReturnCode

---@class ScreepsDir
---@field TOP ScreepsDirection
---@field TOP_RIGHT ScreepsDirection
---@field RIGHT ScreepsDirection
---@field BOTTOM_RIGHT ScreepsDirection
---@field BOTTOM ScreepsDirection
---@field BOTTOM_LEFT ScreepsDirection
---@field LEFT ScreepsDirection
---@field TOP_LEFT ScreepsDirection

---@class ScreepsTerrain
---@field PLAIN TerrainMask
---@field WALL TerrainMask
---@field SWAMP TerrainMask

---@class ScreepsFind
---@field EXIT_TOP FindConstant
---@field EXIT_RIGHT FindConstant
---@field EXIT_BOTTOM FindConstant
---@field EXIT_LEFT FindConstant
---@field EXIT FindConstant
---@field CREEPS FindConstant
---@field MY_CREEPS FindConstant
---@field HOSTILE_CREEPS FindConstant
---@field SOURCES_ACTIVE FindConstant
---@field SOURCES FindConstant
---@field DROPPED_RESOURCES FindConstant
---@field STRUCTURES FindConstant
---@field MY_STRUCTURES FindConstant
---@field HOSTILE_STRUCTURES FindConstant
---@field FLAGS FindConstant
---@field CONSTRUCTION_SITES FindConstant
---@field MY_SPAWNS FindConstant
---@field HOSTILE_SPAWNS FindConstant
---@field MY_CONSTRUCTION_SITES FindConstant
---@field HOSTILE_CONSTRUCTION_SITES FindConstant
---@field MINERALS FindConstant
---@field TOMBSTONES FindConstant
---@field RUINS FindConstant
---@field DEPOSITS FindConstant
---@field POWER_CREEPS FindConstant
---@field MY_POWER_CREEPS FindConstant
---@field HOSTILE_POWER_CREEPS FindConstant

---@class ScreepsPart
---@field MOVE BodyPartType
---@field WORK BodyPartType
---@field CARRY BodyPartType
---@field ATTACK BodyPartType
---@field RANGED_ATTACK BodyPartType
---@field TOUGH BodyPartType
---@field HEAL BodyPartType
---@field CLAIM BodyPartType

---@class ScreepsCost
---@field move integer
---@field work integer
---@field carry integer
---@field attack integer
---@field ranged_attack integer
---@field tough integer
---@field heal integer
---@field claim integer
---@field [BodyPartType] integer

---@class ScreepsResource
---@field ENERGY ResourceType
---@field HYDROGEN ResourceType
---@field OXYGEN ResourceType
---@field UTRIUM ResourceType
---@field LEMERGIUM ResourceType
---@field KEANIUM ResourceType
---@field ZYNTHIUM ResourceType
---@field CATALYST ResourceType
---@field GHODIUM ResourceType
---@field HYDROXIDE ResourceType
---@field ZYNTHIUM_KEANITE ResourceType
---@field UTRIUM_LEMERGITE ResourceType
---@field UTRIUM_HYDRIDE ResourceType
---@field UTRIUM_OXIDE ResourceType
---@field KEANIUM_HYDRIDE ResourceType
---@field KEANIUM_OXIDE ResourceType
---@field LEMERGIUM_HYDRIDE ResourceType
---@field LEMERGIUM_OXIDE ResourceType
---@field ZYNTHIUM_HYDRIDE ResourceType
---@field ZYNTHIUM_OXIDE ResourceType
---@field GHODIUM_HYDRIDE ResourceType
---@field GHODIUM_OXIDE ResourceType
---@field UTRIUM_ACID ResourceType
---@field UTRIUM_ALKALIDE ResourceType
---@field KEANIUM_ACID ResourceType
---@field KEANIUM_ALKALIDE ResourceType
---@field LEMERGIUM_ACID ResourceType
---@field LEMERGIUM_ALKALIDE ResourceType
---@field ZYNTHIUM_ACID ResourceType
---@field ZYNTHIUM_ALKALIDE ResourceType
---@field GHODIUM_ACID ResourceType
---@field GHODIUM_ALKALIDE ResourceType
---@field CATALYZED_UTRIUM_ACID ResourceType
---@field CATALYZED_UTRIUM_ALKALIDE ResourceType
---@field CATALYZED_KEANIUM_ACID ResourceType
---@field CATALYZED_KEANIUM_ALKALIDE ResourceType
---@field CATALYZED_LEMERGIUM_ACID ResourceType
---@field CATALYZED_LEMERGIUM_ALKALIDE ResourceType
---@field CATALYZED_ZYNTHIUM_ACID ResourceType
---@field CATALYZED_ZYNTHIUM_ALKALIDE ResourceType
---@field CATALYZED_GHODIUM_ACID ResourceType
---@field CATALYZED_GHODIUM_ALKALIDE ResourceType
---@field SILICON ResourceType
---@field METAL ResourceType
---@field BIOMASS ResourceType
---@field MIST ResourceType
---@field UTRIUM_BAR ResourceType
---@field LEMERGIUM_BAR ResourceType
---@field ZYNTHIUM_BAR ResourceType
---@field KEANIUM_BAR ResourceType
---@field GHODIUM_MELT ResourceType
---@field OXIDANT ResourceType
---@field REDUCTANT ResourceType
---@field PURIFIER ResourceType
---@field BATTERY ResourceType
---@field COMPOSITE ResourceType
---@field CRYSTAL ResourceType
---@field LIQUID ResourceType
---@field WIRE ResourceType
---@field SWITCH ResourceType
---@field TRANSISTOR ResourceType
---@field MICROCHIP ResourceType
---@field CIRCUIT ResourceType
---@field DEVICE ResourceType
---@field CELL ResourceType
---@field PHLEGM ResourceType
---@field TISSUE ResourceType
---@field MUSCLE ResourceType
---@field ORGANOID ResourceType
---@field ORGANISM ResourceType
---@field ALLOY ResourceType
---@field TUBE ResourceType
---@field FIXTURES ResourceType
---@field FRAME ResourceType
---@field HYDRAULICS ResourceType
---@field MACHINE ResourceType
---@field CONDENSATE ResourceType
---@field CONCENTRATE ResourceType
---@field EXTRACT ResourceType
---@field SPIRIT ResourceType
---@field EMANATION ResourceType
---@field ESSENCE ResourceType
---@field POWER ResourceType
---@field OPS ResourceType

---@class ScreepsStructure
---@field SPAWN StructureType
---@field EXTENSION StructureType
---@field ROAD StructureType
---@field WALL StructureType
---@field RAMPART StructureType
---@field LINK StructureType
---@field STORAGE StructureType
---@field TOWER StructureType
---@field CONTAINER StructureType
---@field CONTROLLER StructureType
---@field EXTRACTOR StructureType
---@field TERMINAL StructureType
---@field LAB StructureType
---@field FACTORY StructureType
---@field POWER_BANK StructureType
---@field POWER_SPAWN StructureType
---@field OBSERVER StructureType
---@field KEEPER_LAIR StructureType
---@field INVADER_CORE StructureType

---@class ScreepsColor
---@field RED integer
---@field PURPLE integer
---@field BLUE integer
---@field CYAN integer
---@field GREEN integer
---@field YELLOW integer
---@field ORANGE integer
---@field BROWN integer
---@field GREY integer
---@field WHITE integer

---RawMemory segments: up to 10 of 100 string segments (ids 0-99, 100 KB each) active at once.
---@class RawMemory
---@field segments table<integer, string> active segments, from the turn after setActiveSegments; all left here are saved
---@field foreignSegment? { username: string, id: integer, data?: string } another player's segment, from the turn after setActiveForeignSegment; no data when it was never written
local RawMemory = {}

---Memory as a JSON string.
---@return string
function RawMemory.get() end

---Replaces Memory. An error unless value is a JSON object of at most 2 MB.
---@param value string
function RawMemory.set(value) end

---The segments other players may read.
---@param ids integer[]
function RawMemory.setPublicSegments(ids) end

---The segment another player reads when they name none; nil clears it.
---@param id integer?
function RawMemory.setDefaultPublicSegment(id) end

---Load a segment of another player from the next turn on: their default public one with no id,
---and none with no username.
---@param username string?
---@param id? integer
function RawMemory.setActiveForeignSegment(username, id) end

---Load these segments from the next turn on.
---@param ids integer[] at most 10 ids, 0-99
function RawMemory.setActiveSegments(ids) end

---@class ScreepsDensity
---@field LOW integer
---@field MODERATE integer
---@field HIGH integer
---@field ULTRA integer

---@class ScreepsEvent
---@field ATTACK integer
---@field OBJECT_DESTROYED integer
---@field ATTACK_CONTROLLER integer
---@field BUILD integer
---@field HARVEST integer
---@field HEAL integer
---@field REPAIR integer
---@field RESERVE_CONTROLLER integer
---@field UPGRADE_CONTROLLER integer
---@field EXIT integer
---@field POWER integer
---@field TRANSFER integer

---@class ScreepsEventAttackType
---@field MELEE integer
---@field RANGED integer
---@field RANGED_MASS integer
---@field DISMANTLE integer
---@field HIT_BACK integer
---@field NUKE integer

---@class ScreepsEventHealType
---@field MELEE integer
---@field RANGED integer

---@class ScreepsLook
---@field CREEPS LookType
---@field ENERGY LookType
---@field RESOURCES LookType
---@field SOURCES LookType
---@field MINERALS LookType
---@field STRUCTURES LookType
---@field FLAGS LookType
---@field CONSTRUCTION_SITES LookType
---@field TERRAIN LookType
---@field TOMBSTONES LookType
---@field RUINS LookType
---@field DEPOSITS LookType
---@field POWER_CREEPS LookType

---@class ScreepsCreepConst
---@field MAX_SIZE integer MAX_CREEP_SIZE
---@field LIFE_TIME integer
---@field CLAIM_LIFE_TIME integer
---@field SPAWN_TIME integer ticks per body part
---@field CARRY_CAPACITY integer what one CARRY part holds

---@class ScreepsPowerConst
---@field HARVEST integer
---@field REPAIR integer
---@field BUILD integer
---@field ATTACK integer
---@field UPGRADE_CONTROLLER integer
---@field RANGED_ATTACK integer
---@field HEAL integer
---@field RANGED_HEAL integer
---@field HARVEST_DEPOSIT integer HARVEST_DEPOSIT_POWER

---@class ScreepsEnergyCapacityConst
---@field ENERGY_CAPACITY integer

---@class ScreepsCapacityConst
---@field CAPACITY integer

---@class ScreepsTerminalConst
---@field CAPACITY integer
---@field HITS integer
---@field SEND_COST number
---@field MIN_SEND integer
---@field COOLDOWN integer

---@class ScreepsLabConst
---@field HITS integer
---@field MINERAL_CAPACITY integer
---@field ENERGY_CAPACITY integer
---@field BOOST_ENERGY integer per body part
---@field BOOST_MINERAL integer per body part
---@field COOLDOWN integer unused, as in the reference
---@field REACTION_AMOUNT integer
---@field UNBOOST_ENERGY integer
---@field UNBOOST_MINERAL integer

---@class ScreepsMarketConst
---@field FEE number
---@field MAX_ORDERS integer
---@field ORDER_LIFE_TIME integer in ticks (30 market days of 1,500 ticks), not milliseconds

---@class ScreepsOrder
---@field SELL "sell"
---@field BUY "buy"

---@class screeps
---@field OK ScreepsReturnCode
---@field ERR ScreepsErr
---@field DIR ScreepsDir
---@field TERRAIN ScreepsTerrain
---@field FIND ScreepsFind
---@field PART ScreepsPart
---@field COST ScreepsCost
---@field RESOURCE ScreepsResource
---@field STRUCTURE ScreepsStructure
---@field LOOK ScreepsLook
---@field COLOR ScreepsColor
---@field EVENT ScreepsEvent
---@field EFFECT { INVULNERABILITY: integer, COLLAPSE_TIMER: integer } an object's effects that no power made
---@field DENSITY ScreepsDensity
---@field RawMemory RawMemory
---@field EVENT_ATTACK_TYPE ScreepsEventAttackType
---@field EVENT_HEAL_TYPE ScreepsEventHealType
---@field CREEP ScreepsCreepConst
---@field POWER ScreepsPowerConst per part
---@field SOURCE ScreepsEnergyCapacityConst
---@field SPAWN ScreepsEnergyCapacityConst
---@field STORAGE ScreepsCapacityConst
---@field CONTAINER ScreepsCapacityConst
---@field LINK ScreepsCapacityConst
---@field TOWER ScreepsCapacityConst
---@field RUIN { DECAY: integer }
---@field DEPOSIT { EXHAUST_MULTIPLY: number, EXHAUST_POW: number, DECAY_TIME: integer } a deposit's cooldown is ceil(EXHAUST_MULTIPLY × harvested^EXHAUST_POW)
---@field INVADER_CORE { HITS: integer }
---@field POWER_SPAWN { HITS: integer, ENERGY_CAPACITY: integer, POWER_CAPACITY: integer, ENERGY_RATIO: integer } processPower takes 1 power and ENERGY_RATIO energy
---@field POWER_LEVEL { MULTIPLY: integer, POW: integer }
---@field POWER_CREEP { LIFE_TIME: integer, MAX_LEVEL: integer, SPAWN_COOLDOWN: integer, DELETE_COOLDOWN: integer } cooldowns in ticks (the reference's 8 and 24 hours, at 1,500 ticks a day)
---@field PWR table<string, integer> the PWR_* numbers by name: PWR.GENERATE_OPS is 1
---@field POWER_CLASS { OPERATOR: string }
---@field POWER_INFO table<integer, PowerInfo> by PWR number
---@field PowerCreep PowerCreepStatics
---@field OBSERVER { HITS: integer, RANGE: integer } observeRoom reaches RANGE rooms along each axis
---@field POWER_BANK { HITS: integer, CAPACITY_MAX: integer, CAPACITY_MIN: integer, CAPACITY_CRIT: number, DECAY: integer, HIT_BACK: number, RESPAWN_TIME: integer } a bank holds CAPACITY_MIN to CAPACITY_MAX power, CAPACITY_MAX more in CAPACITY_CRIT of banks, and strikes back with HIT_BACK of the damage it takes
---@field TERMINAL ScreepsTerminalConst
---@field FACTORY { CAPACITY: integer, HITS: integer }
---@field MARKET ScreepsMarketConst
---@field LAB ScreepsLabConst
---@field REACTIONS table<ResourceType, table<ResourceType, ResourceType>> what two reagents make, either way round
---@field COMMODITIES table<ResourceType, { amount: integer, cooldown: integer, level?: integer, components: table<ResourceType, integer> }> what a factory makes, from what
---@field REACTION_TIME table<ResourceType, integer> the lab cooldown a reaction making the compound leaves
---@field ORDER ScreepsOrder
---@field CONTROLLER_STRUCTURES table<StructureType, table<integer, integer>> how many of each structure a room may have at RCL 0–8
---@field CONSTRUCTION_COST table<StructureType, integer> energy to build each structure
---@field BOOSTS table<BodyPartType, table<string, table<string, number>>>
---@field Game Game
---@field Memory Memory
---@field PathFinder PathFinder
---@field Room RoomStatics
local screeps = {}

---@class RoomStatics
local RoomStatics = {}

---Serializes a findPath result into a compact string.
---@param path PathStep[]
---@return string
function RoomStatics.serializePath(path) end

---Turns a serialized path string back into a findPath result.
---@param path string
---@return PathStep[]
function RoomStatics.deserializePath(path) end

---Construct a new RoomPosition.
---@param x integer
---@param y integer
---@param roomName string
---@return RoomPosition
function screeps.RoomPosition(x, y, roomName) end

---Log one or more values to the bot console.
---@param ... any
function screeps.log(...) end

return screeps

---One power's POWER_INFO entry. ops and duration are one number for every level or a list, one a
---level; effect is one a level.
---@class PowerInfo
---@field className string
---@field level integer[] the creep level each of the five power levels needs
---@field cooldown integer
---@field duration? integer|integer[]
---@field range? integer
---@field ops? integer|integer[]
---@field effect? number[]
---@field period? integer
---@field energy? integer
