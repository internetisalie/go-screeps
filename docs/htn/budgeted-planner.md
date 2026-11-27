# Budgeted HTN planner implementation plan

Lua bots define tasks and methods; Go searches for a feasible sequence of tasks. The tick controller decides how much of the remaining tick to spend on search, reserving enough CPU and time for creep actions. Budget exhaustion cancels the planning context. The planner returns only its search result; the controller can inspect `context.Cause(planCtx)` to learn why search stopped.

## 1. Prove cancellation across Go and Lua

Start in `internal/lua`. The tick sandbox in `sandbox.go` enforces both golua CPU units and elapsed milliseconds. A Go context alone cannot interrupt a Lua callback that never returns.

- At the start of each planning call, compute a CPU allowance and a time allowance from the resources **remaining in this tick**. For each, use the smaller of the per-call cap and the amount left after the execution reserve. If either allowance is zero, cancel the child context before entering the planner. Handle zero explicitly: `vm.contextDef(0)` selects the default limit.
- Pair the Go child context with a nested golua resource context on the VM's owning thread. Go search observes `ctx.Done()`; the nested VM limit can interrupt a running callback. When the planning slice is exhausted, record `ErrPlanningBudget` as the child context's cancellation cause. Preserve ordinary Lua errors and parent tick termination as distinct events.
- Charge work to the parent tick exactly once. A second call must see the first call's consumption.

**Acceptance test:** a looping Lua method exhausts the planning slice. The child context carries the budget cause, no sibling method runs, and the bot can still issue a creep command that tick. In a separate test, exhaust the parent budget and verify that the planning boundary does not swallow parent termination.

## 2. Adapt the Go search from `sim`

Create `internal/htn` in `go-screeps`, using `~/Documents/src/sim/internal/activity/{planner,task}.go` as the starting point. Keep ordered decomposition, primitive preconditions, predicted effects, and backtracking. Use branch-local planning state in place of `sim`'s concrete `WorldState`. Keep pacing and telemetry policy in the caller.

An inapplicable method permits the next method; cancellation stops the entire search. Check the context before expanding a node, before invoking a method, after a callback returns, and before publishing a plan. Publish only complete plans. The context owner can distinguish cancellation from an exhaustive search with no solution by inspecting the cause before cleanup.

Meter native work before performing it: node expansions, method attempts, state copies, and plan export. Scale charges for copies and export with their size. Connect the Go meter to `t.RequireCPU` in the Lua adapter; golua already meters Lua instructions. Keep structural limits for deep or cyclic task graphs.

**Acceptance test:** the preferred method spends hypothetical energy, then fails a later prerequisite. Its sibling sees the original balance and succeeds. Cancel at the same branch boundary and verify that the sibling is never entered.

## 3. Expose planner types to Lua

Add an `htn` module in `internal/lua` and type declarations in `bots/types/`. Expose Go-backed primitive tasks, compound tasks, ordered methods, and a planning entry point. Register task definitions per VM and supply a fresh snapshot of visible game state for each search.

Planning callbacks operate on hypothetical facts. They must not issue live intents: backtracking can undo a predicted energy deduction, but not a spawn request. Export completed plans as plain task names and arguments suitable for `Memory`. Replace the active operation only after the full plan is available. Following interruption, the executor can continue its previous operation if its preconditions still hold.

## 4. Pilot with Raider squad assembly

Start in `bots/raider/colony.lua`. Give Raider two methods: assemble its preferred squad or assemble a smaller viable squad. Both must protect the energy needed for a replacement harvester. Let the existing executors spawn and control creeps, and advance the operation when the bot observes a step's completion.

Compare the pilot with the current Raider in `cmd/sim-bench` on matched scenarios. Record planning units, methods tried, cancellation causes, successful squad assemblies, and missed economy replacements. Use those measurements to tune the execution reserve and native charge weights.

**Ship criterion:** Raider finds a feasible fallback squad without compromising harvester replacement, and even a costly planning callback can be interrupted while leaving the bot enough budget to execute its next creep action.
