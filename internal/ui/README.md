# internal/ui — the viewer

The desktop application (main package `cmd/go-screeps`): a [gowaku](https://github.com/bankai-tensei/gowaku)
widget tree over a local simulation (`internal/lua.LocalRunner`) or a remote
Screeps server (`internal/screeps`), drawn by the isometric painter in
`internal/iso`. The design of each page is in
[docs/ui.md](../../docs/ui.md).

## How it fits together

```
Run (app.go)                    flags → launchMode → gowaku.App
└── viewerApp / viewerState     viewer.go: the root, and the one owner of state
    ├── worldScene              world_scene.go: what every page reads
    ├── buildEmpireBar          tactical.go: the top bar, on every page
    └── the current page's pane, built from its model:
        ├── worldPane       ← worldModel       world_page.go
        ├── coloniesPane    ← coloniesModel    dashboard.go
        ├── marketPane      ← marketModel      market.go
        └── workbenchPane   ← workbenchModel   workbench.go
            ├── logsPane    ← logsModel        workbench_logs.go
            └── consolePane ← consoleModel     workbench_console.go
```

**Launch and session.** `app.go` parses the flags into a `launchMode`
(`launch.go`): a `localLaunch`, naming a world source and a bot roster, or a
`remoteLaunch`. `viewerSession` (`session.go`) holds what the launch opened:
the snapshot provider, the local runner when there is one, and the contexts
that stop them. `openLocal` builds the world, attaches the bots and restores
a save. `viewerState.activateLocal` then applies the saved camera, speed and
bookmarks, and starts the ticks.

**Updates.** The local runner, or the server client, runs off the UI thread
and calls `session.onUpdate` after each tick. A `refreshScheduler` coalesces
those calls onto the UI thread, where `applySnapshot` takes the new snapshot. At Max speed snapshots are
capped at 30 a second. A separate 16 ms ticker (`frame_clock.go`) eases
creeps between tiles (`creep_motion.go`), keeps a followed creep centred and
fades event pings at 60 frames a second; otherwise it still repaints the
World page 15 times a second, so the map's own animations run on the clock,
not on ticks, paused or not. It repaints through `worldScene.signal` without
rebuilding any widgets, and stops on the other pages.

**The scene.** `worldScene` is the world as shown: the snapshot, the camera,
the painter, creep motion, playback speed, follow mode and blueprints. Every
page reads it, so `viewerState` embeds it. A change to it goes through
`scene.update` — the viewer's `SetState`. A new snapshot or room calls
`scene.persist`, which hands the room, camera and speed to the runner's next
save.

**Pages.** Each page is a pane widget with a model:

- The **model** holds what the page keeps while another page shows — the
  selected colony, the Console's input and history, zen mode, the collapsed
  sidebar sections. `viewerState` owns one model per page and passes the pane
  a pointer to it.
- The **pane** is a stateful widget whose state embeds that pointer (the World
  pane also embeds `*worldScene`). Its `InitState` and `DidUpdateWidget` set
  the pointers, so its methods read the fields as their own.
- A change only the page shows — a collapsed section, a hover — calls the
  pane's own `SetState` and rebuilds the page alone. A change the rest of the
  viewer shows goes through the model's `update` hook or the scene's, and
  rebuilds from the root.

`viewerState.Build` picks the pane from `page`. Colonies, Market and the
workbench pages need a local runner; a remote session always shows World.

## Where things are

| Area | Files |
| --- | --- |
| World page | `world_page.go` (the pane, its model, the H, Space, `.` and Tab keys); `tactical.go` (the playback and layer bars, the sidebar, the viewport and hint bar); `colony.go` (the sidebar's bot cards); `world_surface.go` (pointer: pan, orbit, zoom, select, measure); `map_marks.go` (a selected creep's path and ranges, the ruler); `map_menu.go` (the right-click tile menu); `sandbox_menu.go` (the creep and controller Sandbox menus, Send test raid, Place with its Stockpile and Market submenus); `map_layers.go` (the Traffic and Event Pings layers, the Traffic legend); `energy_layer.go` (the Energy layer's rings and arrows, and its ledger); `inspector.go`, `entity_*.go` (the hover and selection cards); `minimap.go`; `shipments.go` (the Shipments layer on the minimap); `event_feed.go`; `room_edges.go` (where each neighbouring room's border is on screen, for overlays); `tower_legend.go` |
| Colonies and Finances pages | `dashboard.go` (the pane and its model, shared by both); `dashboard_card.go`, `dashboard_directory.go`, `dashboard_events.go`, `dashboard_sector.go`; `finances.go` (the Finances page) |
| Market page | `market.go` (the pane, its model, the order book and the candle chart) |
| Profiler, Logs, Console | `workbench.go` (the shared Bots rail, with the NPC scripts, and the Profiler page); `workbench_logs.go`; `workbench_console.go`, `workbench_memory.go` (the REPL and the `Memory` tree) |
| Top bar and pages | `main_toolbar.go` (the pages and their toolbar); `tactical.go` (`buildEmpireBar`); `failure_banner.go` (the banner under the top bar for a bot whose turns fail) |
| Snapshots | `snapshot_dialog.go`, `snapshot_widgets.go` (the dialog; `snapshotShortcuts` binds F5, F9 and the page keys) |
| Blueprints | `blueprints.go` (a bot's planned structures, drawn on the map) |
| Diagnostics | `profiler.go` (the `-pprof` server); `refresh_scheduler.go` |
| Look | `style/` (colour and metric roles); `widgets/` (shared panels, cards, rows, tags, dialog parts, banners); `viewer_style.go` (the theme); `icons/`, `art/` |

## Testing

Panes are tested with `gowakutest`, pumping a real widget tree against a small
generated world:

- `world_scene_test.go` — `testScene(t)` returns a two-room scene on a local
  runner, with counters for redraws and saves. The scene tests use it
  directly.
- `world_page_test.go` — `worldHost` mounts a `worldPane` over that scene the
  way the viewer does, so `scene.update` rebuilds it. The test drives keys and
  taps and reads the model.
- `dashboard_pane_test.go`, `market_test.go`, `finances_test.go`,
  `workbench_test.go`, `workbench_*_test.go` — the other panes, on small local
  worlds; `marketRunner` adds a terminal and a sale to the Colonies test world.
- `selection_card_test.go`, `failure_banner_test.go` — the World selection
  card and the failure banner.
- `style_boundary_test.go` — `TestViewerColorBoundary`, below.

Check that a new test can fail by breaking the code it covers and watching
it go red.

## Styling

Use gowaku's active theme for typography, spacing and standard controls. The
viewer extends it in `viewerTheme()` with its own roles in package `style`:

- Read them with `styleOf(th)` (`style.Of`) when building a widget: surfaces,
  text, status, gauges, the minimap, emblems and icons. Choose a role by
  meaning — colony energy and source energy share `Gauge.Energy`, and warning
  text uses `Status.Warning`.
- Interactive states come from `Style.Pill` and `Style.Segment`, which give
  the fill, text and border for selected and idle. Toolbar and inspector
  controls share the same selected style.
- Pills and segments (`widgets.Pill`, `SegmentGroup`, `TextSegment`,
  `IconSegment`) are `interact.Pressable`s: they take focus, answer Space and
  Enter, and tint on hover and press with `widgets.PressFill`. A card that
  does something when pressed is a `widgets.PressableCard`, which behaves the
  same way; selection alone gets the accent border. Ease a control's
  state change with `widgets.Eased`, which uses one duration and curve
  (`StateDuration`, `StateCurve`). Change colour only: gowaku eases colour
  even under reduced motion, but jumps moves and resizes.
- Key list rows by what they show (`core.Keyed(id, row)`), so a row that
  moves or is replaced does not inherit its neighbour's easing.
- Use the control and gauge metrics for repeated dimensions. Panel widths and
  map geometry belong to their layouts. Body-part chips use the body palette
  and chip metrics.
- Resolve styles while building and pass them into custom painters. Treat
  palettes as read-only. To try a variant, copy `*style.Default`, change the
  roles, and register the copy with `theme.WithExtension`.
- Start new UI from `widgets/`, so pages match. When a pattern `widgets/`
  lacks is about to get its second copy (a dialog part, a banner, a card
  layout), move it into `widgets/` and use it from both places instead of
  copying it.
- Each vector icon is one `.svg` under `icons/` ([README](icons/README.md)).
  The files hold geometry only; event and entity icon colours are the
  `Icon.Event` and `Icon.Entity` roles.

`TestViewerColorBoundary` fails when widget or painter source outside the
theme boundary constructs a colour directly. It walks the subpackages too.
Run it with `go test ./internal/ui`.
