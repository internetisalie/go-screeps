---@meta
--- The scenario-test module (internal/lua/scenario.go). It exists only in scenario files run by
--- cmd/scenario or TestScenarios, as the global `sim` and as require("sim"); bots never see it.

---@class SimRoomOpts
---@field rows? string[] Terrain, one string per row: '#' wall, '~' swamp, anything else plain. Corners are always walls.
---@field controller? integer[]|false Controller at {x, y} (default {25, 25}); false for none.
---@field sources? integer[][] A full source at each {x, y}.

---@class SimCreepSpec
---@field user string Owner; created when unknown, so a user with no bot works as a passive hostile.
---@field room string
---@field x integer
---@field y integer
---@field body BodyPartType[]
---@field name? string
---@field memory? table Written to Memory.creeps[name] of the owner's bot.
---@field ttl? integer Ticks to live (default a full lifetime).

---@class SimCreepState
---@field room string
---@field x integer
---@field y integer
---@field fatigue integer
---@field hits integer
---@field user string
---@field boosts table<string, integer> boosted parts by compound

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
---@param opts? {level?: integer}
function sim.bot(user, code, room, opts) end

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

---@class SimStructure
---@field type string the structure type; for a construction site, the structure it will be
---@field x integer
---@field y integer
---@field site boolean whether it is a construction site
---@field store table<string, integer> what the structure holds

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
