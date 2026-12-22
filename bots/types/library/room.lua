---@meta
--- Room, RoomPosition, RoomTerrain, RoomVisual, RoomObject, and Store definitions.

---@class PosLike
---@field x integer
---@field y integer
---@field roomName? string

---@class RoomEffect
---@field effect integer an EFFECT number, or a power's PWR number
---@field power? integer the PWR number of a power's effect
---@field level? integer the level the power was used at
---@field ticksRemaining integer

---@class RoomObject
---@field id string
---@field effects? RoomEffect[]
---@field pos RoomPosition
---@field room Room
---@field hits? integer
---@field hitsMax? integer
---@field my? boolean
---@field owner? Owner
---@field store? Store

---@class RoomPosition
---@field x integer
---@field y integer
---@field roomName string
local RoomPosition = {}

---Chebyshev distance to another position or RoomObject (or x, y coordinates).
---@overload fun(self: RoomPosition, x: integer, y: integer): integer
---@param target RoomObject|RoomPosition|PosLike
---@return integer
function RoomPosition:getRangeTo(target) end

---Returns true if Chebyshev distance to target is <= 1.
---@overload fun(self: RoomPosition, x: integer, y: integer): boolean
---@param target RoomObject|RoomPosition|PosLike
---@return boolean
function RoomPosition:isNearTo(target) end

---Returns true if Chebyshev distance to target is <= range.
---@overload fun(self: RoomPosition, x: integer, y: integer, range: integer): boolean
---@param target RoomObject|RoomPosition|PosLike
---@param range integer
---@return boolean
function RoomPosition:inRangeTo(target, range) end

---Returns true if coordinates (and roomName when present) match.
---@overload fun(self: RoomPosition, x: integer, y: integer): boolean
---@param target RoomObject|RoomPosition|PosLike
---@return boolean
function RoomPosition:isEqualTo(target) end

---Finds the closest object from a list (or FIND_* constant) by Chebyshev range.
---@generic T: RoomObject|PosLike
---@param targets T[]|FindConstant
---@return T|nil
function RoomPosition:findClosestByRange(targets) end

---Finds the object reached first by path (one search in this room, toward every candidate).
---@generic T: RoomObject|PosLike
---@param targets T[]|FindConstant
---@param opts? FindPathOpts|{ filter?: fun(obj: T): boolean }
---@return T|nil
function RoomPosition:findClosestByPath(targets, opts) end

---Objects from a list (or FIND_* constant) within range of this position.
---@generic T: RoomObject|PosLike
---@param targets T[]|FindConstant
---@param range integer
---@param opts? { filter?: fun(obj: T): boolean }
---@return T[]
function RoomPosition:findInRange(targets, range, opts) end

---Room.findPath from this position.
---@overload fun(self: RoomPosition, x: integer, y: integer, opts?: FindPathOpts): PathStep[]|string
---@param target RoomObject|RoomPosition|PosLike
---@param opts? FindPathOpts
---@return PathStep[]|string
function RoomPosition:findPathTo(target, opts) end

---Direction constant toward a position or object.
---@overload fun(self: RoomPosition, x: integer, y: integer): integer
---@param target RoomObject|RoomPosition|PosLike
---@return integer
function RoomPosition:getDirectionTo(target) end

---Create a flag here; returns its name or an error code.
---@param name? string
---@param color? integer COLOR.*
---@param secondaryColor? integer
---@return string|ScreepsReturnCode
function RoomPosition:createFlag(name, color, secondaryColor) end

---@class Flag
---@field name string
---@field color integer
---@field secondaryColor integer
---@field pos RoomPosition
---@field room? Room
---@field memory table<string, any>
local Flag = {}

---Remove the flag at the end of the tick.
---@return ScreepsReturnCode
function Flag:remove() end

