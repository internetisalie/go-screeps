# Go-Screeps Desktop UI Roadmap — Batches 2 & 3

This document captures the implementation plan for the remaining four storyboard screens in [docs/mockups/](mockups/), building directly on the completed **Batch 1 (SB-1 + SB-2)** foundation (`internal/ui/tactical.go`, `internal/ui/icons/{events,entities}/`, `internal/iso`, `internal/lua`).

---

## Completed Baseline (Batch 1 — SB-1 + SB-2)

- **SB-1 ([SB-1.jpg](mockups/SB-1.jpg))**: Two-row Empire Telemetry & Playback/Camera control chrome (unified icon/speed radio groups, GCL progress bar, Room Jump), styled Layers bar + floating Tower DPS legend, 288px left sidebar (Colony cards with isometric bot emblems, live Event Feed with embedded SVG icons, graphical 5×5 Empire radar minimap with low/medium/high terrain/building/unit brightness hierarchy), 4 yaw-tracked room-edge jump pills, bottom hotkey hint bar, and Zen mode.
- **SB-2 ([SB-2.jpg](mockups/SB-2.jpg))**: `MouseRegion`-powered Hover Quick-Inspect Card (bottom-left), dismissible floating Location & Entity Detail Card (bottom-right) with stacked-entity icon tabs, all 30 embedded entity SVG icons, Owner pill, balanced `26×26` eyeball Follow toggle + auto-follow on click, split left/right metric bars, lettered `T/W/C/M/A/R/H/K` body-part tiles + inline TTL, target-icon `Action:` line, and database-icon `Memory.creeps[...]` code box.
- **Self-Verification**: Live headless capture pipeline (`xvfb-run` + Lavapipe Vulkan ICD + `-multi` + `scrot`) for pixel-level visual iteration.

---

## Shared Navigation Chrome (Introduced at Start of Batch 2)

The top Empire Telemetry Bar carries the **View Switcher**: groups of icon-only buttons split by thin rules (not the recessed radio track, which is for either/or settings), with each name and shortcut in a tooltip. Buttons that show a page or a dialog are icon-only; command buttons (Run, Clear, Save, Delete…) keep their label beside the icon.

| Group | View | Shortcut | Storyboard |
| :--- | :--- | :--- | :--- |
| Map | `World`: 3D Isometric Viewport + HUD (default) | `F1` | SB-1 + SB-2 |
| Map | `Colonies`: Colony Dashboard, 5×5 Sector & Event Feed | `F2` | SB-3 |
| Bot development | `Profiler`: CPU & bucket profiler, Engine Timing | `F3` | SB-4 |
| Bot development | `Logs`: the selected bot's structured log, with level filters, search and Clear | `F4` | SB-4 |
| Bot development | `Console`: Lua REPL with the Memory Tree beside it | `F6` | SB-4 |
| Session | `Snapshots` dialog | `F5` save · `F9` load | SB-5 |
| — | Remote Server & Bot Slot Manager | not built; needs a free key (`F4` went to Logs) | SB-5 |
| `?` Overlay | Modal Keyboard Shortcuts Cheat Sheet | `?` / `Esc` | SB-6 |

The three bot development pages share the Bots rail and its selection.

---

## Batch 2 — Empire Intelligence & Keyboard Ergonomics (SB-3 + SB-6)

### 1. SB-3: Colony Dashboard & Filtered Event Feed ([SB-3.jpg](mockups/SB-3.jpg))

See the [SB-3 implementation plan](sb-3-colony-dashboard.md) for navigation, selection, scroll behavior, delivery slices, and acceptance checks.

**Target file**: `internal/ui/dashboard.go` (plus small telemetry helpers in `internal/lua/telemetry.go` and `internal/ui/viewer.go`).

