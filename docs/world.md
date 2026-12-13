# A whole world, made at launch

Plan for making a local world a fixed map: every room generated when the world is made, from its
seed and its size, the same however it is viewed or played. Today the rooms that exist are those that
something asked for: the launch, a bot's room, or the viewer looking somewhere.

**Status (2026-12-13):** done. A new world is generated whole, its edge closed, at the size chosen
in the New World dialog or with `-world-size` (one sector by default), grown from the launch room's
sector; new worlds have highway rooms unless turned off; a save without bounds gets the sectors
holding its rooms; viewing never adds rooms; and bots stay inside. Open below is what is left to
decide.

## What happens today

- **A new world is the sector holding the launch room**, or `-world-size` sectors grown from it,
  generated whole (`presets.WorldShape.Generate`, in `internal/ui/session.go`, `internal/ui/match_presets.go`
  `buildMatch` and `cmd/sim-bench`), its edge closed. A rival or `-bot` room outside it is refused.
- **A save or `db.json` without bounds** gets the smallest whole-sector bounds holding its rooms
  when it is loaded (`presets.BoundWorld`, in the launch and `sim-bench -state` and `-db`), saved from
  then on, and the rooms missing inside them are generated. A highway room lies between two sectors
  and widens the bounds only when neither is in them already. An old 5 × 5 save around W9N7 reaches
  W11, so it becomes two sectors, W20N10 to W0N0.
- **Viewing never adds rooms.** Every room switch (a pan over a room's edge, a minimap click, the
  room field, a bookmark, a bot card, an event, the sector map) refuses a room outside the bounds
  (`worldScene.inWorld`). A pan past the edge recentres only along the axis that stays inside. The 3D
  view draws an amber line along each side of a room facing out of the world, and the minimap draws
  the outside as void with the edge marked.
- **Terrain depends on the order rooms were made in.** `World.GenerateRoom` copies an exit from a
  neighbour that already exists and carves a random one otherwise (`roomGenerator.carveExits`). A
  generated world fixes the order; a save's own rooms keep the terrain they were made with.
- **Highways only in new worlds.** A world saved before highway rooms generates every room but a
  sector centre's nine as an ordinary room, those on the 0 and 10 lines included. In any world the NPC
  market's crossroads (`npc_market.go` `npcMarketRooms`) are coordinates, generated only if something
  asks for them.
- **Cost of rooms.** A room at rest, one holding only full sources, a mineral, an unowned and
  unreserved controller and walls, is skipped by every per-room phase of `World.Step`
  ([engine.md](engine.md#rooms-at-rest)), so an empty world costs what its keeper rooms and its
  wakened rooms cost. `World.Step` with no bots (`BenchmarkWorldStep`, on an i7-1280P) takes
  0.15 ms a tick for one sector (121 rooms), 0.48 ms for 2 × 2 (441) and 1.15 ms for 3 × 3 (961),
  about 1.2 µs a room. A starter-against-raider `sim-bench` on the same machine runs about 700 t/s
  on one sector, 400 t/s on 2 × 2 and 310 t/s on 3 × 3.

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
3. **Whole-world generation. Done.** `presets.GenerateWorld(w, seed, bounds)` generates every room in the
   bounds in a fixed order, and `carveExits` carves no exit on an edge that faces out of the bounds.
   The launch, `buildMatch` and `sim-bench` call it instead of `EnsureNeighborhood`; a bot, rival or
   `-bot` room outside the bounds fails the launch with a message naming the bounds;
   `attachDirectories` uses `presets.RoomSeed`. Tests: the same seed gives identical terrain whatever
   order the rooms are asked for in; no exit tile on an outer edge; every room in the bounds exists
   after launch. Until task 7 the bounds are the sector holding the launch room
   (`presets.SectorBounds`), and the 4-Way FFA centres on a room whose corners miss the highways and
   keeper rooms (`ffaMiddle`). Tests in `internal/presets/world_gen_test.go`,
   `internal/ui/launch_bounds_test.go` and `cmd/sim-bench/attach_test.go`.
4. **Loading saves. Done.** A save with bounds is used as it is. A save or `db.json` without them gets
   the smallest whole-sector bounds that hold its rooms (`presets.BoundWorld`), saved from then on;
   rooms missing inside them are generated and its own rooms are unchanged. Tests in
   `internal/presets/world_gen_test.go`, `internal/ui/launch_bounds_test.go` and
   `cmd/sim-bench/attach_test.go`.
5. **Viewer. Done.** `worldScene.ensureNeighborhood` is gone. A switch to a room outside the bounds
   is refused (`switchRoom` reports it; the room field keeps the name), a pan past the edge recentres
   only along the axis that stays inside, and the minimap neither hovers nor clicks outside. The 3D
   view draws the edge (`Painter.InWorld`) and the minimap the void beyond it. Tests in
   `internal/ui/world_scene_test.go` (`TestSwitchRoomStaysInTheWorld`, `TestPanStopsAtTheWorldEdge`)
   and `minimap_test.go`.
6. **Bots and scenarios. Done.** The starter, raider and shared modules pick rooms only through
   `Game.map.describeExits`, which lists only rooms that exist, so they stay inside. Two 30,000-tick
   `sim-bench` matches, the default one and one in the sector's corner (`-home W1N2 -rival W2N1`),
   ran with no bot errors, and `make scenario` passes (51 tests).
7. **World size at creation. Done.** `presets.WorldSize` (`-world-size WxH` on the viewer and
   `sim-bench`, 1 to 9 sectors each way) grows the launch room's sector by whole sectors away from the
   0 lines, so a world stays in one quadrant; `presets.WorldShape` adds `NoHighways`
   (`-highways=false`), and `buildMatch` and the launch generate from it. A preset places its bots in
   the launch room's sector. The New World dialog's World step offers 1 × 1 sector, 2 × 2 or 3 × 3
   with each one's rooms and cost a tick, and a Highways switch, beside a map of the whole world: a
   shaded tile a room and a location pin a bot (`world_preview.go`). Tests in
   `internal/presets/world_shape_test.go`, `launch_bounds_test.go`, `match_presets_test.go`,
   `world_preview_test.go`, `new_world_test.go` and `cmd/sim-bench/attach_test.go`.
8. **Benchmarks and docs. Done.** The figures are under Cost of rooms; `BenchmarkWorldStep` in
   `internal/presets/world_shape_test.go` measures a tick of each size the dialog offers.

## Open

- **Where the world sits.** Today the bounds are the sector holding the launch room, so the same seed
  gives a different world from a start in another sector. A fixed origin instead makes the world a
  function of seed and size alone, with the launch room chosen inside it and refused outside it. If
  fixed: grow north-west from W0N0 (1 × 1 is the reference default map, and every size keeps one
  highway line between sectors), or centre on the crossroads (the official map's double W0/E0 and
  N0/S0 highways, but only even sizes centre on it). Nothing changes unless this
  is decided.
