# Strategy composition

Plan: building a bot out of strategy modules, one per concern (economy, defence, expansion, industry,
offence), with an arbiter that shares out each room's spawn and energy between them, so that a player can run
any mix and `sim-bench` can compare mixes. For anyone changing the embedded bots or writing a module.

**Status (2026-12-11):** a design; nothing is built. The two embedded bots are whole programs
([bots.md](bots.md)): each concern is wired into its own `colony.lua`.

## Where the bots stand

- **Spawning is one ordered list per bot.** `bots/starter/colony.lua` `Colony:computeTargetRoster` sets a
  count for each of 18 roles, and `Colony:manageSpawning` walks a fixed `if … elseif` chain: bootstrap
  harvester and hauler, defenders under threat, aid to a neighbour, miners, harvesters, haulers, upgraders,
  builders, hub, mineral harvester, standing defenders, scout, remotes, reserver, claimer, pioneers, then the
  assault squad. It saves for the first role short of its count and spawns nothing below it.
  `bots/raider/colony.lua` `RaiderColony:manageSpawning` does the same for its nine roles, with
  `bots/raider/raid.lua` holding back energy for the economy (`Raid.reserve`) before it sizes a wave.
- **Concerns read each other through the colony.** The roster reads `self.defense.threatLevel` to hold back
  remotes, expansion and the assault; `Labs.pickBoost` adds a boost to whatever is spawned; the raider's
  wave waits for `ecoHealthy`.
- **A creep runs by its role.** The starter's `CreepAgent:execute` (`bots/starter/roles.lua`) looks up
  `ROLE_HANDLERS[role]`; the raider's `main.lua` sends four roles to `EconomyAgent.run` and the rest to
  `CombatAgent.run`. The same name can mean different things: both bots have a `defender`.
- **Room work outside spawning** is a fixed sequence in `Colony:run`: threat, safe mode, towers, links,
  spawning, labs, trade, decision log.
- **Sharing** is by file: `require('hive')` falls back to `bots/shared/hive.lua` when a bot has none
  (`internal/lua/loader.go` `readBotFile`). Nothing else is shared.

## Modules

A module is a Lua table that owns one concern: its roles, their bodies and handlers, its room work and
what it wants spawned.

```lua
---@class StrategyModule
---@field name string                          -- "economy", "defense", "raid"
---@field roles table<string, RoleSpec>        -- the roles it owns
---@field sense? fun(room: RoomContext)        -- reads the room, writes facts others may read
---@field wants fun(room: RoomContext): SpawnRequest[]
---@field run? fun(room: RoomContext)          -- towers, links, labs, trade: room work
---@field plan? fun(room: RoomContext): boolean -- background planning slice, done when true

---@class RoleSpec
---@field body fun(budget: integer, room: RoomContext): BodyPartType[]|nil
---@field run fun(creep: Creep)
---@field deferrable? boolean                  -- skipped first when the bucket runs low

---@class SpawnRequest
---@field role string
---@field count integer      -- how many the module wants alive
---@field priority integer   -- lower spawns first
---@field budget? "available"|"capacity" -- spend what is there now (bootstrap) or save for a full body
---@field memory? table      -- added to the creep's memory (targetRoom, aidFrom)
```

**One owner per role.** A composition refuses two modules that claim the same role name, so `defender`
means one thing in a bot. A module that needs another's creeps asks through facts (below) or through `Hive`
jobs, never by spawning that role itself.

**Facts.** `RoomContext` carries the room, its counts by role, `rcl`, `energyAvailable`,
`energyCapacity`, and a `facts` table that `sense` writes and the rest read: `facts.threat` (defence),
`facts.economyHealthy` (economy), `facts.remoteRoom`, `facts.expandRoom`, `facts.attackTarget`. A module
reads facts it does not write only as hints and keeps working without them: a raid module in a bot with no
economy module still runs, and spawns nothing until something says the economy is healthy.

## The arbiter

Per owned room, each tick:

1. Every module's `sense`, in the composition's order, then `wants`.
2. The requests are sorted by `priority`, then by module order. The first whose role has fewer creeps
   alive than `count` is the room's next spawn: its body is built from the role's `body` with the budget
   the request names; the room saves for it when it cannot be afforded, and nothing below it spawns.
3. Each module's `run`.

