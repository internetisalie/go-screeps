---@meta
--- The scenario-test module (internal/lua/scenario.go). It exists only in scenario files run by
--- cmd/scenario or TestScenarios, as the global `sim` and as require("sim"); bots never see it.

---@class SimRoomOpts
---@field rows? string[] Terrain, one string per row: '#' wall, '~' swamp, anything else plain. Corners are always walls.
---@field controller? integer[]|false Controller at {x, y} (default {25, 25}); false for none.
---@field sources? integer[][] A full source at each {x, y}.
---@field minerals? table[] A mineral at each {x, y, amount=, type=}: hydrogen by default, and amount 0 is depleted.

---@class SimBotOpts
---@field level? integer The controller's level, 1 to 8 (default 1).
---@field spawn? integer[] Moves the spawn to {x, y}; sim.bot only.

---@class SimCreepSpec
---@field user string Owner; created when unknown, so a user with no bot works as a passive hostile.
---@field room string
---@field x integer
---@field y integer
---@field body BodyPartType[]
---@field name? string
---@field memory? table Written to Memory.creeps[name] of the owner's bot.
---@field ttl? integer Ticks to live (default a full lifetime).
---@field energy? integer Energy it carries.

---@class SimStructureSpec
---@field user string
---@field room string
---@field x integer
---@field y integer
---@field type StructureType
---@field energy? integer
---@field store? table<ResourceType, integer>

---@class SimCreepState
---@field room string
---@field x integer
---@field y integer
---@field fatigue integer
---@field hits integer
---@field user string
---@field boosts table<string, integer> boosted parts by compound
---@field store table<ResourceType, integer> what it carries

---@class sim
sim = {}

---Add a room. Every edge tile that is not a wall is an exit.
---@param name string
---@param opts? SimRoomOpts
function sim.room(name, opts) end

---Attach bot code ("starter" or "raider") for user, claiming room's controller and placing Spawn1;
---opts.level sets the controller's level (default 1).
---@param user string
---@param code string
---@param room string
---@param opts? SimBotOpts
function sim.bot(user, code, room, opts) end

---Generate the sector holding room as a New World does, its highways included. It comes before
---any other room.
---@param spec {room: string, seed?: integer} seed is 42 by default
function sim.world(spec) end

---Build every attached bot's first room out with the bots' own planners, then stock its storage.
---From rcl 4 each colony also gets its hub creep unless hub is false.
---@param spec? {rcl?: integer, gcl?: integer, energy?: integer, mineral?: integer, hub?: boolean} 7, 5, 200,000 and 20,000 by default
function sim.develop(spec) end

---Give user's bot a further room: its controller and a spawn.
---@param user string
---@param room string
---@param opts? SimBotOpts
function sim.claim(user, room, opts) end

---Add resources to the room owner's storage, or its terminal when it has none.
---@param room string
---@param amounts table<ResourceType, integer>
function sim.stock(room, amounts) end

---Set the room's mineral to hold amount; 0 is mined out.
---@param spec {room: string, amount: integer}
function sim.mineral(spec) end

---Send invaders in on the open edge nearest (x, y).
---@param spec {room: string, x: integer, y: integer, kinds: string[], boosted?: boolean} kinds such as "smallMelee" and "bigHealer"
---@return integer count how many entered
function sim.raid(spec) end

---Place a finished structure, skipping the construction rules.
---@param spec SimStructureSpec
---@return string id
function sim.structure(spec) end

---Drop energy on a tile; a container there takes what fits.
---@param spec {room: string, x: integer, y: integer, amount: integer}
---@return string id
function sim.resource(spec) end

---Place the highway room's type of deposit, on the open tile nearest the middle with no x and y.
---@param spec {room: string, x?: integer, y?: integer, harvested?: integer} harvested is how much it has given already
---@return string id
---@return integer x
---@return integer y
function sim.deposit(spec) end

---Place a power bank, on the open tile nearest the middle with no x and y.
---@param spec {room: string, x?: integer, y?: integer, power?: integer, hits?: integer} power is 1,000 and hits POWER_BANK.HITS by default
---@return string id
---@return integer x
---@return integer y
function sim.powerBank(spec) end

---Place an NPC order at a fixed price in credits.
---@param spec {type: "buy"|"sell", resource: ResourceType, price: number, amount: integer, room: string}
---@return string id
function sim.order(spec) end

---What a bot's user holds, after giving it add credits.
---@param user string
---@param add? number
---@return number credits
function sim.credits(user, add) end

---The power a bot's user has processed, after adding add; it sets the user's GPL.
---@param user string
---@param add? integer
---@return integer power
function sim.power(user, add) end

---Place a full-health creep, with a fresh lifetime unless spec.ttl says otherwise.
---@param spec SimCreepSpec
---@return string name
function sim.creep(spec) end

---Place a construction site.
---@param spec {user: string, room: string, x: integer, y: integer, type: string}
---@return string id
function sim.site(spec) end

---Run n ticks (default 1): every bot's turn, then the engine. A bot runtime error fails the test.
---@param n? integer
function sim.tick(n) end

---The creep named name, or nil when it is gone.
---@param name string
---@return SimCreepState|nil
function sim.get(name) end

---The creep named name; the test fails when it is gone.
---@param name string
---@return SimCreepState
function sim.must(name) end

---@class SimStructure
---@field type string the structure type; for a construction site, the structure it will be
---@field x integer
---@field y integer
---@field site boolean whether it is a construction site
---@field store table<string, integer> what the structure holds
---@field level? integer a factory's level once it has one

---A room's structures and construction sites, sorted by position.
---@param room string
---@return SimStructure[]
function sim.structures(room) end

---A copy of user's bot Memory, after merging patch's top-level keys into it.
---@param user string
---@param patch? table
---@return table
function sim.memory(user, patch) end

---Game.time as the bots see it.
---@return integer
function sim.time() end

return sim
