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

**Measure.** Each step is compared with the version before it by `sim-bench -measure` (matches won,
controller level, energy, rooms held). A change of architecture and a change of thinking are made and
measured apart:

- *Architecture*: the same decisions, made by a planner. It must play no worse, stay within the CPU
  limit, and show in its telemetry why each plan was chosen or dropped. A tie is a pass: the layers
  above build on it.
- *Thinking*: different decisions, as those that look ahead. It must beat the version before it.

The work, in order. `CQ-` items are in [quality.md](quality.md#open):

1. **Tactical tier.** One family of roles (builders and haulers) plans its work with the
   [HTN planner](htn.md) in place of hand-written state machines, replanning when a precondition
   fails or the plan runs out, with planner telemetry. Haulers and builders plan at home; what remote
   haulers and builders do in the remote room is left. First the same decisions as plans
   (architecture), then better ones (thinking). Creep roles extracted with scenario tests for their transitions (CQ-15) as part of it.
2. **Operational tier.** Each colony holds [goals](strategy.md#goals) that expire unless refreshed: the
   rooms to mine remotely, claim and attack, and the highway deposit to work. A goal is kept through
   passing changes only where giving it up wastes what was spent on it, as with a deposit; holding
   defence and surplus spending steady does not play better ([commitment](strategy.md#goals)). The arbiter
   still picks each creep, to serve the goals. Each room reviews its goals every 10 ticks, rooms offset
   from one another (`bots/shared/process.lua`). What is left: remote mining keeps
   under a third of what it mines ([remote mining](strategy.md#open)), mostly for its haulers and what decays.
3. **Strategic tier.** A bot chooses across its rooms which room to claim, which to mine remotely and
   which to attack ([the plan across rooms](strategy.md#the-plan-across-rooms)), on a long epoch or a
   major event. It claims the rooms that open the most to the bot as a whole. Colonies still pick the rooms to mine and
   attack one after another: choosing those jointly has nothing to win in ordinary matches and at most 6% more
   remote sources in industry ones, so it is not worth building. What is left is having the plan send the
   highway expeditions, for deposits and power banks, which each colony chooses for itself.
4. **Frame-budget fallback.** With little CPU banked, a bot holds its turns under the limit: the creeps
   that matter least stand idle with the job they have, or the whole bot sits a tick out, and each is counted
   ([bucket policy](bots.md#bucket-policy)). Nothing is left.
5. **Plan repair.** The planner keeps its decomposition tree and repairs a broken plan rather than
   replanning from scratch (sim's next planning step, shown here first).
6. **Population-scale checks.** Many bots over long runs on a leased VM, measuring oscillation and
   goal churn: the checks sim cannot run.

**Alongside.** Engine gaps from [engine-parity.md](engine-parity.md) are fixed in the order the tiers
need them (claiming, reserving, more rooms). Older code is brought up to the loom engineering
contract that `.loom.yml` composes (`~/Documents/src/loom/loom-base/contracts`) as work of its own, not
as part of a feature.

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
