# HTN planner

The hierarchical task network planner that bot code reaches with `require('htn')`: what it does, its Lua
API, and how its search is budgeted against the turn's CPU. For bot authors deciding whether to plan with it
and for anyone changing `internal/htn` or its binding.

**Status (2026-12-25):** the starter's haulers and builders plan each trip with it (`bots/shared/haul_plan.lua`,
`build_plan.lua`), and upgraders the energy they fetch.

## What it is

An ordered, first-feasible task decomposition over integer facts, adapted from
`sim/internal/activity` (`internal/htn/planner.go` `Plan`). A goal is a task; a task is either

- **primitive**: a name, inclusive minimum facts (preconditions), additive fact changes (effects) and
  optional integer arguments; or
- **compound**: one or more methods, each an ordered list of tasks.

The planner expands tasks depth first. For a compound task it tries methods in order and keeps the first one
with which the **whole remaining** task list can still be completed, so a later failure reopens an earlier
choice (`internal/htn/planner_test.go` `TestReopenChoiceOnDownstreamFailure`). Effects are applied to a copy of
the facts per branch; backtracking restores the earlier state. Absent facts count as zero.

Search is declarative: there are no Lua callbacks during planning, so a plan cannot issue game intents or
read live objects. The bot supplies a snapshot of facts and acts on the returned steps itself.

## Lua API

`require('htn')` returns one module table per bot VM (`internal/lua/htn.go` `htnModule`, dispatched in
`internal/lua/loader.go` `luaRequire`). Types are in `bots/types/library/htn.lua`.

| Function | Returns |
|---|---|
| `htn.primitive(name, minimum, delta[, args])` | An immutable task handle. `minimum`, `delta` and `args` are tables of integer facts. |
| `htn.compound(name, method1, method2, ...)` | A task handle. Each method is an array of task handles. |
| `htn.plan(goal, facts[, slice])` | An array of `{name=, args=}` steps, or `nil` and why: `"none"` or `"budget"`. `slice` is the CPU to spend (default 0.5). |

```lua
local htn = require('htn')
local large = htn.primitive('spawn', {energy=400}, {energy=-400}, {budget=400})
local small = htn.primitive('spawn', {energy=250}, {energy=-250}, {budget=250})
local replacement = htn.primitive('reserve', {energy=200}, {})
local goal = htn.compound('prepare', {large, replacement}, {small, replacement})

-- In loop:
local steps = htn.plan(goal, {energy=500}, 0.5)
-- {{name='spawn', args={budget=250}}, {name='reserve', args={}}}
```

Define tasks at module load; `htn.plan` raises an error outside a tick. Only complete plans are returned: an
empty table is a successful empty decomposition, and `nil` means no plan. The second result says why: `"none"`
when no method can be completed from the facts, so asking again needs other facts; `"budget"` when the CPU ran
out first, so the same question may be answered with more.

**Structural limits** (each raises a Lua error):

| Limit | Value |
|---|---|
| Facts per table | 64, integer values, keys up to 64 bytes |
| Task name | 64 bytes |
| Methods per compound | 1–32 |
| Tasks per method | 32 |
| Search nodes per plan | 1,000 |
| Depth | 100 (so a cyclic task graph fails, `TestCycleBound`) |
| Fact arithmetic | `int64` overflow is an error |

## Haulers

A hauler's trip is one task, `TRIP`: collect a load, then deliver it. The methods of `collect` are its sources
in order of preference ([bots](bots.md), "Hauler energy"); those of `DELIVERY`, planned once it is loaded, are a store
that needs energy, a worker, or waiting. `haulers.lua` gathers the facts (`collectable`, `deliverable`: which targets there
are, and whether spawns are low and the storage stocked) and carries out the first step as a `Hive` job. The
planner sees whether a kind of target exists; which one of its kind is the finder's choice.

With a part-load, a target counts only when topping up there is worth the way (`worthTopUp`): it must add at least as much energy
a tick, over the detour, as setting off home now brings on the round trip. With none left the plan is to deliver.

It plans again when the job ends, not every tick, and on the tick it ends: a creep acts and moves in one tick, so once
a hauler has filled up or delivered it plans from the load it will have and sets off (`lookAhead`, `Hive.aim`). With
a part-load taken it waits for the next tick, as a source container fills again under its miner. `Memory.plans.hauler` counts the plans `made`, by first step
(or `budget` when the CPU ran out: the hauler then waits a tick, or was [held back](bots.md#bucket-policy)), and `ended`, by reason:

| Reason | The job ended because |
|---|---|
| `done` | the hauler is loaded, or empty |
| `served` | the target has nothing left, or no room |
| `gone` | the target no longer exists |
| `review` | it is 15 ticks old, so a better one may exist |
| `refused` | the target could not be reached or used |
| `misjudged` | the load was not the one foreseen, as when another creep got there first |
| `changed` | a better step came up (workers) |
| `blocked` | three failures in a row to reach the site (builders) |

`sim-bench -outcomes` prints them (`internal/lua/plan_counts.go`). A plan takes about 0.003 CPU.

## Builders

A builder's trip (`TRIP`) is to fetch a load of energy, then use it (`WORK`). The methods of `fetch` are the places to
take energy in order of preference ([bots](bots.md), "Worker energy"); upgraders fetch theirs with it too, once the
controller has none for them. `CreepAgent:fetchEnergy` asks again when the job ends or is 15 ticks old, and plans round a step that is
refused; a plan counts as made when the step or its target changes (`memory.step`).

`WORK` is to build, repair, raise ramparts, or upgrade the controller with nothing else to do. The best candidate of
each kind is `builder_orders.lua`'s choice, and the plan's first step becomes the builder's order
([bots](bots.md#builder-orders-botssharedbuilder_orderslua)), which stands until the site is done or given up. A remote
builder plans like this at home; in the remote room its work is still written by hand.

## Budget rules

The bot decides how much CPU a search may spend; the engine only meters it and stops it
(`internal/lua/planning_budget.go`). The turn's own budget is described in
[engine](engine.md#cpu-model).

- **Allowance.** A call may spend `min(slice, remaining − reserve)`, where `remaining` is what is left of
  this turn's `tickLimit` and `reserve` is 20,000 metered units (about 0.29 CPU at 70,000 units per CPU) kept
  for the bot to act on the result. Each call is measured against what is left of the turn, not a fresh
  budget, so a second call sees the first one's spending. If the allowance is zero, the search is not
  entered.
- **Metering.** The search runs in a nested golua context with that CPU limit. Native work is charged before
  it is done: 16 units per node, `8 + len(method) + len(rest)` per method tried, a size-proportional charge per
  primitive, 16 per fact read, and `8 + 4n` to export the plan. Everything spent is charged to the turn.
- **Stopping.** Running out of the allowance cancels the search
  with `ErrPlanningBudget`; `htn.plan` returns `nil, "budget"` and the turn continues normally. Other terminations, such as
  the inherited memory limit, fail closed: they terminate the turn (`TestPlanningPreservesErrors`).
- **Telemetry.** Each VM counts calls, CPU units, methods tried and budget stops (`PlanningStats`, reported
  through `internal/lua/telemetry.go`). `cmd/sim-bench` prints them for any bot with at least one call.

`internal/lua/planning_budget_test.go` checks that a looping callback is stopped without running its sibling
and that the bot can still spawn that tick, that allowances shrink with prior spending, and that the parent
limit is still enforced afterwards.

## Open

- A plan looks one stop ahead: its first step is carried out, and the rest is planned again on the way. Longer trips
  and the tiers above are the [Roadmap](README.md#roadmap)'s.
