-- haul_plan.lua: a hauler's trip as tasks for the planner (docs/htn.md). The order of a task's
-- methods is the hauler's preference; haulers.lua gathers the facts and carries the steps out.

local htn <const> = require("htn")
local Plans <const> = require("plans")

local step <const> = Plans.step

---@class HaulPlan
local M = {}

local LOAD <const> = { load = 1 }

-- Where to collect. A stocked storage comes first while spawns and extensions are under half full: it
-- refills them at once with full loads, where dropped piles and the source containers refill them a
-- part-load at a time at the sources' rate, and a big creep waits on them. The piles wait: they
-- decay slowly. Over half full it comes after the piles, and still before the source containers.
local collect <const> = htn.compound("collect",
    { step("refill", LOAD, "low", "critical", "stocked") },
    { step("pile", LOAD, "pile") },
    { step("tomb", LOAD, "tomb") },
    { step("stocked", LOAD, "critical", "stocked") },
    { step("source", LOAD, "source") },
    { step("scraps", LOAD, "scraps") }, -- small piles, once no container has energy
    { step("storage", LOAD, "critical", "stored") },
    { step("container", LOAD, "critical", "container") })

---Collect a load and deliver it; with nothing to collect, deliver a part-load, or else wait.
M.TRIP = htn.compound("trip",
    { collect, step("deliver", {}, "load") },
    { step("leave", {}, "load"), step("deliver", {}, "load") },
    { step("park", {}) })

---Bring the load to a store that needs it, or to a worker, or wait for one.
M.DELIVERY = htn.compound("delivery",
    { step("store", {}, "store") },
    { step("worker", {}, "worker") },
    { step("park", {}) })

return M