---Move the flag at the end of the tick.
---@overload fun(self: Flag, target: RoomPosition|PosLike|RoomObject): ScreepsReturnCode
---@param x integer
---@param y integer
---@return ScreepsReturnCode
function Flag:setPosition(x, y) end

---Change the flag's colours at the end of the tick.
---@param color integer
---@param secondaryColor? integer
---@return ScreepsReturnCode
function Flag:setColor(color, secondaryColor) end

---@class PathStep
---@field x integer
---@field y integer
---@field dx integer
---@field dy integer
---@field direction integer

---@class FindPathOpts
---@field ignoreCreeps? boolean
---@field ignoreRoads? boolean
---@field plainCost? integer
---@field swampCost? integer
---@field maxOps? integer
---@field maxRooms? integer
---@field range? integer
---@field serialize? boolean
---@field costCallback? fun(roomName: string, costMatrix: CostMatrix): CostMatrix?

---@class RoomTerrain
local RoomTerrain = {}

---Returns terrain mask (TERRAIN_MASK_PLAIN=0, TERRAIN_MASK_WALL=1, TERRAIN_MASK_SWAMP=2) at (x, y).
---@param x integer
---@param y integer
---@return TerrainMask
function RoomTerrain:get(x, y) end

---@class VisualStyle
---@field color? string
---@field fill? string
---@field stroke? string
---@field strokeWidth? number
---@field width? number
---@field radius? number
---@field opacity? number
---@field lineStyle? "solid"|"dashed"|"dotted"
---@field font? string|number
---@field align? "left"|"center"|"right"

---@class RoomVisual
---@field roomName string
local RoomVisual = {}

---@overload fun(self: RoomVisual, pos: RoomPosition|PosLike|RoomObject, style?: VisualStyle): RoomVisual
---@param x number
---@param y number
---@param style? VisualStyle
---@return RoomVisual
function RoomVisual:circle(x, y, style) end

---@overload fun(self: RoomVisual, pos1: RoomPosition|PosLike|RoomObject, pos2: RoomPosition|PosLike|RoomObject, style?: VisualStyle): RoomVisual
---@param x1 number
---@param y1 number
---@param x2 number
---@param y2 number
---@param style? VisualStyle
---@return RoomVisual
function RoomVisual:line(x1, y1, x2, y2, style) end

---@overload fun(self: RoomVisual, pos: RoomPosition|PosLike|RoomObject, w: number, h: number, style?: VisualStyle): RoomVisual
---@param x number
---@param y number
---@param w number
---@param h number
---@param style? VisualStyle
---@return RoomVisual
function RoomVisual:rect(x, y, w, h, style) end

---@param points (number[]|RoomPosition|PosLike)[]
---@param style? VisualStyle
---@return RoomVisual
function RoomVisual:poly(points, style) end

---@overload fun(self: RoomVisual, text: string, pos: RoomPosition|PosLike|RoomObject, style?: VisualStyle): RoomVisual
---@param text string
---@param x number
---@param y number
---@param style? VisualStyle
---@return RoomVisual
function RoomVisual:text(text, x, y, style) end

---@class Store
---@field energy? integer
---@field [string] any
local Store = {}

---Returns amount of the given resource (or total used capacity if nil).
---@param resource? ResourceType
---@return integer
function Store:getUsedCapacity(resource) end

---Returns free capacity for the given resource (or total free capacity if nil).
---@param resource? ResourceType
---@return integer
function Store:getFreeCapacity(resource) end

---Returns total capacity for the given resource (or overall capacity if nil).
---@param resource? ResourceType
---@return integer
function Store:getCapacity(resource) end

---@class Room
---@field name string
---@field energyAvailable integer
---@field energyCapacityAvailable integer
---@field controller? StructureController
---@field storage? StructureStorage
---@field terminal? StructureTerminal
---@field visual RoomVisual
---@field memory table<string, any>
local Room = {}

---Find objects in the room matching a FIND_* constant.
---@param findType FindConstant
---@param opts? { filter?: fun(obj: RoomObject): boolean }
---@return any[]
function Room:find(findType, opts) end

