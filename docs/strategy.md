# Strategy composition

Bots built out of strategy modules, one per concern (economy, defence, expansion, industry, offence), with an
arbiter that shares out each room's spawn and energy between them, so that a player can run any mix and
`sim-bench` can compare mixes. For anyone changing the embedded bots or writing a module.

**Status (2026-12-13):** all six steps are done. `bots/shared/compose.lua` runs a
bot from strategy modules with either of two arbiters, a fixed order or scoring by needs and wants. The
modules and the files they use are one library (`bots/shared/`); each bot is a `main.lua` that picks its
modules from it, all on scoring: the starter seven, the raider four, two of them the starter's, and the
merchant seven, six of them the starter's.
`sim-bench -measure` compares bot versions; `-home-bot`, `-rival-bot` and `-round-robin` compare
compositions, named or listed as modules.

## Where the bots stand

- **The starter is a composition.** `bots/starter/main.lua` lists eight modules: `defense`, `economy`,
  `remotes`, `expansion`, `industry`, `deposits`, `powerbanks` and `assault`. `bots/shared/colony.lua` is the room context they share
  (body builders, links, the choice of remote, expansion and attack rooms), and each role's creeps run through
  `CreepAgent.runner(role)` (`bots/shared/roles.lua`).
- **The raider is a mix.** `bots/raider/main.lua` lists four modules: the starter's `defense` and
  `economy`, with `raid` and `scouting`, whose creeps run `CombatAgent.run` (`bots/shared/combat.lua`). It
  uses the starter's room context and planner. `bots/shared/raid.lua` sizes the wave. The raid module reads
  two facts the others publish, `threatLevel` (defence) and `income` (economy), and publishes `raiding`,
  which the economy reads, as the starter's `assault` does. Its composition sets three options the starter
  leaves at their defaults:
  `namePrefix` (`R_`), `homeOf` (wave members count for the colony that spawned them, `memory.homeRoom`;
  other creeps for the room they are in) and `adoptUnknown` (a creep with a role no module owns, one another
  bot spawned, is adopted again by its body).
- **Sharing** is by file: a `require` a bot has no file for is read from `bots/shared/`
  (`internal/lua/loader.go` `readBotFile`), so a bot of its own files shadows the library's.

## Modules

A module is a Lua table that owns one concern: its roles, their bodies and handlers, its room work and
what it wants spawned. All hooks are optional; `c` is the room's context.

```lua
---@class StrategyModule
---@field name string
---@field roles? table<string, StrategyRole>          -- the roles it owns
---@field provides? string[]                         -- the facts it sets (sense, or run before a later module reads it)
---@field needs? string[]                            -- facts or roles it cannot work without, from another module in the mix
---@field adopt? fun(parts: table<string, integer>, creep: Creep): string|nil -- a role for a creep without one, by its body
---@field sense? fun(c: RoomContext)                  -- reads the room, sets c.facts; towers, links
---@field orders? fun(c: RoomContext, energyCap: integer, fresh: boolean) -- sets the rooms the plan across rooms gives the colony (Strategic.set); fresh: choose anew, else keep one that serves
---@field goals? fun(c: RoomContext, energyCap: integer): GoalProposal[]|nil -- the goals it would have the colony hold until the next review
---@field wants? fun(c: RoomContext, energyCap: integer): table<string, integer>|nil -- how many of its roles it wants alive
---@field urgent? fun(c: RoomContext, energyAvail: integer, energyCap: integer): UrgentRequest[]|nil -- fixed: spawns ahead of the roster
---@field requests? fun(c: RoomContext, energyAvail: integer, energyCap: integer): SpawnRequest[]|nil -- scoring: its needs and wants
---@field decorate? fun(c: RoomContext, role: string, body: BodyPartType[], memory: table) -- adds to any new creep's memory (boosts)
---@field run? fun(c: RoomContext)                    -- labs, trade: room work after spawning
---@field report? fun(c: RoomContext)                 -- the decision log

---@class StrategyRole
---@field priority? integer          -- fixed: lower spawns first; bands in docs/strategy.md
---@field body fun(budget: integer, c: RoomContext): BodyPartType[]|nil
---@field run fun(creep: Creep)
---@field minCost? integer           -- shown while saving when no body fits yet
---@field prespawn? integer          -- a creep this close to death no longer counts
---@field deferrable? boolean        -- skips its turn when the bucket is critical
---@field first? boolean             -- takes its turn before the others when CPU is short
---@field spawnMemory? fun(c: RoomContext): table|nil -- added to a new creep's memory (targetRoom)

---@class UrgentRequest
---@field role string
---@field priority integer
---@field budget? integer|"available" -- default the room's capacity
---@field memory? table               -- in place of the role's spawnMemory (aidFrom)
```

Both arbiters take the roster from `wants`, refreshed when the composition's `roster` says it is due; a
composition names its arbiter (`arbiter = "fixed"` or `"scoring"`) and, for scoring, its `spawns`.

**Checked at load.** `Compose.bot` checks a composition against these annotations before it builds the
bot (`compose_check.lua`) and fails with every problem it finds: a field of the wrong type, an unknown role
or composition field, a role without `body` or `run` (or `priority` under the fixed order), an arbiter
other than `fixed` or `scoring`, a default role no module owns, a role two modules claim, and a fact a
module `needs` that no module in the mix `provides`. A module keeps helpers of its own beside its hooks,
so unknown module fields are allowed.

**One owner per role**, so `defender` means one thing in a bot. A module that needs another's creeps asks
through facts, never by spawning that role itself: `scouting` owns the one `scout`, and `remotes`
(`facts.scoutNeighbours`) and `raid` (`facts.explore`) ask it for rooms looked at. **One provider per
fact**, likewise: `raid` and `assault` both set `raiding`, so they are alternatives, the bot's offence.

