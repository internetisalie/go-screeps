# go-screeps documentation

The design documentation for go-screeps: how the engine, the bot runtime, the bots and the viewer work
today, and where the engine still differs from Screeps. Start with the root [README](../README.md) for
building and running; read these when changing the code.

**Status (2026-12-12):** each document describes the current code and ends with its open work. The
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
| [world.md](world.md) | Plan: a local world generated whole at launch, of a fixed size, the same however it is viewed. |
| [ui.md](ui.md) | The viewer, page by page, against its storyboards. Code structure is in [internal/ui/README.md](../internal/ui/README.md). |
| [ui-use-cases.md](ui-use-cases.md) | The viewer's use cases in MoSCoW priority, with what is built. |
| [gowaku-tips.md](gowaku-tips.md) | How the viewer uses gowaku: state, dialogs, layout traps, styling, shaders, gowakutest. |

## Roadmap

The order of the remaining work. Each step's detail and open decisions are in the document named.

| # | Step | Document | Waits for |
| --- | --- | --- | --- |
| 1 | World tasks 1–3: bounds in the engine, highway rooms, whole-world generation | [world.md](world.md) | Nothing for task 1; the highway-terrain decision (task 2) and the snapshot-lines decision (task 3) |
| 2 | World tasks 4–8: loading saves, the viewer, bots and scenarios, a size choice in New World, benchmarks | [world.md](world.md) | Step 1; the sizes-offered decision (task 7) |
| 3 | Industry Phase 3: deposits, factories and commodities, a `merchant` rival, the viewer's factory and deposit parts | [industry.md](industry.md) | Highway rooms from step 1; the factory-tier decision |
| 4 | The partial Industry & Trade use cases: five come with step 3, UC-10.5 needs the Colonies sector map | [ui-use-cases.md](ui-use-cases.md) | Step 3 for five of the six |
| 5 | Industry Phase 4 (optional): late-game parity | [industry.md](industry.md) | Step 3 |

Work that fits between steps, since nothing waits on it and it waits on nothing:

- Bot tuning from [strategy.md](strategy.md) Open: far sources under-hauled, early defence without
  safe mode, small upgraders that linger, starvation of wants, a stored-energy budget.
- Engine gaps from [engine-parity.md](engine-parity.md), fixed as a feature needs them.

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
