# go-screeps documentation

The design documentation for go-screeps: how the engine, the bot runtime, the bots and the viewer work
today, and where the engine still differs from Screeps. Start with the root [README](../README.md) for
building and running; read these when changing the code.

**Status (2026-12-22):** each document describes the current code and ends with its open work. The
[Roadmap](#roadmap) orders the work across them.

## Documents

| Document | Covers |
| --- | --- |
| [engine.md](engine.md) | The simulation and the Lua runtime: tick order, intents, reproducible replays, the sandbox, the CPU model, NPCs, world generation, saves, `cmd/sim-bench`. |
| [engine-parity.md](engine-parity.md) | Row-by-row audit of go-screeps against the reference Screeps engine: what matches, what differs and how much it matters. |
| [npc-scripts.md](npc-scripts.md) | Running the invaders or source keepers from a Lua script, and the `npc` API. |
| [bots.md](bots.md) | The embedded `starter` and `raider` bots, `bots/shared/hive.lua`, the type definitions and the Lua scenario tests. |
| [htn.md](htn.md) | The budgeted HTN planner behind `require('htn')`. |
| [strategy.md](strategy.md) | Bots composed of strategy modules with an arbiter for spawning: the composer, the starter and raider as modules, mixes, and comparing compositions in `sim-bench` and in the viewer's New World dialog. |
| [industry.md](industry.md) | Plan: moving go-screeps from combat to industry, phase by phase. |
| [world.md](world.md) | A local world generated whole at launch, of a chosen size, grown north-west from W0N0, the same however it is viewed. |
| [ui.md](ui.md) | The viewer, page by page, against its storyboards. Code structure is in [internal/ui/README.md](../internal/ui/README.md). |
| [ui-use-cases.md](ui-use-cases.md) | The viewer's use cases in MoSCoW priority, with what is built. |
| [gowaku-tips.md](gowaku-tips.md) | How the viewer uses gowaku: state, dialogs, layout traps, styling, shaders, gowakutest. |
| [quality.md](quality.md) | Code quality: known defects with their reproductions, the coverage and complexity baseline, and where the code should be separated. |

## Roadmap

**Goal.** go-screeps is one person's sandbox for exploring planning and simulation. It is finished
when it demonstrates the layered planning and the technologies that sim (`~/Documents/src/sim`) is
built to show, in bots that play well locally: they win matches, run a full economy and expand to
further rooms. Engine rules match the reference as closely as the architecture allows.

**Why here.** sim plans on three tiers, each on its own cadence (its
`docs/architecture/patterns/planning-horizons.md`): tactical (every tick: the plan runner replans
when a precondition fails or the plan runs out), operational (staggered epochs: goals for an agent or
group) and strategic (long epochs or major events). Goals flow down and progress flows up; a goal not
refreshed expires; a lower tier never waits on the one above; only the tactical tier runs inside the
frame budget. sim has the planner and the epoch gate; plan repair and its population-scale checks
(hundreds of agents over long runs, watching for oscillation) are not done, the checks for want of an
environment that can run them. go-screeps is single-process, deterministic and tick-based, which is
that environment. sim's transport (actors, Watermill, NATS, the outbox) has no counterpart in a Lua
sandbox and is not carried over; the planning tiers, frame budgets, determinism and replay, telemetry
and the engineering contract are.

**Measure.** Each planning step is compared with `sim-bench -measure` against the reactive starter
(matches won, controller level, rooms held): the planning has to beat what it replaces.

The work, in order. `CQ-` items are in [quality.md](quality.md#open):

1. **Foundations.**
   - The loom engineering contract (`~/Documents/src/loom/loom-base/contracts`: `default.md`,
     `go/base.md`, `go/archetype/desktop.md`, `go/tech/golua.md`, `go/tech/gowaku.md`), which `.loom.yml`
     composes: every commit's lint, vet and test results recorded as SARIF and CTRF with `loom-cli`,
     nothing counted or excluded by hand (it needs `loom-cli` and the object store's credentials on the
     CI runner), and the tests that order events by `time.Sleep` given an injected clock. Bringing older
     code up to the contract is work of its own, not part of a feature.
   - Coverage gate (CQ-20): UniTrack's quality gate configured for the project, reported as an
     indicator until it has been seen to fail, then a gate.
   - Lua static analysis (CQ-24) and Lua line coverage (CQ-28), since the planning work is Lua.
   - One simulation setup policy (CQ-18), so the viewer and `sim-bench` measure the same match.
   - Lua API bindings split by capability (CQ-13) before the planner's API grows.
2. **Tactical tier.** One family of roles (builders and haulers) plans its work with the
   [HTN planner](htn.md) in place of hand-written state machines, replanning when a precondition
   fails or the plan runs out, with planner telemetry. Creep roles extracted with scenario tests for
   their transitions (CQ-15) as part of it.
3. **Operational tier.** Each colony sets its goals on a staggered epoch (grow the controller, staff
   the remotes, defend) and hands them to the roles, in place of the [arbiter](strategy.md)'s choices
   every tick; goals expire unless refreshed. The question of spending once the industry preset's
   stored energy is gone is answered here.
4. **Strategic tier.** A bot chooses across its rooms which room to claim, which to mine remotely and
   which to attack, on a long epoch or a major event. One highway expedition module for deposits and
   power banks (CQ-26) as an operation it can choose.
5. **Frame-budget fallback.** A planner out of CPU reuses its cached plan, then idles, then reports
   it.
6. **Plan repair.** The planner keeps its decomposition tree and repairs a broken plan rather than
   replanning from scratch (sim's next planning step, shown here first).
7. **Population-scale checks.** Many bots over long runs on a leased VM, measuring oscillation and
   goal churn: the checks sim cannot run.

**Alongside.** Engine gaps from [engine-parity.md](engine-parity.md) are fixed in the order the tiers
need them (claiming, reserving, more rooms).

**After the goal**, by priority: snapshot accessors (CQ-27), frame preparation separated from drawing
(CQ-14), scheduled benchmark comparisons (CQ-22), layout generation separated (CQ-19), fuzzing (CQ-12)
and graphical comparison (CQ-23). Comparing two bot versions from one checkpoint side by side in the
viewer is a candidate, not decided.

## Images

| Folder | Holds |
| --- | --- |
| `mockups/` | Storyboards SB-1 to SB-6, the concept sheet and the 3D unit reference. |
| `captures/` | Screenshots of the running viewer; current as of 2026-12-03. |
| `art/` | Source art for the colony dashboard (SB-3). |

## Conventions

Each document opens with what it covers and a dated status line, describes the current design in `##`
sections, cites code as a path plus identifier (`internal/lua/cpu.go` `chargeIntent`) rather than line
numbers, and ends with `## Open`. History is left to git. `engine-parity.md` is the exception: it is an
audit table and cites `file:line` on both sides.