#### Layout (3-Column Full-Window View below Top Empire Bar)
1. **Left Rail (`240px`) — Room Directory & Bookmarks**:
   - **Jump to Room** search box (`W9N7`, Enter to jump & switch to Tactical view).
   - **Bookmarked Rooms** (persisted in `viewerState` / `ViewerState` save file; star toggle on any room row to pin/unpin).
   - **My Rooms** (owned rooms with RCL pill and active-room indicator).
   - **Scouted / Nearby Rooms** (generated/scouted rooms with Neutral / Rival / Remote status).
2. **Center Column (Flexible) — Colony Dashboard + 5×5 Sector Minimap**:
    - **Expandable Colony Cards** (first card in stable display order expanded on first entry; the list scrolls above the fixed minimap):
     - Header: Bot emblem icon, `Room — Username`, tag pill (`Home` / `Threat` / `Remote`), `RCL N` badge.
     - Economy row: Energy progress bar (`1,180 / 1,300` + `%`), Spawn HP (`3,000 / 3,000 HP`).
     - **Roles Grid (Actual / Desired)**: 2-column compact table (`harvester 2/2`, `hauler 2/2`, `upgrader 2/2`, `builder 1/1`, `defender 2/2`, `dismantler 1/1`, `healer 1/1`, etc.) sourced directly from `BotSummary.RoleCounts` & `BotSummary.DesiredRoles`.
     - Right status column: `Next Spawn` (with ETA/saving progress), `Threat` level badge (`Low` / `Medium` / `High`), and `Targets` (e.g., `W9N8 (raid)`).
   - **5×5 Sector Minimap + Legend**:
     - Interactive 5×5 room sector panel (reusing `minimapPainter` / sector data) paired with a crisp color/icon Legend (`Owned`, `Active`, `Neutral`, `Remote`, `Expansion`, `Combat/Raid`, `Bookmarked`).
3. **Right Column (`360px`) — Filtered Colony Event Feed + Detail Preview**:
   - **Category Filter Pills** (radio/filter strip): `All | Combat | Raid | RCL | Build | Danger | Spawn` using the embedded SVG icons from `internal/ui/icons/events/`.
   - **Scrollable Event List**: `[tick]`, `#ROOM`, embedded event SVG icon, message, and clickable `Jump →` button (switches room + returns to Tactical view). Clicking a row selects it into the preview card below.
   - **Selected Event Detail Card** (bottom-right): Event icon + title, tick badge, Room / Type / Actor metadata, full description, and `Center Camera` / `Open in Viewport` action buttons.

#### Backend / State Additions
- Add `BookmarkedRooms []string` to `lua.ViewerState` (persisted in `world_state.json`).
- Add `SpawnHP`, `SpawnHitsMax` to `lua.BotSummary` in `internal/lua/telemetry.go`.
- Add `Actor string`, `X, Y int` (optional coordinates) to `engine.WorldEvent` in `internal/engine/world.go` so `Center Camera` can snap directly to the event's tile.

---

### 2. SB-6: Keyboard Shortcuts Overlay & Global Hotkeys ([SB-6.jpg](mockups/SB-6.jpg))

**Target file**: `internal/ui/shortcuts.go` (plus keyboard handler wiring in `internal/ui/viewer.go`).

#### Global Hotkey Bindings (disabled automatically when a text `field.Input` has focus)
| Category | Key | Action |
| :--- | :--- | :--- |
| **Playback** | `Space` | Pause / Play simulation |
| | `.` | Step +1 tick |
| | `1`–`6` | Set speed (`1x`, `2x`, `5x`, `10x`, `25x`, `Max`) |
| | `Shift+R` | Reset local simulation |
| **Camera** | `W`/`A`/`S`/`D` or Arrows | Pan viewport |
| | `Q` / `E` | Orbit yaw `-90°` / `+90°` |
| | `0` | Reset camera fit |
| | `G` | Focus Room Jump input |
| **Selection** | `Tab` | Cycle stacked entities on selected tile |
| | `F` | Toggle Follow on selected creep |
| | `Esc` | Close modal overlay (`?`) or clear tile selection |
| **Panels & Views** | `H` | Toggle Zen mode |
| | `F1`–`F4` | Switch view (`Tactical`, `Colonies`, `Workbench`, `Session`) |
| | `?` | Toggle Keyboard Shortcuts Overlay |
| **Layers** | `V` | Toggle Visuals |
| | `A` | Toggle Action Beams |
| | `B` | Toggle HP Bars |
| | `G` (or `Shift+G`) | Toggle Grid |
| | `D` | Toggle Tower DPS heatmap |

