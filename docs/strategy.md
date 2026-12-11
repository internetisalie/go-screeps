# Strategy composition

Plan: building a bot out of strategy modules, one per concern (economy, defence, expansion, industry,
offence), with an arbiter that shares out each room's spawn and energy between them, so that a player can run
any mix and `sim-bench` can compare mixes. For anyone changing the embedded bots or writing a module.

**Status (2026-12-11):** step 1 is done: the composer and a fixed-order arbiter (`bots/shared/compose.lua`)
run the starter as six modules (`bots/starter/mod/`), and step 2 is done: `sim-bench -measure` scores a bot
version, with the starter's baseline below. The scoring arbiter (needs and wants) is a design. The raider is
still a whole program ([bots.md](bots.md)).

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

## The arbiter (fixed order, built)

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

## Scoring: needs and wants (planned)

The fixed order reproduces the starter's old `if … elseif` chain, which nobody showed to be right, and it
cannot be: the best next creep depends on the room's state. It also has hazards of its own: the order is
the sum of numbers set in separate modules, so no file states it, and mixing modules interleaves them by
accident; any module's `urgent` request can hold every spawn for good; bands are a convention nothing
enforces; equal priorities fall back to role names. The scoring arbiter replaces it.

**Two tiers.** Every spawn request is a *need* or a *want*, and every need ranks above every want:

- A **need** is a creep whose absence causes a loss: the economy collapsing, a room or structures lost, the
  controller downgrading, an investment wasted (a reserved remote lapsing). Needs rank by what delay
  costs, never by what the creep costs. An expensive need is paid for, and the room saves for it.
- A **want** is discretionary growth: more upgraders, scouts, remotes, an assault wave. Wants rank by
  value per cost, in energy and spawn time, and get what needs leave.

A ratio over all requests would rank a 50-energy scout above a 1,300-energy replacement miner; the tiers
are what prevent that.

**A need names its loss.** If a module could call anything a need, everything would be one. A need
states the loss and when it starts, in energy per tick so that needs compare: "income −20/t in 80 ticks"
(a miner dying), "spawn lost in about 300 ticks at this damage rate" (hostiles the towers cannot hold), "all
income now" (no harvester and no miner). The decision log shows the reason of every need that spawns or
holds the spawn, so a bogus one is visible. The old special cases become needs: the bootstrap harvester is
the need with the largest loss, and aid to a neighbour is a need on that neighbour's behalf.

**The tier comes from the state, not the role.** The first upgrader keeps the controller from downgrading
and is a need; the third is a want. The first defender under a threat the towers cannot handle is a need;
a standing guard in peace is a want. A role can therefore appear in both tiers.

```lua
---@class SpawnRequest
---@field role string
---@field kind "need"|"want"
---@field reason string    -- for the decision log
---@field loss? number     -- need: energy per tick lost while it is unmet
---@field from? integer    -- need: ticks until the loss starts; 0 = now
---@field value? number    -- want: energy per tick it adds once working
---@field budget? integer|"available"
---@field memory? table
```

**Ranking.** Needs due now (the loss starts before a body spawned now could arrive) go first, largest
`loss` first. Then wants, by net value per unit of whichever resource binds: energy when the room is saving,
spawn time when energy is plentiful (a body takes 3 ticks a part, and a creep's value accrues only over its
life left after spawning and travel).

**Look-ahead.** A need that is not yet due is a reservation: a miner dying in 80 ticks reserves its body's
energy and spawn time from when it must start spawning. A want may not start a spawn, or spend saved
energy, that would make a reserved need late.

**Gap-filling.** While the room saves for a need, a want may still spawn, but only when it delays nothing:
the spawn would otherwise stand idle and the energy it spends is not what the need is waiting for.

**Values in one unit.** Energy per tick: income for the economy, controller progress (energy spent) for
upgraders, the energy value of what is saved for defence, the energy denied the enemy for offence. The
estimates start rough and are tuned against the measure (below).

**Every spawn.** The arbiter fills each idle spawn in the room, not only the primary one, from the same
ranked list.

**What counts as correct** is measured, not argued: over several seeds in `sim-bench`, time to each
controller level, energy income, and survival and wins against the raider. The fixed-order arbiter stays
as the baseline; the scoring arbiter replaces it in the starter when it does at least as well on all
three.

