# Bots

The design of the two Lua bots embedded in the binary — `starter` and `raider` — their shared library
`bots/shared/hive.lua`, the LuaLS type definitions in `bots/types`, and the Lua scenario tests in
`bots/scenarios`. For anyone changing bot behaviour or writing a bot against the same API. The CPU budget the
bots run under is described in [engine](engine.md#cpu-model); the HTN planner, which the starter's haulers use, is in
[htn](htn.md).

**Status (2026-12-03):** both bots run their `loop` every tick under the metered CPU model, keep persistent
creep orders, plan rooms in background slices and schedule deferrable work against `Game.cpu.limit`. Only
the starter sheds work as its bucket drains; only road routing of a room layout is sliced across ticks.

## Where the bots live and how they are loaded

| Path | What |
|---|---|
| `bots/embed.go` | `StarterFS`, `RaiderFS`, `MerchantFS` (the `starter/*.lua`, `raider/*.lua`, `merchant/*.lua` files) and `NPCFS` (`bots/npc`, see [NPC scripts](npc-scripts.md)). |
| `bots/starter/` | The economy bot: `main.lua`, `colony.lua`, `roles.lua` (with `agent.lua`, `haulers.lua`, `plans.lua`, `haul_plan.lua`, `claims.lua`, `build_plan.lua`, `builders.lua`), `defense.lua`, `planner.lua`, plus helpers `lab_stamp.lua`, `labs.lua`, `factory.lua`, `hub_load.lua`, `process.lua`, `cpu_budget.lua`, `builder_orders.lua`, `energy_plan.lua`, `room_scan.lua`, `site_sweep.lua`, `structures.lua`. |
| `bots/raider/` | The aggressive bot: `main.lua`, `colony.lua`, `economy.lua`, `combat.lua`, `planner.lua`, `raid.lua`. |
| `bots/merchant/` | The economic rival: a `main.lua` that composes the starter's modules without assault, plus `market` ([Merchant](#merchant)). |
| `bots/shared/hive.lua` | Shared order, scheduling and logging helpers, embedded as `shared.Kernel` (`bots/shared/source.go`). |
| `bots/types/` | LuaLS addon (`config.json` + `library/`) with type stubs for `screeps`, `htn` and `sim`. |
| `bots/scenarios/` | Lua scenario tests against the real engine and both bots, and the scenes the viewer opens. |

Each bot runs in its own sandboxed VM; modules are loaded with `require` from the bot's own files.
`require('hive')` falls back to `shared.Kernel` when the bot has no `hive.lua` of its own
(`internal/lua/loader.go` `readBotFile`), so directory bots loaded with `-bot` get it too.

The viewer and `sim-bench` set up matches by one policy (`internal/presets/match.go`): a list of seats, each
a player, a room and a script. The usernames do not match the directories:

| Match | Starter user | Raider user |
|---|---|---|
| A duel: the viewer with `-preset duel` or `-rival`, or its New World preset; `cmd/sim-bench` (`-home`, `-rival`) | `Hivemind` | `Raider` |
| Industry, a new `-local` world's default; `sim-bench -preset industry` | `Hivemind`, `Hivemind 2` | none |
| 4-Way FFA (viewer) | `Hivemind`, `Hivemind 2` | `Raider`, `Raider 2` |

| World | Who plays |
|---|---|
| New, or from a database (`StartBots`) | Each seat's bot, as its room's owner, or as a new player where there is none. A room another seat's player owns is refused. |
| A save (`RestoreBots`) | The bots the save lists, on their saved scripts; none, if they were all removed. `sim-bench`'s `-home-bot` and `-rival-bot` replace the script of the bot in that room. |
| A save from before bots were listed | The seats whose rooms are owned, as the owners. A bot that lost its room stays out. |

The viewer's `-bot` roster names its own players and wins over a save's.

So in `sim-bench` output "Hivemind" is the **starter** bot (unless `-home-bot` runs another in its room),
named after [Mirroar/hivemind](https://github.com/Mirroar/hivemind), from which the process scheduling and
persistent orders were borrowed.

## Tick structure

Both bots do the same thing each tick, in this order:

1. Drop `Memory.creeps` entries for dead creeps; adopt creeps that have no role (or, for the raider, a role
   it does not run) by inspecting their body.
2. For every owned room, build a colony object and run it: count roles, assess threat, run towers (and, in
   the starter, safe mode and links), choose and spawn the next creep.
3. Run every creep's role.
4. Offer one room a background planning slot (`Hive.maintain`); the starter also sweeps stalled construction
   sites.
5. Log changed decisions (`Hive.notice`).

Steps 2 and 3 always run, except that the starter skips deferrable roles when its bucket is critical.
Inside them, expensive work is either cached across ticks or admitted as a scheduled process.

## CPU scheduling

The engine meters each turn and interrupts it at `Game.cpu.tickLimit` ([engine](engine.md#cpu-model)).
Everything else is the bot's job. The bots never time-slice a running function: they decide **before**
starting a piece of work whether to run it this tick, and every piece of work they admit must be bounded on
its own.

### Room processes (`bots/shared/process.lua`)

A room-local process is `runProcess(memory, roomName, id, interval, urgent, game, work)`. State lives in
`Memory.rooms[room].processes[id]` as `{firstDue, due, cost}`, so intervals survive save and restore.

- Not yet due: skipped, unless `urgent`.
- Due, but `getUsed() + cost` would reach `Game.cpu.limit`: deferred, unless `urgent` or already overdue by
  a full interval. A due room is therefore never starved for more than one interval.
- After running, `cost` is updated as an exponential average (weight 0.25) of measured CPU, and the next
  due tick is `now + interval`, plus a per-room offset (a hash of the room name) the first time, so rooms
  set up together do not refresh on the same tick.

The starter's only process is the **roster** (the composition's `roster` in `bots/starter/main.lua`, interval 10): the choice of remote rooms and
the desired role counts. It is urgent when there is no roster yet, or when RCL, energy capacity or threat
level changed since the last one. Spawning uses the last roster between refreshes. Covered by
`bots/orders_test.go` `TestRosterAdmissionUnderSustainedLoad`.

### Background room planning (`Hive.maintain`)

`Hive.maintain(memory, game, colonies, work, period)` gives at most one room per tick a planning slot. Rooms
are sorted by name and visited from a cursor in `Memory.kernel`, which also holds each room's due tick. A due
room is admitted when CPU used so far is below `Game.cpu.limit`, when it is a full period overdue, or when it
has no room plan yet. If `work` returns `false` (a layout draft is still in progress), the room is due again
next tick; otherwise after `period` ticks. The starter uses a period of 25 and the raider 20.

### Bucket policy

`bots/shared/compose.lua` sheds work as the bucket drains, at the thresholds a composition sets. The starter, the
raider and the module mixes set a tenth of the usual Screeps thresholds, because the bucket holds at most 1,000:

| Bucket | Effect |
|---|---|
| below 200 (`bucketSave`), until it is back at 400 | Creeps take their turns until the turn has used 90% of `Game.cpu.limit`; the rest stand idle. `Hive.maintain` is not called and no site sweep runs: no background room planning. |
| below 50 (`bucketCritical`) | Roles marked `deferrable` also skip their turn: `scout`, `claimer`, `pioneer`, `reserver`, `remoteBuilder`, `mineralHarvester`, `depositScout`, `depositHarvester`, `depositHauler`, `bankHealer`, `bankAttacker`, `bankHauler`. |
| below 3 × `Game.cpu.limit` | The bot sits the tick out. |

Held turns go role by role: those marked `first` (defenders and assault creeps), the others by priority, then the
deferrable ones. Within a role another creep is first each tick. An idle creep keeps its job and
takes it up again on its next turn. Each is counted in `Memory.plans.<role>.made.budget`, and a tick sat out in
`Memory.plans.bot.made.budget`; `sim-bench -outcomes` prints both.

Turns are held because an empty bucket is a trap. The engine stops a turn at the limit and discards its Memory changes,
so a room's overdue planning is done again every tick, no turn finishes, the bucket stays at 0 and the
creeps die without being replaced. Covered by `bots/cpu_trap_test.go` and `bots/compose_test.go`.

Each change of state is logged once (a `WARN:` notice while shedding).

### Growth gate (starter only, `bots/shared/cpu_budget.lua`)

The starter keeps an exponential average of CPU per tick in `Memory.cpuAvg` (α = 0.01, about the last 100
ticks). `canGrow` allows one more worked room (owned or remote) only when the bucket is at least 200 and
`avg × (n+1)/n ≤ 0.9 × Game.cpu.limit`, where `n` is the number of rooms worked now. A colony takes on
a **new** remote room or expansion target only when `canGrow` holds, counting rooms taken in the same review; a
room already chosen is kept. Covered by `bots/cpu_policy_test.go`.

### Caches

Lua tables that outlive a tick (Screeps' `global`) hold data that is expensive to find and slow to change;
they are rebuilt after a restore.

| Cache | Where | Refresh |
|---|---|---|
| Source and mineral ids | `bots/shared/room_scan.lua` | Never; resolved with `getObjectById`. |
| Per-tick `room.find` results | `room_scan.lua`, keyed on the room wrapper | One tick. |
| Structure ids by type, and damaged structures | `bots/shared/structures.lua` | Every 50 ticks, or when a known construction site disappears. |
| Tower repair target | `bots/shared/defense.lua` `selectTowerRepairTarget` (in room Memory) | Every 10 ticks, or when repaired or gone. |
| Raider tower ids and repair target | `bots/shared/combat.lua` `roomTowers`, `towerRepairTarget` | 50 and 10 ticks. |
| Decoded room plan | `bots/shared/planner.lua` `planCache` (weak table keyed by the Memory plan) | When the stored plan changes. |

Room plans are stored in Memory with each position list packed into one string (`"x,y[,stype];..."`,
`RoomPlanner.packPlan`), because every Memory value is paid for on every turn.

## Persistent creep orders

A creep keeps what it is doing across ticks as plain data in its memory — ids, coordinates, counters, never
live objects — and issues the next action every tick without re-deciding. The policy (the role's state
machine) always regains control when the order no longer fits.

### Shared economic orders (`Hive.act`, `Hive.resume`)

`Hive.act(creep, action, target)` performs `pickup`, `withdraw`, `transfer`, `harvest`, `build`, `repair` or
`upgradeController` and records `creep.memory.job = {v=1, id, action, range, room, role, review}` with
`review` 15 ticks ahead. Before running its role, a creep calls `Hive.resume`, which repeats the job when
all of these hold: same version, room and role; before `review`; target still visible; the job's phase
(gathering vs delivering) matches the role's; and the creep still has free capacity (gathering) or energy
(delivering). Otherwise it clears the job and the role decides afresh.

When the action is out of range, the order moves the creep (`moveTo`, range 1 or 3, `reusePath` 8,
`maxOps` 2000, Screeps' default) and checks actual movement on the next tick, because an accepted move intent is not progress.
After three ticks on the same tile the creep searches again with `maxOps` 4000 and keeps doing so for that
target (`memory.wideTo`, which outlives the job): a target behind a long detour can be beyond the first
search, whose partial path ends at the tile nearest by range, often a dead end. Three more ticks stuck mark the
target blocked for that creep for 50 ticks (`memory.blockedJob`), long enough to reach another
target before the policy can choose the blocked one again. Policies that list energy sources in order
(`acquireWorkerEnergy`) take the next one when a target is blocked. A failed `moveTo` backs off
`2^failures` ticks. Fatigue does not count as a failure.

**Moving round other creeps** (`Hive.moveTo`, used for every starter move). A path is planned through
other creeps: the engine lets two creeps that move into each other's tiles swap, so creeps meeting head-on
in a one-tile corridor pass. Planning round creeps, as `moveTo` does by default, each sees the other as a
wall and finds only a partial path into a side pocket, so no one orders the move the swap needs. A creep
that has not moved for two ticks it tried to move in is behind one that is not moving; it plans round
creeps, with no path reuse, for the next five ticks (`memory.stuck`). Stuck again within 20 ticks of
that detour ending, it walked back into the same jam, as behind the hub parked for good in the one
corridor to the mineral, and avoids twice as long each time, up to 80 ticks. Where no path round them leads all
the way (`wayRound`), as in a one-tile corridor with a creep coming the other way, or a pocket whose one way out is
blocked, it plans through them again: a part of a way leads to the dead end nearest the target and back. A target in the creep's own room is
reached within that room (`maxRooms` 1). Harvesters, miners, haulers, upgraders, builders and mineral
harvesters that end up outside their room walk home first: their roles work only there.

Haulers check their load state first and resume only a job in the matching phase; other roles call
`Hive.resume` in their dispatcher (`bots/shared/roles.lua` `CreepAgent.run`). Combat roles do not use
orders.

### Builder orders (`bots/shared/builder_orders.lua`)

The starter's builder has its own order, `memory.builderOrder = {v=1, room, target, action, limit}`, that
survives refills: when the builder runs dry it refills and returns to the same site.

- **Assignment** plans the work (`build_plan.lua`, see [HTN planner](htn.md#builders)) over the best candidate of each
  kind. It ranks construction sites by the role's site priority, then repairs: ramparts below
  `min(50,000, RCL × 10,000)` hits and other non-wall structures below 80% hits. Within a site tier, a build already
  within range 3 is preferred to a journey; the tier comes first, so a road beside the builder never outranks
  an extension. Candidates are computed once per room per tick.
- **Progress** is measured, not assumed: the order records the creep's position before moving and checks it
  next tick. No movement, or 50 moves without getting closer than its best range so far, counts as a failure:
  a route round a wall can lead away for dozens of tiles.
  A creep that did not move tries again the same tick, so `Hive.moveTo` sees it stuck on consecutive ticks
  and routes round the creep in its way; the detour limit and failed `moveTo` calls back off `2^failures` ticks. Moves search with `maxOps` 2000, and with 4000 once the order has failed or
  is detouring, so a site reached the long way round through swamp is still found.
- **Blocked targets:** three failures put the target on the creep's cooldown list (`builderCooldown`) for 50
  ticks. While any target is on cooldown and the best remaining one is out of range, assignment runs one
  multi-goal `PathFinder.search` (`maxOps` 4000, up to 64 goals, structures from `hive.structureCosts`)
  and takes the first target the path actually reaches.
- With nothing to build or repair, the builder upgrades the controller.

Covered by `bots/orders_test.go` `TestBuilderOrderSurvivesRefillAndSkipsBlockedTarget`.

## Room planning

Both bots plan with `bots/shared/planner.lua`. Each owned room keeps a full layout in room Memory and
places construction sites from it as RCL allows. The layout is planned in the background slot
(`Colony:plan`), not every tick.

| | Planner |
|---|---|
| Stored as | `Memory.rooms[r].plan` (packed strings) |
| Layout | RCL 1–8: source and controller containers, storage, up to 6 towers, links (hub, controller, sources), extractor and mineral container, the terminal beside the storage and a 10-lab stamp (RCL 6), the factory beside the storage (RCL 7), the power spawn beside the storage, the observer 3–5 tiles from it, and the second and third spawns 2–5 tiles from it, each with at least 4 open tiles round it (RCL 8), 3×3 extension bays around a hauler tile, then checkerboard extensions up to 60, ramparts over key structures, roads; a bay or extension that would cut its neighbouring free tiles off from each other is skipped, and no extension, bay or tower goes within 3 tiles of the controller (upgrade range; plans saved before this skip such tiles when building). From RCL 4, walls and rampart gates two tiles in from exits (each gate on the tile nearest the exit run's middle with open ground inward and outward); a wall that would cut off ground reachable from the spawn becomes a rampart |
| Site placement limit | 5 extensions and 6 roads per run |

**Resumable roads.** The layout geometry is computed in one slice. Roads are not: the planner writes a
`layoutDraft` to room Memory holding the plan, the road goals (sources, controller, storage, mineral, bays),
a cursor and the set of used tiles, all plain values safe across save and restore. Each later slot routes
one goal (`Hive.advanceRoads`) and the plan is published only when the last goal is done. Until then the
previous plan, if any, stays in use; a moved spawn discards the draft. `Colony:plan` returns `false` while a
draft is pending, so `Hive.maintain` offers that room the slot again next tick.

**Labs (starter, `bots/shared/lab_stamp.lua`).** At RCL 6 the planner chooses a 4×4 lab stamp and keeps
it in the plan (`labs`, inputs first, and `labRoads`): two input labs on one diagonal, a road along the other,
and eight output labs round them, each within range 2 of both inputs and beside the road, so one creep on the
road reaches every lab. It is the stamp nearest the storage, its centre within 10 tiles, whose labs stand on
open ground at least 2 tiles from the storage and terminal, out of upgrade range, off every tile the plan
holds (a road may cross the stamp's road), and leave the ground round them connected. A stamp over labs
already built wins, so a colony that lost its memory finds the stamp it built. Its tiles are kept from the
rest of the plan, and its labs placed as the RCL allows: 3 at RCL 6, 6 at 7, 10 at 8, inputs first.

The starter also plans remote rooms (`RoomPlanner.planRemoteRoom`: roads from remote source containers to the
home exit) and places the first spawn in a newly claimed room (`RoomPlanner.placeInitialSpawn`).

**Stalled sites (starter, `bots/shared/site_sweep.lua`).** Every 100 ticks the starter notes the progress of
each of its construction sites in `Memory.siteSweep`, and removes (`ConstructionSite.remove`) a site whose
progress has not changed in 5,000 ticks: a remote room given up on, a tile the layout moved away from, a
spawn site whose pioneers died. Such sites still count against the 100-site limit. Removal returns half the
progress as energy on the tile, and the planner places the site again if the layout still wants it.

## Starter

An economy bot, built from eight strategy modules in `bots/shared/mod/` run by `bots/shared/compose.lua`
([strategy.md](strategy.md)): `defense`, `economy`, `remotes`, `expansion`, `industry`, `deposits`,
`powerbanks` and `assault`, in that order. Per owned room it counts roles, assesses threat, activates safe mode, runs towers and links (the
modules' `sense`), spawns, runs labs and trade, and logs decisions. `bots/shared/colony.lua` is the room
context the modules share: body builders, links, and the choice of remote, expansion and attack rooms; `remote_rooms.lua` shares the remote creeps
between the rooms mined.

**Roles** (`bots/shared/roles.lua`, on `CreepAgent` in `agent.lua`; `haulers.lua` and `builders.lua` add theirs): `harvester`, `miner`, `hauler`, `upgrader`, `builder`, `defender`,
`scout`, `remoteHarvester`, `remoteHauler`, `remoteBuilder`, `mineralHarvester`, `reserver`, `claimer`,
`pioneer`, `assault`, `dismantler`, `healer`, `hub` (`bots/shared/hub.lua`), `depositScout`,
`depositHarvester` and `depositHauler` (`bots/shared/deposits.lua`), and `bankHealer`, `bankAttacker` and
`bankHauler` (`bots/shared/powerbanks.lua`). What both expeditions share is in `bots/shared/expedition.lua`: the
highway rooms to look at, the route around keepers, claims, and the trips out and home.

**Energy staffing** (`bots/shared/energy_plan.lua`): once energy has to be carried (RCL 2+, or energy on the
floor) and capacity is at least 300, every source gets stationary miners, with or without a container, and
haulers enough to carry every source's 10 a tick over its round trip from the primary spawn
(`energy_plan.haulers`: a route's `PathFinder` cost with plains 2, swamps 10 and roads 1 is a loaded hauler's
ticks, plus a tick a tile back empty; measured every 1,500 ticks, `trips` in `mod/economy.lua`), at least
`max(2, sources)` and at most 3 a source. A miner body is WORK first (2 to 5, then MOVE, CARRY and a second MOVE as they fit),
and a source gets `ceil(5 / WORK)` miners, as many as the open tiles beside it allow
(`bots/shared/source_seats.lua`). One miner stands on the source's container; the rest harvest beside it and
their overflow drops for haulers. Before that, two or three mobile harvesters supply the room, with a carrier
when energy lies on the floor.

**Roster** (each module's `wants`) adds upgraders (1, then 2 from RCL 2; below RCL 8, one more each
time the roster runs while energy goes unspent, up to 8: spawn energy full with nothing to spawn, or over
1,000 in containers, on the floor and in storage above 20,000; while the room raids only the first counts,
up to 4; the extras age out once it is spent; `upgraders` in `mod/economy.lua`), builders (by site count and
damage; while energy goes unspent and a site is for a spawn, extension, tower, container, storage or link,
one more each time instead of an upgrader, up to 4; `builders`), defenders by threat (`DefenseManager:desiredDefenders`, up to 4) or a standing guard of 1–2 at RCL 2+ (capacity 400+;
none while safe mode has 1,500 ticks or more to run), a
scout when intel is stale (adjacent rooms, then two hops), remote mining in the three best safe unowned neighbours ([remote rooms](strategy.md#goals)),
expansion (claimer, then two pioneers) into a safe two-source neighbour when GCL allows, the one that opens the most sources to the bot ([claims](strategy.md#the-plan-across-rooms); [lost rooms](strategy.md#goals)), a mineral harvester
at RCL 6+ (it takes the mineral to the nearer of the storage and the terminal), a hub creep once the storage and terminal stand (it also loads and empties the labs; a need, `TestHubIsANeed`), the deposit
creeps below, and a counter-raid squad (2 assault, 1–2 dismantlers, 1–2 healers) against an adjacent room owned
by another player.

**Deposits** (`bots/shared/deposits.lua`, `mod/deposits.lua`): from RCL 6 with a storage (and, to start, no
threat and the room's own mineral being mined), a `depositScout` (one MOVE) visits the highway rooms within 10 rooms by
route that nobody has looked at for 5,000 ticks, nearest first; every creep's room is recorded
(`Deposits.record` in `everyRoom`) in `Memory.deposits` and `Memory.highways`. The colony's
`deposit` goal is the one
whose harvester (5–20 WORK, 2 CARRY, a MOVE more than WORK; sized to the room's energy capacity) would bring
home the most over its life, `WORK × (1500 − travel) ÷ lastCooldown`, at least 1,000 units; travel is
what the colony's last creep there measured on its way out, else 50 ticks a room. A deposit another colony claimed in the last 100 ticks, or whose room had hostiles in the last
300 (armed ones only, for the merchant), is skipped, and a colony with a room to claim (the `expand` goal)
starts on none. A deposit it already works it keeps, though a better one appears, a raider is at home or an
unarmed creep stands there, until it is gone or claimed, armed hostiles are seen there, or a harvester would
bring home under 500; it then moves on to the next deposit worth starting, whatever is at home. One `depositHarvester` and 1–3 `depositHaulers` (4–16 CARRY/MOVE pairs, enough for the
round trip) go there; the harvester hands what it harvests to a hauler beside it, and the haulers deliver to
the storage, or the terminal when the storage is full, setting off home once they have only the trip out
plus 50 ticks of life left. Deposit creeps travel by `Game.map.findRoute` round
source keeper rooms and rooms other players own (`Deposits.route`, kept in `creep.memory._route`), turn home
from a room with armed hostiles, and go home to be recycled once the colony stops working their deposit.
A colony with an observer looks at the stalest of those highway rooms with it, one a tick, and sends no
scout.

**Power banks** (`bots/shared/powerbanks.lua`, `mod/powerbanks.lua`): from RCL 8 (its three spawns keep a
party going beside the economy) with a storage, no threat and 3,000 energy capacity (a healer of 10 HEAL), the colony looks at its highway rooms every 1,000 ticks
rather than 5,000. Every bank seen is recorded (`PowerBanks.record` in `everyRoom`) in `Memory.powerBanks`
with its power, hits, decay tick and open tiles; a bank gone with power left in its room is kept as broken
until the power is gone. A healer is 10–25 HEAL/MOVE pairs (300 energy each); an attacker as many
ATTACK/MOVE pairs as its healer keeps up with against the half of its damage the bank returns (12 HEAL a
15 ATTACK, at most 20), 600 damage a tick for a full pair. The colony goes after the bank with the most
power, within 10 rooms by route, that the fewest pairs (at most 3, and no more than the bank has open
tiles) crack before it decays with a fifth to spare after travel and spawning, and whose power at 50
energy a unit is worth more than the generations of pairs and the haulers (enough `Deposits.haulerBody`s
for the power, at most 6) it takes. Banks another colony claimed in the last 100 ticks or with armed
hostiles in the last 300 are skipped; it keeps its bank while its pairs could still crack it in time, through
a threat at home too. Party creeps are wants (each its energy cost ÷ 1,500 × the power's worth over the
party's cost) until the bank is first hit; from then the colony's shortfalls are needs, each losing the
power's worth times the share of the bank's hits its pairs take a tick (all of it once it is broken), so
dead pairs are replaced before the economy's wants. A
healer goes first and each attacker follows one, which keeps beside it and heals it; the attacker hits the
bank only with its healer beside it and half its hits. Once an attacker is out the haulers are reserved needs
(`PowerBanks.haulersDueIn`), due when a hauler spawned then would arrive within 50 ticks of the bank breaking or
decaying, whichever is sooner, so the room saves for them while the pairs work; from then no more pairs are
sent (`bots/powerbanks_test.go`). The attackers hold the last blow until the
haulers within 3 of the bank can carry all its power, since its ruin lasts 10 ticks, or until 20 ticks before
the bank decays, when the haulers there take what they can. Haulers take the power
from the ruin or the ground to the storage; every party creep is recycled once the colony is done with the
bank.

**Spawn order** (the scoring arbiter in `compose.lua`; [strategy.md](strategy.md#the-scoring-arbiter-needs-and-wants)):
needs before wants. Needs, by the energy a tick lost while unmet: a harvester or hauler when the economy has
none, defenders under threat, aid to a neighbouring colony (see Defense), miners, harvesters and haulers
short of the roster or about to die, the first upgrader near a downgrade, a reserver for a lapsing remote.
Wants, by value over the creep's life per energy: upgraders, builders, the rest of the roster. A need not yet
due holds back wants that would make it late. The bootstrap creep and the first defender use the energy
available now; others size the body to capacity and wait. Every idle spawn is filled.

**Trading** (`bots/shared/trade.lua`): the planner places the terminal beside the storage at RCL 6. The
hub creep carries between them: terminal energy back to 15,000–25,000 (from storage above 20,000), then the
storage's minerals in, up to 60,000. Every 5 ticks, when the terminal is off cooldown, the colony makes at most
one deal of 100 units or more, or of fewer paying 1,000 credits (asked about only for levelled commodities):
the room's mineral beyond 3,000 to the buy order with the best price net of transfer energy (unless
the factory is compressing it), else a factory product beyond what it keeps (no commodities, 200 of each bar; all of each product and bar in
the recipes below the factory's target),
else each other base mineral it holds under 1,000 from the cheapest sell order. A deal spends only terminal
energy above 5,000 and credits above 2,000.

**Factory** (`bots/shared/factory.lua`), from RCL 7 with a factory, while the storage and terminal hold 10,000 energy between them. The
colony plans a target (`Memory.rooms[r].chain`): of the deposit resources' first commodities (wire, cell,
alloy, condensate), and the commodities of the factory's level (level 1 for one never operated) while a power
creep of the colony knows `OPERATE_FACTORY` at that level or the factory is operated at it, the one whose run
the best buy prices pay most for over its components (energy at 0.05; the higher level, then the name, on a
tie) among those it can make from what its storage, terminal, factory and hub hold, energy above the 10,000
included, and stock of the product itself not. A chain may run recipes of no level and of the factory's
level, but never one turning a bar back into its mineral; making a component's bar or intermediate counts what a run makes beyond the need toward
the next use. The target is planned again every 500 ticks, once the colony can no longer make it or gains or
loses the means to operate the factory, and every run while it has none. The product (`Memory.rooms[r].factory`)
is the target once the colony holds a run's components, else the first component short of a run, in name
order, that the chain may make, followed down the same way. With no target the product is its own
mineral's bar from what it holds beyond 3,000, while the best buy price of 100 bars beats that of 500 of the
mineral plus 200 energy at 0.05 (asked every 500 ticks; while no one buys either, no verdict is kept). The
factory produces whenever it is off cooldown and holds a run's components, and a levelled product only while
the factory is operated. The hub's factory jobs come after the labs': anything the product does
not take goes to the terminal (the storage when the terminal is full), then each component the factory has
under one run of is loaded up to five runs, from the terminal then the storage; energy from whichever of the
two holds more, never taking them under 10,000 together.

**Power** (`bots/shared/power.lua`), at RCL 8 with a power spawn. The hub's power spawn jobs come after the
factory's: power from the terminal, then the storage, once the power spawn holds 50 or less, and energy from
whichever holds more once it holds 2,500 or less, while the storage and terminal hold 50,000 energy between
them. The power spawn processes a unit whenever it holds one and 50 energy. With a free GPL level the colony
creates its operator (`operator_<room>`, its home in `Memory.powerCreeps`) and spends further free levels on
`GENERATE_OPS`, then `OPERATE_FACTORY`, then `GENERATE_OPS` again; so it generates ops at GPL 2 and operates
the factory at GPL 3. `OPERATE_FACTORY` stays at level 1, since a factory keeps the level its first operation
gives it. Once it has a level the operator is spawned at the power spawn; there it enables powers in the room,
generates ops whenever the power is off cooldown, and renews at the power spawn under 1,000 ticks of life.
When the factory's effect has under 50 ticks left and the colony holds a run's components of a recipe of the
factory's level (level 1 for a factory never operated), it operates the factory, taking ops from the storage
or terminal first if it holds under 100. It keeps 100 ops for that once it knows `OPERATE_FACTORY`, takes
those beyond it to the storage at 10, and otherwise waits beside the power spawn.

**Reactions** (`bots/shared/labs.lua`), from RCL 6 with at least three labs. The colony keeps 1,000 KH (the
haulers' boost), 3,000 XGH2O and 1,000 each of GH2O and GH (the upgraders'), the first short one made first;
a batch toward an earlier one takes over from a later one's.
For it, the colony works back through `REACTIONS` to a reaction whose reagents it holds at least 100 of,
depth first, making intermediates first (ghodium from ZK and UL before GH); base minerals it lacks are bought
by trading, which keeps 1,000 of each. What the hub carries counts as held (`hub_load.lua`).
A batch (`Memory.rooms[r].lab`) is one product and up to 1,000 of it.
The input labs are the planner's stamp inputs when both stand, else the pair with the most labs within range 2
of both; the outputs are the labs within range 2 of both inputs. The hub creep empties an input lab holding a
reagent the batch does not use and an output lab holding anything but the product, or 500 of it, into the
terminal, then loads the inputs from the terminal or storage. Every output lab off cooldown reacts.

**Boosts.** A hauler or upgrader spawned while the storage and terminal hold enough of its compound for every
part it boosts (30 each) gets `memory.boost`: KH for a hauler's CARRY, the best of XGH2O, GH2O and GH for an
upgrader's WORK. Before working it goes to the boost lab, the last output lab, and waits there until it is
boosted, unless it has under 1,200 ticks to live. While one waits, the hub's first jobs are emptying any other
mineral from that lab and loading the compound and 20 energy per part, and the lab reacts nothing.

**Worker energy** (`CreepAgent:acquireWorkerEnergy`, planned by `build_plan.lua`, see [HTN planner](htn.md#builders)): upgraders try the controller's link and container first;
then all workers take storage, dropped energy, containers and scraps. When none has any, they draw from a spawn or
extension if spawn energy is full and nothing is waiting to spawn, and only then harvest a source themselves.

**Hauler energy** (`CreepAgent:hauler`, planned by `haul_plan.lua`, see [HTN planner](htn.md#haulers)): while spawns and extensions are under half full and the storage holds
10,000, the storage first, in full loads, where piles and source containers come a part-load at a time at the
sources' rate (`TestHaulerStockedStorageFirst`); else dropped energy, then tombstones; then, while spawns,
extensions or towers need energy and the storage holds 10,000, the storage; then source containers, scraps,
the storage and any container while they need energy.

**Energy claims** (`bots/shared/claims.lua`): a hauler passes over a pile, tombstone or source container whose
energy the other creeps of the room will take. A claim is a creep's own `memory.job` with its free capacity,
so there is nothing to keep up. A hauler keeps the target it set out for when a later claim covers it. Stores to fill
are not claimed: measured, that gained nothing. Workers fetching energy pass over claimed piles and containers the same way; the
storage, and an upgrader's controller link and container, they take from regardless.

**Dropped energy** (`CreepAgent:findDroppedEnergy`): the nearest pile of at least 25 by range, smaller piles
only when there is no larger one. A creep keeps the pile it chose until it is full, so a pile behind it that
refills does not turn it back on a long road.

**Defenders** never step onto an exit tile, and hold where they are for 15 ticks after the last hostile
leaves the room, so one that hops back across the exit comes back into reach. While every hostile in the room
shoots and none has a live ATTACK part, a defender is spawned ranged (`DefenseManager.kitersOnly`,
`buildRangedDefenderBody`: TOUGH, RANGED_ATTACK and MOVE in pairs, a MOVE to spare): a kiter keeps out of a
melee defender's reach and shoots it down, but trades shots with a ranged one. A ranged defender steps away
from any creep with ATTACK within 2 while it shoots (`CreepAgent:stepAwayFrom`), unless no tile is farther
(`bots/defense_test.go`).

**Parking** (`CreepAgent:park`): creeps with nothing to do wait near the spawn on a tile 3–12 away that blocks
nobody. That tile has no structure, site or road, and open ground with none of those, and no other creep, on
all eight sides. Every way past it goes round it, so a waiting creep never closes a corridor, a gate or the way
out of the spawn's ring of extensions. These creeps park:
- idle defenders;
- scouts with no room left to scout;
- haulers with nothing to fetch or deliver;
- remote creeps held at home by hostiles in their remote room.

**Defense** (`bots/shared/defense.lua`): threat level 0–3 from a part-weighted strength score (ATTACK,
RANGED_ATTACK, HEAL, WORK and CLAIM count; a creep with none of these, a scout or an empty hauler, makes no
threat, so it draws no defender and holds back no raid or growth; `bots/defense_test.go`); towers focus
one hostile (lowest hits, nearest to the anchor), then heal, then repair; safe mode, when available, as soon as
the spawn is damaged, or when a hostile is within range 4 of it and no defender is alive. The threat in
`Memory.rooms[room].threat` records the hostiles' healing a tick (12 per live HEAL part) and whether the
room is **outmatched**: that healing is at least the damage of its towers at their weakest (150 each) and
of as many defenders as it wants, of the body its energy capacity builds (`DefenseManager:fieldableDamage`).
A young colony with no extensions builds 1-ATTACK defenders, so two healers out-heal anything it can make.

**Aid** (`Colony:aidRoom`): a colony under no threat, with more energy capacity than an adjacent colony of
the same bot that is outmatched and saw its hostiles in the last 20 ticks, spawns defenders for it, ahead
of its own economy, until their damage passes the hostiles' healing or it has sent 3. An aid defender's
`memory.room` is the room it defends (`memory.aidFrom` the one that sent it), so it goes there and counts
as that room's.

**Room crossings** (`CreepAgent:moveAcrossExit`): a creep keeps the exit tile it picked while it crosses a
room, and its path there avoids every other exit tile, which would carry it out of the room. It takes the
exit tile nearest by range; when no path reaches that one, it backs off 20 ticks and then takes the one
nearest by path. A creep that starts its turn on the exit tile it chose was sent back: every tile beside its
landing was taken, so it could not step off the edge. It takes an exit tile two or more along instead
of bouncing at the same one every tick. A scout reaches a
two-hop room through a neighbour that borders it and has no recent hostiles, and drops the target when there
is none. A remote builder sent home by an idle or hostile remote room builds at home for 50 ticks first. A remote hauler
or remote harvester whose colony has no remote room, as after claiming it to expand, hauls or
harvests at home.

**Counter-raids**: the target is an adjacent room owned by another player whose intel shows hostile creeps
or a hostile structure other than the controller; a room left with only its controller is no target, since
a wave would wait there for the controller to downgrade. Nor is a room in safe mode (room intel records
when it ends), or one whose towers at their weakest (150 a tick each) out-hit what the wave's healers heal
(`assault.waveHeal`: 1–2 healers of the room's capacity; `bots/assault_test.go`). Assault creeps rally near the exit toward the
target and launch together when 3 (4 at capacity 800+) are staged with a healer, or after 220 ticks with at
least two; either way only with an assault or dismantler creep among them, as healers alone heal each other
in the target room for ever. A healer out on a wave whose assault and dismantler creeps are all gone goes
home and rejoins the rally. When the target is called off they go home, step off the exit and walk to within 4 of the spawn,
leaving the tiles by the exit free for the creeps behind them. After 100 ticks with no target they are
recycled at a spawn.

**Miners** are replaced 80 ticks before they expire. A replacement takes the source with the fewest miners,
not counting one in its last 80 ticks, so it goes to the source of the miner it replaces.

## Merchant

An economic rival (`bots/merchant/main.lua`): the starter's defense, economy, remotes, expansion, industry
and deposits modules with no assault, plus `market` (`bots/shared/mod/market.lua`), run as a mix
(`bots/shared/mix.lua`). The market module runs before industry and sets three facts the others read:

- **Orders** (`bots/shared/market.lua`). Every 50 ticks a room with a terminal keeps one sell order for
  each resource it offers: its mineral beyond 3,000 and the factory's products beyond what it keeps, up
  to 2,000 and at least 100. The order asks a step under the cheapest sell order that is not its own:
  1%, at least 0.001. It must ask more than the best buy order, or the order is cancelled and a deal
  sells the stock. With no other seller there is no order. An order is repriced when the asks move,
  and replaced when it sells out. Its 5% fee may spend credits down to 1,000, below the 2,000 deals
  keep. The stock the orders offer (`c.facts.reserve`) is held back from deals unless the last run found no
  price worth asking or no fee it could pay. NPCs never fill a player's order, so the buyers are other
  players: the starter buys the base minerals it is short of from the cheapest seller.
- **Mineral rooms** (`claimMinerals`). Expansion takes a room whose mineral the bot owns in no room yet
  before any other, and one source is then enough. Room intel records each room's `mineral`.
- **Contested deposits** (`contestDeposits`). A deposit's room is skipped only for armed hostiles seen
  there in the last 300 ticks (room intel's `armed`), so the merchant works a deposit beside a rival's
  harvesters, where the starter leaves it.

On the industry preset (seeds 1–12, 15,000 ticks, `-rival-bot merchant`) the starter bought 475–3,000 units
from the merchant's orders, and on 10 seeds both worked the same deposit. Both bots ran with no errors.

## Raider

An aggressive bot: synchronized raid waves against the best-scoring hostile room its scouts have found, fed
by the starter's economy. It is a composition of four modules from the shared library
([strategy.md](strategy.md)): the starter's `defense` and `economy`, with `raid` and `scouting`, on the
scoring arbiter and the starter's room context, planner and bucket thresholds. Its economy and defence are
the starter's, described above.

**Roles**: the starter's economy and defence roles; `scout`, `brawler`, `skirmisher`, `medic`
(`bots/shared/combat.lua`).

**Finding a target.** A scout (`{MOVE}`) visits the least recently seen adjacent room, spends 12 ticks
there and comes back. A room with no reachable exit toward it is skipped as if just seen
(`Memory.scoutBlocked`). Every visible room that is not the raider's is scored into `Memory.scoutedRooms`:
100 per hostile spawn, 20 per hostile creep, 10 per hostile structure, 50 for a hostile controller, with
the tick its safe mode ends (`safeModeUntil`). The highest-scoring room not in safe mode becomes
`Memory.raidTarget`: no attack lands in a room in another player's safe mode. A new scout is spawned when there is none and the target is
missing or its intel is older than 250 ticks.

**Choosing a squad** (`bots/shared/raid.lua`). The room raids while there is a target, no threat at home
(`facts.threatLevel`, from the defence module) and an income of at least one source's worth (`facts.income`,
10 a tick, from the economy module); it sets `facts.raiding` then, which holds the economy's surplus
upgraders to 4, as the starter's assault does. `Raid.choose` takes the first squad that two refills of the
capacity can pay for, each member fitting one refill:

| Squad | Members (body budget) | Needs spendable capacity |
|---|---|---|
| Full | brawler 280, skirmisher 260, medic 300 | 420 |
| Small | brawler 260, skirmisher 250 | 260 |

The choice is kept in `Memory.rooms[r].raidOperation` until the target or the spendable capacity changes.
Each member's body is built from the smaller of its budget and the energy available.

**Spawn order** (the scoring arbiter): the economy's and defence's needs and wants as in the starter, with
the wave's members wanted at 5 each and the scout at 1. Each colony fills its own wave: squad members are
counted by `memory.homeRoom`, wherever they are, since a wave gathers and launches from the colony that
spawned it; other creeps count for the room they are in. New creeps are named `R_<role>_<tick>`.

**The attack** (`CombatAgent:handleRaidTransit`). New raiders hold at a rally point four tiles in from the
exit toward the target. The wave launches when every member of the chosen squad is staged; all staged
creeps switch to `state = "raid"` together and cross, stepping off exit tiles in intermediate rooms. A
creep leaving a room takes the exit tile nearest by path, chosen once per room and direction
(`memory.exitTile`). Home
defence takes precedence while hostiles are in the home room. In the target room all raiders share one
focus target per tick (`selectRaidTarget`, cached in `Memory.raidFocus*`): hostile creeps first (healers,
then armed creeps, then the most damaged and nearest), then towers, spawns, other structures, and finally
hostile construction sites, which brawlers stomp. Below 25% hits a raider retreats toward a medic or home, and a raider
that goes home rejoins the rally for the next wave;
skirmishers keep firing and kite melee creeps at range 3. Medics heal the most wounded ally and otherwise
follow the nearest fighter at range 2.

`sim-bench -legacy-raid` sets `Memory.legacyRaid`, which restores the raider's original policy: squad size by
capacity, launch at 3–5 staged (with a medic from capacity 550), or after 220 ticks with two.
`-known-raid-target` seeds `Memory.raidTarget` with the starter's room. `sim-bench` prints wave launches and
harvester shortfalls for the raider.

## Logging decisions

`Hive.notice(memory, key, value, message)` prints a message only when the value under `key` in
`Memory.notices` changes, so a standing decision is logged once. A message starting `WARN:` or `ERROR:` is
logged at that level. `Hive.noticeThreat` reports an attack when it starts and "attack over" after 100 quiet
ticks. The starter logs bucket state, remote rooms, expansion and counter-raid target; the raider its raid
target. Covered by `bots/cpu_policy_test.go` `TestHiveNoticesReportChangesOnce`.

## Type definitions (`bots/types`)

A LuaLS addon: `config.json` activates it in any file that does `require('screeps')`, and `library/` holds
`---@meta` stubs for the `screeps` module (`screeps.lua`, `room.lua`, `creep.lua`, `structures.lua`,
`pathfinder.lua`), the HTN planner (`htn.lua`) and the scenario module (`sim.lua`). The repository's
`.luarc.json` adds the library and the `starter` and `raider` directories to the LuaLS search path.

`make lint-lua` runs LuaLS over all the bots' Lua, scenarios included, and luacheck (`.luacheckrc`) for unused,
shadowed and undefined variables. It fails on any warning; CI runs it on every push. A module with functions of its own declares a class (`---@class EconomyModule: StrategyModule`),
and one that calls the colony's own methods types its context `Colony`. `Game.getObjectById` returns a
`RoomObject|nil`, so its result is cast to what the id was stored for (`--[[@as Structure|nil]]`).

The stubs are written by hand; `TestBotTypesMatchTheAPI` (`internal/lua/bot_types_test.go`) holds their names to
the running API. It walks the modules and one of every object with every optional field set, and fails on a
name with no stub and on a stub with no name. It does not check parameters, value types or the keys of option
tables such as `FindPathOpts`. A class the API returns only from a new kind of call needs a sample in the test.

## Scenario tests (`bots/scenarios`)

Scenario files are Lua tests that run real bot code against the real engine (`internal/lua/scenario.go`).
A file defines global `test_*` functions (Lunity style) and an optional `before()`. Each test gets a fresh
empty world and builds it with the `sim` module, a global also reachable as `require('sim')`, which bots never
see:

| Function | Does |
|---|---|
| `sim.world{room, seed}` | Generate the sector holding `room` as a New World does (seed 42 by default), its highways included. It comes before any other room. |
| `sim.develop{rcl, gcl, energy, mineral, hub}` | Build every attached bot's first room out with the bots' own planners, as the Industry preset does: controller to `rcl` (7), GCL `gcl` (5), every site finished, then the storage stocked with `energy` (200,000) and the room's mineral (20,000). From RCL 4 each colony also gets its hub creep (16 CARRY, 8 MOVE) beside the storage, unless `hub = false`. The bots keep the Memory they made. |
| `sim.stock(room, {res = amount})` | Add resources to the room owner's storage (its terminal when it has none). |
| `sim.mineral{room, amount}` | Set the room's mineral to hold `amount`; 0 is mined out. |
| `sim.raid{room, x, y, kinds, boosted}` | Invaders of `kinds` (`smallMelee`, `bigHealer`, ...) entering on the edge nearest (x, y), boosted if asked; returns how many. |
| `sim.room(name, opts)` | Add a room: terrain rows (`#` wall, `~` swamp), controller position or `false`, sources, and minerals as `{x, y, amount=, type=}` (hydrogen by default; amount 0 is depleted). Non-wall edge tiles are exits. |
| `sim.bot(user, code, room, opts)` | Attach `"starter"`, `"raider"` or `"merchant"` for `user`, claim the room's controller and place `Spawn1`. `opts.level` sets the controller level (1–8); `opts.spawn = {x, y}` moves the spawn to a room's real spawn tile. |
| `sim.claim(user, room, opts)` | Give `user`'s bot (attached with `sim.bot`) a further room: claim its controller and place a spawn; `opts` as `sim.bot`'s. |
| `sim.creep{user, room, x, y, body, name, memory, ttl, energy}` | Place a creep, carrying `energy` if given; an unknown user is created as a passive owner. |
| `sim.site{user, room, x, y, type}` | Place a construction site; returns its id. |
| `sim.structure{user, room, x, y, type, energy?, store?}` | Place a finished structure, skipping the construction rules, optionally holding `energy` or the resources in `store` (`{K = 2000, ...}`); returns its id. |
| `sim.resource{room, x, y, amount}` | Drop `amount` energy on a tile (a container there takes what fits); returns the pile's id. |
| `sim.order{type, resource, price, amount, room}` | Place an NPC order (`type` `buy` or `sell`) at a fixed price in credits in a room; returns its id. |
| `sim.credits(user, add)` | Give a bot's user `add` credits (none when `nil`); returns what it holds. |
| `sim.power(user, add)` | Add `add` to the power a bot's user has processed (none when `nil`), which sets its GPL; returns the total. |
| `sim.deposit{room, x, y, harvested}` | Place the highway room's deposit type on a tile (with no `x` and `y`, the open tile nearest the middle), already harvested `harvested` times over (its `lastCooldown` follows); returns its id, x and y. A room that is not a highway is an error. |
| `sim.powerBank{room, x, y, power, hits}` | Place a power bank on a tile (an open tile nearest the room's centre if `x` and `y` are not given), holding `power` (1,000 if not given) with `hits` (`POWER_BANK.HITS` if not given); returns its id, x and y. |
| `sim.tick(n)` | Run `n` ticks (default 1): every bot's turn, then the engine. |
| `sim.get(name)` | Room, position, fatigue, hits and owner of a creep or a power creep in the world, `boosts` (boosted parts by compound) and `store` (what it carries), or `nil`. |
| `sim.must(name)` | The same for a creep the test needs: it fails the test, naming the creep, when there is none. |
| `sim.structures(room)` | A room's structures and construction sites, sorted by position, as `{type, x, y, site, store, level}`; a site's type is the structure it will be, `store` what the structure holds, `level` a factory's level once it has one. |
| `sim.memory(user, patch)` | Copy of a bot's Memory, after merging `patch`'s top-level keys. |
| `sim.time()` | `Game.time` as the bots see it. |

A bot runtime error or any Lua error fails the test; a test is capped at 20,000 ticks. Two runners:

- `go test ./internal/lua -run TestScenarios` runs every `bots/scenarios/*.lua` test as a parallel subtest.
- `cmd/scenario` prints Lunar's Lunity events as JSON lines, so it can stand in as the interpreter of a Lunar
  "Lua Test" run configuration: `bin/scenario [-run test_a,test_b] file.lua|dir ...`.

### Scenes

A scenario file can also define global `scene_*` functions: worlds built with the same `sim` module that
check nothing, for the viewer to open (`internal/lua/scene.go`; the New World dialog's Scenes tab and
`-scene`, [ui.md](ui.md)). The `--` comment lines straight above one describe it:

```lua
-- Scene: Running factory
-- Topic: Industry
-- Icon: factory
-- Camera: W9N7 factory
-- RCL 7 colony making wire from stocked silicon and utrium.
-- The starter's own base at RCL 7, built out by its planner, ...
function scene_running_factory()
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 7 }
    sim.stock("W9N7", { silicon = 2000, U = 2000 })
end
```

`Scene` is the title (the function's name by default), `Topic` the group it lists under (`Other` by
default), `Icon` the viewer glyph its row shows (`factory`, `resources`, `flask`, `market`, `colonies`,
`towerdps`, `target`, `bolt`, `route`; the topic's by default), and `Camera` where the camera opens: a
room and a tile, a room and a structure type (the first of that type), or a room alone for its centre;
none is the first bot's room. The other lines are the description; its first line is the blurb. A scene
builds a real generated world with `sim.world` and lets the bots' planners build it out with
`sim.develop`, so it looks as a played colony does; it can also call the file's own helpers. `before()`
runs first, and a scene may run `sim.tick` to warm the world up. `cmd/scenario` and `TestScenarios` run only `test_*`;
`TestEmbeddedScenesBuild` (`internal/ui`) builds every scene. `bots.ScenariosFS` embeds the files.

| Scene | File | Opens on |
|---|---|---|
| Power bank and operator | `power.lua` | An RCL 8 colony at GPL 2 with 3,000 power stocked; its power spawn processes it and it spawns an operator that generates ops. A 3,000-power bank with a scout beside it waits in the highway room to the west. |
| Running factory | `factory.lua` | An RCL 7 colony with stocked silicon and utrium; it makes wire within 150 ticks. |
| Levelled factory | `factory.lua` | An RCL 8 colony at GPL 3 with stocked ops, silicon, utrium and oxygen; its operator operates the factory at level 1 and it makes oxidant, utrium bars and wire toward switches, which it sells. |
| Deposit in reach | `deposits.lua` | An RCL 6 colony with its mineral mined out and a scout beside a fresh deposit next door; its deposit harvester sets out about 600 ticks in. |
| Labs reacting | `labs.lua` | An RCL 6 colony with three labs and stocked potassium and hydrogen; KH from the first ticks. |
| Fresh colony | `economy.lua` | A starter at RCL 1 with a spawn in a generated room. |
| Raid incoming | `raids.lua` | An RCL 4 colony's one tower against a boosted five-creep invader squad; about 60 ticks. |
| Market rivalry | `merchant.lua` | The merchant and the starter at RCL 6, each with a terminal; the merchant lists its mineral, both buy minerals. |

`bots/scenarios/exits.lua` holds nine tests: raider re-adoption of unknown roles left on an exit, raider
economy creeps outside an owned room going home, three starter scout targeting and routing cases, a
starter scout keeping off exit tiles on its way to another exit, a starter defender hitting a creep
that bounces on an exit, a starter creep crossing at another exit tile when its landing is blocked, and a
starter builder outside its room going home.

Go tests in `bots/` cover the rest: `embed_test.go` (both bots compile and run cleanly for 200 ticks, raider
scouting and combat), `orders_test.go`, `cpu_policy_test.go`, `deposits_test.go` (keeper rooms, the route
round them, deposit bodies and yield), `arbiter_test.go` (both arbiters' decisions on the same
situations), `powerbanks_test.go` (bank party bodies, the plan, the last blow
held, and watching the highways by observer or scout), `power_test.go` (the power spawn's hub jobs,
processing, free GPL levels, the operator and its operating the factory) and `factory_test.go` (the factory's product, its hub jobs, and
trade holding the mineral back and selling products; the chain planner, the target, its next step and the
pieces trade keeps). `bots/scenarios/power.lua` makes a switch from raw silicon, utrium and oxygen, and keeps
wire in the terminal from a buyer until the switch takes it. `bots/scenarios/factory.lua` places the factory at
RCL 7, makes and sells wire from silicon and utrium, compresses oxygen when oxidant pays and sells it raw
when that pays more. `market_test.go` covers the merchant's prices, orders, held stock and
mineral-first claims, and trade leaving held stock alone; `bots/scenarios/merchant.lua` has the merchant
selling zynthium to the starter under the NPCs' ask, and the merchant working a deposit beside an unarmed
rival worker that keeps the starter away.

## Behaviour checks

Scenario tests pin down cases someone has already thought of. To find the ones nobody has,
`internal/behave` watches whole matches for creeps that look broken from outside. Both watchers read every
creep after each tick; when an episode opens, sim-bench notes the creep's Memory (role, job, target room,
exit tile).

- **Oscillation** (`Watcher`): over the last 20 ticks a creep moved at least 10 times, stood on at most 3
  tiles, and had no action applied (being healed or handed energy does not count as acting). An episode
  runs from the first such window to the last.
- **Idle workers** (`IdleWatcher`): a creep with WORK or CARRY parts and no ATTACK, RANGED_ATTACK, HEAL or
  CLAIM part goes 300 ticks without working: no harvest, build, repair, upgrade, dismantle, transfer,
  withdraw or pickup, and nothing handed to it. The episode runs until it works again or dies. It is
  *travelling* if it moved on at least one tick in ten and four moves in five reached a tile new to the
  episode, *wandering* if it moved that often over tiles it had stood on, otherwise *waiting*.

```
go run ./cmd/sim-bench -seed 7 -ticks 10000 -report 0 -oscillation 20 -idle 20
go run ./cmd/sim-bench -state copy-of-world_state.json -ticks 5000 -report 0 -oscillation 20 -idle 20
```

Each report counts episodes and creep-ticks by player, then lists the longest with Memory. Pass a copy of
a save to `-state`: the run does not write it, but a copy keeps the original out of reach.

Oscillation episodes of a few dozen ticks happen in fights (a melee creep chasing a kiting one). A worker
may wait with nothing to do: the starter's carrier at controller level 2 waits up to about 1000 ticks
between piles to move, and spawning it anyway delivers more energy over a match than spawning it only when
energy lies on the floor. A worker stuck for most of its 1500-tick life, or wandering, is a bug.

### Snapshot lines

Late-game states take too long to replay from tick 0 in a test (a match runs at 300–900 ticks per second,
slower as colonies grow), so they are grown once and saved. A *line* is a directory of saves of one match,
`tick-<game time>.json`, with a `manifest.json` holding the seed and, per save, a fingerprint of the bot
Lua that played up to it and the commit sim-bench was built from. `-grow` extends a line a chunk at a time:

```
go run ./cmd/sim-bench -grow lines/seed1 -seed 1 -ticks 25000 -report 0      # starts the line
go run ./cmd/sim-bench -grow lines/seed1 -ticks 25000 -report 0              # each run adds 25,000
go run ./cmd/sim-bench -grow lines/seed1 -regrow -ticks 25000 -report 0      # starts again from the seed
```

A save made by older bots is still a valid world to test today's bots from, but no longer one today's bots
would reach. `-grow` warns when it extends a line whose newest save other bots made; `-regrow` deletes the
line's saves and starts it again, for after a fix that changes how matches go. A resumed match has the
bots its save lists, on their saved scripts.

### The behaviour test

`TestSoakBotBehaviour` (`cmd/sim-bench/behaviour_test.go`, a soak test: `make soak`, by hand on a leased VM after a change lands, and nightly under the race detector) plays the starter against the
raider for 3000 ticks from a new world on seeds 1–5 and for 1500 ticks from every save in
`cmd/sim-bench/testdata/lines` (the 50,000- and 100,000-tick saves of the lines for seeds 1–5), and fails on an oscillation over 60 ticks, an idle episode over 1200 ticks (600 if wandering; a travelling creep has the 1200), or over 4000
idle creep-ticks in a match. It also fails on a turn that ends in a Lua error or is cut short for CPU,
and on a player whose energy harvested or spent per 1,000 ticks falls under 80% of
`cmd/sim-bench/testdata/behaviour-baseline.json`. A bot change that lowers output on purpose rewrites
the baseline with `go test ./cmd/sim-bench -run TestSoakBotBehaviour -update-behaviour`. The
cases run in parallel.

## Open

- Only road routing is sliced; the rest of a room layout is computed in a single planning slot.
- Two order formats coexist: the starter builder's `builderOrder` and the shared `Hive` job.
- The legacy fixed wave remains in `bots/shared/mod/raid.lua` and `combat.lua` behind `Memory.legacyRaid`,
  for comparison only.
- Scenario coverage is limited to exit handling and scout targeting (`bots/scenarios/exits.lua`), miner
  replacement (`economy.lua`), recycling of assault creeps without a target (`exits.lua`), remote haulers and harvesters without a remote room (`economy.lua`), builders
  reaching sites the long way round through swamp (`builders.lua`), idle defenders and haulers parking out of the way (`parking.lua`), upgraders refused the controller link drawing from storage (`upgraders.lua`), builders going round a creep in the way and giving up a site behind a blocked way out (`builders.lua`), haulers keeping to the pile they set out for and not sharing one load (`haulers.lua`), remote creeps passing head-on in a one-tile corridor (`exits.lua`), a raider colony filling its own wave (`raids.lua`), deposit scouting, working and giving up (`deposits.lua`), cracking a power bank, holding the last blow for the haulers, leaving one not worth its party and finding one by observer (`powerbanks.lua`), factory placement, production, compression and sales (`factory.lua`), power spawn and observer placement, power processing and holding it short of energy, and the operator waiting for its level, generating ops and operating the factory (`power.lua`), exit gate placement and plan connectivity in three late-game rooms, and upgrade range kept clear round a controller in a dead-end pocket
  (`planner.lua`).
- The committed lines reach 100,000 ticks. By then the starter has destroyed the raider (about 25,000 ticks
  in), so the latest saves test the starter alone. Longer lines (millions of ticks) need growing in the
  background: a match runs at 300–900 ticks per second, most of it in Lua.
- Over 25,000 ticks the starter still idles 1,000–8,000 creep-ticks per line, mostly remote creeps
  wandering between jobs; none of it stays over the behaviour test's limits.
