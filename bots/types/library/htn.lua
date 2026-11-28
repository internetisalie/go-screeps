---@meta
---Opaque handle returned by the native planner's task constructors.
---@class HTNTask

---@alias HTNFacts table<string, integer>

---@class HTNStep
---@field name string
---@field args HTNFacts

---@class HTNModule
local htn = {}

---Missing facts are zero. Preconditions are inclusive lower bounds; effects are additive.
---@param name string
---@param minimum HTNFacts
---@param delta HTNFacts
---@param args? HTNFacts
---@return HTNTask
function htn.primitive(name, minimum, delta, args) end

---Methods are considered in argument order; tasks in each method run in sequence.
---@param name string
---@param ... HTNTask[]
---@return HTNTask
function htn.compound(name, ...) end

---Only available during a tick. No partial plans are returned.
---Planning stops at `slice` CPU (default 0.5) and returns nil.
---@param goal HTNTask
---@param facts HTNFacts
---@param slice? number CPU to spend on this search
---@return HTNStep[]|nil steps
function htn.plan(goal, facts, slice) end

return htn
