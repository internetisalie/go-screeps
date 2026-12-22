# Viewer UI

The desktop viewer's design, page by page: what each page shows, the layout and behaviour it keeps,
which storyboard it follows, and what is still open. For people changing the viewer or judging what to
build next. How the code is organised (models, panes, the scene, styling, tests) is in
[`internal/ui/README.md`](../internal/ui/README.md) and is not repeated here; the use-case checklist is
[ui-use-cases.md](ui-use-cases.md). How the viewer uses gowaku, and its traps, is in
[gowaku-tips.md](gowaku-tips.md).

**Status (2026-12-17):** Eight pages (World, Colonies, Finances, Manufacturing, Market, Profiler, Logs, Console), the world as a document (Open, Save) and
the failure banner are built for local simulations; a remote session shows World only. The Remote
Server dialog switches between the two. Not built from the storyboards: the scripts tree of SB-4. The
SB-6 shortcuts overlay was dropped.

## Pages and the top bar

The viewer's main package is `cmd/go-screeps`; `internal/ui/app.go` parses the flags (listed in the
top-level README). Every page sits under the same top bar (`internal/ui/tactical.go` `buildEmpireBar`)
and the failure banner (below).

| Page | Key | Storyboard | Capture (2026-12-03) | Code |
|---|---|---|---|---|
| World | Ctrl+1 | [SB-1](mockups/SB-1.jpg), [SB-2](mockups/SB-2.jpg) | [ui-world](captures/ui-world.png) | `world_page.go`, `tactical.go`, `inspector.go` |
| Colonies | Ctrl+2 | [SB-3](mockups/SB-3.jpg) | [ui-colonies](captures/ui-colonies.png) | `dashboard*.go` |
| Finances | Ctrl+3 | UC-10.10 (local only) | — | `finances.go` |
| Manufacturing | Ctrl+4 | mockup A (local only) | — | `manufacturing.go`, `manufacturing_data.go` |
| Market | Ctrl+5 | UC-10.4 mockup (local only) | — | `market.go` |
| Profiler | Ctrl+6 | [SB-4](mockups/SB-4.jpg) | [ui-profiler](captures/ui-profiler.png), [NPC script](captures/ui-profiler-npc.png) | `workbench.go` |
| Logs | Ctrl+7 | SB-4 | [ui-logs](captures/ui-logs.png) | `workbench_logs.go` |
| Console | Ctrl+8 | SB-4 | [ui-console](captures/ui-console.png) | `workbench_console.go`, `workbench_memory.go` |
| Remote Server (dialog) | — | SB-5, left panel | — | `remote_dialog.go`, `recent_servers.go` |
| Checkpoints (dialog) | F5 add, F9 back to the latest | — | [ui-checkpoints](captures/ui-checkpoints.png) | `checkpoints.go`, `checkpoint_dialog.go` |
| Open World, Save World As (dialogs) | — | [SB-5](mockups/SB-5.jpg), centre panel | — | `document.go`, `snapshot_dialog.go`, `snapshot_widgets.go` |
| Debugger (dialog) | — | — | — | `debug_dialog.go` |
| Failure banner | — | SB-4, top banner | [ui-failure-banner](captures/ui-failure-banner.png) | `failure_banner.go` |

