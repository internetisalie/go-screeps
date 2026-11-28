# `go-screeps` UI Use Cases (MoSCoW)

- **Priority**: **`[Must]`** core release requirement · **`[Should]`** high-value bot-dev / tactical UX · **`[Could]`** nice-to-have sandbox/overlay extras · **`[Won't]`** out of scope for now
- **Status**: `[Done]` implemented in the viewer (`internal/ui`) · `[Partial]` partially implemented · `[Planned]` not yet built
- **As of 2026-11-28**, checked against the code. Each Partial item says what is missing.

| Priority | Done | Partial | Planned | Total |
| :--- | :---: | :---: | :---: | :---: |
| **Must** | 10 | 6 | 0 | **16** |
| **Should** | 6 | 6 | 1 | **13** |
| **Could** | 0 | 1 | 6 | **7** |
| **Won't** | 0 | 0 | 4 | **4** |

---

## 1. Simulation & Server Control
- **UC-1.1 Pause / Play** **`[Must]`** `[Done]` — Toggle simulation execution (`Space` or toolbar button) without losing camera or selection state.
- **UC-1.2 Single-Step Tick** **`[Must]`** `[Done]` — Advance exactly 1 tick while paused (`.` / Step button) to debug creep intents, combat, or pathfinding frame-by-frame.
- **UC-1.3 Tick Speed Control** **`[Must]`** `[Done]` — Switch between speed presets (`1x`, `2x`, `5x`, `10x`, `25x`, `Max`) and display actual achieved ticks/sec (`t/s`).
- **UC-1.4 Reset Simulation** **`[Must]`** `[Done]` — Reset the local simulation to a fresh world (`Reset` button).
- **UC-1.5 Seed Picker & Match Presets** **`[Could]`** `[Planned]` — UI seed input and match presets (*Hivemind vs Raider*, *Sandbox Solo*, *4-Way FFA*); CLI `-seed` already covers reproducible runs.
- **UC-1.6 Save / Load State Snapshots** **`[Should]`** `[Done]` — Auto-save to `-state`, a **Simulation Snapshots** dialog (Save As, Load, Delete, with a preview) and **Quicksave / Quickload** on F5 / F9. See `docs/uc-1.6-simulation-snapshots.md`.
- **UC-1.7 Remote Server Connection** **`[Should]`** `[Partial]` — CLI flags (`-server`, `-user`, `-pass`) connect to a remote Screeps server. Missing: a connection dialog in the viewer (URL, email/token, room selector, connection health pill, manual reconnect) and switching between local and remote without a restart.

---

## 2. Camera, Navigation & World Map
- **UC-2.1 Pan, Zoom, Orbit & Reset Camera** **`[Must]`** `[Done]` — Smooth drag-pan, scroll-zoom, yaw rotation, and one-click camera reset.
- **UC-2.2 Seamless Multi-Room Navigation** **`[Must]`** `[Done]` — Pan across room borders or click directional arrows to switch the active room while rendering the surrounding neighborhood.
- **UC-2.3 Room Jump & Bookmarks** **`[Must]`** `[Partial]` — Room Jump is in the top bar on every page. The Colonies page has bookmarks (star toggle) and a directory of owned, bookmarked and nearby rooms. Missing: bookmarks or quick-jump buttons on the World page itself.
- **UC-2.4 Sector Minimap / World Overview** **`[Should]`** `[Partial]` — Collapsible empire minimap in the World sidebar with ownership tint, spawn, controller and creep blips, and click-to-switch-room; the Colonies page has a 5×5 sector map. Missing: active raid / combat pulses.
- **UC-2.5 Follow Selected Unit** **`[Should]`** `[Done]` — Follow toggle on the selection card (or click a creep) keeps the camera on it and switches rooms when it crosses an exit.
- **UC-2.6 Jump to Event** **`[Should]`** `[Partial]` — Clicking a World event-feed entry switches to its room, and the Colonies page opens an Event Detail. Missing: centering the camera on the event's tile (`WorldEvent` already carries `X`, `Y`, `HasTile`).

---

## 3. Inspection & Selection
- **UC-3.1 Hover Quick-Inspect Tooltip** **`[Must]`** `[Done]` — Hovering over a tile highlights it and shows a compact floating card: unit/structure name, owner, HP bar, energy/store summary.
- **UC-3.2 Click-to-Select & Stacked Entity Disambiguation** **`[Must]`** `[Done]` — Clicking a tile selects it; when several entities share a tile, clickable tabs in the selection card (and `Tab`) pick each one.
- **UC-3.3 Location Detail Pane** **`[Must]`** `[Partial]` — The selection card shows room name, `(x, y)`, terrain (`plain` / `swamp` / `wall`), its base move cost, and the stacked entities. Missing: the real CostMatrix cost, with roads and structures counted.
- **UC-3.4 Unit (Creep) Detail Inspector** **`[Must]`** `[Partial]` — Name, owner, HP / Max HP, TTL, fatigue, store contents, body-part strip, Follow, and a Console button that opens `Memory.creeps[name]` in the Console's Memory tree. Missing: role, and current action / target.
- **UC-3.5 Structure Detail Inspector** **`[Must]`** `[Partial]` — Controller (RCL, progress, downgrade, Safe Mode, reservation, `upgradeBlocked`), spawn (energy, spawning creep and progress), stores, hits, decay timers, source / mineral regen, construction progress. Missing: link and extractor cooldowns.

---

