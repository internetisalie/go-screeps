# go-screeps documentation

The design documentation for go-screeps: how the engine, the bot runtime, the bots and the viewer work
today, and where the engine still differs from Screeps. Start with the root [README](../README.md) for
building and running; read these when changing the code.

**Status (2026-12-03):** consolidated from the earlier per-feature notes into the set below; each document
describes the current code and ends with its open work and a short history.

## Documents

| Document | Covers |
| --- | --- |
| [engine.md](engine.md) | The simulation and the Lua runtime: tick order, intents, reproducible replays, the sandbox, the CPU model, NPCs, world generation, saves, `cmd/sim-bench`. |
| [engine-parity.md](engine-parity.md) | Row-by-row audit of go-screeps against the reference Screeps engine: what matches, what differs and how much it matters. |
| [npc-scripts.md](npc-scripts.md) | Running the invaders or source keepers from a Lua script, and the `npc` API. |
| [bots.md](bots.md) | The embedded `starter` and `raider` bots, `bots/shared/hive.lua`, the type definitions and the Lua scenario tests. |
| [htn.md](htn.md) | The budgeted HTN planner behind `require('htn')`. |
| [ui.md](ui.md) | The viewer, page by page, against its storyboards. Code structure is in [internal/ui/README.md](../internal/ui/README.md). |
| [ui-use-cases.md](ui-use-cases.md) | The viewer's use cases in MoSCoW priority, with what is built. |

## Images

| Folder | Holds |
| --- | --- |
| `mockups/` | Storyboards SB-1 to SB-6, the concept sheet and the 3D unit reference. |
| `captures/` | Screenshots of the running viewer; `ui-*.png` are current as of 2026-12-03, the others are kept for history. |
| `art/` | Source art for the colony dashboard (SB-3). |

## Conventions

Each document opens with what it covers and a dated status line, describes the current design in `##`
sections, cites code as a path plus identifier (`internal/lua/cpu.go` `chargeIntent`) rather than line
numbers, and ends with `## Open` and a dated `## History`. `engine-parity.md` is the exception: it is an
audit table and cites `file:line` on both sides.