#### Overlay Modal (`internal/ui/shortcuts.go`)
- Translucent dark backdrop over the current view, centered floating panel (`max ~980×620px`) with `Esc to close` pill + `×` button.
- 6 structured category cards (`PLAYBACK`, `CAMERA`, `SELECTION`, `PANELS & UI`, `OVERLAYS (LAYERS)`, `SESSION & BOTS`) with styled keycap badges (`Space`, `1`..`6`, `W A S D`, etc.).
- Bottom strip: 3 **Focus Flows** (`Inspect an event`, `Debug a creep`, `Analyze tower pressure`) + **Legend** card.

#### Batch 2 Verification
- `go vet ./...`, `make test`, `make build`.
- Xvfb screenshots for **SB-3** (Colony Dashboard + filtered Event Feed) and **SB-6** (`?` shortcuts modal) verified visually against [SB-3.jpg](mockups/SB-3.jpg) and [SB-6.jpg](mockups/SB-6.jpg).

---

## Batch 3 — Bot Dev Workbench & Session Management (SB-4 + SB-5)

### 3. SB-4: Bot Dev Workbench ([SB-4.jpg](mockups/SB-4.jpg))

**Target files**: `internal/ui/workbench.go`, `internal/lua/workbench.go` (metrics ring buffer, REPL eval, hot-reload, structured memory tree).

CPU figures follow the engine's Screeps model (`internal/lua/cpu.go`): one CPU is one metered millisecond, `Game.cpu.limit` is the per-tick allowance (2 + 1 per GCL level, at most 30, as Screeps' CPU Unlock scaled to the sim), unused allowance accrues in `Game.cpu.bucket` (up to 10,000), and a turn reaching `tickLimit = min(500, limit + bucket)` is interrupted with its Memory changes discarded. The workbench shows metered CPU, not wall time, against `limit`; wall time appears only in the engine timing card, where it decides throughput.

Delivered in two phases. **Phase 1 (profiler)**: the bots selector, the CPU & bucket profiler, the engine timing card and the measured t/s badge. **Phase 2**: error banner, scripts tree, hot-reload card, console and REPL, memory tree.

#### Layout (3-Column Developer Workspace)
1. **Top Sandbox Error Banner** (phase 2; conditional, dismissible):
   - Appears whenever a bot hits a Lua runtime error or is interrupted at `tickLimit` (`Sandbox Error - Hivemind (t2415): combat.lua:412: interrupted at tickLimit (500 CPU)`), with `Copy Trace` and `×` buttons.
2. **Left Rail (`240px`) — Bots, Script Tree & Hot-Reload**:
   - **Bots selector** (phase 1): Clickable cards showing each bot's status dot (green running, amber bucket below 2,000 or recent interrupt, red error), mean CPU over the window with `% of limit`, and bucket.
   - **Scripts file tree** (phase 2): Lists loaded `.lua` modules for the selected bot (read-only preview or click to highlight).
   - **Hot-Reload card** (phase 2): Shows last reload tick & changed files + `Reload Scripts (<Bot>)` button (`Ctrl+R`) that re-reads bot scripts from disk (or embedded FS) without resetting world state.
