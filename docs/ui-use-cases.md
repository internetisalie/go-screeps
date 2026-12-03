# Viewer use cases (MoSCoW)

The viewer's use cases, prioritised, with what the code does today. For deciding what to build next;
the design of each page is in [ui.md](ui.md).

**Status (2026-12-03):** 16 Done, 12 Partial, 12 not built (11 of them Could or Won't); every status was
re-checked against `internal/ui` on this date, and each Partial item says what is missing.

- **Priority**: **`[Must]`** core release requirement · **`[Should]`** high-value bot-dev / tactical UX · **`[Could]`** nice-to-have sandbox/overlay extras · **`[Won't]`** out of scope for now
- **Status**: `[Done]` implemented in the viewer (`internal/ui`) · `[Partial]` partially implemented · `[Planned]` not yet built

| Priority | Done | Partial | Planned | Total |
| :--- | :---: | :---: | :---: | :---: |
| **Must** | 10 | 6 | 0 | **16** |
| **Should** | 6 | 6 | 1 | **13** |
| **Could** | 0 | 0 | 7 | **7** |
| **Won't** | 0 | 0 | 4 | **4** |

---

## 1. Simulation & Server Control
- **UC-1.1 Pause / Play** **`[Must]`** `[Done]` — Pause and Play in the World control strip, or `Space` on the World page, without losing camera or selection.
- **UC-1.2 Single-Step Tick** **`[Must]`** `[Done]` — Step (or `.`) advances a paused simulation by one tick; the button is disabled while playing.
- **UC-1.3 Tick Speed Control** **`[Must]`** `[Done]` — Speed presets `1x`, `2x`, `5x`, `10x`, `25x`, `Max`; the top bar shows the measured ticks per second, the Profiler's Engine Timing the measured against the requested rate.
- **UC-1.4 Reset Simulation** **`[Must]`** `[Done]` — Reset starts a fresh world (a new seed for a generated world).
- **UC-1.5 Seed Picker & Match Presets** **`[Could]`** `[Planned]` — UI seed input and match presets (*Hivemind vs Raider*, *Sandbox Solo*, *4-Way FFA*); the CLI `-seed` already gives reproducible runs.
- **UC-1.6 Save / Load State Snapshots** **`[Should]`** `[Done]` — Autosave to `-state`, a **Simulation Snapshots** dialog (Save As, Load…, Load Selected, Delete, with a preview) and **Quicksave / Quickload** on F5 / F9. See [ui.md](ui.md#snapshots).
- **UC-1.7 Remote Server Connection** **`[Should]`** `[Partial]` — CLI flags (`-server`, `-user`, `-pass`) connect to a remote Screeps server, shown on the World page. Missing: a connection dialog in the viewer (URL, email/token, room selector, connection health, manual reconnect) and switching between local and remote without a restart.

---

## 2. Camera, Navigation & World Map
- **UC-2.1 Pan, Zoom, Orbit & Reset Camera** **`[Must]`** `[Done]` — Drag to pan, wheel to zoom about the pointer, right-drag to orbit, Yaw button for 90° turns, Reset Cam.
- **UC-2.2 Seamless Multi-Room Navigation** **`[Must]`** `[Done]` — Panning across a room edge makes the neighbour current; four yaw-tracked edge pills switch rooms; the surrounding rooms are drawn.
- **UC-2.3 Room Jump & Bookmarks** **`[Must]`** `[Partial]` — A room field in the World page's minimap header (moved there from the top bar on 2026-11-29). The Colonies page has bookmarks (star toggle, saved with the world) and a directory of bookmarked, owned and nearby rooms. Missing: bookmarks or quick-jump buttons on the World page.
- **UC-2.4 Sector Minimap / World Overview** **`[Should]`** `[Partial]` — Collapsible 5×5 minimap in the World sidebar with terrain, ownership tint, structure and creep blips, and click-to-switch-room; the Colonies page has a 5×5 sector map that marks rooms with hostiles. Missing: raid / combat marks on the World minimap.
- **UC-2.5 Follow Selected Unit** **`[Should]`** `[Done]` — Follow on the selection card keeps the camera on the creep and switches rooms when it crosses an exit.
- **UC-2.6 Jump to Event** **`[Should]`** `[Partial]` — The Colonies page's Event Detail jumps to World centred on the event's tile when it has one (`WorldEvent.HasTile`), else to its room; event rows there jump to the room. Clicking a World event-feed entry switches to its room. Missing: centring on the tile from the World feed.

---

## 3. Inspection & Selection
- **UC-3.1 Hover Quick-Inspect Tooltip** **`[Must]`** `[Done]` — The hovered tile's top entity in a floating card: icon, name, coordinates, type, owner, HP, last action, and how many more share the tile.
- **UC-3.2 Click-to-Select & Stacked Entity Disambiguation** **`[Must]`** `[Done]` — Clicking a tile selects it; when several entities share it, icon tabs in the selection card (and `Tab`) pick each one.
- **UC-3.3 Location Detail Pane** **`[Must]`** `[Partial]` — The selection card shows room, `(x, y)`, terrain (`plain` / `swamp` / `wall`), its base move cost, and the entities on the tile. Missing: the real CostMatrix cost, with roads and structures counted.
- **UC-3.4 Unit (Creep) Detail Inspector** **`[Must]`** `[Partial]` — Name, owner, HP, TTL, fatigue, store, body-part tiles, an `Action:` line (last tick's action and target tile, from the action log), Follow, and a Console button that opens `Memory.creeps[name]` in the Memory tree. Missing: the creep's role and the task or target object its bot assigned.
- **UC-3.5 Structure Detail Inspector** **`[Must]`** `[Partial]` — Controller (RCL, progress, downgrade, Safe Mode, reservation, `upgradeBlocked`), spawns and invader cores (spawning creep and progress), energy and stores, hits, decay timers, source regeneration, mineral type and amount. Missing: cooldowns (link, extractor, lab and others; the snapshot carries them) and construction-site progress, which is drawn on the map but not shown in the card.

---

## 4. Colony & Empire Observability
- **UC-4.1 Colony Dashboard Cards** **`[Must]`** `[Done]` — Per-colony cards on the Colonies page: RCL, energy / capacity, spawn HP, roles actual / desired, next spawn and saving, threat, remote / raid target. See [ui.md](ui.md#colonies).
- **UC-4.2 Empire & GCL Header** **`[Should]`** `[Partial]` — The top bar shows GCL level and progress, colonies, rooms and creeps. Missing: net energy income / spend per tick.
- **UC-4.3 Bot CPU & Memory Profiler** **`[Should]`** `[Partial]` — Profiler page (F3): per bot and NPC script, metered CPU per tick (mean, peak, min, share of the limit, interrupted turns, wall time), bucket, CPU and bucket charts over 60 / 300 / 1,000 ticks, and Engine Timing (where a tick's wall time goes). Missing: Lua memory usage (golua does not report a bot's heap).
- **UC-4.4 Colony Event Feed with Filters** **`[Must]`** `[Partial]` — The Colonies page's event list filters by category (`All`, `Combat`, `Raid`, `RCL`, `Build`, `Danger`, `Spawn`). Missing: filters on the World sidebar's event feed.
- **UC-4.5 Per-Bot Console & Interactive Lua REPL** **`[Should]`** `[Done]` — Logs page (F4) with the Bots rail, level filters (`All`, `Info`, `Warn`, `Error`), search, Clear and error tracebacks, for bots and NPC scripts; Console page (F6) with a Lua prompt in the bot's VM.

---

## 5. Tactical Visual Overlays & Layers
- **UC-5.1 Layer Toggle Bar** **`[Must]`** `[Partial]` — Toggles for Visuals (`RoomVisual` and blueprint plans together), Beams, HP Bars, Grid and Tower DPS. Missing: creep speech bubbles, room borders, and a blueprint toggle separate from Visuals.
- **UC-5.2 Tower Damage & Range Heatmap** **`[Should]`** `[Done]` — Tower DPS layer with a legend (600 per tick at range ≤ 5 down to 150 at range ≥ 20).
- **UC-5.3 Pathfinding / CostMatrix Inspector** **`[Could]`** `[Planned]` — Visualize walkable basins, exit anchors, or a selected creep's planned path.
- **UC-5.4 Energy & Logistics Overlay** **`[Could]`** `[Planned]` — Highlight source → container → storage → extension bay flow and energy fill levels.

---

## 6. Bot Management & Live Coding
- **UC-6.1 Hot-Reload Status & Manual Reload** **`[Should]`** `[Partial]` — Directory bots reload when a `.lua` file is added, removed or modified (checked by modification time) and keep `Memory`; the reload is logged on the Logs page and a failed reload raises the failure banner. Missing: a reload badge and a manual **Reload Scripts** button (the SB-4 hot-reload card).
- **UC-6.2 Sandbox Error Banner** **`[Must]`** `[Done]` — A bot whose turn fails (a Lua error, a CPU interrupt, or a failed hot reload) gets a banner pinned under the top bar on every page: bot name, the error, the top of its Lua stack, how many turns in a row it has failed and whether it still is, with **Copy error**, **Logs** and dismiss. A dismissed banner returns when the bot starts a new run of failures. The engine enforces no `Memory` size limit, so there is no memory-limit failure to report.
- **UC-6.3 Live `Memory` Tree Explorer** **`[Should]`** `[Done]` — Console page: a collapsible tree of each bot's `Memory`, read live, with a go-to-path box, Copy as JSON / Copy path / Insert path, and opening at a creep's memory from the selection card.
- **UC-6.4 Bot Slot Manager (Local Sim)** **`[Should]`** `[Planned]` — Assign or swap bot scripts (`starter`, `raider`, or local directory) for any room, or spawn a rival bot into an empty room mid-match.

---

## 7. Local Sandbox / God-Mode Tools
- **UC-7.1 Spawn Test Raid / Stress Test** **`[Could]`** `[Planned]` — Drop a configurable hostile squad on a room edge to test tower focus-fire, rampart defense, and Safe Mode.
- **UC-7.2 Entity & Resource Spawner** **`[Could]`** `[Planned]` — Click-to-place construction sites, full-energy containers, or boost a controller's RCL/GCL to test late-game layouts immediately.
- **UC-7.3 Kill / Damage / Refill Selected Entity** **`[Could]`** `[Planned]` — Quick inspector actions for local debugging (refill energy, damage to 10% HP, kill creep → inspect Tombstone).

---

## 8. UX, Ergonomics & Desktop Polish
- **UC-8.2 Collapsible Panels & Zen Mode** **`[Should]`** `[Done]` — Collapsible World sidebar sections, and `H` (or the Zen button) for map-only mode.
- **UC-8.3 In-App Screenshot Capture** **`[Could]`** `[Planned]` — A one-click in-app screenshot button saving to disk. Nothing is built (`make snapshot` is a goreleaser snapshot build, not a screen capture); captures are taken outside the app.

---

## 9. Out of Scope for Now (`[Won't]`)
- **UC-8.1 Keyboard Shortcuts & Cheat Sheet (`?`)** **`[Won't]`** `[Planned]` — Dropped 2026-11-28. The keys that exist stay (`Space`, `.`, `Tab`, `H` on the World page; `F1`–`F4` and `F6` for pages; `F5` / `F9`); no further hotkeys or `?` overlay.
- **UC-9.1 In-App Lua Code Editor / IDE** **`[Won't]`** `[Planned]` — Keep code editing in external editors (with `bots/types/` LuaLS/Lunar support + hot-reload).
- **UC-9.2 MMO Market, Shards & Power Creep UI** **`[Won't]`** `[Planned]` — Not applicable to the local simulation engine.
- **UC-9.3 Timeline Scrubbing / Full Match Video Replay** **`[Won't]`** `[Planned]` — Defer full tick-history recording/scrubbing in favor of state snapshots (`UC-1.6`).

---

## History

- 2026-11-28: list moved into the repo (b18558e); UC-8.1 hotkeys dropped by the user.
- 2026-12-03: renamed from `ui_use_cases.md` and re-verified. Changes: UC-8.3 from Partial to Planned
  (nothing was built); UC-2.3 room field is in the minimap header, not the top bar (4993f12); UC-2.6
  tile centring exists on the Colonies page; UC-3.4 has an action line; UC-3.5 does not show
  construction progress in the card; UC-6.1 reload is by modification-time check, not a file watcher.
