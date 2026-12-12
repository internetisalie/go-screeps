# A whole world, made at launch

Plan for making a local world a fixed map: every room generated when the world is made, from its
seed and its size, the same however it is viewed or played. Today the rooms that exist are those that
something asked for: the launch, a bot's room, or the viewer looking somewhere.

**Status (2026-12-12):** tasks 1 and 2 are done: the engine has `World.Bounds`, but nothing sets them
yet, so every world still holds every room; new worlds generate highway rooms. Tasks 3 to 8 are
planned. One decision is open (see Open).

## What happens today

- **The launch makes the 5 × 5 rooms around the starting room** (`presets.EnsureNeighborhood`,
  radius 2, in `internal/ui/session.go`, `internal/ui/match_presets.go` `buildMatch` and
  `cmd/sim-bench`), plus any rival or `-bot` room outside them (`attachRival`, `attachDirectories`).
- **The viewer makes more as it looks.** A pan over a room's edge, and any other room switch (a
  minimap click, the room field, a bot card, an event), generates the 5 × 5 rooms around the new room
  (`worldScene.ensureNeighborhood`). The world's extent is the trail of where the camera went, and
  the save holds that trail.
- **Terrain depends on the order rooms were made in.** `World.GenerateRoom` copies an exit from a
  neighbour that already exists and carves a random one otherwise (`roomGenerator.carveExits`), so
  the same room name and seed give different terrain depending on which rooms came first.
- **The edge is open.** A room at the edge of what exists has exits carved towards rooms that do not;
  creeps cannot cross them (`movement.go` skips a missing destination) and `Game.map.describeExits`
  leaves them out (`internal/lua/route.go` `roomExitsLocked`), but the terrain shows a passage.
- **Highways only in new worlds.** A world saved before highway rooms generates every room but a
  sector centre's nine as an ordinary room, those on the 0 and 10 lines included. In any world the NPC
  market's crossroads (`npc_market.go` `npcMarketRooms`) are coordinates, generated only if something
  asks for them.
- **`attachDirectories` seeds a `-bot` room with the world seed** instead of `presets.RoomSeed`.
- **Cost of rooms.** `World.Step` with no bots takes 0.16 ms a tick for 25 generated rooms and 0.46 ms
  for 121 (3 to 4 µs a room). Bot turns take milliseconds, so a whole sector does not show in the
  tick rate.

## Target

- A new local world is a rectangle of rooms, its **bounds**, saved with it. Its size is chosen when
  the world is made, beside the seed: in the New World dialog, and with `-world-size` for the
  viewer's and `sim-bench`'s flags. Sizes are whole sectors, each the 9 × 9 rooms between highways
  with the highways around them; the default is one, W10N10 to W0N0 (11 × 11, 121 rooms), which
  holds the default starting rooms (W9N7, rival W9N8).
- **Every room in the bounds is generated when the world is made**, in a fixed order (row by row from
  the north-west), so the world is a function of its seed and bounds alone. A new world's terrain
  therefore differs from today's for the same seed: `sim-bench -regrow` starts a new line from it,
  while existing lines keep their saves. There is no switch back to the old generation order.
- **The edge is closed**: no exits face outward from a room on the bounds.
- **Highway rooms** (a coordinate on a multiple of 10) have no controller, sources or mineral. The
  crossroads where NPC orders sit are real rooms. Their terrain matches the reference server's default
  map (`@screeps/launcher/init_dist/db.json`, which is itself one closed sector, W10N10 to W0N0): mostly
  plain, 12% wall away from the room edge against 31% in an ordinary room, and almost no swamp (1%
  against 8%).
- **Viewing never adds rooms.** Outside the bounds the 3D view and the minimap show the end of the
  world; pans, jumps and the room field stay inside it.
- A bot, rival or preset room outside the bounds is an error at launch, not a new room.

## Tasks

