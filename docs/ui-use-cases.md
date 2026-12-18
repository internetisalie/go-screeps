# Viewer use cases (MoSCoW)

The viewer's use cases, prioritised, with what the code does today. For deciding what to build next;
the design of each page is in [ui.md](ui.md).

**Status (2026-12-17):** 46 Done, 5 not built (all Won't).

- **Priority**: **`[Must]`** core release requirement · **`[Should]`** high-value bot-dev / tactical UX · **`[Could]`** nice-to-have sandbox/overlay extras · **`[Won't]`** out of scope for now
- **Status**: `[Done]` implemented in the viewer (`internal/ui`) · `[Partial]` partially implemented · `[Planned]` not yet built

| Priority | Done | Partial | Planned | Total |
| :--- | :---: | :---: | :---: | :---: |
| **Must** | 16 | 0 | 3 | **19** |
| **Should** | 13 | 0 | 5 | **18** |
| **Could** | 6 | 0 | 2 | **8** |
| **Won't** | 0 | 0 | 5 | **5** |

---

## 1. Simulation & Server Control
- **UC-1.1 Pause / Play** **`[Must]`** `[Done]` — Pause and Play in the World control strip, or `Space` on any page, without losing camera or selection.
- **UC-1.2 Single-Step Tick** **`[Must]`** `[Done]` — Step (or `.`) advances a paused simulation by one tick; the button is disabled while playing.
- **UC-1.3 Tick Speed Control** **`[Must]`** `[Done]` — Speed presets `1x`, `2x`, `5x`, `10x`, `25x`, `Max`; the top bar shows the measured ticks per second, the Profiler's Engine Timing the measured against the requested rate.
- **UC-1.4 Reset Simulation** **`[Must]`** `[Done]` — New world… in the Open World dialog starts a fresh world from the New World dialog, which first asks to save the current world's unsaved ticks.
- **UC-1.5 Seed Picker & Match Presets** **`[Could]`** `[Done]` — The New World dialog (New world… in the Open World dialog) offers *Industry* (chosen first, and what a new `-local` world starts as), *Hivemind vs Raider*, *Sandbox Solo*, *4-Way FFA* and *Current bots*, a seed field with Random, and a map of the world it will start; a Players step then picks each player's composition (Starter, Raider or a mix of modules). See [ui.md](ui.md#snapshots).
- **UC-1.6 Save / Load State Snapshots** **`[Should]`** `[Done]` — The world is a document: its title in the top bar, marked while it has unsaved changes; **Open** and **Save** in the toolbar, Save writing back to where the world came from, with Save As… and the checkpoints in its menu; an **Open World** dialog (saved worlds beside the one picked, with its map and bots, Rename, Delete, Load file…) and **Save World As**; and a "Save changes?" alert before anything replaces a world with unsaved ticks. Each world keeps its own **checkpoints**: F5 adds one, F9 goes back to the latest, automatic ones come before edits hard to undo, and a **Checkpoints** dialog goes back to any or opens it as a new world. Autosave to `-state`. See [ui.md](ui.md#snapshots).
- **UC-1.7 Remote Server Connection** **`[Should]`** `[Done]` — A Remote Server dialog from the toolbar: server URL (with recent servers), email, password, initial room, connection health (latency, protocol, player, or why it fails), Reconnect, and switching between local and remote without a restart. The `-server`, `-user` and `-pass` flags still launch remote. See [ui.md](ui.md#remote-server).

---

## 2. Camera, Navigation & World Map
- **UC-2.1 Pan, Zoom, Orbit & Reset Camera** **`[Must]`** `[Done]` — Drag to pan, wheel to zoom about the pointer, right-drag to orbit, Yaw button for 90° turns, Reset.
- **UC-2.2 Seamless Multi-Room Navigation** **`[Must]`** `[Done]` — Panning across a room edge makes the neighbour current; the minimap switches rooms; the surrounding rooms are drawn.
- **UC-2.3 Room Jump & Bookmarks** **`[Must]`** `[Done]` — In the World page's minimap header, a star that bookmarks the room in view and a room field that suggests bookmarks and lists them from its caret; the minimap stars bookmarked rooms. The Colonies page shares the bookmarks (saved with the world) and has a directory of bookmarked, owned and nearby rooms.
- **UC-2.4 Sector Minimap / World Overview** **`[Should]`** `[Done]` — Collapsible 5×5 minimap in the World sidebar with terrain, ownership tint, structure and creep blips, and click-to-switch-room. A room with a combat or danger event in the last 100 ticks is outlined and flagged red; a room with a raid event, or that a bot's raid is under way against, in the raid colour. The Colonies page has a 5×5 sector map that marks rooms with hostiles.
- **UC-2.5 Follow Selected Unit** **`[Should]`** `[Done]` — Follow on the selection card keeps the camera on the creep and switches rooms when it crosses an exit.
- **UC-2.6 Jump to Event** **`[Should]`** `[Done]` — The Colonies page's Event Detail, and an entry of the World event feed, open World centred on the event's tile when it has one (`WorldEvent.HasTile`), else on its room; the World feed also selects the tile. Event rows on Colonies jump to the room.

---

## 3. Inspection & Selection
- **UC-3.1 Hover Quick-Inspect Tooltip** **`[Must]`** `[Done]` — The hovered tile's top entity in a floating card: icon, name, coordinates, type, owner, HP, last action, and how many more share the tile.
- **UC-3.2 Click-to-Select & Stacked Entity Disambiguation** **`[Must]`** `[Done]` — Clicking a tile selects it; when several entities share it, icon tabs in the selection card (and `Tab`) pick each one.
- **UC-3.3 Location Detail Pane** **`[Must]`** `[Done]` — The selection card shows room, `(x, y)`, terrain (`plain` / `swamp` / `wall`), the fatigue a step there costs per part, the path cost a default search gives the tile (roads 1, swamp 5, obstacles 255, with the player a private rampart lets through or an obstacle site blocks), whether a creep stands there, and the entities on the tile.
- **UC-3.4 Unit (Creep) Detail Inspector** **`[Must]`** `[Done]` — Name, owner, HP, TTL, fatigue, store, body-part tiles, the `Role:` and `Task:` its bot keeps in Memory (the bundled bots' `role`, `job`, `builderOrder` and `targetRoom`, the target named by type and tile), an `Action:` line (last tick's action and target tile, from the action log), Follow, and a Console button that opens `Memory.creeps[name]` in the Memory tree.
- **UC-3.5 Structure Detail Inspector** **`[Must]`** `[Done]` — Controller (RCL, progress, downgrade, Safe Mode and its cooldown, reservation, `upgradeBlocked`), spawns and invader cores (spawning creep and progress), construction sites (structure and build progress), link and extractor cooldowns, energy and stores, hits, decay timers, source regeneration, mineral type and amount.

---

## 4. Colony & Empire Observability
- **UC-4.1 Colony Dashboard Cards** **`[Must]`** `[Done]` — Per-colony cards on the Colonies page: RCL, energy / capacity, spawn HP, roles actual / desired, next spawn and saving, threat, remote / raid target. See [ui.md](ui.md#colonies).
- **UC-4.2 Empire & GCL Header** **`[Should]`** `[Done]` — The top bar shows GCL level and progress, colonies, rooms and creeps, and energy harvested and spent per tick over the last 100 ticks with the net.
- **UC-4.3 Bot CPU & Memory Profiler** **`[Should]`** `[Done]` — Profiler page (Ctrl+6): per bot and NPC script, metered CPU per tick (mean, peak, min, share of the limit, interrupted turns, wall time), bucket, the bot's `Memory` size as saved, bytes allocated per turn against the turn's memory limit, charts over 60 / 300 / 1,000 ticks, and Engine Timing (where a tick's wall time goes). A live Lua heap figure is out of scope: golua does not report one, and only a fork could estimate it.
- **UC-4.4 Colony Event Feed with Filters** **`[Must]`** `[Done]` — The Colonies page's event list and the World sidebar's event feed filter by category (`All`, `Combat`, `Raid`, `RCL`, `Build`, `Danger`, `Spawn`; icons on World).
- **UC-4.5 Per-Bot Console & Interactive Lua REPL** **`[Should]`** `[Done]` — Logs page (Ctrl+7) with the Bots rail, level filters (`All`, `Info`, `Warn`, `Error`), search, Clear and error tracebacks, for bots and NPC scripts; Console page (Ctrl+8) with a Lua prompt in the bot's VM.

---

## 5. Tactical Visual Overlays & Layers
- **UC-5.1 Layer Toggle Bar** **`[Must]`** `[Done]` — The World button's View menu toggles Visuals (`RoomVisual`), Blueprints (bot plans), Speech (`Creep.say` bubbles), Borders (room boundaries), Beams, HP Bars (damaged creeps, and structures for 2 s after a repair or hit, with their damage) and Grid. The layers strip has Tower DPS and Reach (walkable basins and exits) and, in a local simulation, Traffic (a heatmap of where creeps stood over the last 100, 300 or 1,000 ticks) and Event Pings (an event's tile flashes with its icon).
- **UC-5.2 Tower Damage & Range Heatmap** **`[Should]`** `[Done]` — Tower DPS layer with a legend (600 per tick at range ≤ 5 down to 150 at range ≥ 20).
- **UC-5.3 Pathfinding / CostMatrix Inspector** **`[Could]`** `[Done]` — A selected creep shows the path its `moveTo` keeps, and Shift+click measures range and path cost from the selected tile. In a local simulation, the route button in its card opens the last search `moveTo` made for it: goal, steps, cost, ops, the `costCallback`'s file and line, and the map tinted by the tiles that search priced off their terrain, or by its full matrix. The Reach layer tints each walkable basin its own colour, names any sealed off, and marks each run of exit tiles with the room it leads to, blocked or not. See [ui.md](ui.md#behaviour).
- **UC-5.4 Energy & Logistics Overlay** **`[Could]`** `[Done]` — In a local simulation, the Resources layer, showing energy, rings each extension, spawn, tower, container and link by how full it is, draws arrows for where the room's energy went over the last 100, 300 or 1,000 ticks (from sources, containers and the ground into stores, the controller, sites and repairs), and a ledger panel gives harvest in, upgrade, spawn, build, repair and towers out, the storage's trend, extensions full and energy on the ground.

---

## 6. Bot Management & Live Coding
- **UC-6.1 Hot-Reload Status & Manual Reload** **`[Should]`** `[Done]` — Directory bots reload when a `.lua` file is added, removed or modified (checked by modification time) and keep `Memory`. Each directory bot's card in the Bots rail shows its last reload (tick, or a failure in red with the error as its tooltip) and a **Reload scripts** button that reloads now, paused or running; reloads are logged on the Logs page and a failed one raises the failure banner.
- **UC-6.2 Sandbox Error Banner** **`[Must]`** `[Done]` — A bot whose turn fails (a Lua error, a CPU interrupt, or a failed hot reload) gets a banner pinned under the top bar on every page: bot name, the error, the line of bot code it names, a plain-English hint for common Lua errors, the top of its Lua stack, how many turns in a row it has failed and whether it still is, with **Copy error**, **Logs** and dismiss. A dismissed banner returns when the bot starts a new run of failures. The engine enforces no `Memory` size limit, so there is no memory-limit failure to report.
- **UC-6.3 Live `Memory` Tree Explorer** **`[Should]`** `[Done]` — Console page: a collapsible tree of each bot's `Memory`, read live, with a go-to-path box, Copy as JSON / Copy path / Insert path, and opening at a creep's memory from the selection card.
- **UC-6.4 Bot Slot Manager (Local Sim)** **`[Should]`** `[Done]` — From the Bots rail, mid-match: change a bot's script (`starter`, `raider`, or a local folder), remove a bot, or add a new bot, under a name of its own, in an unowned room.

---

## 7. Local Sandbox / God-Mode Tools
- **UC-7.1 Spawn Test Raid / Stress Test** **`[Could]`** `[Done]` — In a local simulation, the tile menu's Send test raid sends invaders in from the room's open edge nearest the tile, claimed neighbour or not: a lone melee invader, a small squad (melee, ranged, healer), or a big boosted squad of five. They enter at once, paused or running, and the event feed records the raid.
- **UC-7.2 Entity & Resource Spawner** **`[Could]`** `[Done]` — In a local simulation, the tile menu's Place puts down a construction site by the game's rules (those refused are greyed), a built container or storage full of energy, or a 1,000-energy pile; sites and structures go to the room's owner, or to a bot chosen from the menu in an unowned room. An owned controller's Sandbox menu (the flask in its card) sets its RCL from 1 to 8 and raises its owner's GCL a level.
- **UC-7.3 Kill / Damage / Refill Selected Entity** **`[Could]`** `[Done]` — In a local simulation, a creep's Sandbox menu (the flask in its selection card, or Sandbox in the tile menu) fills or empties its energy, sets its HP to 75, 50, 25 or 10% or heals it, and kills it, leaving a tombstone to inspect. Each takes effect at once, paused or running.
- **UC-7.4 Open a Scene** **`[Should]`** `[Done]` — The New World dialog's Scenes tab lists ready-made worlds from the scenario files (a running factory, a worked deposit, reacting labs, a fresh colony, a market rivalry), grouped by topic with a filter, each described with a picture of its room; Start scene opens it paused or running with the camera on what it shows. `-scene` opens one at launch.

---

## 8. UX, Ergonomics & Desktop Polish
- **UC-8.2 Collapsible Panels & Zen Mode** **`[Should]`** `[Done]` — Collapsible World sidebar sections, and `H` (or the Zen button) for map-only mode.

---

## 10. Industry & Trade

The viewer's side of moving the simulation toward industry: the engine, Lua API and bot work, and the
phases named here, are in [industry.md](industry.md). Each item waits for the phase it names.

- **UC-10.1 Industry Match Preset** **`[Must]`** `[Done]` — Phase 1. A New World preset that starts mid-game colonies, guarantees a spread of minerals across the area and has invaders off.
- **UC-10.2 Credits & Stockpiles** **`[Must]`** `[Done]` — Phase 1. Each player's credits and their rate in the top bar; key resource stockpiles on the Colonies cards, in place of Threat and Raid target in an industrial match. See [ui.md](ui.md#pages-and-the-top-bar).
- **UC-10.3 Industry Object Inspection** **`[Must]`** `[Done]` — Phases 1–4. The selection card shows every resource in any store, the terminal's store and cooldown, and in turn labs (mineral, cooldown, reaction), factories (level, cooldown, product) and deposits (type, cooldown, decay). Built: every resource in a store, in its own colour and icon; the terminal's cooldown; labs (mineral, energy, cooldown, the reaction its neighbours feed it, and what its compound boosts); a factory (a product block with the product's icon, the amount a run makes and a cooldown dial, its level and the operated effect's ticks left on a gold bar, and the chain's target, then its components held against a run's and the runs it holds); and a deposit (a hero row with its last cooldown and a cooldown dial, what was harvested and when it decays, and the players whose creeps work it). Power objects: a power spawn (processing, energy and power, its owner's GPL, what it processed), a power bank (its power and a decay dial, who attacks it and when it breaks), a power creep (level, TTL dial, ops, each power's cooldown, whether room powers are enabled) and an observer (the room it observes, or the one it last observed and when). See [ui.md](ui.md#world). Mockups: `docs/mockups/UC-10.3-factory-B.png`, `docs/mockups/UC-10.3-factory-level-A.png`, `docs/mockups/UC-10.3-power-A.png`.
- **UC-10.4 Market Page** **`[Should]`** `[Done]` — Phase 1. The market as a whole: each resource's price, the order book, a candle per market day (open, high, low, close and average) with its volume, and every recent deal. A player's own finances are in UC-10.10. See [ui.md](ui.md#market).
- **UC-10.5 Resource Flows** **`[Should]`** `[Done]` — Phases 1–2. The Energy layer widened to every resource, and terminal shipments between rooms on the minimap and the Colonies sector map. Built: shipments on the minimap and the Colonies sector map (the Shipments layer, one setting with a toggle in each map's header), and the Resources layer, which shows any one resource's flows, stores and ledger, picked in its card's header (mockup: `docs/mockups/UC-10.5-resources-B.png`).
- **UC-10.6 Industrial Events** **`[Should]`** `[Done]` — Phase 1. Trade, produce and extract event kinds in the World and Colonies feeds, each with its filter. Built: trade, extract, lab (a lab beginning a new product, a creep boosted) and factory (a factory beginning a new product); the Industry filter keeps lab and factory events, which the filter row has no room to part.
- **UC-10.7 Production Pipelines** **`[Should]`** `[Done]` — Phases 2–3. The lab reactions and factory recipes running, their cooldowns and inputs, and the boosts applied to creeps. Built: the Labs and Factory layers' cards, flow diagrams from top to bottom: for labs, from reagents through each product to the creeps boosted with it; for the factory, toward the chain's target its bot keeps, from its components (a deposit resource from the highway, a bar from the room's mineral, a commodity from its own parts) held against a run, the one being made now marked, through the target, with its level and operated time for a levelled one, to the market (see [ui.md](ui.md#world)). Mockups: `docs/mockups/UC-10.7-factory-B.png`, `docs/mockups/UC-10.7-factory-chain-A.png`.
- **UC-10.8 Industry Models** **`[Should]`** `[Done]` — Phases 2–4. 3D models for lab, factory, deposit and the power objects, and action visuals for reactions, production and terminal transfers. Built: the lab, a reactor drum (`objects.hlsl` kind 18) whose window strips fill with its mineral in that mineral's colour, a rim ring of that colour, the mineral's symbol lying flat on its lid (zoom 1.5 and over), and a yellow pip while it holds energy; a reaction draws a beam from each reagent lab into the product lab (out of it for a reverse reaction) in the reagent's colour, with pulses running the way the minerals go, until the lab's cooldown ends (`iso/labs.go`; the engine logs both reagent labs, as actionLog's x1, y1, x2, y2). A compound takes the colour of its first mineral other than H, O and X. The factory (kind 19), a hall with lit windows, a chimney and a press on its roof whose head takes its product's colour, drops as a run begins and rises as the cooldown runs out, over an arc at its base that shrinks with the cooldown; once it has a level, that level on a white diamond over its roof from zoom 1, and while it is operated a thin gold ring round its base that empties clockwise from the back as the effect runs out, faint where it passes behind the factory, with a bright head that breathes; a run draws beams from the room's storage and terminal into it in the product's colour, with pulses running in, and a puff from its chimney (`iso/factory.go`). The deposit (kind 20), tall hexagonal crystals in its resource's colour splaying out of a round dark plinth, ringed by ten segments lit in that colour where its cooldown has run, so a deposit ready to harvest is lit all round, and a soft glow of that colour round its crystals; harvest beams to a deposit take its colour. The room's mineral (kind 4), set apart from the source's slab of golden pyramids, is a basalt geode split open at the top with crystals in its mineral's colour, dull metal while it regenerates, and from zoom 0.8 its symbol floating above it on a dark badge ringed in that colour, kept 16–30 px across so it reads zoomed out (`iso/minerals.go`; mockup `docs/mockups/mineral-B.png`, kept locally). The power bank (kind 21), a crimson crystal in a square stone frame that cracks as its hits fall, its glow dimming with them, and a strip on the frame lit for the decay left; the power spawn (kind 22), an octagonal base with a standing ring round a pulsing crimson core, its rim lit yellow for its energy and red for its power, and while it processes a red beam rising from the core with pulses running up; the observer (kind 23), a dish on a mast that turns while it observes, with a cyan scan of pulses running toward the observed room's bearing to the room's edge, both held for 20 ticks after an observation and the scan fading over them, since a bot may observe a room only once in a thousand ticks; the power creep (kind 24), a bobbing capsule in its owner's colour with a visor and a gold halo, golden sparks spiralling up when it uses a power, and its level on a white diamond at its shoulder from zoom 1 (`iso/power.go`). Mockups: `docs/mockups/UC-10.8-lab-B.png`, `docs/mockups/UC-10.8-factory-A.png`, `docs/mockups/UC-10.8-factory-level-A.png`, `docs/mockups/UC-10.8-power-A.png`, and the Bots rail `docs/mockups/UC-10-power-rail-A.png`.
- **UC-10.9 Industrial Sandbox Tools** **`[Could]`** `[Done]` — Phases 1–3. Seed a stockpile, place a terminal or labs, spawn a deposit, and inject NPC orders or a price shock, alongside Send test raid. Built: a terminal, labs and a factory (placed full of energy; a lab loaded with any mineral or compound from its Sandbox menu), stockpiles and credits, NPC orders and price shocks, and in a highway room a fresh deposit of the room's type.
- **UC-10.10 Empire Inventory & Finances** **`[Could]`** `[Done]` — Phase 1. A Finances page beside Colonies, per player: resource totals across their rooms with their trend, and their finances — credits and rate, what they sold and bought, each deal against the day's price, and the energy deals cost. See [ui.md](ui.md#finances).

---

## Out of Scope for Now (`[Won't]`)
- **UC-8.1 Keyboard Shortcuts & Cheat Sheet (`?`)** **`[Won't]`** `[Planned]` — The cheat sheet is dropped. The keys are Ctrl+1–8 for the toolbar's pages by position, `Space` to play or pause and Alt+1–6 for the speed on every page, `.`, `Tab` and `H` on the World page, and `F5` / `F9`; there is no `?` overlay.
- **UC-8.3 In-App Screenshot Capture** **`[Won't]`** `[Planned]` — Dropped. Captures are taken outside the app (`make snapshot` is a goreleaser snapshot build, not a screen capture).
- **UC-9.1 In-App Lua Code Editor / IDE** **`[Won't]`** `[Planned]` — Keep code editing in external editors (with `bots/types/` LuaLS/Lunar support + hot-reload).
- **UC-9.2 MMO Market, Shards & Power Creep UI** **`[Won't]`** `[Planned]` — Not applicable to the local simulation engine.
- **UC-9.3 Timeline Scrubbing / Full Match Video Replay** **`[Won't]`** `[Planned]` — Defer full tick-history recording/scrubbing in favor of state snapshots (`UC-1.6`).

---
