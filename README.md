# go-screeps

A desktop Screeps simulator in pure Go. It runs a Screeps engine in-process,
plays Lua 5.4 bots against it under the game's CPU rules, and draws the world
in an isometric GPU viewer built with [gowaku](https://github.com/bankai-tensei/gowaku).
No Node.js server and no CGO are needed.

The bots are written against the Screeps API and idioms — `Game`, `Memory`,
`room.find`, `creep.moveTo`, the CPU bucket — so what they do here is what
they would do on a server. The engine changes only in ways that keep that API's
meaning.

## Quick start

```bash
make build
./go-screeps -local -room W9N7
```

This generates the sector around W9N7 as the Industry preset: two starter
colonies, in W9N7 and the room diagonal to it, developed to RCL 7 with stocked
storages, trading and refining with no invaders. `-preset duel` starts the
starter in W9N7 against a Raider bot in a connected neighbour instead. The viewer
then opens. The world and the bots'
`Memory` are saved every 100 ticks and on exit, to `world_state.json` in the
working directory if one exists there, otherwise under the user config
directory (`go-screeps/world_state.json`); the next launch resumes from it.
Ctrl-C or SIGTERM saves and quits as closing the window does. A save that
cannot be read is moved aside to `world_state.json.bad-<unix time>`, and the
viewer says so.

Without `-local` the viewer connects to a Screeps private server instead
(`-server`, `-user`, `-pass`) and shows its rooms on the World page only.

## The viewer

A toolbar along the top switches pages. The pages other than World need a
local simulation.

| Page | Key | What it shows |
| --- | --- | --- |
| World | Ctrl+1 | The isometric map of the current room and its neighbours, playback and layer controls, the bots' colonies, a live event feed, the empire minimap, and cards for the tile under the pointer and the selected tile. |
| Colonies | Ctrl+2 | Every colony in the world, a sector map, bookmarks, a room directory, and each colony's recent events. |
| Finances | Ctrl+3 | A player's credits and their trend, what it bought and sold and at what prices, its recent deals, and its inventory. |
| Manufacturing | Ctrl+4 | What a player's factories, labs and deposit harvesting made, and how busy they were. |
| Market | Ctrl+5 | The whole market: each resource's prices and volume, and its order book. |
| Profiler | Ctrl+6 | A bot's CPU per tick and the spans that make it up. |
| Logs | Ctrl+7 | A bot's console output. |
| Console | Ctrl+8 | A Lua prompt in a bot's VM and a browser for its `Memory`. |

On every page, **Space** plays or pauses and **Alt+1** to **Alt+6** pick the speed, from 1× (4 ticks a
second) to Max. On macOS, Ctrl is Command.

**Open** and **Save** in the top bar keep named worlds. F5 adds a checkpoint to the open world and F9
goes back to the latest; the world's title lists them. See [Snapshots](docs/ui.md#snapshots).

On the World page:

- **Drag** pans, **right-drag** orbits, the **wheel** zooms, and a **click**
  selects a tile. Clicking a creep follows it.
- **.** steps one tick while paused.
- **H** toggles zen mode, which hides everything but the map and the top bar.
- **Tab** cycles the entities on the selected tile when there is more than one.

## Command-line flags

| Flag | Default | |
| --- | --- | --- |
| `-local` | off | Run the embedded engine and Lua bots. |
| `-room` | `W9N7` | The room to open, and the starter bot's home in a new world. |
| `-preset` | `industry` | What a new world starts as, as the New World dialog's presets: `industry`, `duel` (Hivemind vs Raider), `solo` or `ffa`. A save, `-db` or `-bot` keeps its own world. |
| `-state` | see above | Save file for the world and bot memories; empty disables saving. |
| `-seed` | `42` | Seed for a generated world. |
| `-tick` | `250ms` | Initial tick period. |
| `-rival` | `auto` | Room for the duel's Raider bot; `auto` picks a connected neighbour, empty disables it. Given without `-preset`, it starts the duel. |
| `-bot` | | Comma-separated `Name=Dir@Room` bots loaded from directories, in place of the embedded pair. |
| `-db` | | Import rooms from a Screeps `db.json`. |
| `-migrate` | off | With `-db`, import the full live state: structures, creeps and game time. |
| `-tick-timings` | `0` | Log the time spent in each tick phase every N ticks. |
| `-npc-keeper` | | Run source keepers with a Lua NPC script: `lua` for the bundled one, or a directory holding `main.lua` ([docs/npc-scripts.md](docs/npc-scripts.md)). |
| `-npc-invader` | | Run invaders with a Lua NPC script from a directory holding `main.lua`. |
| `-strongholds` | on | Generate invader strongholds in keeper rooms of a new world. |
| `-server`, `-user`, `-pass` | | Private server connection, without `-local`. |
| `-multi` | off | Allow more than one viewer window. |
| `-pprof` | off | Serve CPU and allocation profiles on `127.0.0.1:6060`. |

## The bots

Two bots are embedded in the binary (`bots/`):

- **starter** — an economy bot: harvesting, logistics, building from room
  plans, upgrading, remote mining and defence, with its work scheduled
  against the CPU bucket. Its design is in
  [Bots](docs/bots.md).
- **raider** — an aggressive bot that builds an economy and sends assault
  waves at its neighbours.

Both share `bots/shared/hive.lua`. `bots/types/` holds LuaLS type
definitions for the API, including the HTN planner a bot can load with
`require('htn')` ([guide](docs/htn.md)); neither embedded bot uses it today.

Each bot runs in its own sandboxed VM. CPU is metered, not timed: Lua
instructions plus fixed charges for API work, one CPU being one millisecond of
metered work. A turn that overruns its limit and bucket is interrupted, as on
a server.

## Repository layout

| Path | |
| --- | --- |
| `cmd/go-screeps` | Starts the viewer. |
| `internal/engine` | The simulation: world state, intents, movement and path finding, harvesting, building, spawning, combat, towers, links, decay, room generation and persistence. |
| `internal/lua` | The bot runtime: the Screeps API in Lua, CPU metering and sandboxing, `Memory`, telemetry, logs, the console REPL and save files. |
| `internal/htn` | The budgeted HTN planner behind `require('htn')`. |
| `internal/iso` | The isometric renderer: camera, hit-testing, and the terrain and object shaders. |
| `internal/screeps` | Client for a Screeps private server. |
| `internal/ui` | The viewer application. See [its README](internal/ui/README.md). |
| `bots/` | The embedded Lua bots and their type definitions. |
| `cmd/sim-bench` | Headless runner for bot matchups and engine profiling. |
| `cmd/lint-sarif` | Runs a linter that has no SARIF output, prints its findings and writes them as SARIF. |
| `cmd/type-spacing` | Lint check for spacing between Go type declarations. |
| `docs/` | Design documentation (index: [docs/README.md](docs/README.md)), the engine parity audit, storyboards and captures. |

## Development

```bash
make test              # vet, then the three kinds of test below
make test-unit         # every package but internal/ui, without the integration and soak tests
make test-ui           # internal/ui, set in the Go fonts: no fonts need to be installed
make test-integration  # TestIntegration*
make soak              # TestSoak*: the bots played for thousands of ticks; after landing, on a leased VM, never a gate
make coverage-gate     # UniTrack's verdict on COMMIT's CI run (default HEAD)
make coverage          # after test-unit and test-ui: coverage.out, coverage-lua.lcov, coverage.txt by package and Lua file
make vet               # go vet
make lint              # golangci-lint v2.15.0 and the type-spacing check
make lint-lua          # luacheck 1.2.0 and LuaLS 3.19.4 over the bots' Lua (fetched once; Linux x64)
make fmt               # format Go files and group imports
make fmt-check         # fail, printing the diff, if a file is not formatted
make vulnerability     # govulncheck
make bench     # Go benchmarks, six runs each, into bench.txt, summarised by benchstat
make sim-bench # sim-bench: 4000 ticks, a report every 1000
make shaders   # rebuild the SPIR-V and Metal shaders from HLSL
```

`make lint` builds the pinned linter with the project's Go toolchain. To use
an installed v2.15.0 binary built with the same toolchain instead, run
`make lint GOLANGCI_LINT=golangci-lint`. CI (`.gitea/workflows/build.yml`) calls these targets, one
job each: build with vet, lint and fmt-check; test-unit; test-ui; test-integration; vulnerability;
and coverage, which runs no tests but merges the unit and UI jobs' coverage and sends every job's
results to UniTrack.

`make shaders` needs `dxc` and `spirv-cross`. The shaders are written once in
HLSL (`internal/iso/shaders/`), compiled to SPIR-V for Vulkan on Linux and to
MSL for Metal on macOS, and the outputs are committed, so an ordinary build
does not need either tool. `objects.hlsl` is compiled once per object model
(`objects_kNN`, with `OBJ_KIND` fixed), and the creep once per role
(`objects_k09_rNN`, with `OBJ_FLAGS` fixed as well): as one shader it took
Intel's Vulkan driver about 30 s to compile with an empty shader cache, all on
the UI thread, and the desktop offered to kill the window. Per shader it takes
0.2–0.4 s, and 1.1 s for the ruined tower. The
World page compiles them before it shows the world, a few a frame under a
"Loading 3D models" notice, and the simulation starts when they are done or
another page is shown (`iso/shader_warmup.go`); with a warm cache that takes a
few frames. Mark loops `[loop]`: unrolled, every step inlines the scene, and
the ruined tower's rubble and flame loops alone took its compile from 1.1 s to
2.7 s.

`cmd/sim-bench` runs a matchup without the viewer, from a generated world, a
`db.json` (`-db`) or a viewer save (`-state`). `-home-bot` and `-rival-bot` pick the bots, a
composition or a list of strategy modules, and `-round-robin` plays several against each other over
`-measure` seeds. `-outcomes` reports per-bot turn
percentiles, action counts and market totals, `-cpuprofile` profiles the simulation loop, and
`-trace-creep` follows one creep's routing. Run it with `-h` for the rest.
