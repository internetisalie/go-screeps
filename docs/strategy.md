# Strategy composition

Plan: building a bot out of strategy modules, one per concern (economy, defence, expansion, industry,
offence), with an arbiter that shares out each room's spawn and energy between them, so that a player can run
any mix and `sim-bench` can compare mixes. For anyone changing the embedded bots or writing a module.

**Status (2026-12-11):** step 1 is done: the composer and arbiter (`bots/shared/compose.lua`) run the
starter as six modules (`bots/starter/mod/`). The raider is still a whole program ([bots.md](bots.md)).

## Where the bots stand

- **The starter is a composition.** `bots/starter/main.lua` lists six modules: `defense`, `economy`,
  `remotes`, `expansion`, `industry` and `assault`. `bots/starter/colony.lua` is the room context they share
  (body builders, links, the choice of remote, expansion and attack rooms), and each role's creeps run through
  `CreepAgent.runner(role)` (`bots/starter/roles.lua`).
- **The raider is one program.** `bots/raider/colony.lua` `RaiderColony:manageSpawning` walks its nine roles
  in a fixed chain, with `bots/raider/raid.lua` holding back energy for the economy (`Raid.reserve`) before
  it sizes a wave; its `main.lua` sends four roles to `EconomyAgent.run` and the rest to `CombatAgent.run`.
  Both bots have a `defender`, meaning different creeps.
- **Sharing** is by file: `require('hive')` and `require('compose')` fall back to `bots/shared/` when a bot
  has its own copy of neither (`internal/lua/loader.go` `readBotFile`).

## Modules

A module is a Lua table that owns one concern: its roles, their bodies and handlers, its room work and
what it wants spawned. All hooks are optional; `c` is the room's context.

```lua
---@class StrategyModule
---@field name string
---@field roles? table<string, StrategyRole>          -- the roles it owns
---@field adopt? fun(parts, creep): string|nil        -- a role for a creep without one, by its body
---@field sense? fun(c)                               -- reads the room, sets c.facts; towers, links
---@field wants? fun(c, energyCap): table<string, integer> -- how many of its roles it wants alive
---@field urgent? fun(c, energyAvail, energyCap): SpawnRequest[] -- spawns ahead of the roster
---@field decorate? fun(c, role, body, memory)        -- adds to any new creep's memory (boosts)
---@field run? fun(c)                                 -- labs, trade: room work after spawning
---@field report? fun(c)                              -- the decision log

---@class StrategyRole
---@field priority integer           -- lower spawns first
---@field body fun(budget, c): BodyPartType[]|nil
---@field run fun(creep)
---@field minCost? integer           -- shown while saving when no body fits yet
---@field prespawn? integer          -- a creep this close to death no longer counts
---@field deferrable? boolean        -- skips its turn when the bucket is critical
---@field spawnMemory? fun(c): table -- added to a new creep's memory (targetRoom)

---@class SpawnRequest
---@field role string
---@field priority integer
---@field budget? integer|"available" -- default the room's capacity
---@field memory? table               -- in place of the role's spawnMemory (aidFrom)
```

**One owner per role.** `Compose.bot` refuses two modules that claim the same role name, so `defender`
means one thing in a bot. A module that needs another's creeps asks through facts, never by spawning that
role itself.

**Facts.** The context carries the room, `rcl`, `memory`, `counts` by role and a `facts` table that `sense`
writes and the rest read. The starter's modules share `facts.threatLevel` (defence), which holds back
remotes, expansion, minerals and the assault; the remote, expansion and attack rooms are in room memory.

## The arbiter

Per owned room, each tick, `compose.lua`:

1. counts the room's creeps by role (all rooms in one pass), leaving out those within their role's
   `prespawn`;
2. runs every module's `sense`, in the composition's order;
3. refreshes the roster from every module's `wants`, when the composition's `roster` says it is due (the
   starter: every 10 ticks, at once when level, capacity or threat changes);
4. picks the room's next spawn: the most urgent request, unless a role of higher priority is short of its
   roster; else the first role by priority short of its roster. Its body is built from the request's
   budget; the room saves for it when it cannot afford it, and nothing below it spawns. Every module's
   `decorate` adds to the new creep's memory;
5. runs every module's `run`, then every module's `report`.

Then every creep runs its role's `run`, and planning and the bucket policy follow (below). The starter's
priorities, in bands:

| Band | Priorities | Starter roles |
|---|---|---|
| Survival | 0–99 | bootstrap harvester (0) and hauler (1), defenders under threat (20), aid (30) |
| Economy | 100–199 | miner, harvester, hauler, upgrader, builder (100–104) |
| Industry | 200–299 | hub (200), mineral harvester (201) |
| Growth | 300–399 | standing defender (300), scout, remotes, reserver (301–305), claimer, pioneer (310–311) |
| Offence | 400–499 | healer, dismantler, assault (400–402) |

The starter's composition spawns the same creeps, tick for tick, as its `Colony:manageSpawning` chain
did: checked over 3000 ticks from new worlds on seeds 1–3 and 800 ticks from each committed line, with the
world state hashed every 100 ticks, with and without the CPU limit.

**Energy beyond spawning.** Trade, labs and boosts spend stored energy. Each such module is to honour a
room floor, `facts.energyFloor`, set by the economy module, in place of the floors `bots/starter/trade.lua`
keeps for itself (`Trade.ENERGY_FLOOR`, `Trade.STORAGE_FLOOR`); the arbiter does not budget stored energy.

**CPU.** Below the composition's `bucketCritical`, roles marked `deferrable` skip their turn; at or above
`bucketSave`, the composition's `plan` runs through `Hive.maintain` and then its `background` work. Each
change of state is logged once.

## Compositions

A composition is a bot whose `main.lua` returns `Compose.bot` of its modules and settings: the default role,
how to build a room's context, the primary spawn, the roster interval, planning and the bucket
thresholds (`bots/starter/main.lua`).

The starter's modules are in `bots/starter/mod/` and use the starter's own files. To mix them with other
bots' modules (step 3), the modules and the files they use move to `bots/modules/`, found as `hive` is.

| Composition | Modules |
|---|---|
| `starter` | defense, economy, remotes, expansion, industry (hub, minerals, labs, boosts, trade), assault |
| `raider` (step 2) | raider-economy, raider-defense, scout-intel, raid |

A composition may move a module's band, which is how an aggressive mix would differ from a peaceful one
with the same modules; nothing does yet.

## Comparing compositions

`sim-bench` gains `-home-bot` and `-rival-bot`, each a composition name or a list of modules
(`economy,defense,raid`), in place of the fixed starter and raider. `-outcomes` already reports what a
comparison needs per player: colony output, energy, minerals, compounds, deals, CPU. A small driver runs a
round robin of named compositions over a few seeds and prints one table.

The viewer's New World dialog picks a composition per player; the bot card names it. Both need mockups
before they are built.

## Steps

Each step keeps the committed snapshot lines and the behaviour test (`bots.md`, Behaviour checks) passing.

1. **Composer and arbiter**, with the starter re-expressed as modules. Done.
2. **Raider as modules**, the same way.
3. **Mixed compositions and the `sim-bench` flags**, with a round-robin report; the modules move to
   `bots/modules/`, and a composition can move a module's band.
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