3. **Center Column — Profiler, Engine Timing, Console & Lua REPL**:
   - **CPU & Bucket Profiler** (phase 1, selected bot):
     - Summary stats: `avg`, `peak`, `min` CPU; `% of limit`; interrupted turns; bucket now and lowest. Window switcher (`60 ticks | 300 | 1,000`).
     - Custom `control.CustomPaint` area sparklines for **CPU** (with a `limit` line and red markers on interrupted turns) and **Bucket** (0 to 10,000).
     - Lua VM memory is not charted: golua does not report a bot's live heap.
   - **Engine Timing** (phase 1, all bots): measured t/s against the requested rate, and mean wall time per tick split into bots (the slowest bot), world step, summaries, autosave and time between ticks, over the same window. These are the `-tick-timings` log fields.
   - **Console & Lua REPL** (phase 2, done, as separate Logs and Console pages sharing the Bots rail):
     - Filter pills (`All | Info | Warn | Error`), live log search input, and `Clear` button.
     - Color-coded scrollable log stream (`t2415 [ERROR] ... #W9N7`).
     - Bottom interactive **Lua REPL input** (`> require("screeps").Game.rooms["W9N7"]:find(105)` + `Run` button) executing sandboxed expressions inside the selected bot's `BotVM` and appending the formatted result to the console.
4. **Right Column (`320px`) — Interactive Memory Tree** (phase 2, done, on the Console page, with a divider to the console that drags; the tree keeps its width as the window resizes, and a double click on the divider puts it back at 320):
   - Go-to-path box (`rooms.W9N7`, `Memory.creeps["a b"]`, `list[2]`): it opens the tables on the way as they are read and selects the key, or the first key the last step starts, so the tree follows as a path is typed. Memory is not searched by text, which would mean walking all of it.
   - Expandable/collapsible tree of the selected bot's live `Memory`, drawn as code in GitHub Primer's dark syntax roles, adjusted for the viewer's bluer panels (punctuation and comments in the viewer's text colors, strings toward cyan `#a3edff` and literals toward periwinkle `#85a9ff`, keys Primer's `#7ee787`): keys, punctuation, strings, numbers and booleans, with entry counts as comments (`rooms {3}`, `plans [2]` for an array). Type marks: folder for a table, `{}` empty, `#`, `""`. The root shows how many values Memory held at the bot's last turn; the byte size of the mockup is not shown, as it needs a full serialization. The rows are a virtualized `collection.List` rather than `collection.Tree`, whose rows take only plain-text labels; the keys are those of a tree (Up/Down, Home/End, Right opens then enters, Left closes then goes to the parent, Enter toggles).
   - The selected row, and the row under the pointer, carry a copy-as-JSON button and a `⋯` menu (Copy as JSON, Copy path, Insert path in console); a right click opens the same menu.
   - Read-only: edit Memory through the console, which refreshes the tree when a command finishes.

The empire bar's t/s badge shows the measured rate, not the requested one, whenever a local simulation runs.

#### Backend Additions (`internal/lua/`)
- Phase 1: a rolling `1000`-tick ring buffer on `LocalRunner` (`metrics.go`). Each tick records a `TickSample` (tick, end time, wall time per phase) and one `TurnSample` per bot (tick, metered CPU, limit, tickLimit, bucket, wall time, interrupted, error). `LocalRunner.Metrics()` returns a copy; the UI reads it when it rebuilds, never once per tick.
- Phase 2 (done): structured `LogEntry{Seq, Tick, Level, Bot, Room, System, Message, Trace}` ring buffer (500 per bot) replacing flat `[]string`, in `internal/lua/botlog.go`. Sources: the bot's `print()` (a leading `WARN:`/`ERROR:` tag sets the level, the first room name is its room), uncaught errors and CPU-limit kills with the Lua stack, script reloads, and world events whose actor is the bot (spawns, kills, room entries, RCL changes). The built-in bots report decisions once, when they change, through `Hive.notice`.
- Phase 2 (done): `LocalRunner.EvalConsole(botName, src string) (string, error)` in `internal/lua/repl.go`. It runs between ticks under `stepMu`, so it works paused or running and no tick starts during it, with `Game` refreshed to the current world. A one-second cap stops runaway commands and discards their Memory changes, as an interrupted turn does; console CPU is not charged to the bucket or recorded as a turn. `Game` and `Memory` are console globals; Memory changes persist into the next turn, and actions queue intents for the next tick.
- Phase 2: `LocalRunner.ReloadBot(botName string) ([]string, error)` (reloads Lua modules in-place while preserving `Memory`).
- Phase 2 (done): `LocalRunner.ReadMemory(botName, paths []MemoryPath) (MemoryView, error)` and `LocalRunner.MemoryJSON(botName, path)` in `internal/lua/memtree.go`, in place of a whole-tree export. The tree reads only its open tables, one listing per table (typed, sorted, capped at 1000 entries with the rest counted), between ticks under `stepMu`, at most twice a second while the simulation runs and at once when a table opens or a console command finishes. A table that closes is dropped and read afresh when it opens again.

