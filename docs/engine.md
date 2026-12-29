# Engine and bot runtime

How the simulation and the Lua bots run: the order of a tick, how intents are queued and applied, the
Lua sandbox, the CPU model, the NPCs, world generation, saves, and the headless runner. It is for anyone
changing `internal/engine`, `internal/lua` or `cmd/sim-bench`, or writing a bot against them. Differences
from Screeps, feature by feature, are in [engine-parity.md](engine-parity.md); the viewer is described
in [internal/ui/README.md](../internal/ui/README.md).

**Status (2026-12-03):** The engine follows the reference processor's tick order and intent rules, runs
invaders, source keepers and invader strongholds (levels 0–5), and replays reproducibly. Bots run in
metered Lua 5.4 VMs under a Screeps-shaped CPU limit and bucket. Open items are listed under [Open](#open).

## Packages

| Path | Role |
|---|---|
| `internal/engine` | World state, intent queues, `World.Step`, movement and path finding, every game rule, NPC AIs, room generation, `db.json` import, world save format. |
| `internal/lua` | The bot runtime: one sandboxed VM per bot (`BotVM`), the Screeps API, CPU metering, Memory, console, logs, metrics, save files and snapshots, NPC scripts, scenario tests. `LocalRunner` drives a world and its bots. |
| `internal/htn` | The HTN planner bots reach through `require('htn')` ([htn.md](htn.md)). |
| `bots/` | Embedded bots (`starter`, `raider`), the shared library `bots/shared/hive.lua`, NPC scripts (`bots/npc`), scenarios, type stubs. See [bots.md](bots.md). |
| `cmd/go-screeps` | The viewer's main package; it calls `internal/ui`. |
| `cmd/sim-bench` | Headless runner (see [below](#headless-runs-cmdsim-bench)). |
| `cmd/scenario` | Runs Lua scenario tests (`bots/scenarios`) against the real engine and bots (`internal/lua/scenario.go`). |
| `internal/luacover`, `cmd/lua-coverage` | Record which lines of the bots' Lua the tests run, and report them ([quality.md](quality.md#coverage)). |

## How a tick runs

`LocalRunner.step` (`internal/lua/runner.go`) does one tick under its step lock:

1. **Bots.** Every bot's `RunTick` runs at once, one goroutine per bot, each holding the world's read
   lock. Bots see the world as it stood at the end of the last tick and `Game.time` is `World.GameTime`.
   Their API calls queue intents; nothing in the world changes.
2. **`World.Step`** (`internal/engine/processor.go`) takes the write lock and processes the tick.
3. World events are copied to the bots' logs, colony summaries refresh, and the autosave runs when due.

Each phase is timed (`TickSample`) for the profiler and the `-tick-timings` log.

`World.Step` increments `GameTime` first, so the reference's `gameTime` is `GameTime-1` during
processing; stored absolute times (downgrade, regeneration, decay) keep the reference's values. The
phases, in order:

| # | Phase | Code |
|---|---|---|
| 0 | Clear last tick's action logs, `say` text and room event logs; promote queued room visuals; find the rooms [at rest](#rooms-at-rest). | `Step`, `roomAtRest` |
| 1 | NPC preticks: each NPC controller (invaders, keepers) runs over every room holding its active creeps, rooms in name order; then the stronghold AI runs for every invader core, cores in ID order. Their intents join the queues. | `runNPCsLocked`, `runStrongholdsLocked` |
| 2 | Drain every user's intent queue into one (see [ordering](#intents)). | `takePendingLocked` |
| 3 | Mark spawns and extensions beyond the controller's allowance as off, against the level at tick start. | `updateOffFlags` |
| 4 | Safe-mode activations, construction sites, flag changes. | `activateQueuedSafeModes`, `createConstructionSiteLocked`, `applyFlagRequests` |
| 5 | Intents, all against start-of-tick positions: spawn intents, creep and link actions (in the order each object got its first intent), towers, invader-core actions. Creep damage and healing are buffered; structure damage and tower repair apply at once, so a structure destroyed mid-tick is gone for later intents. | `processSpawnIntents`, `processCreepActions`, `processTowers`, `processCoreActions`, `tickLinks`, `combatDeltas` |
| 6 | Movement, room by room in name order, then fatigue; then every creep on an exit tile crosses to the next room. | `resolveMovement` |
| 7 | Buffered creep damage and healing land. | `combatDeltas.apply` |
| 8 | Spawning creeps (from spawns and cores) finish onto the post-move tiles. | `completeSpawns`, `completeCoreSpawns` |
| 9 | Passive ticks, per room, objects in ID order: spawn regeneration, sources, minerals, extractors, keeper lairs, controllers (reservation, downgrade), road/container/rampart decay, invader cores, dropped resources, tombstones, ruins, creep deaths (tombstones), collapse timers, removal of destroyed structures. | `processRoomPassives`, `tickRoomEntity` |
| 10 | Invader raids for the next tick, stronghold generation and stronghold expansion. | `genInvadersLocked`, `genStrongholdsLocked`, `expandStrongholdsLocked` |

### Rooms at rest

A room is at rest when its tick would change nothing: it holds only sources full at the capacity
its controller gives them, minerals not mined out, an unowned and unreserved controller, and
constructed walls, none under an effect (`roomAtRest`, `internal/engine/rest.go`). Phase 0 marks
each room at rest or not; phases 1, 3, 5 (links) and 6 run over the rooms not at rest, in name order. Before phase
8 a room at rest is looked at again, since a creep may have walked in or a site or a nuke been placed,
and phases 8, 9 and the terminals of the global phase run over every room not at rest by then. Phase
10 still runs over every room. A room at rest gives the same result skipped as run: a 2,000-tick
match on one sector and on 2 × 2, and an 8,000-tick one with raids and strongholds, save byte for
byte as before. The rooms' order and the NPC market's rooms are kept while the room count holds
(`sortedRoomNamesLocked`); a load clears them.

The reference's order is `processor.js`: intents first against where creeps stood, then
`movement.check` and the per-object tick handlers. `internal/engine/tick_order_test.go` pins that a
creep that acts and moves in one tick acts from where it stood.

Movement within a room: the last move intent per creep counts. A creep moves only without fatigue and
with an active MOVE part, unless it is being pulled onto its puller's tile. A contested tile goes, as in
`movement.js`, to a swap partner, then the creep with the longest queue behind it, then towed creeps,
pullers, and the most MOVE power per weight, with the lowest creep ID breaking ties (`claimOrder`). Moves
into a tile whose creep stays put are cancelled, repeated until nothing changes
(`resolveDestinationConflicts`); under safe mode the room owner's creeps are blocked only by their own.
A creep's own obstacle-type construction sites block it, a road makes a wall tile walkable, and stepping
onto another player's site destroys it unless that player's safe mode covers the room (`trampleSite`).
Path searches (`moveTo`,
`PathFinder.search`) are A* over world coordinates, so they cross rooms (`pathfinder.go`,
`pathfinder_rooms.go`); see engine-parity.md for how this differs from the native jump-point search.
`moveTo` and `Room.findPath` search a grid of roads, obstacles and creeps, with plains at 2 and swamps at
10; `PathFinder.search` sees only terrain (plain 1, swamp 5) and whatever its `roomCallback` matrix adds.
`moveTo` keeps a found path for `reusePath` ticks in `creep.memory._move` (`internal/lua/move_route.go`),
in the reference's format and serialized unless `serializeMemory` is false: a blocked creep keeps
pushing the same way until the path expires, and a bot that edits or clears `_move` steers or repaths
the creep, as in Screeps. `CostMatrix:serialize` and `PathFinder.CostMatrix.deserialize` give and take
the reference's 625 integers, so matrices can be kept in Memory. A construction site gives no vision of its
room; a tombstone gives its creep's owner vision until it decays.

## Intents

**Queueing and validation.** A Lua call such as `creep.harvest(source)` validates against the world at
once and returns the Screeps code; an accepted intent is appended to that user's queue,
`World.pending[user]` (`internal/engine/request_queue.go` `queueActor`). Validation holds the world read
lock plus `pendingMu`, so bots queue concurrently and never wait on each other's turns. Some checks read
the user's own queue (a creep name already requested this tick, construction-site counts). Every
intent is checked again when applied; one that no longer holds is dropped without a code, as in the
reference. Each queue call charges the turn `chargeIntent` ([CPU](#cpu-model)).

**One intent per kind.** A creep holds at most one intent per action kind; a later call replaces the
earlier one (`creepActionKey`), and `Creep.cancelOrder` removes one (`CancelCreepOrder`). Spawns,
cores and moves follow the same rule.

**Order within a creep.** Creeps are processed in the order their first intent reached the drained
queue. Each creep's actions run in a fixed kind order, whatever order the bot called them in
(`actionKind`, the reference's `creepActions`: drop, transfer, withdraw, pickup, heal, rangedHeal,
dismantle, attack, harvest, repair, build, rangedMassAttack, rangedAttack, say, suicide, claim, upgrade,
reserve, attackController, pull). The priority table `actionPriorities` (from `creeps/intents.js`) drops
an action when the creep also has one it yields to: for example `harvest` is dropped by attack, build,
repair, dismantle, attackController, rangedHeal or heal. Spawns run createCreep, renewCreep,
recycleCreep, setSpawnDirections and cancelSpawning in that order (`processSpawnIntents`).

**Order between users.** `takePendingLocked` concatenates the queues one user at a time: users sorted
by ID, the starting user rotating each tick (`GameTime % users`), each user's intents in the order the
bot issued them. The reference also processes a room's intents user by user, in the order their
runtimes finished; bots here run in parallel, so that order would vary. The rotation keeps any player
from a standing head start on contested piles, containers and sources. NPC intents use the same path
(`queueActorLocked`, under the write lock) and the same per-user queues (users `2` and `3`).

## Reproducible replays

Two runs from the same save with the same bots issue the same intents and reach the same state. What
makes it so:

- the world is read-only during the bot phase, and each bot's intents go to its own queue, so running
  bots in parallel does not change what they queue;
- users are drained in a fixed rotating order; rooms, creeps and passive objects are processed in
  sorted order;
- Lua `next` and `pairs` visit keys in a fixed order (below);
- the engine's random draws (raids, strongholds, mineral regeneration) are FNV hashes of a key, the tick
  and a draw counter (`internal/engine/minerals.go` `mineralRandom`), not a process RNG;
- CPU is metered, not timed, so the same turn is interrupted at the same point every run.

Exceptions: Lua table keys that are tables, functions or
userdata; and a directory bot whose files change during the run. Whole-run reproducibility has no test
yet (see [Open](#open)).

## Lua runtime

**One VM per bot.** `NewBotVM` (`internal/lua/sandbox.go`) builds a golua (Lua 5.4) runtime per bot. NPC
scripts and scenario files get their own runtimes built the same way. Each VM keeps its globals,
loaded modules and `Memory` table between ticks.

**Sandbox.** Only the base, package, table, string, math and utf8 libraries are loaded; there is no
`io`, `os` or `debug`, and `dofile`, `loadfile` and `collectgarbage` are removed. `package` keeps only
`loaded`. `require` is the VM's own: `require('screeps')` returns the API module, `require('htn')` the
planner, and any other name loads a sibling `.lua` file of the bot (`hive.lua` falls back to the
embedded shared library). A turn may load at most 64 modules, each charged 5,000 units. Every call runs
in a golua context with hard limits on CPU and memory (64 MiB); file system access is denied. Nothing is
limited by wall-clock time, which depends on the machine: host functions charge CPU for their work, and wall
time is only reported (the Profiler's wall time per turn, a reload's load time).

**Loading.** `main.lua` returns the loop function or a table with `loop` (`extractLoopFn`). Embedded bots
load from the binary (`LoadFS`); `-bot Name=Dir@Room` bots load from a directory (`LoadDir`) and reload
when any `.lua` file changes, checked at the start of each turn, keeping `Memory`. Loading has a limit of
2,000 CPU (`loadCPU`) outside tick accounting; compiling a required module is charged by its size.

**Game and Memory.** No game globals are placed in `_G`. The loop is called as `loop(Game, Memory)`;
both are also fields of `require('screeps')`. `Game` is rebuilt every turn (`refreshGame`): rooms the
bot can see (rooms holding any of its objects), its creeps, spawns, structures, sites and flags,
`Game.cpu`, `Game.gcl`, `Game.map`. Object wrappers are created on first access and charged then.
`Memory` is a live Lua table that persists in the VM between ticks; it is not serialized each tick. It
becomes JSON only when a save is written. `RawMemory.get` encodes the table as it stands, and
`RawMemory.set` takes a JSON object and replaces the table's contents in place (`raw_memory.go`).
RawMemory segments, public segments and the foreign segment a bot reads are held by the engine
(`segments.go`) and saved with the world.

**Errors.** A Lua error ends the turn: intents already queued stand and Memory changes are kept, as on
Screeps. The error and its Lua stack go to the bot's log (500 entries kept); consecutive failures of the
same kind are grouped into one run (`TurnFailure`) for the viewer.

**Ordered `next` and `pairs`.** golua's traversal follows its hash table, and string keys of 8 bytes or
more hash with Go's per-process seed. The sandbox replaces both functions
(`internal/lua/ordered_next.go`): numbers ascending, then strings by byte order, then `false`, `true`,
then other keys in the table's own order. `pairs` sorts once per traversal and the sort is charged
about one unit per key per level. Screeps visits string keys in insertion order, which Lua tables do
not record; sorted is the nearest reproducible choice.

**Debugger.** `LocalRunner.ConnectDebugger` (`internal/lua/debug.go`) attaches bots to a golua
debugger hub and dials an IDE's MobDebug listener; the viewer's [Debugger dialog](ui.md#debugger) drives
it. Debugged bots compile with debug info. A bot stopped at a breakpoint holds the tick, and no CPU is
charged while it waits, since no instructions run. Watches and expressions the IDE evaluates run in a
context of their own, capped like the console, and are not charged to the turn.

**Console.** `LocalRunner.EvalConsole` (`internal/lua/repl.go`) evaluates an expression or statements
in a bot's VM, like the Screeps console. It runs between ticks under the step lock, refreshes `Game`
first, and exposes `Game` and `Memory` as globals in a console environment that persists between
commands and falls through to the bot's globals. Intents it queues apply next tick and Memory changes
persist. It has a 1,000 CPU cap (`consoleCPU`) and is not charged to the bucket; a capped command loses its Memory changes.
The viewer's Console page (Ctrl+8) uses it.

## CPU model

**Principle: effort equivalence.** A bot's base allowance is 2 CPU, standing for Screeps' 20: on it a bot
can do about the same tasks at the same speed as a Screeps bot on 20, averaged over hundreds of ticks.
It is not a conversion ratio for individual operations (Lua on golua, Go API calls and V8 differ by
different amounts per operation). The other limits are Screeps' at the same scale.

**Metering.** One CPU is one millisecond of metered work: 70,000 golua units (`cpuUnitsPerMs`,
`internal/lua/sandbox.go`). A turn is charged the Lua instructions golua counts plus fixed charges for
Go-side work (`internal/lua/cpu.go`):

| Charge | Units | When |
|---|---:|---|
| `chargeTurn` | 5,000 | every turn, before the loop (Game table, helpers) |
| `chargeMemValue` | 4 | per Memory value snapshotted at turn start |
| `chargeEntityWrap` | 100 | first lookup of a game object in a turn |
| `chargeRoomWrap` | 400 | first lookup of a room in a turn |
| `chargeFindCall` + `chargeFindID` | 500 + 10 per match | `room.find` and finds built on it |
| `chargeMoveCall` + `chargePathOp` | 800 + 15 per node expanded | `moveTo`, `PathFinder.search`, path helpers |
| `chargeRouteRoom` | 100 per room expanded | `Game.map.findRoute` |
| `chargeIntent` | 20 | each intent queue call, accepted or not |
| `require` | 5,000 | each module loaded during a turn |

Metering rather than timing makes interruption reproducible: a GC pause or a busy host never decides
which turn is cut short. The comment on the constants says they were calibrated on 2,000-tick replays of
three reference saves so that mean metered CPU is within 9% of mean wall time for both stock bots; that
measurement has not been re-run for this document.

**Limits** (`DefaultCPUConfig`, read at the start of each turn):

| Value | Formula here | Screeps |
|---|---|---|
| `Game.cpu.limit` | 2 + 1 × GCL level, at most 30 (so 3 at GCL 1) | 20 + 10 per GCL with CPU Unlock, at most 300 |
| `Game.cpu.bucket` | after each turn: clamp(bucket + limit − used, 0, 1,000); a new bot starts full | cap 10,000 |
| `Game.cpu.tickLimit` | max(limit, min(50, limit + bucket)) | min(500, limit + bucket) |

The whole turn counts against `tickLimit`, Game preparation and the Memory snapshot included.

**Interruption.** A turn that reaches `tickLimit` is stopped. Intents it already queued stand. Its Memory
changes are discarded in place from the snapshot taken at turn start (`memSnapshot`; subtables keep their
identity, so references a bot holds stay valid). The turn is charged the full `tickLimit`, counted in
`BotVM.Interrupts`, and logged. The private server keeps Memory written before a timeout; the rollback is
a deliberate divergence. Buckets are saved per bot with the world.

**Scheduling is the bot's job.** The engine only meters and interrupts. The stock bots admit deferrable
work while `Game.cpu.getUsed()` is under `Game.cpu.limit` and shed it as the bucket drains; see
[bots.md](bots.md). `htn.plan` takes its CPU slice from the caller ([htn.md](htn.md)).

**NPC scripts** run under their own limit of 50 CPU per call and have no bucket
([npc-scripts.md](npc-scripts.md)).

## NPCs

NPC users are `2` (Invader) and `3` (Source Keeper) (`internal/engine/npc.go`). Every world gets their
built-in controllers in `NewWorld`; they are not saved.

| NPC | What runs it | Spawned by |
|---|---|---|
| Invaders | `invaderAI` (`invaders.go`), a port of `creeps/invaders/pretick.js`, behind the `NPCController` interface; replaceable by a Lua script | `genInvadersLocked` every 300 ticks: a room with no invaders whose sources have given up its energy goal (100,000 by default, re-drawn at 70–130% after each raid) gets a raid at a random open exit, sized by its controller level. With strongholds on, a room needs a deployed level ≥ 1 core in its sector. |
| Source keepers | `keeperAI` (`keepers.go`), a port of `creeps/keepers/pretick.js`, behind `NPCController`; replaceable by a Lua script (`bots/npc/keeper/main.lua` is a bundled port) | Keeper lairs in the eight rooms around each sector centre: a lair whose keeper is missing or below full hits replaces it 300 ticks later (`tickKeeperLair`). |
| Invader cores and strongholds | The stronghold AI (`stronghold_ai.go`, `stronghold_ai_high.go`), ports of `invader-core/pretick.js` and `stronghold/*.js`. It runs per core and is not an `NPCController`; no script replaces it. | `genStrongholdsLocked` every 300 ticks puts a stronghold (templates for levels 1–5, `stronghold_templates.go`) in a free keeper room of each sector with no core or core ruin. Deployed cores of level ≥ 1 spread level-0 cores to reachable unowned rooms of the sector (`expandStrongholdsLocked`, every 900 ticks). |

An `NPCController` sees one room through an `NPCView`: a snapshot of its objects, the reference's
fake-runtime helpers (`findPath`, `moveTo`, `flee`, `findClosestByPath`), creep memory kept on the
entity (`NPCMemory`, saved with the world), and intent methods that go through the same validation as
a player's. Stronghold creeps carry a `StrongholdID` and are driven by their core, not by the invader
controller. Cores spawn their own defenders (`core_spawning.go`), apply boosts (`boosts.go`), carry
effects such as invulnerability and the collapse timer (`effects.go`), hold commodity loot
(`commodities.go`), and leave ruins (`ruins.go`).

Raids and strongholds are switched per world (`World.Invaders`, `World.Strongholds`) and saved with it.
The viewer turns raids on for new worlds and strongholds on unless `-strongholds=false` (its Sandbox Solo
preset turns both off); `sim-bench`
has both off unless `-invaders` / `-strongholds` are given.

To run invaders or keepers from a Lua script, see [npc-scripts.md](npc-scripts.md).

## World generation

A new local world is the sector holding the starting room (`presets.SectorBounds`: the 9 × 9 rooms
between highways and the highways around them, 121 rooms; W10N10 to W0N0 for W9N7), or with `-world-size WxH` that many sectors grown from it away from the 0
lines (`presets.WorldSize`), with highway rooms unless `-highways=false` (`presets.WorldShape`), generated whole
at launch by `presets.GenerateWorld` in `internal/presets`, row by row from the north-west, so it is a
function of its seed and bounds alone (about 70 ms). Its bounds are saved with it (`World.Bounds`,
`internal/engine/bounds.go`), no exit faces out of them (`roomGenerator.carveExits`), and a rival or
`-bot` room outside them is refused: a warning in the viewer, an error in `sim-bench`. A save or
`db.json` without bounds gets the smallest whole-sector bounds holding its rooms when loaded
(`presets.BoundWorld`), with the rooms missing inside them generated. The viewer never adds
rooms; [world.md](world.md) plans the rest.

`World.GenerateRoom(name, seed)` (`internal/engine/room_generation.go`) builds a room from a per-room
seed derived from the world seed and the room name (`presets.RoomSeed`): noise-based terrain in one of several
archetypes, smoothed; exits copied from any neighbour already generated, otherwise random; the centre
cleared and every exit connected. An ordinary room gets two sources, a controller and a mineral, one in
each quadrant. Its mineral type comes from the room's coordinates and `World.MapSeed` (set from the
world seed when the world is made, and saved): `RoomMineral` permutes the seven base minerals by the
seed and indexes them by (x + a·y) mod 7, with a from 2 to 5, so every 3 × 3 block of rooms has all
seven. With `World.KeeperRooms` (on for new worlds), the eight rooms around a sector centre get
three keeper-capacity sources, a mineral, keeper lairs and no controller, and the centre itself the
same without lairs (`placeKeeperResources`). With `World.HighwayRooms` (on for new worlds), a room
with a coordinate on a multiple of 10 is a highway: sparse rock, almost no swamp, and no controller,
sources or mineral (`highwayTerrain`), as on the reference server's default map. The mineral layout
then counts only the rooms off the highways (`World.RoomMineralAt`, `offHighway`), so every 5 × 5 area
still has all seven. Worlds saved before either flag keep their old rooms and layout. There are no
portals.

### Deposits

Deposits are not generated with rooms but appear while the world runs (`internal/engine/deposits.go`,
the reference's `cronjobs.js genDeposits`). Every 300 ticks (the reference's 5 minutes, as strongholds
count them), each sector whose deposits give less than 2.5 a tick between them gets one in an edge
room of the four highways round it that holds none, on a wall tile at 5 to 44 with open ground beside
it and nothing within 2; a deposit counts for the sector it is within 250 tiles of, so an edge room's
two halves belong to its two sectors. A sector with no such room left ends that run for the sectors
after it, as in the reference. The deposit's resource is its room's (`RoomDepositType`): the
reference's default map gives every highway room one, and this repeats its layout everywhere. Only
worlds with highway rooms get deposits. A creep harvests 1 a WORK part (boosts apply); the deposit's
cooldown becomes `ceil(0.001 × harvested^1.2)` when that is over 1, and it goes 50,000 ticks after
its last harvest.

### Power

Power banks also appear while the world runs (`internal/engine/powerbanks.go`, the reference's
`cronjobs.js genPowerBanks`), every 300 ticks, in worlds with highway rooms. The first run gives each
highway room a time 37,500 to 62,500 ticks ahead; once that has passed the room gets a bank and a new
time. The bank goes on a wall tile at 5 to 44 with open ground beside it, and holds 500 to 5,000
power, with 5,000 more in 30% of banks. It has 2,000,000 hits and no owner, and it goes 5,000 ticks
after it appears. Whatever damages it (attack, ranged attack, ranged mass attack, which hits it though
no one owns it) takes half that damage back, logged as an `EVENT_ATTACK` of type hit back. The
reference keeps the half hit from an odd amount as fractional hits; here the creep owes it
(`Entity.HalfHit`) until the next half lands. Nothing withdraws from a bank. Destroyed, it leaves a
ruin holding its power for 10 ticks.

**Power spawns and GPL.** A power spawn (`internal/engine/powerspawn.go`), one at RCL 8, holds 5,000
energy and 100 power. Each `processPower` takes 1 power and 50 energy and adds 1 to its owner's power
total (`World.UserPower`, saved and imported from a `db.json` user's `power`); a second call on the
same tick is the same intent. Global Power Level is floor(√(power/1000)), as `Game.gpl` reports it.

**Observers.** An observer (`internal/engine/observer.go`), one at RCL 8, takes `observeRoom` for a
room up to 10 rooms away along each axis, counted as the reference's `roomNameToXY` counts them (W1 to
E8 is 10). Its owner sees that room on the next turn only: every tick starts by clearing what each
observer watches, and the last call in a tick wins. For the viewer the observer also keeps the room
it last observed and the tick (`LastObserved`, `LastObservedTime`, saved), which the snapshot gives
as `lastObserved` and `lastObservedAgo`.

**Power creeps.** A player's power creeps (`internal/engine/powercreeps.go`) are records that
outlive their bodies: one GPL level creates one, at level 0, and each further level goes to an
upgrade, which adds 1,000 hits and 100 carry. `spawn` puts one on an active power spawn's tile
with 5,000 ticks to live; `renew` beside a power spawn or power bank restores them. In the world it
moves with no fatigue (taking 100 off a road per step), carries, transfers, withdraws, picks up,
drops and says; NPCs attack it. Death leaves a 500-tick tombstone and a 500-tick wait before it
spawns again; `delete` takes it away 1,500 ticks later along with the power its level cost. The
reference's 8- and 24-hour cooldowns are counted in ticks at the market's 1,500 a day. The Lua side
(`internal/lua/powercreeps.go`) is `screeps.PowerCreep.create`, `Game.powerCreeps` and
`Memory.powerCreeps`.

**Powers.** A power creep uses powers (`internal/engine/powers.go`) in a room whose controller it
has enabled with `enableRoom` from beside it, and not under another player's safe mode. Each use
spends the power's ops, starts its cooldown and logs `EVENT_POWER`. `GENERATE_OPS` makes 1 to 8
ops by level, dropping what will not fit. `OPERATE_FACTORY` gives a factory with no level the
creep's power level for good, and the factory makes that level's commodities for the 1,000 ticks
the effect lasts. The other powers return `ERR_INVALID_ARGS`; `screeps.POWER_INFO` has them all.

**Developed colonies.** `presets.Develop` (`internal/presets/presets.go`) takes starter colonies to
a mid-game level: it sets their RCL and GCL, runs the starter bot with every construction site it
places built at once (`World.SandboxCompleteSites`) until it places nothing but walls and ramparts
for 60 ticks, then fills spawns, extensions and towers and stocks the storage with energy and the
room's mineral. The structures are those the starter's own planner lays out at that level. The
Industry preset (RCL 7, GCL 5, 200,000 energy and 20,000 mineral) settles in 330–400 ticks.

**Importing `db.json`.** A Screeps private server's LokiJS `db.json` can seed the world instead:
`World.LoadFromDBJSON` takes rooms, terrain, sources, minerals and controllers (the viewer's `-db`);
`World.ImportFullDBJSON` takes the live state as well, game time, users, structures and creeps (the
viewer's `-db -migrate`, and `sim-bench -db`).

## Persistence

**Save file** (`internal/lua/persist.go` `SaveFile`), one JSON document:

| Field | Content |
|---|---|
| `world` | `engine.WorldState` (`internal/engine/persist.go`): game time, users, GCL, rooms with terrain and every entity (including NPC creep memory, effects, cores, ruins), flags, RawMemory segments, the raid, stronghold and keeper-room switches. |
| `memories` | Each bot's `Memory`, by username. Functions, userdata, NaN and cycles are dropped; nesting beyond 64 levels or values beyond 50,000 are silently left out. |
| `cpuBuckets` | Each bot's bucket; a bot missing here starts full. |
| `bots` | Each bot's name and script: a directory, or a built-in set (`starter`, `raider`) by name. A launch with the default roster and a snapshot restore bring back these bots, including those placed, replaced or removed in the viewer; `-bot` rosters still win at launch. |
| `viewer` | Camera, room, speed, pause and bookmarks. |
| `lineage` | The checkpoints the world came from, the latest first. |
| `snapshot` | Name, tick and summary, for named snapshots and checkpoints. |

Writes are atomic (temp file, fsync, rename). The viewer autosaves every 100 ticks and on exit to
`world_state.json` (see the top-level README for where); the next launch resumes from it and re-attaches
bots by username, each with the script the save names. A bot whose script does not load then is warned
of and not replaced: its place in the roster, script, Memory and bucket are written back into every
save until a bot of that name runs again, which takes them up (`internal/lua/held_bots.go`). Lua
globals, the bots' code, and the choice of NPC scripts are not saved.

**Adding a bot** (`LocalRunner` `AddEmbeddedBot`, `AddDirBot`, `AttachEmbeddedBot`, `AttachDirBot`,
`PlaceBot`, `AttachBot`) loads its script before anything is placed. A new player's first room must
exist and have no owner and room for a spawn (`World.SpawnBot` finds the tile before claiming the
controller); a name already running is refused. Attaching runs a player on the colony it has in the
room, or places it there as a new player when it has none. A refusal leaves the world and the bots as
they were.

**Removing a player** (`World.RemoveUser`) is leaving the game: creeps leave tombstones, owned
structures become ruins, construction sites, flags and reservations go, owned controllers return to
neutral, and each room they owned records "<name> left the game". The user entry stays, so ruins and
logs still name them.

**Snapshots** (`internal/lua/snapshots.go`): named saves in the user config directory under
`go-screeps/snapshots/<id>.json`, each world's checkpoints in `checkpoints/<id>/` beside them
(`checkpoints.go`). A load builds a new, stopped runner
with the same scripts and restores into it (`PrepareRestore`). The viewer side is in
[ui.md](ui.md).

## Headless runs: `cmd/sim-bench`

`sim-bench` runs two bots against each other with no viewer, by default the starter in `-home` and the
raider in `-rival`, for matchups, engine profiling and CPU calibration. The world comes from one of: the generated sector holding `-home` (`-seed`, default 42; `-world-size`, `-highways`), a
`db.json` (`-db`, full import), or a viewer save (`-state`, read-only; its bots play on with their scripts,
Memory and buckets, [bots.md](bots.md)). It steps `-ticks` ticks
(default 10,000) as fast as it can and prints status every `-report` ticks and the throughput at the end.

| Flag | Effect |
|---|---|
| `-outcomes` | Per-bot turn percentiles, errors, applied action counts, colony output, market (credits, minerals extracted, sold and bought, deal volume), labs (compound units reacted, creep parts boosted), factories (units produced), deposits (units harvested, deposit commodities sold), power (units harvested from banks, processed, GPL), and CPU (mean, percentiles, interrupts, bucket). |
| `-measure SEEDS`, `-measure-json FILE` | Plays a match from a new world on each seed (`1-5`, `1,3,7`) in parallel for `-ticks` each and prints, per bot, the tick it first held each controller level, energy harvested and energy used per tick, each over the match and over its last 1,000 ticks, rooms owned at the end and the tick it lost its last room, then medians over the seeds; FILE gets the matches as JSON. The measure for bot changes ([strategy.md](strategy.md#the-measure)). |
| `-home-bot SPEC`, `-rival-bot SPEC` | The bots in `-home` and `-rival`: a composition (`starter`, `raider`) or strategy modules joined by `+` (`economy+defense+raid`), run with the starter's settings by `bots/shared/mix.lua` ([strategy.md](strategy.md#comparing-compositions)). Default `starter` and `raider` (`starter` in the second colony with `-preset`), or the script a save has there. `-measure` plays them too. |
| `-no-safe-mode` | With `-measure` or `-round-robin`, both starting rooms begin without safe mode, as a room claimed after the first does; the JSON marks the matches `noSafeMode` (`TestEndSafeMode`). |
| `-round-robin LIST` | Plays every pair of the comma-separated compositions in both seats on each `-measure` seed, at most half the CPUs at a time, and prints each composition's won-drawn-lost record with its median controller-level ticks and energy, then a head-to-head table; `-measure-json` gets the matches. |
| `-trace-creep NAME` | Follows one creep's route searches, movement and productive actions. |
| `-oscillation N` | Lists the N longest episodes of creeps moving without getting anywhere (`internal/behave`; -1 lists all). See [bots.md](bots.md#behaviour-checks). |
| `-idle N` | Lists the N longest episodes of workers going 300 ticks without working (`internal/behave`; -1 lists all). See [bots.md](bots.md#behaviour-checks). |
| `-snapshot-every N`, `-snapshot-dir D` | Write a save to D every N game ticks, as `tick-<game time>.json`. |
| `-grow D`, `-regrow` | Extend the snapshot line in D from its newest save (`-regrow`: start it again from its seed). See [bots.md](bots.md#snapshot-lines). |
| `-cpuprofile FILE` | Go CPU profile of the loop. |
| `-tick-timings N` | Phase timings every N ticks. |
| `-autosave-every N` | Writes saves every N ticks to a temporary directory under the user cache directory (removed at exit), to include save cost. |
| `-invaders`, `-strongholds` | Turn raids and strongholds on (both off by default in a new world; a save keeps its own setting unless the flag is given). |
| `-npc-keeper`, `-npc-invader` | Run keepers or invaders from a Lua script; a script that fails to load stops the run. |
| `-legacy-raid`, `-known-raid-target` | Raider policy switches for comparisons. |
| `-preset industry` | Start from the viewer's Industry preset: starter colonies in `-home` and a room diagonal to it (replacing `-rival` and the raider), developed to RCL 7 with stocked storages. |

`make sim-bench` runs 4,000 ticks with a report every 1,000.

On an i7-1280P the default match runs about 700 t/s on one sector, 400 t/s on 2 × 2 and 310 t/s on
3 × 3; a tick of an empty world costs about 1.2 µs a room (`BenchmarkWorldStep`,
[world.md](world.md#what-happens-today)).

## Open

- **Ordinary-room terrain is not the reference's.** Away from the room edge, generated rooms are 18%
  wall and 29% swamp; the reference default map's ordinary rooms are 31% wall and 8% swamp
  (`internal/engine/highway_rooms_test.go` logs ours). Highway rooms match.
- No test checks that a whole run reproduces.
- The fixed charges were calibrated before intents were charged and have not been re-measured since.
- Not modelled, among others (full list in engine-parity.md): portals, powers other than
  GENERATE_OPS and OPERATE_FACTORY; an empty bucket never skips a turn (parity C4).
