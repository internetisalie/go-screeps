-- build_plan.lua: a builder's trip as tasks for the planner (docs/htn.md). The order of a task's
-- methods is the builder's preference; agent.lua gathers the facts of FETCH and builder_orders.lua
-- those of WORK, and they carry the steps out.

local htn <const> = require("htn")
local Plans <const> = require("plans")

local step <const> = Plans.step

---@class BuildPlan
local M = {}

local LOAD <const> = { load = 1 }

local fetch <const> = htn.compound("fetch",
    { step("storage", LOAD, "storage") },
    { step("pile", LOAD, "pile") },
    { step("container", LOAD, "container") },
    { step("scraps", LOAD, "scraps") }, -- small piles
    { step("spare", LOAD, "spare") },   -- a full spawn's energy, with nothing to spawn
    { step("source", LOAD, "source") })

---Fetch a load of energy and use it. An upgrader's is the same.
M.TRIP = htn.compound("trip",
    { fetch, step("work", {}, "load") })

---Use the load: build, repair what is worn, then raise ramparts; with none of it to do, upgrade the
---controller.
M.WORK = htn.compound("work",
    { step("build", {}, "build") },
    { step("repair", {}, "repair") },
    { step("rampart", {}, "rampart") },
    { step("upgrade", {}) })

return M
