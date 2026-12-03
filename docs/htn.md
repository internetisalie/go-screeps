# HTN planner

The hierarchical task network planner that bot code reaches with `require('htn')`: what it does, its Lua
API, and how its search is budgeted against the turn's CPU. For bot authors deciding whether to plan with it
and for anyone changing `internal/htn` or its binding.

**Status (2026-12-03):** the planner, its Lua module and type stubs exist and are tested in Go. Neither
embedded bot uses it: both former uses were replaced by plain rules on 2026-11-28 (`d13bef5`). It is kept for
operation-level planning (expansion, room bootstrap, a siege), which no bot does yet.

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
| `htn.plan(goal, facts[, slice])` | An array of `{name=, args=}` steps, or `nil`. `slice` is the CPU to spend (default 0.5). |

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
empty table is a successful empty decomposition, and `nil` means no plan — either none exists or the slice ran
out. Lua cannot tell those apart; the bot's telemetry can (below).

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
- **Stopping.** Running out of the allowance (or reaching the turn's wall-clock backstop) cancels the search
  with `ErrPlanningBudget`; `htn.plan` returns `nil` and the turn continues normally. Other terminations, such as
  the inherited memory limit, fail closed: they terminate the turn (`TestPlanningPreservesErrors`).
- **Telemetry.** Each VM counts calls, CPU units, methods tried and budget stops (`PlanningStats`, reported
  through `internal/lua/telemetry.go`). `cmd/sim-bench` prints them for any bot with at least one call.

`internal/lua/planning_budget_test.go` checks that a looping callback is stopped without running its sibling
and that the bot can still spawn that tick, that allowances shrink with prior spending, and that the parent
limit is still enforced afterwards.

## Open

- No bot uses the planner, and no test exercises `require('htn')` from Lua since the Lua-level test was
  removed with the pilot in `d13bef5`; the Go search and the budget scope are tested directly.
- The intended use — an operation layer that picks multi-step operations with prerequisites and real
  alternatives, above per-tick creep orders — has not been designed.

## History

- 2026-11-27 — `0d882a5` added the planner and Lua binding, following a plan to search in Go, cancel through
  a child context, and pilot it on raider squad assembly. The per-call ceilings were then 50,000 units and
  8 ms with a 20,000-unit and 2 ms reserve.
- 2026-11-27 — `20c0747` raider pilot: choose a three-creep or a cheaper two-creep squad while protecting the
  energy for a replacement harvester. The recorded 3,000-tick comparison against the legacy policy
  (`sim-bench -legacy-raid`) showed no harvester shortfalls on seeds 42 and 43 (legacy: 2 and 1) and no budget
  stops, with fewer waves launched on seed 42 (2 against 3). Not re-measured since.
- 2026-11-28 — `615d9a6` also planned the starter's energy staffing with it.
- 2026-11-28 — `d13bef5` replaced both uses with plain rules giving the same results on every input checked:
  each was a one-level choice between two or three fixed options with threshold preconditions. See
  [bots](bots.md) (`bots/starter/energy_plan.lua`, `bots/raider/raid.lua`).
- 2026-11-28 — `4c73f71` made the slice a CPU amount chosen by the caller (default 0.5) under the metered CPU
  model, replacing the fixed ceilings.