---

### 4. SB-5: Session & Bots Manager ([SB-5.jpg](mockups/SB-5.jpg))

**Target files**: `internal/ui/session.go`, `internal/lua/snapshots.go`.

#### Layout (3-Column Control Center + Top Mode Sub-Tabs)
1. **Header Strip**: `Session & Bots` title, active mode pill (`Local Simulation` vs `Remote Server`), and current session/autosave label (`autosave (t2400)`).
2. **Column 1 — Connect to Remote Screeps Server (`UC-1.7`)**:
   - Live connection status badge (`Connected` / `Local Only` / `Disconnected`) + banner (`Latency`, `API`, `Player`).
   - Inputs: `Server URL`, `Email / Token`, `Initial Room`.
   - Collapsible `Connection Details` table (`Status`, `Latency`, `User`, `Rooms owned`, `Last Sync`).
   - Actions: `Reconnect` and `Switch to Local Sim` / `Connect Remote` buttons.
3. **Simulation Snapshots (`UC-1.6`)** — the center panel of SB-5 is the reference for a standalone dialog. See the [implementation plan](uc-1.6-simulation-snapshots.md).
   - Quick action buttons: `Quicksave (F5)`, `Quickload (F9)`, `Save As...`, `Load...`.
   - Scrollable snapshot table (`Name`, `Tick`, `Size`, `Date`) scanning the user config snapshots directory (`~/.config/go-screeps/snapshots/*.json`).
   - Selected snapshot preview card (`Rooms`, `Creeps`, `GCL`, `Size`, `Created`) + `Load Selected` and `Delete` buttons.
4. **Column 3 — Bot Slot Manager (`UC-6.4`)**:
   - Action bar: `+ Add Bot...`, `Swap Bots...`, `Remove Bot`.
   - Active slots table (`Room`, `Bot / Owner`, `Type`, `Status`) with row selection.
   - **Bot Templates** picker (`Starter`, `Raider`, `From Directory...`) showing roles/goal summary + `Assign "<Template>" to Selected Room (<Room>)` button.

#### Backend Additions (`internal/lua/`)
- Named snapshot save/load/list/delete helpers in `internal/lua/snapshots.go` (reusing the existing `SaveState` JSON format with metadata header for fast listing without full deserialization).
- `LocalRunner.RemoveBot(username string)` and `LocalRunner.SwapBotScript(username, templateOrDir string)` under `stepMu`.
- Live runtime switching between `LocalRunner` and `screeps.Client` in `viewerState` (`internal/ui/viewer.go`).

#### Batch 3 Verification
- Unit tests in `internal/lua/` for REPL sandboxing/CPU cap, hot-reload preserving `Memory`, snapshot save/list/load/delete, and bot slot add/swap/remove (`go test -race -count=1 ./...`).
- Xvfb screenshots for **SB-4** (Bot Dev Workbench) and **SB-5** (Session & Bots) verified visually against [SB-4.jpg](mockups/SB-4.jpg) and [SB-5.jpg](mockups/SB-5.jpg).