## 4. Colony & Empire Observability
- **UC-4.1 Colony Dashboard Cards** **`[Must]`** `[Done]` — Per-colony summary (RCL, Energy / Cap, Spawn HP, Role Roster `actual/desired`, next spawn / saving status, threat level, active remote/raid targets). See `docs/sb-3-colony-dashboard.md`.
- **UC-4.2 Empire & GCL Header** **`[Should]`** `[Partial]` — The top bar shows GCL level and progress bar, colonies, rooms and creeps. Missing: net energy income / spend per tick.
- **UC-4.3 Bot CPU & Memory Profiler** **`[Should]`** `[Partial]` — Profiler page (F3): per-bot CPU per tick (mean, peak, % of limit, wall time), a CPU chart and the spans that make up a tick. Missing: Lua memory usage.
- **UC-4.4 Colony Event Feed with Filters** **`[Must]`** `[Partial]` — The Colonies page's event list filters by category (`All`, `Combat`, `Raid`, `RCL`, `Build`, `Danger`, `Spawn`). Missing: filters on the World sidebar's event feed.
- **UC-4.5 Per-Bot Console & Interactive Lua REPL** **`[Should]`** `[Done]` — Logs page (F4) with a bot rail, level filters (`All`, `Info`, `Warn`, `Error`), search, Clear and error tracebacks; Console page (F6) with a Lua prompt in the bot's VM.

---

## 5. Tactical Visual Overlays & Layers
- **UC-5.1 Layer Toggle Bar** **`[Must]`** `[Partial]` — Toggles for Visuals (`RoomVisual` and blueprint plans together), Beams, HP Bars, Grid and Tower DPS. Missing: creep speech bubbles, room borders, and a blueprint toggle separate from Visuals.
- **UC-5.2 Tower Damage & Range Heatmap** **`[Should]`** `[Done]` — Tower DPS layer with a legend (600 at range ≤ 5 down to 150 at range ≥ 20).
- **UC-5.3 Pathfinding / CostMatrix Inspector** **`[Could]`** `[Planned]` — Visualize walkable basins, exit anchors, or a selected creep's planned path.
- **UC-5.4 Energy & Logistics Overlay** **`[Could]`** `[Planned]` — Highlight source → container → storage → extension bay flow and energy fill levels.

---

## 6. Bot Management & Live Coding
- **UC-6.1 Hot-Reload Status & Manual Reload** **`[Should]`** `[Partial]` — File-watcher hot-reload works for directory bots and keeps `Memory`. Missing: a reload toast/badge and a manual **Reload Scripts** button.
- **UC-6.2 Sandbox Error Banner** **`[Must]`** `[Done]` — A bot whose turn fails (a Lua error, a CPU interrupt, or a failed hot reload) gets a banner pinned under the top bar on every page: bot name, the error, the top of its Lua stack, how many turns in a row it has failed and whether it still is, with **Copy error**, **Logs** and dismiss. A dismissed banner returns when the bot starts a new run of failures. The engine enforces no `Memory` size limit, so there is no memory-limit failure to report.
- **UC-6.3 Live `Memory` Tree Explorer** **`[Should]`** `[Done]` — Console page: a collapsible tree of each bot's `Memory`, read live, with search, Copy as JSON, and opening at a creep's memory from the selection card.
- **UC-6.4 Bot Slot Manager (Local Sim)** **`[Should]`** `[Planned]` — Assign or swap bot scripts (`starter`, `raider`, or local directory) for any room, or spawn a rival bot into an empty room mid-match.

---

## 7. Local Sandbox / God-Mode Tools
- **UC-7.1 Spawn Test Raid / Stress Test** **`[Could]`** `[Planned]` — Drop a configurable hostile squad on a room edge to test tower focus-fire, rampart defense, and Safe Mode.
- **UC-7.2 Entity & Resource Spawner** **`[Could]`** `[Planned]` — Click-to-place construction sites, full-energy containers, or boost a controller's RCL/GCL to test late-game layouts immediately.
- **UC-7.3 Kill / Damage / Refill Selected Entity** **`[Could]`** `[Planned]` — Quick inspector actions for local debugging (refill energy, damage to 10% HP, kill creep → inspect Tombstone).

---

## 8. UX, Ergonomics & Desktop Polish
- **UC-8.2 Collapsible Panels & Zen Mode** **`[Should]`** `[Done]` — Collapsible World sidebar sections, and `H` (or the Zen button) for map-only mode.
- **UC-8.3 In-App Screenshot Capture** **`[Could]`** `[Partial]` — Missing: a one-click in-app screenshot button saving to disk. (`make snapshot` is a goreleaser snapshot build, not a screen capture.)

---

## 9. Out of Scope for Now (`[Won't]`)
- **UC-8.1 Keyboard Shortcuts & Cheat Sheet (`?`)** **`[Won't]`** `[Planned]` — Dropped 2026-11-28. The keys that exist stay (`Space`, `.`, `Tab`, `H`, `F1`–`F6`, `F5` / `F9`); no further hotkeys or `?` overlay.
- **UC-9.1 In-App Lua Code Editor / IDE** **`[Won't]`** `[Planned]` — Keep code editing in external editors (with `bots/types/` LuaLS/Lunar support + hot-reload).
- **UC-9.2 MMO Market, Shards & Power Creep UI** **`[Won't]`** `[Planned]` — Not applicable to the local simulation engine.
- **UC-9.3 Timeline Scrubbing / Full Match Video Replay** **`[Won't]`** `[Planned]` — Defer full tick-history recording/scrubbing in favor of state snapshots (`UC-1.6`).