That is the starter's chain as data: its order becomes priorities in bands, so a composition of the
starter's modules spawns exactly what `Colony:manageSpawning` spawns today.

| Band | Priorities | Starter roles today |
|---|---|---|
| Survival | 0–99 | bootstrap harvester and hauler, defenders under threat, aid |
| Economy | 100–199 | miner, harvester, hauler, upgrader, builder |
| Industry | 200–299 | hub, mineral harvester |
| Growth | 300–399 | standing defenders, scout, remotes, reserver, claimer, pioneer |
| Offence | 400–499 | healer, dismantler, assault; the raider's wave |

A composition may move a module's band (`{ module = raid, band = "growth" }`), which is how an aggressive
mix differs from a peaceful one with the same modules.

**Energy beyond spawning.** Trade, labs and boosts spend stored energy. Each such module honours a room
floor, `facts.energyFloor`, set by the economy module, in place of the floors `bots/starter/trade.lua`
keeps for itself today (`Trade.ENERGY_FLOOR`, `Trade.STORAGE_FLOOR`); the arbiter does not budget stored
energy itself.

**CPU.** A role marked `deferrable` is skipped below the starter's `BUCKET_CRITICAL`, and `plan` slices
run through `Hive.maintain` above `BUCKET_SAVE`, as now. The policy moves from `bots/starter/main.lua` into
the composer, so every composition gets it.

## Compositions

A composition is a bot whose `main.lua` names its modules:

```lua
return require('compose') {
  require('mod.economy'), require('mod.defense'), require('mod.remotes'),
  require('mod.expansion'), require('mod.industry'), { module = require('mod.raid'), band = 'growth' },
}
```

`compose` (a shared module, found as `hive` is) builds the tick loop: memory cleanup, adoption of creeps
without a role (each module recognises its own bodies), the arbiter per room, creeps by their role's
`run`, background planning and the bucket policy.

Modules live in `bots/modules/` and are embedded once, with `require('mod.<name>')` falling back to them
as `require('hive')` falls back to `bots/shared/hive.lua`. The embedded bots become two compositions:

| Composition | Modules |
|---|---|
| `starter` | economy, defense, remotes, expansion, industry (labs, trade, hub, minerals), assault |
| `raider` | raider-economy, raider-defense, scout-intel, raid |

A `-bot` directory may hold a composition of its own, mixing these modules with its own files.

## Comparing compositions

`sim-bench` gains `-home-bot` and `-rival-bot`, each a composition name or a list of modules
(`economy,defense,raid`), in place of the fixed starter and raider. `-outcomes` already reports what a
comparison needs per player: colony output, energy, minerals, compounds, deals, CPU. A small driver runs a
round robin of named compositions over a few seeds and prints one table.

The viewer's New World dialog picks a composition per player; the bot card names it. Both need mockups
before they are built.

## Steps

Each step keeps the committed snapshot lines and the behaviour test (`bots.md`, Behaviour checks) passing.

1. **Composer and arbiter**, with the starter re-expressed as modules whose priorities reproduce its chain.
   Done when `sim-bench` over the committed lines gives the starter the same spawns, tick for tick, as
   today's code.
2. **Raider as modules**, the same way.
3. **Mixed compositions and the `sim-bench` flags**, with a round-robin report.
4. **Viewer**: composition per player in the New World dialog, named on the bot card.

## Open

- **Strict priority or scores.** Strict priority (above) reproduces today's bots exactly and is easy to
  read in the decision log; scores (each request weighs its urgency) handle trade-offs such as "one more
  hauler or the wave" better but make behaviour harder to predict and to keep stable. Recommended: strict
  priority with bands, and scores only if a mix shows a module starving another.
- **Shared roles.** One owner per role keeps meanings clear but means, for example, the industry module
  cannot ask for more haulers. Recommended: owners only; a module that needs another's creeps raises a
  fact (`facts.extraHaulers = 1`) that the owner may honour.
- **Stored-energy budget.** A floor per room is the smallest change that keeps trade and labs from
  starving spawning; a real budget across modules may be needed once factories (industry Phase 3) spend
  energy too.
- **The HTN planner** ([htn.md](htn.md)) stays unused here. It fits an operation layer above the modules
  (expand to a room, siege, a deposit run) once there are operations with real alternatives.