**Facts.** The context carries the room, `rcl`, `memory`, `counts` by role and a `facts` table that `sense`
writes and the rest read:

```lua
---@class RoomFacts
---@field threatLevel? integer    -- defence: 0 when the room is safe
---@field income? number          -- economy: energy per tick its sources give; scoring reservations refill at it
---@field raiding? boolean        -- assault or raid: a wave is out; the economy holds back extra upgraders
---@field claimMinerals? boolean  -- market: mine and keep minerals
---@field contestDeposits? boolean -- market: send deposit harvesters to contested deposits
---@field highwayTTL? integer     -- powerbanks: how long a highway room may go unseen, while the colony goes after banks
---@field scoutNeighbours? boolean -- remotes: keep the neighbours' intel fresh, for choosing the remote rooms
---@field explore? boolean        -- raid: explore unowned rooms for a raid target
---@field reserve? table<string, integer> -- market: the stock its sell orders hold, set in run

---@class RoomContext
---@field room Room
---@field rcl integer
---@field memory table             -- the room's memory; desiredRoles is the roster
---@field facts RoomFacts          -- written by sense, read by the rest
---@field counts table<string, integer> -- creeps alive by role, those within their prespawn left out
---@field ttls table<string, integer[]> -- ticks to live of those counted, by role
```

A module lists the facts it sets in `provides` and those it cannot work without in `needs`; a fact it reads
with a default is optional. A need may name a role instead, which some module in the mix must own.
`remotes`, `expansion`, `industry` and `assault` need `threatLevel`, so a defence module; `remotes` and
`raid` need a `scout`, so the scouting module; and `raid` needs `income`, so the economy. The starter's modules share
`facts.threatLevel` (defence), which holds back remotes, expansion, minerals and the assault, and
`facts.raiding` (assault), which holds back the economy's extra upgraders.

## Goals

