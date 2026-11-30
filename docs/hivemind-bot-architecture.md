# Bot architecture: continue the current plan

## CPU model: engine guardrail versus bot scheduling

The engine enforces one hard budget per bot turn, with Screeps semantics (`internal/lua/cpu.go`). One CPU is one millisecond of *metered* work: Lua instructions counted by golua plus fixed charges for Go-side API work (object wrapping, `room.find`, `moveTo` and path-search node expansions, the Memory snapshot). Metering rather than timing makes interruption reproducible.

- `Game.cpu.limit` is the per-tick allowance. As on the official server with CPU Unlock (20 CPU plus 10 per GCL level, at most 300), it grows with the bot's GCL, scaled to a base of 2 CPU: 2 + 1 per GCL level, at most 30. The base of 2 stands for Screeps' 20 by effort equivalence: on it a bot can do about the same tasks at the same speed, averaged over hundreds of ticks. It is not a conversion of per-operation costs.
- Unused allowance accrues in `Game.cpu.bucket`, up to 1,000 (Screeps' 10,000 at the same scale). Overspend drains it.
- `Game.cpu.tickLimit = min(50, limit + bucket)` (Screeps' 500 at the same scale) is the hard budget. The whole turn counts against it, including Game preparation before `loop` is called.
- A turn that reaches `tickLimit` is interrupted. Intents it already issued stand; its Memory changes are discarded in place (subtables keep their identity). The private server keeps them; the rollback is a deliberate divergence. Buckets are saved with Memory.
- A wall-clock backstop of twice `tickLimit` plus 10 ms remains for Go calls that stall without charging CPU. Module loading and console commands run under a separate 2 s limit.

Scheduling is the bot's job. The stock bots admit deferrable work while `Game.cpu.getUsed()` is below `Game.cpu.limit` (`bots/starter/process.lua`, `bots/shared/hive.lua`); urgent work and overdue work run regardless, and the bucket absorbs the overspend. `htn.plan(goal, facts, slice)` takes its slice in CPU from the caller (default 0.5); the engine only meters it and stops the search. The charge constants are calibrated against wall time with `cmd/sim-bench`.

The VM's six-turn `screeps.continueOrders(n)` lease extension has been removed; every bot runs `loop` every tick.

## Planner scope: HTN retired from economy staffing and squad choice

Neither embedded bot calls `require('htn')` any more. StarterBot's energy staffing (`bots/starter/energy_plan.lua`) and Raider's wave composition (`bots/raider/raid.lua`) were one-level choices between two or three fixed options with threshold preconditions; both are now plain rules with identical results. Stationary miners and haulers when capacity is at least 550 and a source container exists, otherwise harvesters plus a carrier when needed. The full squad when 420 or more energy is spendable, the two-member squad from 260. The retired `memory.energyPlan` and raid retry fields are cleared on first use. The Go planner (`internal/htn`), its Lua module and type stubs remain for operation-level planning — multi-step work with prerequisites and real alternatives such as expansion, room bootstrap or a siege — beneath a separate layer that chooses which operations to pursue. Spawn sizing and allocation stay as formulas; per-tick creep behavior stays in persistent orders.

## Alignment correction: run role state transitions each tick

The stock bots no longer request the VM's optional six-turn continuation. They run their Lua loop each tick, retaining the economic assignment and admitting background planning separately. Haulers evaluate their current load before resuming a pickup or delivery. The lease measurements below are historical.

In 3,000-tick headless runs, StarterBot delivered 109,181 energy on tick-429427, 86,054 on High TPS and 98,732 on Low TPS (previous lease runs: 83,230, 77,320 and 79,395). Throughput was respectively 164, 179 and 191 TPS. Both bots had zero reported errors. HTN calls were zero on all three replays. The seed-42 known-raid-target control did exercise the raider planner: six calls, twelve methods, two waves, zero budget stops in 3,000 ticks. This comparison establishes use, not a combat advantage over the legacy policy.

## Implementation and acceptance (November 28)

Both embedded bots use `bots/shared/hive.lua`. Lua retains economic assignments in creep memory and runs background layout jobs on a rotating room schedule. Layout drafts serialize their goals and cursor, connect one road destination per slice, and publish on completion. Initial layout geometry is still computed together. At the time the local VM exposed an optional `screeps.continueOrders(n)` extension (since removed): established bots could request up to six subsequent ticks of revalidated work, tower actions and movement before a new full Lua decision.

Measured in 3,000-tick windows with StarterBot at W9N8, Hivemind (raider) at W9N7, autosave every 100 ticks. The baseline is the first-checkpoint implementation. Both builds used the existing local 20 ms guard experiment. Headless values below are single paired runs, not a throughput guarantee. Viewer values are actual runner timings on copies opened in World at Max (1280×800, Xvfb, software Vulkan with two raster threads).

| Save | Headless TPS, baseline → new | Viewer TPS, consecutive complete windows | StarterBot structures completed, baseline → new | StarterBot energy transferred, baseline → new |
|---|---:|---:|---:|---:|
| Tick 429427 | 122 → 513 | 296.5, 250.2 | 121 → 148 | 102,074 → 83,230 |
| High TPS | 136 → 418 | 338.3 | 7 → 12 | 78,115 → 77,320 |
| Low TPS | 136 → 558 | 373.7, 309.1 | 120 → 91 | 95,730 → 79,395 |

Zero reported bot errors in the three headless candidate runs (18,000 bot turns). Headless passes the throughput gate. **The full acceptance gate remains open:** World missed 300 TPS on the tick-429427 replay, and energy throughput and controller upgrades per tick fell. The reduction in decision frequency trades responsiveness for speed; medians below 1 ms do not imply full decision turns are below 2 ms. On Low TPS StarterBot's build progress fell from 29,523 to 22,723 and spawns from 78 to 70. Target the delays at refill/delivery transitions before lengthening leases. `-outcomes` now reports actual energy transferred, construction progress, structure completions, upgrade progress and spawn completions, in addition to action counts and latency percentiles. The older checkpoint below records the first migration stage.

**Decision proposed:** adopt Mirroar Hivemind’s process scheduling and persistent creep orders in the embedded Lua bots. Give each bot a working target of **2 ms per turn**. The acceptance target is **300 sustained simulation TPS with productive colonies**. First implementation slice: the builder in W9N8, from the replay starting at tick 429427.

## What we are borrowing

Source: [Mirroar/hivemind, revision dcad7a7](https://github.com/Mirroar/hivemind/tree/dcad7a76de39a40e41fbbbe030ea7520d544ce19). These are distinct mechanisms:

| Upstream source | What it actually does | Local design |
|---|---|---|
| [Main loop](https://github.com/Mirroar/hivemind/blob/dcad7a76de39a40e41fbbbe030ea7520d544ce19/src/main.ts) and [kernel](https://github.com/Mirroar/hivemind/blob/dcad7a76de39a40e41fbbbe030ea7520d544ce19/src/hivemind.ts) | The caller offers processes in explicit order. `runProcess` checks interval, priority/bucket policy and `shouldRun`, records last run and CPU cost, and checks an 85%-of-tick-limit brake **before** starting work. | Use a small cooperative Lua kernel with stable process IDs and explicit run order. Admission does not interrupt a running function. Every expensive task must itself be bounded. |
| [Creep manager](https://github.com/Mirroar/hivemind/blob/dcad7a76de39a40e41fbbbe030ea7520d544ce19/src/creep-manager.ts) and [builder role](https://github.com/Mirroar/hivemind/blob/dcad7a76de39a40e41fbbbe030ea7520d544ce19/src/role/builder.ts) | The manager dispatches roles, staggers throttling and records role cost. The builder keeps its mode and `memory.order.target`, selecting a target when the order is missing, invalid or needs reprioritization. | Persist the assignment; issue the next action every eligible tick. Separate changing the order from changing the route used to carry it out. |
| [Room planner](https://github.com/Mirroar/hivemind/blob/dcad7a76de39a40e41fbbbe030ea7520d544ce19/src/room/planner/room-planner.ts) | Planning has its own admission checks and advances in steps within a CPU allowance. An active room plan can outlive a planning pass. | Execute the last valid plan while its replacement is computed. Save a cursor between slices; publish a replacement only when complete. |

## Local tick contract

1. **Observe what changed.** Refresh a room-level snapshot once per tick as needed. Share construction candidates, energy suppliers and current threats among creeps. A disappearing site, newly available spawn or new threat marks the relevant decision for review. Use staggered periodic checks where no change notification exists.
2. **Continue orders first.** Store a compact, versioned order under `Memory.creeps[name]`: action, target ID, target room and action range. Resolve live objects each tick. A builder in range with energy issues `build` immediately. Running out of energy changes its immediate task to refilling; it can retain the site. Completion, target loss or an urgent defense override can invalidate the assignment. For an unseen remote room, lack of a visible object alone is not proof of loss.
3. **Repair only the failed part.** Record the expected next position and check actual movement next tick; an accepted move intent is not progress. Distinguish fatigue, temporary traffic, an incomplete path with usable steps, and no path. Keep a valid job across a short blockage. Bound search operations, memoize a failed route request with a retry tick, and increase the delay for identical failures. Movement or a relevant room change can release the retry early. After repeated failed retries, release the target for reassignment and temporarily suppress that creep–target pairing. Workers request action range; a miner needing an exact standing tile requests range zero. Keep the engine’s existing route cache disposable.
4. **Spend the remaining budget on decisions.** Offer emergency defense and essential actions first; then unassigned workers, spawning/hauling decisions, and finally scouting, layouts and expansion. Key tasks by purpose and room (e.g. `roster:W9N8`); multiple creeps request the same task only once. Track next eligible tick, last run, cost estimate and deferred age. Rotate rooms/creeps within a priority and advance a cursor so the same colony is not always last. Recheck the deadline between slices; estimates guide admission but never make an unbounded search safe.

**Budget accounting:** 300 TPS allows 3.33 ms wall time per simulation tick. The bots overlap; the slower bot determines when the world can advance. With about 0.8 ms measured outside bots, start with 2 ms **including Game refresh and Lua execution**, then measure the headroom. (Superseded by the CPU model above: the bucket is now real and the hard budget is `tickLimit`.) If refresh plus essential actions alone exceed budget, profile the Go/Lua binding cost before further throttling strategy.

## Delivery and review gates

| Slice | Implementation | Evidence before advancing |
|---|---|---|
| 1. Reproducible baseline | Extend `cmd/sim-bench` to collect action outcomes, colony output, bot percentiles, terminations and search counts. Record bot programs **and** rooms. | Replay High TPS, Low TPS, and the tick-429427 save with StarterBot in W9N8 and Hivemind running raider in W9N7. Preserve input files. Report the unmodified baseline. |
| 2. One persistent order end to end | Convert the builder in `bots/starter/roles.lua`. Trace `builder_428308` before changing policy: initial search, fallback, move intent, next position and construction progress. Add order validation, bounded retries and a room-shared site list. | The same builder previously searched 436 times from the same tile in 600 ticks. Demonstrate progress on its site or useful reassignment, bounded searches, and recovery when a temporary obstruction clears. A lower search count by itself is insufficient. |
| 3. Kernel and room work | Replace unconditional work in `bots/starter/main.lua` and `colony.lua` incrementally. Start with roster and construction planning; split large scans into resumable slices. Keep last valid roster usable by spawns. | A due emergency runs ahead of background work. Under sustained load every room receives service. Save/reload mid-plan resumes safely. Old saves with no order or cursor initialize lazily, without discarding role memory. |
| 4. Remaining roles and second bot | Migrate hauling, mining and upgrading, then remote/defense roles. Share scheduling and order primitives with `bots/raider`; retain its distinct raid policy and existing planning budgets. Rebuild ephemeral indexes after a VM reset. | No duplicate room scans per decision, no repeated pioneer placement on the same occupied tile, no exact-tile regression for miners, and both bots continue to spawn, move and respond to threats. |
| 5. Throughput and gameplay acceptance | Compare baseline and candidate in alternating order on the same machine: 600-tick diagnostic windows, then at least 3,000 consecutive ticks per save. Keep autosave every 100 ticks. Repeat in the viewer at Max. | Use runner wall-clock TPS, not the toolbar estimate. Target ≥300 TPS per sustained run, zero terminated turns, and report p50/p95/p99 bot time, deferred age by room, and work left unfinished. Compare energy delivered, build/upgrade progress, spawn completions and defense outcomes **per simulated tick** against baseline. Investigate regressions before declaring success. |

Keep profiling and comparison counters outside bot decision-making. Persist strategic state as plain Lua data (IDs, positions, versions, cursors); never persist live object wrappers. Ship each role conversion separately so replay results identify which change improved or degraded colony behavior.

## First implementation checkpoint

The starter builder now retains build/repair orders through refills. Three failed attempts suppress the target for that creep for 50 ticks; assignment can use a bounded multi-goal search to find reachable replacement work. A successful movement intent is checked against actual displacement next tick. Spawn decisions continue using the last roster while a room-local process schedules roster refreshes; threat, RCL and capacity changes bypass its normal interval.

Reproduce the builder check on a copy of the tick-429427 save:

```sh
go run ./cmd/sim-bench -state "$SAVE" -home W9N8 -rival W9N7 -ticks 3000 \
  -autosave-every 100 -report 0 -trace-creep builder_428308 -outcomes
```

`-trace-creep` reports movement, searches after route reuse misses, fallback results and successful actions. `-outcomes` reports turn percentiles, errors, and **action counts**, not energy units. Both switches are optional and carry measurement overhead. Windows below are single baseline/candidate pairs, not averages. Both binaries included the same pre-existing experimental 20 ms VM limit.

| 3,000-tick headless replay | Baseline TPS | Candidate TPS | StarterBot build actions, before → after |
|---|---:|---:|---:|
| Tick 429427 | 111 | 112 | 1,602 → 1,761 |
| High TPS | 130 | 132 | 423 → 315 |
| Low TPS | 129 | 134 | 1,629 → 1,674 |

In the first world the traced builder went from 436 unsuccessful fallback searches, zero movement and zero work to 70 route attempts, three empty results, 146 tile changes and 13 build actions before expiry. **The builder recovery gate passed. The throughput and colony-output gates have not.** In particular the High TPS construction count fell, and four 20 ms timeouts occurred in the candidate tick-429427 replay. Before migrating more roles, compare completed structures and construction progress (counts alone do not measure work volume), then address refill/delivery orders and binding/role costs. Full resumable layout planning, raider migration, and live-viewer acceptance remain open.
