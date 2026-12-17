# go-screeps documentation

The design documentation for go-screeps: how the engine, the bot runtime, the bots and the viewer work
today, and where the engine still differs from Screeps. Start with the root [README](../README.md) for
building and running; read these when changing the code.

**Status (2026-12-14):** each document describes the current code and ends with its open work. The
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
| [world.md](world.md) | A local world generated whole at launch, of a chosen size, the same however it is viewed; done but for where the world sits. |
| [ui.md](ui.md) | The viewer, page by page, against its storyboards. Code structure is in [internal/ui/README.md](../internal/ui/README.md). |
| [ui-use-cases.md](ui-use-cases.md) | The viewer's use cases in MoSCoW priority, with what is built. |
| [gowaku-tips.md](gowaku-tips.md) | How the viewer uses gowaku: state, dialogs, layout traps, styling, shaders, gowakutest. |
| [quality.md](quality.md) | Code quality: known defects with their reproductions, the coverage and complexity baseline, and where the code should be separated. |

## Roadmap

The remaining work, fixes and features together, in order of importance. Each step's detail and open
decisions are in the document named; `CQ-` items are in [quality.md](quality.md#open).

| # | Step | Why here | Document | Waits for |
| --- | --- | --- | --- | --- |
| 1 | Renderer tests (CQ-11), starting with the picking against drawing mismatch on stacks and one table of object heights | The renderer is the least tested code, and the power models' picking heights are a default | [quality.md](quality.md#renderer) | — |
| 2 | Structure kinds in one table (CQ-25), then Industry Phase 5: factory levels 1–5 and the full commodity chains | Phase 5 touches the same switches on type; its Lua bindings go in their own file (CQ-13) | [quality.md](quality.md#composability), [industry.md](industry.md) | — |
| 3 | Shipments on the Colonies sector map, which finishes UC-10.5 | The one partial use case | [ui-use-cases.md](ui-use-cases.md) | A Colonies sector map |

Work that fits between steps, since nothing waits on it, most important first:

- **Test fonts** (CQ-05), with CI running the UI tests: they panic on a machine without fonts.
- **Measurement** (CQ-07 to CQ-10): coverage in CI, engine and monitoring timed apart, productivity and
  Lua-error checks in the replays, hot-path benchmarks. Before tuning bots or chasing TPS.
- **Strategy contracts** (CQ-06, CQ-16, CQ-17): annotations that match both arbiters, arbiters tested
  apart, mixes validated at load. Before the bot tuning below.
- **Bot tuning** from [strategy.md](strategy.md) Open: far sources under-hauled, early defence without
  safe mode, starvation of wants, a stored-energy budget.
- **Engine gaps** from [engine-parity.md](engine-parity.md), fixed as a feature needs them.
- **Splitting large files** (CQ-13 to CQ-15, CQ-18, CQ-19) when work next goes into them: CQ-14 with a
  large renderer change, CQ-13 with a large API change (new bindings go in a file of their own from now
  on), CQ-15 with role work, CQ-26 with the next highway work.
- **Snapshot accessors** (CQ-27) with the next viewer card or model.
- **Continuous checks** (CQ-20 to CQ-24) once the measurement above gives baselines; fuzzing (CQ-12)
  and graphical comparison (CQ-23) last.

Open decisions, each recommended in its document: the default launch preset ([industry.md](industry.md#open))
and where the world sits ([world.md](world.md#open)).

The [HTN planner](htn.md) waits for a bot that plans operations (expansion, a siege); no step above
needs one.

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