---Queue a construction site at (x, y) or pos for the given structureType. A spawn site takes
---name, or Spawn1, Spawn2 and so on; a name over 100 characters or already used by one of your
---spawns or spawn sites gives ERR_INVALID_ARGS.
---@overload fun(self: Room, pos: RoomPosition|PosLike|RoomObject, structureType: StructureType, name?: string): ScreepsReturnCode
---@param x integer
---@param y integer
---@param structureType StructureType
---@param name? string
---@return ScreepsReturnCode
function Room:createConstructionSite(x, y, structureType, name) end

---Returns the RoomTerrain accessor for this room.
---@return RoomTerrain
function Room:getTerrain() end

---Returns objects of the specified LOOK_* type at (x, y) or pos.
---@overload fun(self: Room, lookType: LookType, pos: RoomPosition|PosLike|RoomObject): any[]
---@param lookType LookType
---@param x integer
---@param y integer
---@return any[]
function Room:lookForAt(lookType, x, y) end

---Returns exit direction constant (FIND_EXIT_TOP/RIGHT/BOTTOM/LEFT) toward targetRoom, or ERR_NO_PATH.
---@param targetRoom string
---@return FindConstant|ScreepsReturnCode
function Room:findExitTo(targetRoom) end

---Create a flag; returns its name (FlagN when none is given) or an error code.
---@overload fun(self: Room, pos: RoomPosition|PosLike|RoomObject, name?: string, color?: integer, secondaryColor?: integer): string|ScreepsReturnCode
---@param x integer
---@param y integer
---@param name? string
---@param color? integer
---@param secondaryColor? integer
---@return string|ScreepsReturnCode
function Room:createFlag(x, y, name, color, secondaryColor) end

---@class RoomEvent
---@field event integer EVENT.*
---@field objectId string
---@field data? table<string, any>

---The room's events from the last tick, or with raw the JSON string.
---@param raw? boolean
---@return RoomEvent[]|string
function Room:getEventLog(raw) end

---Path inside this room from fromPos toward toPos (cut where it leaves the room).
---@param fromPos RoomPosition|PosLike
---@param toPos RoomPosition|PosLike
---@param opts? FindPathOpts
---@return PathStep[]|string
function Room:findPath(fromPos, toPos, opts) end

---@class LookResult
---@field type LookType|"terrain"
---@field terrain? "plain"|"swamp"|"wall"
---@field creep? Creep the object found is under its own type
---@field powerCreep? PowerCreep
---@field structure? Structure
---@field constructionSite? ConstructionSite
---@field source? Source
---@field mineral? Mineral
---@field deposit? Deposit
---@field resource? Resource
---@field energy? Resource a pile of energy, also found as a resource
---@field tombstone? Tombstone
---@field ruin? Ruin
---@field flag? Flag
---@field x? integer
---@field y? integer

---Everything at (x, y) or pos, as {type = t, [t] = object}.
---@overload fun(self: Room, target: RoomPosition|PosLike|RoomObject): LookResult[]
---@param x integer
---@param y integer
---@return LookResult[]
function Room:lookAt(x, y) end

---Everything in a rectangle: result[y][x] = LookResult[], or a flat list with x and y when asArray.
---@param top integer
---@param left integer
---@param bottom integer
---@param right integer
---@param asArray? boolean
---@return table<integer, table<integer, LookResult[]>>|LookResult[]
function Room:lookAtArea(top, left, bottom, right, asArray) end

---Objects of one LOOK_* type in a rectangle: result[y][x] = objects, or a flat list of
---{x, y, [type] = object} when asArray.
---@param lookType LookType
---@param top integer
---@param left integer
---@param bottom integer
---@param right integer
---@param asArray? boolean
---@return table
function Room:lookForAtArea(lookType, top, left, bottom, right, asArray) end