A colony's goals (`bots/shared/goals.lua`) are its operational planning tier: what it is trying to do,
chosen at a review and held until the next, where the arbiter picks each creep as a spawn falls idle and
each role plans its next trip. At a review, which runs with the roster, the colony takes on its orders from the
[plan across rooms](#the-plan-across-rooms), every module's `goals` proposes others, then every module's `wants`
staffs them. They are in `memory.goals`, by name, each with its `target`, who set it (`by`: `strategy` or the
module), the tick it was set (`since`) and the tick it lapses (`expires`):

| Goal | Set by | Target |
|---|---|---|
| `remote`, `remote2`, `remote3` | the plan across rooms | the neighbours to mine, one each |
| `expand` | the plan across rooms | the room to claim, until its first spawn stands |
| `attack` | the plan across rooms | the hostile neighbour to send waves at |
| `deposit` | deposits | the highway deposit to work ([rules](bots.md#starter)) |

Roles and modules read them with `Goals.target(memory, name)`; the goals are the only place these targets
are kept. A goal proposed again is refreshed. It ends when it is no longer proposed (`dropped`), when its
target changes (`replaced`), or 30 ticks after its last refresh (`lapsed`), so a colony whose reviews stop
does not go on serving a goal chosen long ago. The decision log says when each is set and ends, with the
reason, and `Memory.plans` counts both, which `sim-bench -outcomes` prints.

**Commitment.** No goal has a hold time beyond its lease, but the `deposit` goal is easier to keep than to
set, because giving it up costs what was spent on it: its creeps are away for most of their lives. When a
raider at home, or any creep by the deposit, ended it, 245 of 300 deposit creeps in six matches were called
home and recycled early, and 49 of 92 harvesters harvested nothing. So a colony starts on a deposit only with
no threat and no room to claim, and then keeps it until it is gone, claimed, guarded or too slow, when it
moves on to another. Holding that move to the rules for a first deposit changes 2 of 30 matches (progress
+0.2% ± 0.2%), so it is not done. On the industry preset, starter against starter for 30,000 ticks, paired by seed (each colony, mean difference ± standard error
against ending it at once):

| | Ended at once | Kept, seeds 21–50 |
|---|---|---|
| Upgrade and build progress | 1,152,762 | +36,200 ± 20,000 (+3.1%) |
| Build progress | 407,849 | +21,700 ± 10,500 (+5.3%) |
| Energy delivered | 1,485,835 | −19,300 ± 18,500 (−1.3%) |
| Deposit units | 3,281 | +370 ± 420 (+11%) |

The rule was picked from three on seeds 1–20, where it gained 2.9% ± 1.7% in progress. It is no better in
progress than working no deposits (seeds 1–20: −0.2% ± 1.5% for upgrading and building together), but makes 16% more
commodities and ends with 26% more credits.

**Rooms mined.** A colony mines three neighbours from RCL 2: those with the most sources that are safe and unowned,
the second and third ones that no other colony of the bot mines or is claiming. Each new one needs CPU headroom
([growth gate](bots.md#growth-gate-starter-only-botssharedcpu_budgetlua)). A remote creep keeps its room while the
colony mines it; else it takes the one with the fewest of its role for its sources, or for the haulers it needs
(`bots/shared/remote_rooms.lua`). Each room gets [the haulers its distance takes](#the-measure).
Paired by seed against mining one room (mean difference ± standard error, the starter; ordinary matches against the
raider, seeds 11–30 × 60,000 ticks; industry matches, starter against starter, seeds 21–50 × 30,000):

| | One room | Two | Three |
|---|---|---|---|
| Energy per tick | 72.5 | +13.0 ± 1.0 | +17.0 ± 1.2 |
| Energy per tick over the last 1,000 | 117.3 | +21.5 ± 3.5 | +30.6 ± 2.4 |
| RCL 4 reached, tick | 21,898 | −669 ± 101 | −661 ± 109 |
| Industry: upgrade and build progress | 1,231,246 | +8.9% ± 1.3% | +10.1% ± 1.4% |
| Industry: deposit units | 3,052 | +6.0% ± 7.1% | +4.1% ± 6.4% |

No colony is lost with any. The third room gains 4.0 ± 0.9 energy a tick over two in the ordinary matches and
1.1% ± 0.8% progress in the industry ones.

**Lost rooms.** An own room that borders an enemy often loses its only spawn, and the enemy comes back. The
`expand` goal takes a fresh room first, and rebuilds a neighbour without a spawn only when there is none to
claim and no hostile stands in it. On the industry preset (seeds 21–50, 30,000 ticks) that gives 3.6% ± 0.9%
more upgrading and building than never rebuilding, with 17% ± 7% fewer deposit units; rebuilding before
claiming gives 1.1% ± 1.4% less.

The rooms chosen are steady without a hold time: over
seeds 1–4, 40,000 ticks each, a starter that mines one room changes it 12 times and its expansion room 24. What
does flip is not a goal: the threat at home (2,651 changes, 2,513 of them within 100 ticks, as raiders
step on and off the border), remote staffing with it (2,246), and extra upgraders (2,754) and builders
(773), as unspent energy crosses its one threshold. Holding these steady does not pay: nothing
already spent is lost when they flip. Against this
version over 30 seeds of 45,000 ticks, paired by seed (mean difference ± standard error, the starter):

| Rule | Energy per tick (59.97) | Energy over the last 1,000 ticks (95,180) |
|---|---|---|
| Growth pauses until 100 ticks without a threat | −1.02 ± 0.48 | +2,500 ± 1,490 |
| Growth pauses only once a threat has stood 10 ticks | −0.17 ± 0.40 | +360 ± 1,590 |
| Growth never pauses for a threat | −0.04 ± 0.40 | −560 ± 1,810 |
| Extra upgraders and builders start above 1,000 unspent and go on down to 300 | −0.01 ± 0.52 | +180 ± 1,850 |

None moves RCL 3 or 4 by more than 26 ticks on average, and no colony is lost under any. A hostile is in the
room for only 2–5% of ticks, so there is little to win back.

## The plan across rooms

One plan for the whole bot (`bots/shared/strategic.lua`) is its strategic tier: which rooms each colony mines,
claims and attacks. The modules make the choices (`orders`), seeing every colony's; the colonies take them on
as goals at their next review and choose none themselves. The plan is in `Memory.strategy`:

- **An epoch**, every 500 ticks, chooses every room anew. A room held is given up only for a better one.
- **A check**, every 10 ticks, keeps each room that still serves, replaces one that does not (owned,
  hostile, or in safe mode), and fills a place left empty once a room fits and the CPU allows it.
- **A major event** brings a check at once: a colony won or lost, or one whose level or energy capacity
  changed.

So a better room seen between epochs does not pull a colony off the one it has, while a lost one is replaced
within 10 ticks. The orders lapse 30 ticks after the last check. `Memory.plans.strategy` counts the epochs,
the orders and the cancellations.

**Claims.** The room to claim is the one that opens the most sources to the bot, whichever colony is next to it:
its own sources count double, those of its three best neighbours once if nobody owns them and no colony mines
them. A mineral the bot lacks comes first where the mix asks for it. With one claim left, only the colonies next
to the best room send a claimer, with two those next to the best two, and so on, counting only rooms next to a
colony able to claim (level 3, 650 energy capacity, a spawn): holding back for a room no colony can claim yet
costs claims and progress in the industry matches (−2.4% ± 1.2% against no holding back, seeds 21–38). When each colony chose for
itself, all sent claimers and the first there won, often to a room shut in by the bot's own, which left it
fewer to mine. Scoring the rooms this way without holding the others back changes nothing (+0.0 ± 0.0 energy a
tick). Paired by seed (mean difference ± standard error, the starter; ordinary matches against the raider,
seeds 1–30 × 60,000 ticks; industry matches, starter against starter, seeds 21–50 × 30,000):

| | Each colony chooses for itself | The plan, each its own best room | The plan, the bot's best claims |
|---|---|---|---|
| Energy per tick | 89.6 | −1.9 ± 0.9 | +5.2 ± 0.9 |
| Energy per tick over the last 1,000 | 147.5 | −6.2 ± 2.6 | +14.1 ± 1.9 |
| RCL 4 reached, tick | 21,023 | +9 ± 10 | +9 ± 10 |
| Rooms owned at the end | 4.3 | +0.1 ± 0.1 | −0.2 ± 0.1 |
| Industry: upgrade and build progress | 1,355,223 | +3.2% ± 1.2% | +2.8% ± 1.3% |
| Industry: energy delivered | 1,638,238 | +3.6% ± 0.9% | +3.2% ± 0.9% |

No colony is lost with any.

## The fixed-order arbiter

Per owned room, each tick, `compose.lua`:

1. counts the room's creeps by role (all rooms in one pass), leaving out those within their role's
   `prespawn`;
2. runs every module's `sense`, in the composition's order;
3. once every room is sensed, checks the [plan across rooms](#the-plan-across-rooms) when due, then reviews the colony's [goals](#goals) and refreshes the roster from every module's `wants`, when the composition's `roster` says it is due (the
   starter: every 10 ticks, at once when level, capacity or threat changes);
4. picks the room's next spawn: the most urgent request, unless a role of higher priority is short of its
   roster; else the first role by priority short of its roster. Its body is built from the request's
   budget; the room saves for it when it cannot afford it, and nothing below it spawns. Every module's
   `decorate` adds to the new creep's memory;
5. runs every module's `run`, then every module's `report`.

Then every creep runs its role's `run`, and planning and the bucket policy follow (below).

Both arbiters are in `bots/shared/arbiter.lua`, `Arbiter.fixed` and `Arbiter.scoring`. Each takes the
room's situation (`ArbiterSituation`: roles, counts, roster, spawns, energy, capacity, income, and the
modules' urgent requests or requests, gathered only when the arbiter asks) and returns a decision
(`ArbiterDecision`: the creeps to spawn, each on a spawn, and why it spawns no more). They spawn nothing
and write no memory: `compose.lua` builds the situation, spawns the picks in order, stopping at the
first refused, and keeps the status for the viewer. `bots/arbiter_test.go` gives both the same
situations and checks each decision.

The starter's priorities, in bands:

| Band | Priorities | Starter roles |
|---|---|---|
| Survival | 0–99 | bootstrap harvester (0) and hauler (1), defenders under threat (20), aid (30) |
| Economy | 100–199 | miner, harvester, hauler, upgrader, builder (100–104) |
| Industry | 200–299 | hub (200), mineral harvester (201) |
| Growth | 300–399 | standing defender (300), scout, remotes, reserver (301–305), claimer, pioneer (310–311) |
| Offence | 400–499 | healer, dismantler, assault (400–402) |

Each bot's composition on the fixed order spawns the same creeps, tick for tick, as the `manageSpawning`
chain it replaced: checked over 3000 ticks from new worlds on seeds 1–3 and 800 ticks from each committed
line, with the world state hashed every 100 ticks, with and without the CPU limit. The raider's chain had
per-role budgets the roster cannot carry, so its modules give them as `urgent` requests at the role's own
priority.

**Energy beyond spawning.** Trade, labs and boosts spend stored energy. Each such module is to honour a
room floor, `facts.energyFloor`, set by the economy module, in place of the floors `bots/shared/trade.lua`
keeps for itself (`Trade.ENERGY_FLOOR`, `Trade.STORAGE_FLOOR`); the arbiter does not budget stored energy.

**CPU.** At or above the composition's `bucketSave`, its `plan` runs through `Hive.maintain` and then its
`background` work. Below it, turns are held under the CPU limit: roles marked `first` go first, `deferrable` ones last, and
creeps the turn has no CPU for stand idle. Below `bucketCritical`, `deferrable` roles skip their turn. See
[bots](bots.md#bucket-policy).

## The scoring arbiter: needs and wants

The fixed order reproduces the starter's old `if … elseif` chain, which nobody showed to be right, and it
cannot be: the best next creep depends on the room's state. It also has hazards of its own: the order is
the sum of numbers set in separate modules, so no file states it, and mixing modules interleaves them by
accident; any module's `urgent` request can hold every spawn for good; bands are a convention nothing
enforces; equal priorities fall back to role names. The scoring arbiter (`Arbiter.scoring` in `arbiter.lua`)
ranks what modules ask for instead.

**Two tiers.** Each module's `requests` returns spawn requests, each a *need* or a *want*
(`Compose.need`, `Compose.want`), one per creep. Every need ranks above every want:

- A **need** is a creep whose absence causes a loss. Needs rank by `loss`, energy per tick, largest first,
  never by what the creep costs: an expensive need is paid for, and the room saves for it.
- A **want** is discretionary growth. Wants rank by `value` (energy per tick; a number, or a function of
  the body) times the life the creep has left after spawning (3 ticks a part) and `travel`, per energy;
  a body with a CLAIM part lives 600 ticks. They get what needs leave.

```lua
---@class SpawnRequest
---@field role string
---@field kind "need"|"want"
---@field reason string             -- for the decision log and the viewer's next-spawn line
---@field loss? number              -- need: energy per tick lost while it is unmet
---@field from? integer             -- need: ticks until it is due; 0 or nil = now
---@field value? number|fun(body: BodyPartType[]): number -- want: energy per tick it adds once working
---@field travel? integer           -- want: ticks to reach where it works
---@field budget? integer|"available" -- default the room's capacity
---@field memory? table               -- in place of the role's spawnMemory
```

**The tier comes from the state, not the role.** The starter's first upgrader is a need only while the
controller is within 5,000 ticks of downgrading; its other upgraders are wants. Defenders are needs while
the room has hostiles and wants as a standing guard.

**Per idle spawn**, the primary first:

1. the next due need, if any: spawned if the energy is there, else the room saves for it and nothing
   else spawns;
2. else the best want that a **reservation** allows: a need with `from` > 0 (a worker dying soon) is not
   spawned but holds what it will need from when it must start (`from` minus its spawn time): no want may
   still be spawning then unless another spawn will be free, and the energy left after the want must cover
   each reservation in turn at its start, refilling at `facts.income` per tick up to capacity in between
   (capacity bounds what the room holds at once, not what its reservations owe in all). A want a reservation holds is passed over for
   the next one; if the best allowed want cannot be afforded, the room saves for it;
3. nothing asked: "idle (economy full)", which the starter's surplus-upgrader rule reads.

**The decision log** (`Hive.notice`) names the due need that takes or holds the spawn and its reason
("W9N7: defender needed: threat 2, 3 hostiles"), once each time it changes, and warns when a want has been
short for 3,000 ticks (`starveAfter`).

**The starter's needs and wants** (`requests` in each module of `bots/shared/mod/`; values are energy
per tick, set as named constants and tuned against the measure):

| Module | Needs (loss) | Wants (value) |
|---|---|---|
| economy | no harvester or miner (1,000), miners but no hauler (900), each miner, harvester or hauler short (10 × sources ÷ the role's roster; a tenth of that for miners or haulers while the other side is staffed to a smaller part of its roster), the same for one dying within 300 ticks (reservation), the first upgrader near a downgrade (10 × sources) | upgraders (WORK parts), builders (5 × WORK with sites, else WORK) |
| defense | each defender under threat (800; the first from the energy there is), aid to a neighbour (300) | standing guard (2) |
| scouting | — | scout (1), for a stale neighbour while remotes asks, else to explore while raid asks |
| remotes | renewing a reservation under 1,000 ticks that remote miners use (5 × sources) | remote harvesters (half of 2 × WORK, up to 5), remote haulers, the first once a harvester is there (the energy it brings home a tick), remote builder (2), reserver (5 × sources); each for every room mined |
| expansion | — | claimer (10), pioneers (5) |
| industry | no hub (5) | mineral harvester (WORK) |
| deposits | — | deposit scout (1), deposit harvester (units a tick × 5 × ½), deposit haulers (the harvester's value, shared) |
| powerbanks | bank healers and attackers once the bank is hit (the power's worth × the share of its hits the pairs take a tick); bank haulers once an attacker is out, reserved until due (the same loss) | bank healers and attackers before that (each its energy cost ÷ 1,500 × the bank's power worth over the party's cost) |
| assault | — | each wave member (3) |
| market | — | — (it spawns nothing: it keeps sell orders and sets facts the others read) |

## The measure

`sim-bench -measure 1-10 -ticks 60000` plays the starter against the raider from a new world on each seed, in
parallel, and prints per bot: the match tick it first held each controller level, energy harvested and energy
used per tick, each over the match and over its last 1,000 ticks, rooms and spawns at the end, and the tick it lost its last
spawn (a colony without one is lost though it keeps the controller); then medians over the seeds, with
"n/m" where only some matches reached a level. Energy used is what went into creeps, structures, repairs, the
controller and towers: energy mined and left to decay on the ground counts as harvested but not as used. `-measure-json FILE` writes the matches for comparison.

Each bot's starting room is in safe mode for its first 20,000 ticks, as a first room is in Screeps
(`SpawnBot`; engine-parity.md), so neither bot can harm the other before then. Matches run 60,000 ticks
so that 40,000 follow it.

The baseline, seeds 1–10 over 60,000 ticks (`cmd/sim-bench/testdata/measure-baseline.json`), in a world
of one sector with highways, as a new `-local` world is ([world.md](world.md)):

| Median | Starter | Raider |
|---|---|---|
| RCL 2 / 3 / 4 | tick 491 / 7,743 / 17,561 (10 of 10 reach RCL 4) | 546 / 9,568 / 27,563 (10 of 10) |
| Energy harvested per tick, match / last 1,000 | 107.0 / 203.7 | 19.7 / 19.7 |
| Energy used per tick, match / last 1,000 | 90.7 / 166.0 | 19.5 / 19.4 |
| Rooms, spawns at the end | 5 rooms, 5 spawns | 1 room, 1 spawn |
| Kept its colony | 10 of 10 | 10 of 10 |

The raider's economy is the starter's but its room is one: the starter adds remote rooms (`remotes`),
which the raider's mix leaves out.

**Without safe mode** (`-no-safe-mode`, both rooms open from tick 0, as a room claimed after the first
is), the starter keeps 10 of 10 colonies: median RCL 4 at 17,961, 108.8 energy a tick harvested over the match and
198.9 over its last 1,000. It held only because of its ranged defenders (bots.md, Defenders). With melee ones
alone, a single 1-RANGED_ATTACK skirmisher took seed 2 at tick 1,656: it kites any creep with ATTACK, so
nine defenders in a row chased it to the room edge and died. A ranged defender that stood its ground
then lost seeds 5 and 9 to a 2-ATTACK brawler arriving behind the skirmisher.

**Harmless hostiles.** A creep that can neither attack, heal, dismantle nor claim (a scout) makes no
threat: towers and any defender alive still shoot it, but it spawns no defender and holds back no raid,
expansion or industry. Counted as threat level 1, each bot spawned defenders against the other's scouts
and paused its growth while one stood in the room. Against counting them, seeds 1–10:
both reach RCL 3 earlier on most seeds (the starter on 9, median 9,448 to 9,180; the raider on 8, 10,542
to 10,223, its far-source seed 2 by 611 ticks); and the starter keeps a fourth room on seeds 1 and 6,
where it had three (53 and 55 energy a tick to 58 and 62).

**Hauler claims** (`bots/shared/claims.lua`). Against haulers that did not know of each other's loads, seeds
1–30, the starter reaches RCL 4 earlier on 21 (by 298 ticks on average, standard error 105) and harvests as much.

**Haulers that look ahead** (`lookAhead`, [htn.md](htn.md)). Against haulers that stand a tick at each stop, seeds 1–30,
the starter reaches RCL 3 139 ticks earlier on average (standard error 65; 20 seeds) and RCL 4 187 (89; 19 seeds).

**Worker claims** (`CreepAgent:fetchEnergy`). Against workers that did not look at others' loads, seeds 1–30, the
starter reaches RCL 4 283 ticks earlier on average (standard error 77; 22 seeds) and harvests as much. Keeping the
target past its job's review without looking at others' loads gains nothing (28 ticks later, standard error 66).

**Haulers that go home part-loaded** (`CreepAgent:worthTopUp`, [htn.md](htn.md)). Against haulers that always fill up first, seeds
1–30, the starter reaches RCL 3 281 ticks earlier on average (standard error 55; 27 seeds) and RCL 4 82 (72; 18 seeds),
and harvests 1.9 more energy a tick (0.7; 22 seeds).

**Remote haulers sized by distance** (`RemoteRooms.haulers`). A colony measures the way from its storage, or its spawn
before it has one, to each source of a remote room, and asks for the haulers that carry what is mined there
over that way, four a source at most. They carry up to 500 energy, and wait for four fifths of a load unless
nobody mines there or they are about to die. A new one goes to a room that has had a harvester, and is worth
the energy it brings home a tick: valued higher, the extra haulers are spawned before the mineral harvester.
With one hauler a source, of 250 at most, 42–48% of the energy mined in remote
rooms decayed on the ground. Paired by seed against that (mean difference ± standard error, the starter;
ordinary matches against the raider, seeds 1–30 × 60,000 ticks; industry matches, starter against starter,
seeds 21–50 × 30,000):

| | One a source | By distance |
|---|---|---|
| Energy used per tick | 72.9 | +14.4 ± 0.9 |
| Energy used per tick over the last 1,000 | 121.7 | +33.3 ± 2.1 |
| Energy harvested per tick | 94.7 | +3.3 ± 0.7 |
| RCL 4 reached, tick | 21,033 | −2,237 ± 127 |
| Rooms owned at the end | 4.1 | +0.7 ± 0.1 |
| Industry: energy delivered | 1,691,015 | +15.6% ± 1.4% |
| Industry: upgrade and build progress | 1,393,176 | +0.8% ± 1.3% |
| Industry: build progress | 540,973 | −3.4% ± 1.6% |

No colony is lost with either. On the industry preset the extra energy does not become progress because
the haulers cost most of it: a colony loses 109,000 ± 21,000 less to decay over the match and spends
82,000 ± 10,000 more on remote haulers (seeds 21–28).

**Remote harvesters that drain a reserved source** (`Colony.buildRemoteHarvesterBody`). From 800 capacity a remote
harvester has five WORK parts, which take the 10 energy a tick a reserved source gives, and the room gets haulers for
that much. With three it took 6, so a reservation bought 1 energy a tick a source. Paired by seed against
three (the same matches as above):

| | Three WORK | Five WORK |
|---|---|---|
| Energy harvested per tick | 98.0 | +9.7 ± 1.1 |
| Energy used per tick | 87.3 | +4.0 ± 1.0 |
| Energy used per tick over the last 1,000 | 155.0 | +7.4 ± 6.3 |
| RCL 4 reached, tick | 18,796 | −544 ± 74 |
| RCL 5 reached, tick (18 seeds reach it with both) | 52,480 | −4,443 ± 978 |
| Rooms owned at the end | 4.8 | +0.2 ± 0.1 |
| Industry: upgrade progress | 881,468 | +2.4% ± 1.2% |
| Industry: upgrade and build progress | 1,404,147 | +1.0% ± 1.3% |

No colony is lost with either, with or without safe mode.

**Upgraders that stay at the controller.** Upgraders of mostly WORK, fed at the controller's container and link by
the haulers, lose 7.0% ± 1.9% of the energy put into upgrading and building (seeds 21–28), or 6.6% ± 2.0% with up to two more
haulers a room: the general workers carry much of what they use themselves, and without that it piles up
at the sources and decays. So upgraders fetch their own.

**Assault targets it can beat.** The starter's assault leaves alone a neighbour in safe mode or whose
towers, at their weakest (150 a tick each), hit harder than its wave's healers heal (`TestAssaultTarget`).
Against sending waves at the raider's towered room regardless, which spent its RCL 3–4 energy on them, seeds 1–10, the starter reaches RCL 4 earlier on every seed (median 35,694 to
22,540) and harvests 70.7 a tick against 62.4; the raider, no longer worn down, reaches RCL 4 earlier on
9 seeds and keeps its room on all 10, where it lost it on seeds 3, 5 and 8.

The comparisons below were measured over 30,000 ticks with starting rooms not in safe mode, the setup in
which they were decided.

**Fixed order against scoring**, the same starter on seeds 1–10 over 30,000 ticks (medians):

| | Fixed order | Scoring |
|---|---|---|
| RCL 3 | 12,396 | 13,210 |
| RCL 4 | 26,399 (6 of 10) | 26,698 (5 of 10) |
| Energy per tick, match / last 1,000 | 39.3 / 62.3 | 38.7 / 61.8 |
| Kept its colony | 9 of 10 | 10 of 10 |

Seed by seed, scoring reaches RCL 3 a mean 240 ticks later, against a spread of ±1,300 between seeds, and
harvests the same: no difference the measure can tell apart. It kept the colony on seed 8, which the fixed
order lost. Neither builders valued as upgraders nor dropping the look-ahead changed this (RCL 3 at 13,870
and 13,007). The starter runs on scoring: it removes the fixed order's hazards at no
measurable cost.

**Upgraders from unspent energy.** What held RCL 2–3 back was not the order but the roster: on seed 1,
3,000–9,000 energy lay in containers and on the floor through RCL 2 while three or four upgraders, one
WORK each (spawned at 300 capacity), raised the controller 2 a tick, and the roster added upgraders only
while the spawn stood idle and full, up to 4. The economy now also adds them while more than 1,000 energy
lies unspent, up to 8, except while the room raids (`facts.raiding`): without that exception the raider
on seed 8 fell 7,800 ticks later. Against the scoring starter before it, seeds 1–10, 30,000 ticks:

| | Before | Upgraders from unspent energy |
|---|---|---|
| RCL 3 | 13,210 | 11,640 (earlier on every seed) |
| RCL 4 | 26,698 (5 of 10) | 22,716 (7 of 10) |
| Energy per tick, match / last 1,000 | 38.7 / 61.8 | 40.1 / 69.6 |
| Kept its colony / raider beaten | 10 of 10 / 10 of 10 | 10 of 10 / 10 of 10, sooner on 8 |

**The raider on scoring**, against the starter above, seeds 1–10 over 30,000 ticks. Its modules state
needs (a harvester when there is none, 1,000; a hauler when there is none, 900; defenders under threat,
800; harvesters and haulers short, by their share of income; a dying harvester's replacement, reserved from
80 ticks before; the first upgrader, 10) and wants (upgraders and builders as the starter's, the scout 1,
each wave member 5). Without the upgrader need, waves outranked every upgrader and the raider reached RCL 2
later on 9 seeds.

| Raider | Fixed order | Scoring |
|---|---|---|
| RCL 2 (median) | 915 | 874, earlier on 8 seeds |
| Energy per tick | 2.9 | 5.0, higher on every seed |
| Kept its colony | 0 of 10 | 1 of 10 (seed 8, where it took the starter's spawn) |
| Lost its last spawn (median) | 12,528 | 11,921, sooner on 7 seeds |

The starter's figures above were measured against the raider on the fixed order; later starter changes are
measured against the raider on scoring.

A composition is a bot whose `main.lua` returns `Compose.bot` of its modules and settings: the default role,
how to build a room's context, the arbiter, the spawns, the roster interval, planning and the bucket
thresholds (`bots/starter/main.lua`); optionally a name prefix for new creeps, the room a creep counts for
(`homeOf`) and whether creeps with roles no module owns are adopted again (`adoptUnknown`)
(`bots/raider/main.lua`).

The modules are in `bots/shared/mod/` and use the library's files. Modules that work together agree on
facts, set in `sense`: `threatLevel` (defence), `income` (economy), `raiding` (assault or raid),
`scoutNeighbours` (remotes), `explore` (raid), `highwayTTL` (powerbanks), and `claimMinerals` and
`contestDeposits` (market). `reserve`, the stock its sell orders hold, the market
module sets in `run`, before industry's deals.

| Composition | Modules |
|---|---|
| `starter` | defense, economy, scouting, remotes, expansion, industry (hub, minerals, labs, boosts, factory, power, trade), deposits, powerbanks, assault |
| `raider` | defense, economy, raid, scouting |
| `merchant` | defense, economy, scouting, remotes, expansion, market, industry, deposits |
| a mix, e.g. `economy+defense` | the modules listed, in that order, with the starter's settings (`bots/shared/mix.lua`) |

A mix takes the raider's settings that go with its modules: with `raid`, wave members count for the colony
that spawned them and the raid target is noticed in the decision log; with `raid` or `scouting`, unowned
rooms are scouted for a target. It adopts creeps of roles none of its modules own, so it can take over a
save another composition made. Without the economy it has no default role: a creep no module adopts idles.

How aggressive a mix is comes from which modules it holds and the values they put on their wants, not from
an order between them.

## Comparing compositions

`sim-bench -home-bot` and `-rival-bot` each take a composition, `starter`, `raider`, `merchant` or modules joined by `+`
(`economy+defense+raid`); `bots.Composition` (`bots/embed.go`) turns a list into a `main.lua` that calls
`mix.lua`. `-measure` and `-outcomes` report per player as before.

`-round-robin starter,raider,economy+defense -measure 1-3` plays every pair in both seats on each seed,
since the two rooms differ, at most half the CPUs at a time: the bots run under real CPU limits. A
composition wins a match when it ends with a spawn and the other without one; any other end is drawn. It
prints each composition's won-drawn-lost record over all its matches with its median controller-level ticks
and energy per tick, then a head-to-head table, row against column.

Starter, raider and `economy+defense` over seeds 1–3, 60,000 ticks (18 matches):

| | W-D-L | RCL 3 / 4 (median) | Energy per tick, match / last 1,000 | Kept its colony |
|---|---|---|---|---|
| `starter` | 2-10-0 | 10,042 / 36,106 | 64.0 / 112.2 | 12 of 12 |
| `raider` | 2-9-1 | 10,528 / 28,562 (11 of 12) | 19.3 / 19.8 | 11 of 12 |
| `economy+defense` | 0-9-3 | 10,595 / 27,105 | 19.1 / 19.1 | 9 of 12 |

Without remotes and expansion the starter's economy and defence earn what the raider does, a third of the
starter's income, all of it from one room. With raid and scouting on top, the raider beat that mix twice and
lost to it never; the starter beat each once. Every loss came after 53,000 ticks.

The viewer's New World dialog has a Players step for each player's composition: Starter, Raider, Merchant
or a mix of the modules ticked, run in `bots.ModuleOrder` ([ui.md](ui.md#snapshots)). It reads the
modules' contracts (`bots.Contracts`), so a slot (raid or assault) is one choice and a module brings what
it needs. A composition is fixed
for the match, so the bot card does not name it.

## Steps

Each step keeps the committed snapshot lines and the behaviour test (`bots.md`, Behaviour checks) passing.

1. **Composer and fixed-order arbiter**, with the starter re-expressed as modules. Done.
2. **The measure**: `sim-bench -measure`, with the starter's baseline. Done.
3. **Scoring arbiter**: the starter's modules state needs and wants; the composition chooses its arbiter;
   compared with the fixed order on the measure. Done; the starter runs on scoring.
4. **Raider as modules**, stating needs and wants from the start; compared with its fixed order on the
   measure. Done; the raider runs on scoring.
5. **Mixed compositions and the `sim-bench` flags**, with a round-robin report. Done.
6. **Viewer**: composition per player in the New World dialog. Done.

## Open

- **Changing a composition during a match** would be bot configuration: the Bots rail's Change script
  dialog offers the starter, the raider and folders, not mixes.

- **Rooms with far sources reach RCL 3 late.** The raider's room reaches RCL 3 at 12,533 on seed 2 and
  11,630 on seed 4 (median 10,181). It keeps 6 haulers where a near room keeps 3 or 4, so its upgraders
  come later. Not the hauler cap (`MAX_HAULERS_PER_SOURCE`, 3 a source): at 6 or
  with none, seeds 1–10 reach RCL 3 within 260 ticks of it (13,393 and 12,005), and 6 and none play
  identically, so the plan never asks for more than 6. Building the roads on those routes before other
  sites did not bring RCL 3 sooner either, likely because the roads take RCL 2's energy from extensions
  and upgrading and pay back later. What holds them is the roster: while an extension or container site
  remains, upgraders stay at 2 and the surplus goes to builders, up to 4. On seed 2 that lasts until
  about tick 5,500 with 2,000–6,700 energy unspent (seed 10: 4,500). Letting upgraders take the rest once
  builders are at their cap brings RCL 3 sooner, the raider's by 350 ticks on average and by 620 and 720 on
  seeds 2 and 4, but delays the starter's RCL 4 by 350 (later on 8 of 10 seeds), or by 580 (all 10) when
  limited to RCL 2. Recommended: leave it; RCL 3 sooner is not worth RCL 4 later.
- **Small upgraders linger.** An upgrader spawned at 300 capacity keeps its one WORK for 1,500 ticks
  after extensions allow more. Recycling one at a time, while energy was unspent, the upgrader with at most
  half the WORK of a body at capacity measured the same over seeds 1–10 (RCL 3 earlier on 5 seeds and later
  on 5, mean 117 ticks earlier; energy over the last 1,000 ticks 67.6 against 69.6), so the starter does
  not. Recommended: leave it unless a later change makes early bodies matter more.
- **Ranking needs against each other.** Largest loss first is the simplest rule; loss times how long
  the spawn would delay it accounts for a slow body. Recommended: largest loss first until the measure
  shows a case it gets wrong.
- **Estimating losses and values.** Some are direct (a miner's share of income); some are guesses (the
  energy value of a spawn at risk, of energy denied a rival). Recommended: start from income figures the
  modules already have, and tune the guesses against the measure one at a time.
- **Starvation of wants.** Needs above wants are intended to starve wants. The decision log warns when a
  want waits 3,000 ticks (`starveAfter`); nothing yet acts on it. A flat-valued want whose body grows with
  capacity starves at RCL 7–8: the hub (16 CARRY, 1,200 energy) scored about 6 against an upgrader's 10
  and went thousands of ticks unspawned on the industry preset, which is why it is a need. From capacity
  1,300 the pioneer (5.8), standing guard (4.2), reserver (4.1), wave members (1.4–3.3) and remote builder
  (2.3) all score below an upgrader (7.1); the claimer (8.4) and scouts do not. Over seeds 1–10 the warning
  fires 0–5 times a match: mostly the standing guard (the raider's in 5 seeds just after its safe mode
  ends; the starter's second room in 4), then upgraders and builders while the spawn is simply busy, and
  rarely the remote builder, reserver and pioneer. Making the guard a need cost the starter 2.5 energy a
  tick over the match and 6 over its last 1,000, and the raider reached RCL 4 later on 6 seeds, with no
  colony saved: nothing attacks hard enough in that window to show its worth. Without safe mode
  (`-no-safe-mode`, before ranged defenders) the guard as a need saved nothing either: the one colony lost
  fell at tick 1,656, before any guard is due, and the starter ended with a room fewer on seeds 1 and 3. Recommended: leave the values.
- **Shared roles.** One owner per role keeps meanings clear but means, for example, the industry module
  cannot ask for more haulers. Recommended: owners only; a module that needs another's creeps raises a
  fact (`facts.extraHaulers = 1`) that the owner may honour.
- **Storage on the industry preset is a stock, spent once.** Starter against starter on seeds 1–8
  for 30,000 ticks: every colony spends the preset's 150,000 stored energy by tick 4,800–10,200, mostly
  on upgraders while it is surplus above `STORAGE_RESERVE`, then lives on its income of about 20 a
  tick, all of it spent; spawns wait on energy for a quarter to a half of the match. Trade, labs and
  the factory take about a sixth of what leaves the storage, so a floor for them would change nothing.
  Keeping the source links' energy from the controller link under the reserve halved the waits but
  cost a fifth of the controller progress and left the storage as dry, so the colony does not keep
  one: spawning and upgrading share the income either way.
- **Remote mining keeps little of what it mines.** On the industry preset (seeds 21–28) a colony mines
  769,000 energy in remote rooms and spends or loses 545,000 of it: haulers 168,000, decay there 149,000, containers and
  roads there 83,000, harvesters 71,000, reservers 50,000, builders and repairs 24,000. Haulers and decay are the
  places to save. Recommended: find how full haulers travel and how long they wait before changing their number
  again.
- **The HTN planner** ([htn.md](htn.md)) is unused here. The [Roadmap](README.md#roadmap) brings it in as
  three planning tiers: roles, then colony goals in place of this arbiter's per-tick choices, then
  choices across rooms.