**Top bar.** Left to right: in a local simulation Pause / Play / Step and the speed (`1x 2x 5x 10x 25x
Max`, a pill that opens a menu of them), as they run the game on every page; the tick they advance and
a rate badge; then for a local simulation the world's title, which opens its checkpoints, with an
amber dot while it has unsaved changes ([Snapshots](#snapshots)), GCL level with a progress bar
(control points in its tooltip), the GPL beside it in power's crimson once the first bot has processed
power (the power to the next level in its tooltip), colony, room and creep counts, and the first bot's
energy: harvested and spent per tick over the last 100 ticks, then the net in green or red
(`LocalRunner.EmpireStats`, from `World.EnergyLedger`; spending counts spawning, renewing, building,
repairing, upgrading and tower actions), then its credits and their change per tick over the last
1,000 ticks (`LocalRunner.CreditRate`, from the runner's finance samples, `lua/finance.go`). On a
window narrower than 1,500 px (`wideBarWindow`) the energy figures are in the counts' tooltip instead
and the GCL and GPL bars are shorter; the counts are cut short when there is still no room. The badge
shows the *measured* ticks per second (`LocalRunner.MeasuredTPS`), with the requested speed in its
tooltip; a paused game has none, as the Pause button says so. A remote session shows the requested
rate. Step is disabled while playing; Space works on every page and `.` on the World page. The tick
and badge have minimum widths, and the GCL and GPL gauges a fixed one, so the bar does not shift as
they change. At the right is the page toolbar, and in zen mode an Exit Zen pill.

**Page toolbar** (`main_toolbar.go` `mainToolbar`). Four groups of icon-only buttons split by thin
rules: Open and Save of the world ([Snapshots](#snapshots)), map pages (World, Colonies, Market), bot
development pages (Profiler, Logs, Console), and Remote Server and Debugger. Each
button's name and key are in its tooltip, and the current page is lit. Rule for the whole viewer: a
button that shows a page or a dialog is icon-only; a command button (Run, Clear, Save, Delete) keeps its
label (`commandButton`). The group rule is not a segmented control; the recessed radio track
(`sbRadioGroup`) is kept for choosing one of several settings.

World is a split button (`widgets.SplitIconButton`): its caret opens the **View menu** (`view_menu.go`),
the World map's display settings as checked items: Visuals (`RoomVisual`), Blueprints, Speech, Borders,
Beams, HP Bars and Grid. Taking one flips it and, from another page, shows World. These are set once
and left, so they live here and the layers strip keeps the layers that answer a question.

Action beams (a creep's harvest, transfer, withdraw, pickup, upgrade, build, repair, attack and heal,
and a lab's reaction) carry two pulses running the way what moves goes: into the creep for harvest,
withdraw and pickup, out of it otherwise. They run a beam's length every 5 ticks, at most 2.5 times
a second (`worldScene.flowRate`), and stand still while the simulation is paused. A beam stays at least 0.6 s
(`beamHold`), from where the actor stood when it acted, so it shows at high speeds, where a tick is
over in a frame or two. The viewer samples the world once a frame, so each object also carries the
last actions it logged, with their tick and its tile, as `recentActions`, and a beam from a tick
between frames still draws.

**Keys.** Ctrl+1 to Ctrl+8 open the toolbar's pages by position (Command on macOS), Space plays or
pauses, Alt+1 to Alt+6 pick the speed from 1x to Max, F5 adds a checkpoint and F9 goes back to the
latest, on every page (`shortcuts.go` `viewerShortcuts`); they are bound only in a local simulation. A
focused text field keeps Space. The toolbar and top-bar buttons give up the keyboard after a click
(`widgets` `clickAndRelease`), so Space after a click plays or pauses rather than pressing the button
again. The World page adds H (zen), `.` (step while paused) and Tab (next entity on the selected
tile). There is no `?` overlay (UC-8.1).

**Remote sessions.** Without a local runner the Open, Save, Colonies, Market, Profiler, Logs, Console and Debugger buttons
are disabled, the playback controls are hidden, and the sidebar shows a room overview in place of bot
cards. The Remote Server button, before Debugger in the same toolbar group, is lit.

## World

The 3D isometric map with its controls. Storyboards [SB-1](mockups/SB-1.jpg) (chrome, sidebar, minimap)
and [SB-2](mockups/SB-2.jpg) (hover and selection cards). Capture:
[ui-world](captures/ui-world.png), an upgrader selected; its bot says each creep's role.

### Layout

| Region | Contents | What stays put |
|---|---|---|
| Control strip | The layers: Tower DPS and Reach; in a local simulation also Traffic, Event Pings, Resources, Labs and Factory; icons alone below 780 px (Shipments is in the Minimap header). At the right Yaw (click turns 90°), Zoom readout, Reset (the camera), Zen. The room in view is the viewport's watermark and the Minimap header's field. The display settings are in the View menu on the World button. HP Bars (View menu) covers damaged creeps and, for 2 s after a repair or hit, structures: a bar, green when repaired and red when hit, or for a wall or rampart its hits ("3.9M ▼"); each hit floats its damage up ("−90"). | — |
| Left sidebar, 288 px | Heading "Bots" ("Room" when remote); a two-line card per bot: emblem, name, home room and RCL; then creep count, a 48 px energy pill with the battery icon inside (figures in its tooltip) and the status (threat, raid target, next spawn, or "Economy stable"), cut to the line with the whole of it in a tooltip; a next-spawn goal sits on a pill tinted to its progress (energy saved toward the body, or ticks of it spawning, from the bot's `nextSpawnHave`/`nextSpawnNeed` room memory); click opens the bot's home room. Under them a line per power creep the bot has (`BotSummary.PowerCreeps`): its icon, name, an "Op N" level chip, and its ticks to live and ops once spawned, "not spawned" otherwise. Then Events, its kind filter on the header line, and Minimap with the bookmark star and room field in its header, each collapsible to its header. | Bot cards take their natural height; the feed fills what is left and scrolls inside itself; the minimap is pinned to the bottom, and a collapsed feed leaves its space empty so the minimap stays there. |
| Viewport | Room-name watermark (top left); hover card (bottom left); the right column (`layer_cards.go` `rightColumn`): a card for each lit layer with one (Tower DPS, Reach, Traffic, Resources, Labs, Factory) from the top, and the selection card at the bottom. One layer card is open at a time; the others fold to a header with the layer's one-line summary ("Basin 1 · 1,935 tiles", "in 20.0/t · out 34.7/t"). A layer turned on opens its card; a header opens its card or folds the open one; the open card is saved with the view. The selection card is always shown whole; when the column is short of room, the open card's body scrolls under its header (`basic.Scroll` with `Fit`, no taller than its content). All are 312 px wide (`viewportCardWidth`), so their edges line up. | Mockup: `docs/mockups/right-column-A.png`. |
| Hint bar | Mouse help (including Right-Click: Menu and Shift+Click: Measure) and the session status text. | — |

Zen mode (H, or the Zen button) hides both strips, the sidebar and the hint bar.

### Behaviour

- **Loading the 3D models** (`tactical.go` `loadingNotice`, `iso/shader_warmup.go`): until the GPU
  driver has compiled every object shader (one a model, and the creep's one a role: 28), the viewport
  is covered by a card with "Loading 3D models", the count, a bar and the next model's name
  ([capture](captures/ui-loading.png)). It stays blank for the first 300 ms, so a warm cache does not
  flash it. The simulation waits until the shaders are done or another page is shown
  (`viewerState.releaseSim`).
- **On walls** (`iso/wall_lift.go`): natural walls are drawn raised, (4 + 4·depth ± 0.45)·zoom px
  by their depth into the rock. What stands on a wall tile (a deposit, a keeper lair, a road
  tunnelling through and the creeps in it) is drawn on that top, so it stays on its tile at every
  yaw; a creep climbs into a tunnel over its move.
- **Camera** (`world_surface.go`): drag pans, wheel zooms (0.4× to 8×) about the pointer, right-drag
  orbits. Panning across a room edge makes the neighbouring room current (`worldScene.recenterOnPan`);
  past the world's edge it recentres only along the axis that stays inside. Viewing never adds rooms:
  every switch (pan, minimap, room field, bookmark, bot card, event, sector map) refuses a room
  outside the world (`worldScene.inWorld`), and the room field keeps the refused name. The world's
  edge is an amber line along each side of a room in view that faces out of it (`Painter.InWorld`,
  `iso` `drawWorldEdge`); nothing is drawn past it. Reset keeps the yaw and refits.
- **Map marks** (`map_marks.go`, drawn by `iso/marks.go`): a selected creep gets outlines at range 1
  (solid) and 3 (dashed), labelled at their left corners, and the path its `moveTo` will take: dots on
  the tiles ahead, a hollow marker on the last, labelled with the creep's task and the steps left. The
  path is the creep's `memory._move`, which `moveTo` keeps for `reusePath` (`LocalRunner.CreepRoute`),
  read with the creep's Memory once a tick and shown for up to 50 ticks after it was found; a creep with
  no live path (tired, arrived, or moved some other way) has none. Shift+click pins a ruler from the selected tile to another: a dashed line labelled with the
  range and the cost of the cheapest path there (the per-tile costs above, creeps ignored), or "no
  path". Shift+click on the same tile again takes it away, and it goes with the selection.
- **Path search** (`path_search_view.go`, drawn by `iso/traffic.go`): in a local simulation, the route
  button in a creep's card shows, in place of the card, the last search its bot's `moveTo` made for it
  (`LocalRunner.CreepSearch`, kept by the bot VM for a creep's lifetime): the goal and range, the steps,
  cost and ops found, the `costCallback`'s file and line or none, and ignoreCreeps, ignoreRoads or a
  search that went through creeps for want of a way round them. The map dims the room's ground and tints
  the tiles the search priced off their terrain: cheaper (roads), dearer, or blocked (structures,
  creeps, a callback's 255), outlined above whatever stands on them; tiles the `costCallback` changed
  are outlined white. Show full matrix tints every open tile by its own cost against a plain tile. A
  search kept for another room asks to view that room; `PathFinder.search` is not kept.
- **Reach** (`reach.go`, `reach_layer.go`, drawn by `iso/traffic.go`): works in a local simulation or
  against a server, from the room's terrain and objects. A basin is the tiles a creep can walk between
  (8-way), counting a private rampart's tile as walkable since its owner's creeps can use it, and
  ignoring creeps. Each basin is tinted its own colour, the largest blue; the others are named on the
  map at their middle tile ("Basin 2 · 14 tiles · sealed"), up to six. An exit is a run of exit tiles
  on one edge, as the terrain makes them; each is filled and outlined green, or grey with "blocked"
  when structures leave it reaching no basin, and labelled with the room across that edge and its width
  ("→ W9N8 · 12 tiles"). Its card lists the basins, largest first, with their size and
  the exits each reaches, and counts the exits per side.
- **Map labels** (`map_labels.go` `mapLabel`, `mapLabelLayer`): every chip pinned to the map — range
  rings, the path's end, the ruler, Reach's exits and basins — is a `mapLabel`: a point on screen, text,
  an optional icon, an optional ink for its text and border, a placement (beside the point, centred on
  it, or above it on a stem with a dot on the point) and a nudge. The layer lets the pointer through, is
  clipped to the viewport, so a label by the room's top edge does not cover the toolbar, and leaves out
  labels well off screen.
- **Tile menu** (`map_menu.go`): a right click without a drag selects the tile, without following,
  and opens Copy ID (the top entity's), Copy RoomPosition (`new RoomPosition(x, y, 'room')`), in a
  local simulation Send test raid and Place, and for a creep Follow, Open in Memory and the Sandbox
  submenu.
- **Place** (`sandbox_menu.go` `placeMenu`, `engine/sandbox_place.go`): a construction site by the
  game's own rules, those it would refuse greyed; a built container or storage full of energy,
  greyed on a tile that already holds a structure other than a road or rampart; and a 1,000-energy
  pile. Sites and structures go to the room's owner, or in a room nobody owns to the bot picked
  from a submenu per bot. Each lands at once between ticks, paused or running.
- **Industrial sandbox** (UC-10.9; `sandbox_menu.go`, `engine/sandbox_market.go`): in an owned room,
  Place also offers a built terminal with 20,000 energy and a built lab full of energy; Stockpile, which puts 100k energy, 20k of the
  room's mineral or 5k of every base mineral in the owner's storage (its terminal when it has none),
  greyed until it has one, and gives the owner 10,000 credits; and Market, which places a 10k NPC buy
  or sell order for the room's mineral (never refilled or repriced) or scales that mineral's NPC prices
  ×2 or ×0.5 until cleared. A price shock is not saved with the world. In a highway room, Place also
  offers a fresh deposit of the room's type.
- **Controller Sandbox menu** (`controllerSandboxButton`): an owned controller's card has a flask
  button whose menu sets the RCL from 1 to 8, starting the level afresh with a full downgrade timer
  and recording it in the event feed, and raises the owner's GCL to the start of the next level.
- **Lab Sandbox menu** (`labSandboxButton`): an owned lab's card has a flask button whose menu
  loads it with 3,000 of a base mineral or compound (submenus: base minerals, tier 1 and
  intermediates, tier 2, tier 3) in place of its mineral, empties its mineral, or fills or empties
  its energy (`engine` `SandboxLab`, `SandboxLabEnergy`), so a reaction or boost can be tried at once.
- **Send test raid** (`sandbox_menu.go` `raidMenu`, `engine/sandbox.go` `SandboxRaid`): names the
  room's open edge nearest the tile and offers a lone melee invader, a small squad (melee, ranged,
  healer) or a big boosted squad of five. The squad enters on that edge's open tiles, the first
  nearest the tile and each next beside the last, at once between ticks, whether or not the
  neighbour that way is claimed; the invader AI runs it from the next tick, and the event feed
  records the raid at the first invader.
- **Traffic** (`map_layers.go`, drawn by `iso/traffic.go`): tints each tile of the room in view by how
  many ticks creeps stood on it, blue through violet to magenta on a square-root scale, so roads read
  apart even beside a parked miner. The runner counts every room every tick (`LocalRunner.Traffic`,
  the last 1,000 ticks), because the UI does not see every tick at speed. Its card picks the window
  (100, 300 or 1,000 ticks, 300 by default), shows the scale from 0 to the busiest tile's visits, and
  says how many ticks are recorded while that is fewer than the window.
- **Event Pings** (`map_layers.go`, `iso/traffic.go`): an event with a tile in the room in view sends
  two rings spreading out from that tile, fills and outlines it in the event's colour, and floats a chip
  with its icon above it. The chip grows with the zoom, and an event off screen keeps its chip on the
  viewport's nearest edge. A ping lasts 5 seconds of wall time at any speed, paused or not, fading over
  the last 2. Pings follow the Event Feed's kind filter; events from before the view opened, and those a loaded save brings back, do not ping.
  Pressing an event in the feed pings it again from the start, whether or not the layer is on.
- **Resources** (`energy_layer.go`, `resource_layer.go`, drawn by `iso/energy.go`; UC-5.4, UC-10.5):
  one resource at a time, picked in its card's header (a field with the resource's symbol in its
  colour; its menu lists energy, then the base minerals with their names, then compounds, of what the
  room holds or moved over the window; saved with the view). For energy it dims the map and rings each extension,
  spawn, tower, container and link on its tile, the ring filled round from one corner by how full the
  store is; an empty one's ring is hollow and its tile tinted red. Curved arrows on the ground show where
  the room's energy went over the window, as wide as the energy a tick: yellow from a source, amber from
  a container, the ground or a tombstone, orange from other stores and links, green into upgrading, blue
  into building and repairing. Energy a creep carries counts from where it took it (`engine`'s
  `EnergyFlows`: a source, store or pile), so a hauler's trips draw container → storage; energy carried
  in from another room counts from the edge tile the creep entered on, also amber. Arrows of one
  kind from one tile into one type of target merge per cluster of targets within 3 tiles, ending at the
  cluster's weighted centre; at most 40 are drawn, none under 0.05 a tick. An arrow fades by how long
  ago its energy last moved, down to 20% for energy that last moved at the window's start, and one from
  a pile, tombstone or ruin starts at a chip with that thing's icon, as it may since have gone. The
  runner records every room's flows every tick (`LocalRunner.EnergyFlows`, the last 1,000 ticks). Its
  card picks the window (100, 300 or 1,000 ticks), gives the rates of harvest in and
  upgrade, spawn, build, repair and towers out, the storage's energy and trend, extensions full, and
  energy on the ground. For a mineral or compound, the rings are the storage, terminal, containers,
  labs and factory holding it (a lab's out of its 3,000), and the arrows, all in its colour
  (`iso.MineralColor`), run from the mineral to where miners take it and on to the stores haulers fill,
  and from each reagent lab into the lab that reacts it. Its ledger gives mined, bought, received and
  made by reactions in, and reacted, sold, sent and boosted out; then the storage's amount and trend,
  the terminal's, how many labs hold it, and what lies on the ground. The engine records every
  resource's flows (`EnergyFlow.Resource`; kinds react, produce, boost, buy, sell, send, receive, and
  terminal for a deal's or send's energy fee). The folded card reads "K in 4.0/t · out 2.0/t".
- **Labs** (UC-10.7; `lab_pipelines.go`, `lab_pipeline_card.go`): a card only, for the room in view.
  Each product its labs reacted within 3 of its REACTION_TIMEs (from an output lab's actionLog, or its
  `recentActions` for a tick the viewer did not see) is a flow diagram, top to bottom: the two reagents,
  each with the room's stock (storage, terminal and labs) beside a pie whose bright slice is the
  share in the input labs; the product,
  with its rate (5 a REACTION_TIME per output lab), a stopwatch whose rim empties as the soonest output
  lab's cooldown runs down, with the ticks left or Ready beside it, what the output labs hold of their
  capacity, and the stock; and, joined to it, a node per role and part boosted with it among the
  room's creeps: how many creeps and parts, the boost's effect, and the compound the parts took (30
  each). A compound the creeps carry that the room is not making gets a row of its own. Nodes and
  joins take the map's mineral colours (`iso.MineralColor`). Folded, the card shows the reaction and
  rate, or how many reactions and their total rate, "idle" or "no labs". Mockup:
  `docs/mockups/UC-10.7-labs-B.png`.
- **Cooldowns** count down everywhere (`cooldownText`): the ticks left ("5 ticks") or Ready, and a
  dial or stopwatch of the share left, emptying as it runs.
- **Factory** (UC-10.7; `factory_pipeline.go`): a card only, for the room in view, leading to the
  chain's target, which the bundled bots keep in `Memory.rooms[room].chain.target`
  (`factory_chain.go`, read once a tick in a local simulation) while the factory makes it or a
  commodity in its recipes, else to what the factory makes. Top to bottom: a column per component
  other than energy, with what the room holds of it (storage, terminal and factory) against a run
  of the target ("75 / 35 ✓" once there is enough), the one the factory is making now ringed in blue
  with "making now" and its cooldown — a bar under its mineral's node with the bar's own recipe ("500
  U → 100 in 20 ticks"), another commodity under a node of its own components and what the room
  holds of them — joined into the target's node: its name, a gold diamond with its level and "Level
  N" for a levelled commodity, what a run makes and the energy it takes, a stopwatch for the cooldown
  left, emptying, with the ticks left or Ready, for a levelled one a gold bar of the operated
  effect's ticks left (or "Not operated"), and how much of it the factory has made since it was
  built (`Entity.Made`, saved, in the snapshot's `madeOf`); then the market: the target in stock
  and, in a local simulation, how much its terminal sold in the deals history. Nodes and joins take
  each resource's colour (`resource_ink.go`: a deposit commodity its deposit's, a bar its
  mineral's). Folded, the card shows the product and its cooldown run ("wire · 3/8", or "wire ·
  ready"), "idle"
  or "no factory". Mockup:
  `docs/mockups/UC-10.7-factory-B.png`, levelled `docs/mockups/UC-10.7-factory-chain-A.png`.
- **Shipments** (`shipments.go`; its toggle is in the Minimap header, not this bar, as only the
  maps draw it, and the Colonies sector map's header has the same toggle, sharing the setting):
  draws on the minimap, and on the Colonies sector map over its tiles, the terminal transfers,
  sends and deals, of the last 300 ticks with an end in the 5×5 rooms: an arc per route and
  resource in the resource's colour, from a dot to a ring at the rooms' tile centres, tagged with
  the resource and amount at its middle (`World.TransactionsSince`).
- Reach, Traffic, its window, Event Pings, Energy and its window, Labs, Factory, and Shipments are saved with the view, like Visuals.
- Where the strip is narrower than 780 px, the layer pills show their icons alone, each naming its
  layer in a tooltip.
- **Hover card**: the top entity on the tile under the pointer: icon, name, coordinates, type and owner,
  HP, last action, and how many more share the tile.
- **Selection card** (`inspector.go` `buildFloatingSelectionCard`): location; terrain with the fatigue
  a step costs per part; the path cost a default search gives the tile (`tile_cost.go`: plain 1, swamp
  5, road 1, obstacles 255; a private rampart's owner and an obstacle site's owner see it differently,
  and a creep on the tile is noted). When several entities share the tile, icon tabs (and Tab) pick
  one; then the entity card (`entity_card.go`): HP, controller progress, downgrade, safe mode and its
  cooldown, reservation and upgrade block; construction-site structure and progress; link and
  extractor cooldown; source energy and regeneration; mineral type and amount; spawning creep and
  progress (spawns and invader cores); store, with every resource on a grid when it holds more than
  one; a terminal's cooldown; a lab's mineral (of 3,000) and energy (of 2,000) in place of the store,
  its cooldown out of its compound's reaction time, the reaction two labs within range 2 feed it
  (`lab_section.go`: reagent chips with their labs' tiles, then the product in a dial that fills with
  what the lab holds of it out of 3,000; shown only when both
  stand), and what its compound boosts at 30 of it and 20 energy a part
  ([UC-10.3 mockup](mockups/UC-10.3-lab-AB.png)); a factory's product block (its product's icon, "Making
  wire", what a run makes, a cooldown dial; once it has a level, a gold diamond with it and a gold bar
  of the operated effect's ticks left of its length, or "Not operated"; and the chain's target when
  that is another commodity, with what a run of it makes and its level), its components held against
  a run's and the runs it holds ([mockup](mockups/UC-10.3-factory-level-A.png)); a deposit's hero row (its resource, last cooldown, a cooldown dial), what was harvested and
  when it decays, and chips for the players whose creeps stand beside it
  ([UC-10.3 mockup](mockups/UC-10.3-factory-B.png)); a power spawn's hero row (Processing or Idle,
  "1 power + 50 energy a tick"), its energy of 5,000 and power of 100, its owner's GPL with the power
  to the next level, and what it has processed; a power bank's hero row (its power, a decay dial),
  each player whose creeps beside it attack it with their ATTACK parts' hits a tick, when it breaks at
  that rate, and that it returns half its damage; a power creep's hero row (level, class, a TTL dial),
  its ops, each power with its level, effect and a cooldown dial, and whether its room has powers
  enabled; an observer's room this tick, or the room it last observed and how many ticks ago, and
  its range (`power_section.go`,
  [UC-10.3 mockup](mockups/UC-10.3-power-A.png)); decay. Resources take their own colour and,
  where one is drawn, their icon (`icons/resources`). A creep adds fatigue, its body as lettered part
  tiles with TTL, `Role:` and `Task:` lines, and an `Action:` line from the engine's action log (last
  tick's action and target tile, or Idle). Role and task come from `Memory.creeps[name]`, read off the
  UI thread once a tick (`creep_assignment.go`): `role`, a `job` (`Hive.act`) or `builderOrder`, and
  `targetRoom`, the target named by type and tile when it is in the room. Its header has a Console
  button that opens `Memory.creeps[name]` in the Console's Memory tree, a Sandbox button, and Follow.
- **Sandbox menu** (`sandbox_menu.go`, local simulation only): Fill energy, Empty energy, Set HP
  (75, 50, 25 or 10%), Heal to full, and Kill (leaves a tombstone). Each edit lands at once between
  ticks, paused or running (`LocalRunner.Sandbox`, `engine/sandbox.go`): lower HP is taken off the
  front parts first and cargo past the CARRY capacity left drops, as damage does, and a kill is
  recorded in the event feed.
- **Follow** keeps the camera on the creep as it eases between tiles and switches rooms when it leaves
  through an exit (`worldScene.applySnapshot`, `centerOnFollowedUnit`).
- **Events**: world events (the last 60, saved with the world), newest first, with icon and room tag, filtered by kind (All, or
  one kind's icon) on a row under the header. A deal is a trade event in the dealer's room ("Alpha sold
  2,000 O to NPC @ 2.48 cr"), taking the last of a mineral an extract event on it, and a lab event (the flask) either a lab's first
  reaction of a product other than its last ("Alpha's lab began KH from K and H", at the lab;
  `Entity.LabProduct`, saved) or a boost ("Alpha boosted hauler_4965: 12 CARRY with KH", at the creep), and a
  factory event a factory's first run of a product other than its last ("Alpha's factory began wire");
  the Industry filter keeps lab and factory events. Clicking one opens its room and, when it has a tile, centres on that tile,
  selects it and pings it.
- **Minimap** (`minimap.go`): 5×5 rooms centred on the room in view, drawn from the world:
  terrain, ownership tint, structure and creep blips. A cell outside the world is void, with the
  world's edge drawn in amber, and can be neither hovered nor clicked. A room with a combat or danger event in the last
  100 ticks is outlined with a corner flag in red; one with a raid event, or that a bot's raid is under
  way against, in the raid colour (`roomAlerts`). A bookmarked room has a gold star in its top-left
  corner, and the room in view an outline star when it is not bookmarked. Clicking a room switches to
  it. Its header holds a star that bookmarks the room in view (lit while it is bookmarked), the room
  field and the jump button. Empty, the field shows the room under the pointer on the minimap (or the
  room in view) as a placeholder; typing suggests matching bookmarks, its caret lists them all, and
  taking one, Enter or the jump button goes there and clears it. The bookmarks are those of the
  Colonies page, saved with the world.
- **Blueprints** (`blueprints.go`): a bot's planned structures drawn on the map while that layer is
  on, sampled at display rate.
- **Speech**: what each creep said this tick (`Creep.say`) in a bubble above it, drawn by the renderer
  at a fixed size (`iso` `drawSpeech`, laid out through the page's `text.Labels`).
- **Borders**: the outlines of the rooms around the one in view.

## Colonies

A dashboard of every owned room. Storyboard [SB-3](mockups/SB-3.jpg). Capture:
[ui-colonies](captures/ui-colonies.png), with a bookmarked room and a combat event previewed. Local
simulations only.

### Layout contract

Three columns at 16 / 46 / 38 of the width, as in the storyboard.

| Region | Contents | What stays put |
|---|---|---|
| Left: room directory | Jump to Room field and Go; Bookmarked Rooms; the selected colony owner's rooms with RCL; Scouted / Nearby rooms (within two rooms of the selected colony, or in a bot's scouting reports). A star on any row toggles a bookmark. | The field stays at the top; the lists scroll. |
| Centre: colony cards | One card per owned room, sorted by name. Compact: name, owner, tag (`Owned`, `Threat` when hostiles are in the room, `Expansion` for an owner's later colonies), RCL, energy meter, creep count, threat, target. Expanded: 80 px art (click opens the room in World), energy, spawn HP, creeps against desired, the roles grid (actual / desired), Next Spawn, Saving, Threat, Targets. A room with a terminal, or stock other than energy, shows its stockpiles (storage, terminal and containers) in place of threat and target: the two largest and a count of the rest when compact, all of them two to a row and the terminal's energy and cooldown when expanded. | Cards keep their natural height; the list takes the space above the sector map and scrolls. |
| Centre: sector map | Fixed 5×5 grid centred on the selected colony (or the focused room), one labelled tile per room marked Owned, Remote, Hostiles / raid, Neutral, with ★ for bookmarks, and a legend. Its header has the Shipments toggle, shared with the minimap's: on, the sector's shipments are drawn over the tiles (see Shipments under World). | Its 212 px height is reserved before the cards are laid out, so adding colonies or expanding a card never moves it. |
| Right: colony events | The World feed's filters (All, then an icon per kind, trade, extract and lab included) above the selected colony's events, newest first: tick, room tag, icon, message, jump icon. Event Detail below. | Filters and Event Detail stay visible while the list scrolls. |

### Behaviour

- **Selection.** First entry selects the first card. Clicking a card expands it, collapses the previous
  one and scrolls it into view. Selection is kept by room name across ticks and page switches; if the
  room is lost, the first card is selected; with no colonies the list shows "No owned colonies."
- **Independence.** The expanded colony, the previewed event and the World camera are independent.
  Directory rows, the Jump to Room field and sector tiles only refocus the sector map (and select the card
  of an owned room). Only the expanded card's art, an event row's jump icon and Event Detail's jump icon
  open World.
- **Bookmarks** are kept sorted in the viewer state and saved with the world (autosave, checkpoints,
  named snapshots; `lua.ViewerState.Bookmarks`). Older saves start with none.
- **Event Detail** keeps its event by ID; it clears when a filter hides the event or the event leaves
  the ring. It shows the event's icon or subject (a destroyed tower gets its own art), title, tick, Room,
  Type, Actor, the message and the tile. Its one jump icon centres World on the tile when the event has
  one (`WorldEvent.HasTile`, `(0, 0)` included), otherwise opens the room.
- **Data.** Rooms are read from the world on the viewer side (`dashboard.go` `ownedRoomCards`), so a bot
  with two colonies gets two cards; roles, next spawn and threat come from the owning bot's
  per-room strategy (`LocalRunner.RoomStrategy`). A missing value shows as `—`.
- **Art.** Thumbnails in [`internal/ui/art/`](../internal/ui/art/): 160 × 160 colony emblems
  (hivemind, raider, expansion) and a 192 × 192 destroyed tower, sized for 2× displays. The 1254 × 1254
  masters are kept locally in `docs/art/sb-3/`, which is git-ignored.

## Finances

UC-10.10, on the toolbar beside Colonies; local simulations only, Ctrl+3. One player at a time.
A 240 px Players rail on the left has a card per bot in runner order: its map colour, name, rooms,
credits and their rate per tick; picking a card shows that player (the first bot by default). The
rest splits 55 / 45: Finances, with the player's credits, their change per tick, a
chart of them over the runner's samples (every 10 ticks, the last 2,000 ticks), a table per resource of
what it sold and bought, the average price it got and the market's latest daily average, the energy
its deals cost (the dealer pays), and a table of its last 30 deals (tick, sold or bought, resource, amount, price, energy), each price against the resource's average the market day before, the going price when it dealt (its own day's average takes in the deal itself, often that day's only trade), green when it did better and red when worse; and Empire
Inventory, each resource it holds in its structures and creeps, the change over the last 1,000 ticks
and a trend line. Deals are read from the world's transaction log (the last 1,000 transactions), so
older ones drop out; samples start when the world is loaded.

## Manufacturing

Beside Finances on the toolbar; local simulations only, Ctrl+4. It shares Finances' Players rail.
The panel, "Manufacturing · player", picks a window of the last 1,000 or 10,000 ticks and shows:

- tiles: commodities made, compounds reacted, deposit commodities harvested, each with its change
  against the window before when the history reaches back that far (the 1,000-tick window), and
  utilisation, the share of factory and lab ticks spent working (green from 75%, amber from 40%,
  red below);
- Producers, one table with a row per factory, lab group (a room's labs, "Labs ×6") and deposit
  the player has worked: room, what it makes, an output sparkline in the product's colour, its
  inputs used (a deposit: its harvesters beside it now), utilisation, and why it stood idle
  ("no input 52% · output full 3%"); the picked row is outlined;
- the picked row (the first by default) in detail: output per product stacked over the window
  against an axis of units per column, then, past a rule, each state's share in its colour, a bar
  of them labelled from 10%, and what it made (a deposit: harvested) and used (its crew).

States come from `World.Producers` (`internal/engine/manufacturing.go`), read each tick:
working (cooling down; a deposit: a harvester of the player's beside it), no input, no energy,
output full, inactive (controller level), not run (it could have run), no harvester. The runner
(`internal/lua/manufacturing.go`) counts states every tick and samples the lifetime counters
`Made`, `Used` (factories, labs) and `HarvestedBy` (deposits) every 10 ticks over the last 10,000
ticks; it starts over when the world goes back in time, and drops a producer gone a whole window.

## Market

UC-10.4, the market as a whole; a player's own finances are on the Finances page. Local simulations
only, Ctrl+5. Three columns at 19 / 48 / 33.

| Region | Contents |
|---|---|
| Left: resources | Energy, the base minerals, then any other resource players have sold. Each: its chip, the latest daily average and its change from the day before, today's volume, and a trend line of the averages. Picking one shows it in the middle (O at first). |
| Centre: order book | BUY (best price first) and SELL (lowest first) side by side: price, amount left, room and owner, NPC orders tagged NPC; each side's order count and total amount. |
| Centre: price history | A candle per market day of the last 14 the world has had: a wick from low to high and a body from open to close, green when it closed up and red down, a dot at the day's average, and the day's volume as a bar below, with price and volume axes and day labels. Only player sales make candles (`World.MarketCandles`, from `getHistory`'s days). |
| Right: market deals | The last 60 deals of every resource, newest first: tick, resource, amount, price, seller → buyer (NPC for the market maker) and rooms (`World.MarketDeals`). |

## Bot development pages: Profiler, Logs, Console

Storyboard [SB-4](mockups/SB-4.jpg) (the "Bot Dev Workbench"), built as three pages that share a Bots
rail and its selection (`workbench.go`). Local simulations only.

### Bots rail and NPC scripts

A 240 px rail of cards: every loaded bot in runner order, then the NPC scripts by name
(`workbenchBots`). A bot's card shows a dot in the bot's colour (the one the map draws it in;
NPC scripts share a steel blue-grey no player has), mean CPU over the Profiler's window with its share
of `Game.cpu.limit`, and the bucket. Beside the name it says what is wrong, if anything
(`botProblem`), the worst first: "N failed turns" in red, then "N interrupted" or "bucket low" (under
200, where the stock bot stops background planning) in amber. A bot with nothing wrong, or no turns
yet, says nothing. A bot that has not run since the metrics began (a paused load) is still listed.

The Bot Slot Manager (`bot_dialogs.go`) works from the rail; its dialogs shade the window behind them
as the Open World dialog does.

- **+** in the rail's header opens **Add Bot**: a name, offered from a pool of player-style names no
  player has (Ashford, Kestrel, …) and editable; a start room among those with a controller no player
  owns, typed with suggestions (Down lists them all, Enter takes the highlighted one and adds
  nothing, and a room that is not free is named in red); and a script. Add loads the script, then places a new player's spawn in the room
  (`LocalRunner.PlaceBot`).
- A bot's card (not an NPC script's) has a **bug**, which opens the [debugger dialog](#debugger) for that
  bot alone, a **pencil**, which opens **Change Script** for that bot (its
  colour, name and home room), and a **trash can**, which asks "Remove Hivemind?" ("Its creeps die and
  its rooms become ruins. This can't be undone.") before removing it; Cancel holds the keyboard, so Enter or Space keeps the bot (`LocalRunner.RemoveBot`,
  `World.RemoveUser`). The rail shows "removing…" until it is done.
- Both dialogs pick the script from one list of fixed height: Starter and Raider (built in), then
  folders picked with the folder button beside the Script heading (the system folder chooser; a path field where there is
  none), the last five folders used (kept in the user config directory as
  `go-screeps/recent_bot_dirs.json`) and any folder a bot runs now. A folder must hold `main.lua`. A
  change takes effect between ticks, running or paused (`LocalRunner.ReplaceBotScript`); the bot keeps
  its name, colour, rooms, creeps, Memory and log, since a bot is not named after its script. A script
  that does not load is reported in the dialog, which stays open, and the old one runs on. Apply is
  disabled until another script than the running one is picked, and Add until any is.

A bot loaded from a folder has a reload row under its card: "Reloads when a file changes" until the
first reload, then "Reloaded at tick N" (its tooltip gives the file count and whether a file change or
the button caused it), "Script changed at tick N" after a change, or, in red, "Reload failed at tick N"
with the error as the tooltip. Its button reloads the scripts now, keeping Memory, between ticks whether
running or paused (`LocalRunner.ReloadBot`).

An NPC script ([npc-scripts.md](npc-scripts.md), started with `-npc-keeper` / `-npc-invader`) gets a
card such as "Source Keeper": mean CPU with the number of rooms it ran over and its limit in each, and
"NPC script · no bucket". It has a Profiler and a Logs page; its Console page says "NPC scripts have no
console." Capture: [ui-profiler-npc](captures/ui-profiler-npc.png).

### Profiler

CPU is the engine's metered `Game.cpu` figure, not wall time ([engine.md](engine.md#cpu-model)); wall
time appears only in Engine Timing, where it decides throughput.

- **CPU & Bucket Profiler** (the selected bot), with a window switch of 60, 300 or 1,000 ticks:
  mean CPU and its share of the limit; avg, peak, min, interrupted turns, mean wall time; bucket now and
  its lowest; **Memory**, the size of the bot's `Memory` as a save holds it (compact JSON, measured at
  most once a second, `BotVM.MemorySize`). Three area charts, one value per tick: CPU against a limit
  line, with red marks on interrupted turns; Bucket from 0 to its maximum; and **Allocated per turn**,
  noted with its mean, its peak and the 64 MiB a turn may allocate (`lua.TurnMemoryLimit`). For an NPC
  script, CPU scaled to its peak, since its limit is far above what it uses, and allocation;
  it has no bucket and no Memory. The figures scroll when the panel is shorter than they are.
- **Engine Timing** (all bots, same window): measured t/s against the requested rate (or "paused"), wall
  time per tick, and a stacked bar of where a tick goes: bots (the slowest bot), world step, monitoring,
  summaries, autosave, lock + between; then wall time per tick as a chart. These are the `-tick-timings` log fields.
- Data: a 1,000-tick ring on the runner (`internal/lua/metrics.go`, `MetricsCapacity`), copied when the
  page rebuilds, never once per tick.
- Allocation is what golua counts against the turn's memory limit (`CPUTurn.Alloc`). It never counts
  down for what the garbage collector frees, so it measures churn, not what the bot holds. golua does
  not report a bot's live heap, so the Profiler has none.

### Logs

The selected bot's structured log (`internal/lua/botlog.go`, 500 entries per bot): its `print()` output
(a leading tag such as `WARN:`, `[ERROR]` or `warning` sets the level, the first room name its room), uncaught errors and CPU
interrupts with the Lua stack, script reloads, and world events whose actor is the bot. The stock bots
report decisions when they change through `Hive.notice`.

- Level filter `All Info Warn Error`, a search box (message, room or traceback, case-insensitive), and
  Clear, which hides lines logged so far for that bot.
- Rows: tick, level, message, a room tag (or `SYS` for an engine line about no room); errors and warnings
  coloured; under an error, the line of bot code it names, a plain-English hint and the traceback.
- The log follows new lines while scrolled to the end. Scrolled up, it holds still (new lines and lines
  the ring drops do not move it) and a round button jumps back, with a count of new lines.

### Console and Memory tree

The Console (`LocalRunner.EvalConsole`, `internal/lua/repl.go`) runs Lua in the selected bot between
ticks, paused or running, off the UI thread; one command runs at a time and the last 100 are kept.
`Game` and `Memory` are globals; Memory changes persist into the next turn, and actions queue intents
for the next tick. A one-second cap stops a runaway command and discards its Memory changes; console CPU
is not charged to the bucket.

Beside it, the **Memory tree** (`workbench_memory.go`), default width 320 px behind a divider that drags;
the tree keeps its width as the window resizes, and a double click on the divider restores 320.

- Read lazily: only open tables, one listing each (typed, sorted, at most 1,000 entries with the rest
  counted), between ticks (`LocalRunner.ReadMemory`, `internal/lua/memtree.go`), at most twice a second
  while running and at once when a table opens or a console command finishes. A closed table is dropped
  and read afresh when reopened.
- Drawn as code in GitHub Primer's dark syntax roles adjusted for the viewer's panels (style role
  `Syntax`): keys `#7ee787`, strings `#a3edff`, numbers `#85a9ff`; entry counts as comments
  (`rooms {7}`, `[2]` for an array). Type marks: folder for a table with entries, `{}` empty, `#`, `""`.
  The root shows how many values Memory held at the bot's last turn. No byte size: that needs a full
  serialisation.
- **Go to path** box (`rooms.W9N7`, `Memory.creeps["a b"]`, `list[2]`): opens the tables on the way as they are
  read and selects the key, or the first key the last step starts, so the tree follows as a path is
  typed. Memory is not searched by text.
- Keys as in a tree: Up/Down, Home/End, Right opens then enters, Left closes then goes to the parent,
  Enter toggles. Rows are a virtualised list.
- The selected row and the row under the pointer carry a copy-as-JSON button and a `⋯` menu (Copy as
  JSON, Copy path, Insert path in console); a right click opens the same menu.
- Read-only: Memory is edited through the console.

A creep's Console button on the World page opens this page with the tree at its memory
(`viewerState.openMemory`).

## Failure banner

A bot whose turns fail (a Lua error, a CPU interrupt, a failed hot reload, a Go panic in a binding) gets a banner pinned under
the top bar on every page (`failure_banner.go`). Capture:
[ui-failure-banner](captures/ui-failure-banner.png).

- Bot name; "failed at t*N*" or "failed *k* turns in a row, t*a*–t*b*", then "still failing" or "running
  again"; the message; the line of bot code it names (`LogEntry.Source`, from the message or the
  innermost Lua frame); a plain-English hint (`LogEntry.Hint`); the top four stack frames and how many more.
- Hints come from `lua.ExplainError`, a table of golua's runtime and compile messages (nil index or
  call, arithmetic, concatenation, comparison, length, CPU limit, host-API panic, `error()` with a
  table, missing module, missing `end`, `!=`, `+=`). golua's messages name no variable, so a hint says
  what usually causes the error and the source line shows where. An error the bot raised itself gets no hint.
- **Copy error** (bot, run, message, source line and the whole traceback), **Logs** (opens that bot's log), and
  dismiss. A dismissed banner returns when the bot starts a new run of failures (`lua.TurnFailure.ID`).
  The banner sits at a fixed place in the tree, so a dismissal survives page switches.
- It lists bots from `BotSummaries`; NPC script failures show in their Logs and status dot only.
- The engine has no `Memory` size limit, so there is no memory-limit failure to report.
- A Go panic in the host API (`lua/panic.go`) fails only that turn: its `Memory` changes are discarded,
  the world locks the binding held are released, and the Go stack goes to stderr.
- **Launch problems** (`viewerSession.warnings`) get their own banners above the bots' — a save that
  could not be read (moved to `<state>.bad-<unix time>` before the new world's first autosave), bots
  or NPC scripts that would not load, a malformed `-bot` entry — with a hint when `lua.ExplainError`
  knows the message, **Copy** and dismiss.

## Snapshots

The local world is a document (`document.go`), saved as snapshots: files in the user config
directory under `go-screeps/snapshots/` (`lua.DefaultSnapshotStore`), separate from the autosave file;
the format is in [engine.md](engine.md#persistence). Local simulations only.

- **The document** (`lua.WorldDocument`, kept in the viewer state, so a restart keeps it) is where the
  world was opened from or last saved to, a snapshot or a file Load file… opened, and the tick of
  that. The top bar shows its title, the snapshot's name or the file's, or **Untitled world** for a
  new world, a scene or a launch world never saved; at most 120 px, the whole title in its tooltip,
  and left out on a window narrower than 1,200 px. Pressing it opens Checkpoints. An amber dot follows
  it while the world has ticks since it was saved, their count in the dot's tooltip, or has gone back
  to a checkpoint since. A world resumed from an autosave that names no document has never been saved,
  so all its ticks are unsaved. Changes made while paused, such as adding a bot, are not counted.
- **Open and Save**, the toolbar's first group. **Save** writes the world back to its snapshot or
  file, with a toast; for an Untitled world it opens Save World As. Its caret's menu has **Save As…**,
  **Add checkpoint (F5)** and **Checkpoints…**. **Open** opens Open World.
- **Checkpoints** (`checkpoints.go`, `lua/checkpoints.go`) are a world's own history: whole saves in
  `snapshots/checkpoints/<id>/`, the ID its snapshot's, its file's path hashed, or one given to a world
  never saved (`WorldDocument.HistoryID`). A world keeps its 10 latest checkpoints of the player's and
  its 10 latest automatic ones (`lua.MaxCheckpoints`). None changes the document: Save still writes
  where it did.
  - **F5** adds one. **F9** goes back to the player's latest, so pressing it again tries again from the
    same tick; with none, a toast says so.
  - **Automatic** ones are taken before adding or removing a bot, changing a bot's script, going back,
    and a sandbox edit, only the first of a tick, so a run of edits while paused makes one
    (`LocalRunner.SetBeforeEdit`; kept only when the edit succeeds). Console commands and script
    reloads take none, and nor does a world unchanged since the checkpoint it came from.
  - Those of an Untitled world move to the snapshot it is first saved as, and go when another world
    replaces it unsaved. Save As of a saved world starts the new one with none. Saving over another
    world or deleting it deletes its checkpoints; renaming keeps them.
- **The Checkpoints dialog** (`checkpoint_dialog.go`, 960 wide): on the left a timeline, the world now
  and then its checkpoints, newest first, each its tick, what it is and when: a blue dot for the
  player's, a hollow one for an automatic one ("Before removing Hivemind 2"). On the right the one
  picked, the newest to begin with: its tick, how many ticks ago or ahead, what it holds, its map and
  its bots. **Add checkpoint (F5)**, **Delete**, which asks first, **Open as new world**, an Untitled
  world with no checkpoints, and **Go back to *tick***, which first keeps the world as it is as a
  checkpoint, so going back can be undone. Lines
  left of the rows join each checkpoint to the one it came from, as `git log --graph` does
  (`checkpoint_graph.go`): the line to the world now is blue and stays leftmost, the branches it left
  by going back are grey. Every save keeps the checkpoints its world came from
  (`lua.LocalRunner.Lineage`), so a world closed without saving and opened again branches from where
  it was saved. One whose parent is deleted joins the nearest ancestor left.
- **Save changes?** Whatever replaces the world (Open, Load file…, Open as new world, Start world,
  Start scene; not going back to a checkpoint, which keeps the document) closes its dialog first and
  then, if the world has unsaved changes, asks in a small alert (`viewerState.replaceWorld`): "Save
  changes to *title* before opening *name*?" (or starting, importing), with how many ticks since it
  was saved, or "It has never been saved." **Don't Save** goes ahead; **Cancel**, which holds the
  keyboard, leaves everything as it was, as Escape and a click beside the alert do; **Save** writes
  the world back and goes ahead. For an Untitled world it is **Save…**, which opens Save World As and
  goes ahead once the world is saved.
- **Open World** (folder icon; 960 wide, in the New World dialog's frame): the saved worlds as cards,
  newest first, each its name and tick, date, size and how many checkpoints it has (a file that cannot
  be read says why), the newest picked when the dialog opens; beside them the one picked: its name
  with **Rename** (inline; Enter or Rename keeps it, and a name another saved world has is refused),
  its tick, date and size, its rooms, creeps and GCL, the New World dialog's map of the world
  (`worldMap`; a save from before worlds had bounds is drawn in the rectangle its rooms span) and its
  bots, each with its pin's colour, its home room (its highest controller) and what it runs. The map
  and bots read the whole file, off the UI goroutine, once per saved world (`readSavedWorld`); the map
  says **Reading…** meanwhile. Under them **Load file…** (the system file dialog for any save file, or
  a path field where there is none; a snapshot of the store opens as that snapshot, any other file as
  a document of its own), **New world…**, **Delete**, which asks first ("Delete *name* and its 5
  checkpoints? This can't be undone.", Cancel holding the keyboard) and makes the world Untitled if it
  was the world's own snapshot, and **Open**. Renaming the world's own snapshot renames the world.
- **Save World As** (disk icon): the same list under **Saved worlds**, where pressing one puts its name
  in the field; beside it the world being saved, captured when the dialog opened (`CaptureSnapshot`):
  the name, filled with the world's title or, for an Untitled world, with how it started ("Industry ·
  seed 4676996383", a scene's title), its tick, what it holds, its map and its bots. **Save** saves it
  and makes it the document; a name a saved world has asks first ("*name* already exists. Save replaces
  it.", the button **Replace**).
- **New world…** turns Open World into the **New World** dialog (`new_world_dialog.go`,
  `new_world_players.go`, `new_world_scenes.go`, 960 wide), with two tabs under its title, **Preset
  worlds** and **Scenes**. **Preset worlds** is three steps under a stepper (**World**, **Players**, **Start**),
  each with **Back** and **Next**. Every step's page is the same height (`newWorldBodyHeight`, the World
  step's), so the dialog and its stepper stay put; a longer list of players scrolls. **World**: on the
  left, a choice of world and a **Seed** field (a random seed when it opens, **Random** for another).
  The presets are `matchPresets`, Industry first and chosen when the dialog opens; a new `-local` world
  starts as the one `-preset` names (`industry` by default):
  - **Industry**: `Hivemind` in the launch room and `Hivemind 2` in the room diagonal to it toward
    the south-east (or the next one out with a controller), developed to RCL 7 by the starter's own
    planner with stocked storages (`presets.Develop`) when the world starts, not while the dialog
    shows it; invaders and strongholds off.
  - **Hivemind vs Raider**: `Hivemind` (the starter scripts) in the launch room and `Raider` in the room
    the launch's automatic rival would take; invaders on, strongholds as the launch allows.
  - **Sandbox Solo**: `Hivemind` alone; invaders and strongholds off.
  - **4-Way FFA**: `Hivemind`, `Raider`, `Hivemind 2` and `Raider 2` in the four rooms diagonal to a
    middle room, or the next room out in that corner where one has no controller; invaders on,
    strongholds as the launch allows. The middle room (`ffaMiddle`) is the room nearest the launch
    room whose corners all miss the highways and the keeper rooms: room 2 or 8 of the sector on each
    axis, so W8N8 for W9N7.
  - **Current bots**: the bots playing now, each in its home room (the one the Bots rail names) on its
    script or folder, invaders on and strongholds as the launch allows; a bot whose room has no
    controller in the new rooms is left out, and the summary counts it. For an imported world (`-db`,
    `-migrate`) the choice is **Import again**: the file's rooms and bots, with no seed or map.

  On the right: **World size**, a segmented control of 1 × 1 sector, 2 × 2 or 3 × 3 (`newWorldSizes`;
  the launch's `-world-size` to begin with, none lit for a size not offered), with the rooms it holds
  and about what it costs a tick with no bots; the map; a **Highways** switch (`-highways` to begin
  with); and a line of rooms, bots, invaders and strongholds. A preset builds its world (`buildMatch`:
  the world of that size grown north-west from W0N0, from the seed, as the launch makes it,
  its bots claiming their rooms in the launch room's sector) whenever the choice, seed, size or
  Highways changes: about 70 ms a sector; Industry takes about half a second more to develop its
  colonies. The map (`world_preview.go`) draws every room of that world as one tile, shaded from dark
  to light green by how much of it is not wall, highways pale grey-blue, keeper rooms with an amber
  dot, the world's edge in amber, and each bot as a location pin in its room (the first bot's green,
  drawn on top, the others red) with its name beside it; names on one side of their pins stack so
  none overlaps (`spreadPinLabels`).
  Cancel holds the keyboard.

  **Players** lists the players as cards, each with its name, room and what it runs ("Starter ·
  Assault", "Mix · no raiding"); the card pressed, the first to begin with, shows its composition
  beside the list. That is a **Composition** dropdown (Starter, Raider, Merchant, Mix), a choice for
  each slot, a fact more than one module provides (`bots.Slots`: **Raiding** is None, Raid or
  Assault), and a checkbox for each other strategy module in `bots.ModuleOrder`. Picking a stock
  composition ticks its modules; any change makes it a Mix, the modules ticked run in list order by
  `mix.lua` ([strategy.md](strategy.md#where-the-bots-stand)). The dialog keeps to the modules'
  contracts (`bots.Contracts`, read from their `provides`, `needs` and roles): ticking a module or
  choosing a slot ticks what it needs (`bots.WithNeeds`), and a module that is required (economy) or
  that a ticked module needs (`bots.NeededBy`) is grey, locked, and says why ("needed by raid"), so
  no mix it makes fails `compose_check` at load. A bot on a folder shows the folder instead. A new
  seed keeps the picks; another choice of world resets them.

  **Start** sums up the world and each player's composition beside the map, with **Edit world** and
  **Edit players** to go back, and **Start world** runs that very world (`viewerSession.openMatch`) with the picked compositions, so the same
  seed and choices always start the same world. A save names each bot's composition
  (`economy+defense+raid` for a mix), and loading it runs the same one. New world lives here rather than among the playback controls, where a
  stray click could reach it.

  **Scenes** (`scenes.go`) lists the scenes of the built-in scenario files ([bots.md](bots.md#scenes)):
  a **Filter scenes** field with a magnifier over the title, topic and description, and the scenes
  grouped under their topics (Industry, Economy, Combat, Market, then any other by name), each row the
  scene's icon (its topic's when it names none), a title and a blurb. The first scene is picked when
  the tab opens. Beside the list, a card for the scene picked: its title, its file and function, its
  description, the room the camera opens on (240 px), chips for its rooms, its bots and whether
  invaders raid, and **Start**, Paused (to begin with) or Running, which stays at the card's foot while
  a long description scrolls. The room is drawn tile by tile in the New World map's colours (plain
  green, swamp darker, wall grey), its structures and creeps at tile scale, a pin where the camera
  centres and a **Camera: ROOM (x, y)** badge at its top left. Picking a scene builds its world once,
  off the UI goroutine, on a runner of its own (`buildScene`), for the picture and the chips; the card
  shows **Building…** meanwhile (developing a colony takes most of a second), and a scene whose build
  fails shows the error. Neither can start. **Start scene** builds the scene again on the viewer's own runner
  (`viewerSession.openScene`), so the bots keep the Memory and the ticks the scene gave them, and opens
  World on the camera's tile at zoom 2.5.
  `-scene scene_name` (or `-scene FILE.lua:scene_name` for a file on disk) opens a scene at launch,
  running; it implies `-local`.
- **Restore contract** (`viewerState.restoreSnapshot`): the save is prepared on a new, stopped runner
  with the currently configured bots (`LocalRunner.PrepareRestore`). If that fails the running session is
  untouched. Otherwise the old tick loop is stopped, the new runner takes over with the session's own
  autosave path (loading never makes a snapshot the autosave file), and the saved camera, room, speed,
  pause state and bookmarks are applied before ticks start.

## Debugger

A modal dialog (`debug_dialog.go`) that connects the bots' Lua to an IDE's MobDebug listener. Local
simulations only. The toolbar's bug button debugs every bot; a bot card's bug button debugs that bot
alone. The button is lit while a session is set up.

- **Fields:** IDE address, `127.0.0.1:8172` by default (`lua.DefaultDebugAddr`), then the last address
  connected to. go-screeps is the client: it dials the IDE, every second until the IDE listens and
  again after the IDE disconnects. The note reads "Start your IDE's MobDebug listener first." The
  all-bots dialog says how many bots it attaches ("Attaches all 2 bots."), not their names.
- **Connecting** (`LocalRunner.ConnectDebugger`) reloads the debugged bots compiled with debug info,
  keeping Memory, and attaches them to one debugger hub in all-stop mode: when one bot stops, the others
  stop at their next line, and the IDE shows each as a thread. A new session stops at the first line run.
- **Source paths** the IDE sees (`BotVM.debugSource`): a folder bot's files by absolute path; a built-in
  script's as `bots/<script>/…`, its path in this repository; `hive.lua` a bot does not have as
  `bots/shared/hive.lua`.
- **Banner** while a session is set up: "Waiting for the IDE at …", "Connected to the IDE at …" or
  "*Bot* stopped at *file:line*", with the bots debugged under it.
- **Buttons:** Cancel and **Connect**; with a session, Close, **Disconnect** and **Reconnect**.
  Disconnecting (`LocalRunner.DisconnectDebugger`) resumes any stopped bot; the bots compile without
  debug info from their next reload.

**While a bot is stopped** the tick waits for it. The rate badge is gone, Step is off,
and a banner under the top bar says where the bot stopped, with a Disconnect button. The stopped bot's
card says "stopped" with *file:line*, the other bots' "waiting". The viewer keeps drawing: its reads
take a separate lock (`LocalRunner.listMu`), and actions that need the tick (console, reload, script
changes, adding or removing bots, saves) are refused with `lua.ErrDebugPaused` rather than waiting.

## Remote Server

The SB-5 storyboard's left panel, as a dialog from the toolbar's server button (`remote_dialog.go`).

- **Fields:** Server URL (offering the last five servers connected to, with their email, from
  `recent_servers.json` in the user config directory; passwords are not kept), Email, Password (masked,
  with an eye button inside the field that shows it) and Initial Room. A URL without a scheme gets
  `http://`. The fields start from the server last connected to, or from `-server`, `-user`, `-pass`.
- **Header:** the connection state at the right: Local simulation, Connecting…, Connected or Retrying.
- **Banner** (a remote session only), above the buttons: "Connected to *host*" with latency, protocol and
  player (`screeps.Client.Health`: `/api/version` is timed every 10 s, `/api/auth/me` names the player);
  "Connecting to *host*…"; or "Can't connect to *host*" with the reason while the client retries.
- **Buttons:** in a local simulation, Cancel and **Connect** (off until URL and email are set). In a
  remote session, **Reconnect** (with what the fields say now) and **Switch to Local Sim**. Enter in a
  field connects. The dialog stays open after connecting to show how it goes.
- **Switching:** connecting saves and stops the local simulation (its autosave, as on quitting) and
  shows World. Switch to Local Sim closes the connection and opens the local simulation from its
  autosave, configured by the `-local` flags (their defaults when the viewer was launched remote).

## Not built from the storyboards

| Storyboard part | Use case | Status |
|---|---|---|
| SB-4 left: scripts tree | UC-6.1 | Not started; the hot-reload status and Reload button are on the bot cards. |
| SB-6: keyboard shortcuts overlay and global hotkeys | UC-8.1 | Dropped. |

## Open

- Selection card: a creep's role and task are read only from the bundled bots' Memory conventions;
  another bot's creep shows none. Speech bubbles of creeps on one tile overlap.
- Top bar: energy and credits are the first bot's alone.
- The terminal card has no last send line (in the UC-10.3 mockup).
- The SB-4 scripts tree in the table above.
- Colonies: not checked at the smallest supported window size (an expanded card taller than its
  viewport must stay reachable by scrolling), and Max-speed behaviour not compared with World on the same
  save. Both were acceptance checks of the original plan.
- After a split button's menu closes, the keyboard stays on its caret, so Space opens the menu again
  instead of playing or pausing.
- `bot_brain_card.go` (`botBrainCard`) is not used by any page.