## The measure

`sim-bench -measure 1-5 -ticks 30000` plays the starter against the raider from a new world on each seed, in
parallel, and prints per bot: the match tick it first held each controller level, energy harvested per tick
over the match and over its last 1,000 ticks, rooms and spawns at the end, and the tick it lost its last
spawn (a colony without one is lost though it keeps the controller); then medians over the seeds, with
"n/m" where only some matches reached a level. `-measure-json FILE` writes the matches for comparison.

The baseline, the starter of step 1 on seeds 1–5 over 30,000 ticks (`cmd/sim-bench/testdata/measure-baseline.json`):

| Starter (median) | Value |
|---|---|
| RCL 2 / 3 / 4 | tick 555 / 12,064 / 27,810 (4 of 5 seeds reach RCL 4) |
| Energy harvested | 38.9 per tick over the match, 62.6 over the last 1,000 ticks |
| Rooms, spawns at the end | 2–3 rooms, 2–3 spawns |
| Against the raider | wins 5 of 5: the raider loses its last spawn between ticks 10,782 and 17,535 |

RCL 3 takes about 11,500 ticks after RCL 2: the slowest stretch, and the first place a better spawn order
should show.


A composition is a bot whose `main.lua` returns `Compose.bot` of its modules and settings: the default role,
how to build a room's context, the primary spawn, the roster interval, planning and the bucket
thresholds (`bots/starter/main.lua`).

The starter's modules are in `bots/starter/mod/` and use the starter's own files. To mix them with other
bots' modules (step 3), the modules and the files they use move to `bots/modules/`, found as `hive` is.

| Composition | Modules |
|---|---|
| `starter` | defense, economy, remotes, expansion, industry (hub, minerals, labs, boosts, trade), assault |
| `raider` (step 2) | raider-economy, raider-defense, scout-intel, raid |

How aggressive a mix is comes from which modules it holds and the values they put on their wants, not from
an order between them.

## Comparing compositions

`sim-bench` gains `-home-bot` and `-rival-bot`, each a composition name or a list of modules
(`economy,defense,raid`), in place of the fixed starter and raider. `-outcomes` already reports what a
comparison needs per player: colony output, energy, minerals, compounds, deals, CPU. A small driver runs a
round robin of named compositions over a few seeds and prints one table.

The viewer's New World dialog picks a composition per player; the bot card names it. Both need mockups
before they are built.

## Steps

Each step keeps the committed snapshot lines and the behaviour test (`bots.md`, Behaviour checks) passing.

1. **Composer and fixed-order arbiter**, with the starter re-expressed as modules. Done.
2. **The measure**: `sim-bench -measure`, with the starter's baseline. Done.
3. **Scoring arbiter**: the starter's modules state needs and wants; the composition chooses its arbiter;
   compared with the baseline on the measure, and kept when it does at least as well.
4. **Raider as modules**, stating needs and wants from the start.
5. **Mixed compositions and the `sim-bench` flags**, with a round-robin report; the modules move to
   `bots/modules/`.
6. **Viewer**: composition per player in the New World dialog, named on the bot card.

## Open

- **Ranking needs against each other.** Largest loss first is the simplest rule; loss times how long
  the spawn would delay it accounts for a slow body. Recommended: largest loss first until the measure
  shows a case it gets wrong.
- **Estimating losses and values.** Some are direct (a miner's share of income); some are guesses (the
  energy value of a spawn at risk, of energy denied a rival). Recommended: start from income figures the
  modules already have, and tune the guesses against the measure one at a time.
- **Starvation of wants.** Needs above wants are intended to starve wants; a room that never has a want
  spawn is stuck in needs, which the decision log should report (a want waiting over N ticks).
- **Shared roles.** One owner per role keeps meanings clear but means, for example, the industry module
  cannot ask for more haulers. Recommended: owners only; a module that needs another's creeps raises a
  fact (`facts.extraHaulers = 1`) that the owner may honour.
- **Stored-energy budget.** A floor per room is the smallest change that keeps trade and labs from
  starving spawning; a real budget across modules may be needed once factories (industry Phase 3) spend
  energy too.
- **The HTN planner** ([htn.md](htn.md)) stays unused here. It fits an operation layer above the modules
  (expand to a room, siege, a deposit run) once there are operations with real alternatives.