1. **Bounds in the engine. Done.** `World.Bounds` (`internal/engine/bounds.go`): west, east, north
   and south in `ParseRoomCoords` grid coordinates, inclusive, made from corner rooms by `BoundsOf`.
   Saved as `bounds` (`persist.go`); `World.InBounds(room)`. A world with no bounds (a save made
   before them, an imported `db.json`) holds every room. Tests in `bounds_test.go`.
2. **Highway rooms. Done.** With `World.HighwayRooms` (on for new worlds, saved; off in older saves),
   `GenerateRoom` lays out a room on a highway with sparse terrain (`highwayTerrain`, 11.5% wall and
   1% swamp away from the edge) and no controller, sources or mineral. Minerals are laid out on the
   coordinates off the highways (`World.RoomMineralAt`), so every 5 × 5 area keeps all seven. Tests in
   `highway_rooms_test.go` and `mineral_layout_test.go`; `bots/scenarios/highways.lua` checks the
   starter never mines or claims one.
3. **Whole-world generation.** `presets.GenerateWorld(w, seed, bounds)` generates every room in the
   bounds in a fixed order, and `carveExits` carves no exit on an edge that faces out of the bounds.
   The launch, `buildMatch` and `sim-bench` call it instead of `EnsureNeighborhood`; a bot, rival or
   `-bot` room outside the bounds fails the launch with a message naming the bounds;
   `attachDirectories` uses `presets.RoomSeed`. Tests: the same seed gives identical terrain whatever
   order the rooms are asked for in; no exit tile on an outer edge; every room in the bounds exists
   after launch.
4. **Loading saves.** A save with bounds is used as it is. A save without them gets the smallest
   whole-sector bounds that hold its rooms, saved from then on; rooms missing inside them are
   generated, and every saved room is kept, including one outside them. Tests: an old 5 × 5 save
   loads into one sector with 121 rooms and its own rooms unchanged; a save with a room in a second
   sector gets bounds covering both.
5. **Viewer.** Remove `worldScene.ensureNeighborhood`. A pan stops recentring onto a room outside the
   bounds; the minimap, the room field, bookmarks and the sector map refuse such a room. The 3D view
   draws nothing past the bounds but a world-edge line, and the minimap draws the outside as void
   with the edge marked. Tests: a pan past the edge keeps the room in view inside the bounds; a jump
   outside is refused; a switch adds no rooms (`TestSwitchRoomGeneratesNeighborhood` becomes its
   opposite).
6. **Bots and scenarios.** The starter's scouts and expansion pick only rooms `describeExits`
   reaches, so they stay inside; check with a long `sim-bench` run that no bot errors on the edge,
   and that `make scenario` passes.
7. **World size at creation.** A size choice in the New World dialog beside the seed
   (`new_world_dialog.go`), in sectors across and down; the preview map (`buildMatch`) shows the whole
   world at that size, its edge drawn. `-world-size WxH` on the viewer and `sim-bench`. A preset places
   its bots in the sector holding the launch room. A Highways toggle beside Invaders and Strongholds
   (on by default) sets `World.HighwayRooms`; off, every room on the 0 and 10 lines is an ordinary
   room. `-highways=false` on the viewer and `sim-bench`. Tests: each size builds the rooms it names;
   the dialog's preview and the started world have the same rooms; highways off gives every room in
   the bounds but the keeper rooms a controller.
8. **Benchmarks and docs.** `sim-bench` throughput on the default world before and after;
   [engine.md](engine.md) world generation and headless runs, [ui.md](ui.md) for the edge.

## Open

- **Sizes offered.** 1 × 1 sector (121 rooms, 0.5 ms a tick) as the default, with 2 × 2 (441) and
  3 × 3 (961) beside it? At 3 to 4 µs a room, 3 × 3 costs about 3.5 ms a tick with no bots, which
  starts to show at Max; the dialog can say so. The reference server's default map is one sector.
