# NPC scripts

How to run the invaders or the source keepers from a Lua script instead of the engine's built-in AI,
and the `npc` API such a script gets. It is for anyone writing or changing an NPC AI. How NPCs fit into
the tick is in [engine.md](engine.md#npcs).

**Status (2026-12-03):** Invaders (user `2`) and source keepers (user `3`) can each be driven by a script,
in `sim-bench` and in the viewer. One script is bundled: `bots/npc/keeper/main.lua`, a port of the keeper
AI that plays exactly as the Go one does (`TestNPCScriptKeeperMatchesGo`). Strongholds cannot be
scripted.

## Running a script

The engine drives each NPC user through an `engine.NPCController`. The built-in controllers are Go ports
of the reference pretick AIs (`internal/engine/invaders.go`, `internal/engine/keepers.go`);
`lua.NPCScript` (`internal/lua/npc_script.go`) replaces one of them with a script.

```bash
go run ./cmd/sim-bench -npc-keeper lua            # the bundled keeper script
go run ./cmd/sim-bench -npc-keeper path/to/dir    # any directory holding main.lua
go run ./cmd/sim-bench -npc-invader path/to/dir
./go-screeps -local -npc-keeper lua               # the viewer (make build) takes the same flags
```

`lua` names the bundled script and exists only for keepers (`bots.NPCScriptFS`). When a script fails to
load, the viewer keeps the built-in AI and says so in its log; `sim-bench` stops. Neither choice is
saved: pass the flag again after reloading a save.

In the viewer, a script appears in the Bots rail after the player bots, under the NPC's name (Source
Keeper, Invader). The Profiler charts its CPU per tick, summed over the rooms it ran in; an NPC has no
bucket. The Logs page shows its `print` lines and its errors with their Lua stacks. It has no console.

## The script

`main.lua` returns a function, or a table with a `tick` function. The engine calls it once a tick for
each room holding the user's active creeps, in room name order, at the start of the tick and before any
intent is applied, with the `npc` table below (`World.runNPCsLocked`). Creeps that are still spawning,
and creeps belonging to a stronghold, do not count: the stronghold AI drives those.

It runs in the bots' sandbox (no `io`, `os` or `debug`; `require` loads sibling `.lua` files) under its
own limit: 50 CPU of the bots' metered CPU per call, with a wall-clock backstop. `main.lua` itself loads
under a 2 s limit. A call that raises or runs out of CPU keeps the intents it queued before it stopped.
Its error goes to the script's log with its Lua stack, becomes its `LastError`, and goes to the terminal
when it differs from the one before; the next call runs as usual. The log keeps the last 500 entries.

Only creep memory is saved with the world. Lua globals last as long as the process.

## The `npc` table

| Field or function | What it is |
|---|---|
| `npc.room`, `npc.time`, `npc.user` | The room's name, `Game.time`, and the NPC user id. |
| `npc.objects()` | Every object in the room, sorted by id. |
| `npc.creeps()` | The user's creeps that are not spawning and not a stronghold's. |
| `npc.object(id)` | One object, or nil. |
| `npc.terrain(x, y)` | The terrain mask: 0 plain, 1 wall, 2 swamp. |
| `npc.getMemory(creep, key)` / `npc.setMemory(creep, key, value)` | Creep memory, string values; nil forgets. `sourceId` is the keepers' `memory_sourceId`; `setMemory(creep, "move", nil)` drops `moveTo`'s cached path. |
| `npc.hasActiveBodyparts(creep, part)` | fake-runtime `hasActiveBodyparts`. |
| `npc.findPath(x, y \| from, goals, opts)` | fake-runtime `findPath`: a list of `{x, y}` steps. Goals are `{x, y, range}`. |
| `npc.findClosestByPath(x, y \| from, objects, opts)` | fake-runtime `findClosestByPath`: an object, or nil. |
| `npc.flee(creep, hostiles, range)` | fake-runtime `flee`: a direction, or 0. |
| `npc.moveTo(creep, x, y \| target, opts)` | fake-runtime `moveTo`: the direction of the next step, or 0. It queues nothing; pass the direction to `npc.move`. |
| `npc.move(creep, direction)` | A move intent. |
| `npc.attack`, `rangedAttack`, `heal`, `rangedHeal`, `dismantle`, `harvest` `(creep, target)` | Intents. |
| `npc.rangedMassAttack(creep)`, `npc.suicide(creep)` | Intents. |

Intents go through the same validation as a player's and return the codes the player API does. A creep
or target may be an object or its id.

An object is a table with `id`, `type`, `x`, `y`, `hits`, `hitsMax`, `my`, `spawning`, and where they
apply `user`, `name`, `structureType`, `level` (controllers), `ticksToLive` and `body` (a list of
`{type, hits}`). The same table is returned for an object throughout a call; it is a snapshot of the
room as the call began.

Path options: `ignoreRoads`, `ignoreCreeps`, `ignoreDestructibleStructures`, `flee`, `maxOps`, and
`costCallback(roomName, costMatrix)`, where `costMatrix:get(x, y)` and `costMatrix:set(x, y, cost)`
change the room's matrix as the reference's callback does (0 is the terrain's cost, 255 blocks).
`moveTo` adds `range` and `reusePath` (default 5).

CPU: listing objects costs 200 units per object, each path helper 5,000 units, and `findPath` a further
20 units per node expanded (70,000 units are one CPU).

## Open

- No invader script is bundled; `-npc-invader` needs a directory.
- The stronghold AI (invader cores and their creeps) has no script seam (`internal/engine/stronghold_ai.go`).
- The script choice is not saved with the world.
- The doc comment on `NPCScript` still says scripts run in rooms holding the NPC's cores; that stopped
  in `e0ba5c8`.

## History

- 2026-11-30 `584b161`: the `NPCController` seam; `73c763d`, `c0b1254`: invaders and keepers in Go.
- 2026-11-30 `daf5c51`: Lua NPC scripts and the bundled keeper port; `3cfc888`, `5f7ca7e`: the viewer runs
  them and shows them in its workbench.
- 2026-12-01 `e0ba5c8`: stronghold creeps leave the invader controller; scripts no longer run for rooms
  that hold only a core.
