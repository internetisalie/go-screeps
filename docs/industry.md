# Shifting go-screeps from combat to industry

Plan for moving the centre of gravity of go-screeps from combat (`starter` vs. `raider`, raids,
strongholds) to industry: multi-resource harvesting, chemical and commodity production, inter-room
logistics, and market trading. Each phase carries the engine, Lua API, bot and viewer work it needs,
the [engine parity](engine-parity.md) fixes its features are the first to exercise, and the tests
that show it works. Phase 1 is broken down into ordered tasks; later phases are broken down when they
start.

**Status (2026-12-17):** Phases 1 to 4 are done. The viewer's part is use cases UC-10.1 to UC-10.10 in [ui-use-cases.md](ui-use-cases.md).
One decision is open (see Open).

## What already exists

The repository already has a substantial economic foundation; the gap is that nothing consumes
minerals or commodities, and the default match setup centres on fighting `raider` and NPC threats.

- **Energy & mineral extraction.** `internal/engine/minerals.go` (`tickMineral`, `tickExtractor`,
  `mineralHarvestCode`) implements mineral densities, 50,000-tick regeneration, and
  `StructureExtractor` cooldowns. The starter bot plans extractors and mineral containers
  (`bots/shared/planner.lua`) and mines minerals into the nearer of storage and terminal (`bots/shared/roles.lua`
  `mineralHarvester`).
- **Multi-resource stores.** `Entity.Store` (`internal/engine/world.go`) and `AddStore`/`SubStore`
  (`internal/engine/resources.go`) handle arbitrary resource keys on creeps, containers, storage,
  tombstones and ruins.
- **Boost math and commodity constants.** `internal/engine/boosts.go` (`Boosts`,
  `CalcBodyEffectiveness`, `workBoostBonus`) implements every industrial and combat boost multiplier.
  `internal/engine/commodities.go` defines the four deposit types, bars and all four commodity
  chains (used only as stronghold ruin loot).
- **Renderer head start.** `internal/iso/models.go` (`objectModels`) and
  `internal/iso/shaders/objects.go` (`kindNames`) include SDF models for `mineral`, `extractor`,
  `storage`, `terminal` (kind `15`), `lab` (kind `18`) and `factory` (kind `19`).
- **Energy telemetry.** `EnergyLedger` (`internal/engine/outcomes.go`) and `EnergyFlows`
  (`internal/engine/energy_flows.go`) track each room's flows of every resource, drawn by the
  Resources layer (`internal/ui/energy_layer.go`, `resource_layer.go`).
- **Sandbox building blocks.** `internal/engine/sandbox_place.go` places structures and sites
  (`SandboxStructure`, `SandboxSite`) and sets a room's RCL (`SandboxRCL`); a mid-game preset can
  build on them.

## Phase 1 — Terminal, market and an industry preset

Gives mined minerals a use straight away: bots sell surpluses and buy what their rooms lack, without
waiting for production chains.

**Scope.**

- **Engine.** `StructureTerminal`; a global phase after the per-room phases (as Screeps
  `processor/global.js`) for terminal sends and the market; `Game.market` with credits, orders,
  transactions and history; an NPC market maker; mineral diversity in room generation.
- **Lua API.** `StructureTerminal`, `room.terminal`, `Game.market`,
  `Game.map.getRoomLinearDistance`, and the constants these use.
- **Bots.** `starter` builds a terminal, keeps a hub hauler between storage and terminal, sells
  surplus minerals and buys base minerals it lacks.
- **Viewer.** UC-10.1 (preset), UC-10.2 (credits and stockpiles), UC-10.3 (terminal and multi-resource
  stores), UC-10.4 (market page), UC-10.6 (trade events), UC-10.9 (sandbox tools), UC-10.10 (empire
  inventory and finances); UC-10.5's minimap shipments.
- **Parity fixes it brings** (from [engine-parity.md](engine-parity.md)):
  - The market's constants (parity K8).

**Tasks, in order.** Each lists what it depends on, how it is tested, and the decision it waits for.

1. **Store and transfer parity.** Done: `store[res]` is 0 for every known resource;
   `transfer`/`withdraw`/`drop` return the codes of `game/creeps.js`, and energy transferred to a
   controller is `upgradeController` (`internal/lua/store_parity_test.go`).
2. **Room distance and constants.** Done: `Game.map.getRoomLinearDistance`,
   `screeps.CONTROLLER_STRUCTURES`, `screeps.CONSTRUCTION_COST`, with LuaLS stubs.
3. **Storage tick.** Done: `tickStorage` (`internal/engine/processor.go`), as `storages/tick.js`.
4. **Terminal structure.** Done: `StructureTerminal` with its RCL counts, cost, hits, 300,000
   store and capacity tick; `cooldownTime` saved and imported from `db.json`; `room.terminal`,
   `cooldown`, `STRUCTURE.TERMINAL` and `TERMINAL_*` in Lua, with stubs.
5. **Global phase and `Terminal.send`.** Done: `terminal:send` (`internal/engine/terminal.go`) lands
   in a global phase after every room's tick, with its energy cost, cooldown and a transaction;
   the world keeps the last 1,000 transactions in `WorldState`. `World.UserTransactions` serves
   task 6's `incomingTransactions` and `outgoingTransactions`.
6. **`Game.market`.** Done: credits, orders, deals and queries as `game/market.js` and
   `global-intents/market.js` (`internal/engine/market.go`, `internal/lua/market_api.go`), run in
   the global phase after terminal sends; `MARKET_*` and `ORDER` in Lua, with stubs. A market day
   is 1,500 ticks, so orders expire after 45,000 ticks and `getHistory` rolls daily within a run.
   `World.AddCredits` seeds credits for presets.
7. **NPC market maker.** Done (`internal/engine/npc_market.go`): NPCs buy every mineral,
   compound and commodity and sell the base minerals from the highway crossroads nearest the world's rooms.
   Prices drift by resource and tick within ±25% of a base price (hashed per market day,
   interpolated between days), NPCs buy at 0.8 and sell at 1.25 of it, and orders refill every
   100 ticks. Prices do not yet respond to what players supply.
8. **Mineral diversity.** Done: `RoomMineral` (`internal/engine/room_generation.go`) picks each
   room's mineral from its coordinates and the world's `MapSeed`, so every 3×3 block of rooms,
   keeper rooms included, has all seven base minerals.
9. **Industry preset.** Done: the New World dialog's Industry preset and `sim-bench -preset
   industry` (`internal/presets`) start two `starter` colonies at RCL 7 and GCL 5, with the
   structures the starter's planner builds at that level and 200,000 energy and 20,000 of the
   room's mineral in each storage, the terminal, six labs and the factory included; invaders and
   strongholds off.
10. **`starter` trades.** Done: the planner puts the terminal beside the storage at RCL 6; a `hub`
    creep (`bots/shared/hub.lua`) keeps 15,000–25,000 energy and up to 60,000 minerals in it; and
    `bots/shared/trade.lua` sells the room's mineral beyond 3,000 to the best buy order net of
    transfer energy, and buys each other base mineral up to 1,000, spending only terminal energy
    above 5,000 and credits above 2,000. The mineralHarvester spawns ahead of remote and expansion
    creeps. `TestIntegrationStarterTrades` (`cmd/sim-bench`) checks both colonies earn credits on the industry
    preset, mine at least 500 of their mineral in 2,000 ticks, and keep their terminals at 5,000
    energy or more once stocked. Over 20,000 ticks (`sim-bench -preset industry -outcomes`, seed
    42) each colony mines 10,000–10,700 of its mineral; one ends with 5,100 credits, the other at
    the 2,000 it keeps.
11. **Benchmarks.** Done: `ColonyOutput` (`internal/engine/outcomes.go`) counts minerals
    extracted, minerals sold and bought, and the credits the colony's deals moved. `sim-bench`
    shows each bot's credits in its periodic report, and `-outcomes` adds a market line with
    credits, extracted, sold, bought and volume.
12. **Viewer.** Done: the top bar's credits and the colony cards' stockpiles (UC-10.2), every
    resource in a store and the terminal's cooldown on the selection card (UC-10.3), the Market page
    (UC-10.4; `World.MarketCandles` keeps each market day's open, high, low and close), the Shipments
    layer on the minimap (UC-10.5), trade and extract events (UC-10.6), the industrial sandbox tools
    (UC-10.9) and the Finances page (UC-10.10). See [ui.md](ui.md).

**Done when:** on the industry preset, `starter` builds a terminal, sells minerals and buys what it
lacks over a 20,000-tick `sim-bench` run with credits rising; the market page shows its orders and
deals; the parity rows above are marked implemented in [engine-parity.md](engine-parity.md).

## Phase 2 — Labs and a boosted economy

- **Engine.** `StructureLab` (3/6/10 at RCL 6/7/8), split store (2,000 energy + 3,000 of one
  mineral or compound), `mineralType`, `cooldown`; the `REACTIONS` and `REACTION_TIME` tables;
  `runReaction`, `reverseReaction`, `boostCreep`, `unboostCreep` with range-2 geometry and lab
  cooldowns. `internal/engine/boosts.go` already applies boost effects, so labs give bots the
  industrial multipliers at once (`XUHO2` harvesting, `XGH2O` upgrading, `XLH2O` building and
  repairing, `XKH2O` carry, `XZHO2` fatigue).
- **Lua API.** `StructureLab` binding and stub; `RESOURCE_*` for ghodium and every compound,
  `REACTIONS`, `REACTION_TIME`, `LAB_*`.
- **Bots.** `starter` places a 10-lab stamp (2 input labs within range 2 of 8 output labs), queues
  reactions, and boosts its haulers and upgraders.
- **Viewer.** UC-10.3 (labs), UC-10.5 (flows of every resource), UC-10.7 (lab pipelines), UC-10.8
  (lab model, reaction visuals).
- **Parity fixes it brings.** Boosted CARRY fatigue (task 5) and store capacity methods giving nil
  for a resource a store cannot hold (task 1). Link timing and edge cases, for the hub
  hauler that uses links (parity §7.1). `db.json` import of labs.
- **Done when** `starter` runs a reaction chain and boosts creeps on the industry preset, and the
  boosted hauler's fatigue matches the reference.

**Tasks, in order.** Each lists what it depends on and how it is tested.

1. **Store capacity parity.** Done: `store:getCapacity`, `getFreeCapacity` and `getUsedCapacity`
   give what `game/store.js` gives, nil included (a resource a store cannot hold, no argument on a
   per-resource store, a creep with no CARRY). A store's per-resource capacities sit beside its
   total, as the reference's `capacityForResource` (`Entity.CapacityFor`), so a lab's store of
   2,000 energy and 3,000 of any one mineral needs no more engine work
   (`internal/lua/store_methods_test.go`).
2. **Compounds and tables.** Done (`internal/engine/reactions.go`): `screeps.RESOURCE` names
   ghodium, hydroxide and every tier 1–3 and catalysed compound; `screeps.REACTIONS[a][b]` is what
   two reagents make and `screeps.REACTION_TIME[product]` the lab's cooldown; `screeps.LAB` holds
   the `LAB_*` constants (`MINERAL_CAPACITY`, `ENERGY_CAPACITY`, `BOOST_MINERAL`, `BOOST_ENERGY`,
   `REACTION_AMOUNT`, `UNBOOST_MINERAL`, `UNBOOST_ENERGY`, `HITS`, `COOLDOWN`). All are checked
   against a dump of `common/constants.js` (`internal/engine/testdata/lab_constants.json`). NPCs
   buy every compound, priced at its reagents' worth times 1.2, so reacting one's own minerals
   pays and reacting bought ones does not.
3. **Lab structure.** Done: `StructureLab` (`STRUCTURE.LAB`), 3/6/10 at RCL 6/7/8, 50,000 to
   build, 500 hits, an obstacle. Its store holds 2,000 energy and 3,000 of one mineral, and once
   it holds a mineral takes no other until emptied (`syncLabStore`, as the reference's transfer
   and withdraw). Lua has `mineralType`, `mineralAmount`, `mineralCapacity`, `energy`,
   `energyCapacity` and `cooldown`; labs are saved, imported from `db.json`, placeable as sites
   or built in the sandbox, and show on the minimap. They have no 3D model until task 11
   (`internal/engine/lab_test.go`, `internal/lua/store_parity_test.go`).
4. **Lab intents.** Done (`internal/engine/labs.go`): `runReaction`, `reverseReaction`,
   `boostCreep` and `unboostCreep`, with the reference's check order and codes, range 2 for
   reagent labs and 1 for creeps, amounts and cooldowns, run with the other structures' intents
   after the creeps' (`internal/engine/lab_intents_test.go`, `internal/lua/store_parity_test.go`).
5. **Boosted movement parity.** Done: `creepHeavyParts` (`internal/engine/movement.go`) weighs a
   load as `calcResourcesWeight` does, on living CARRY parts from the back of the body, each
   holding what its boost gives; dead parts other than CARRY still weigh
   (`internal/engine/boosts_test.go`).
6. **Link parity.** Done: `transferEnergy` checks and codes in the reference order, the amount
   fixed at the call (a link that lost energy before its turn sends nothing), the last call of a
   tick kept, and links run among the creep intents in the order the bot called them
   (`internal/engine/links_test.go`).
7. **`starter` lab stamp.** Done (`bots/shared/lab_stamp.lua`): at RCL 6 the planner chooses a
   4×4 stamp near the storage, 2 input labs within range 2 of the other 8 and every lab beside the
   stamp's road, and places labs as the RCL allows, inputs first; the industry preset builds the
   first three (planner scenarios in `bots/scenarios/planner.lua`, `TestIndustryPresetRuns`).
8. **`starter` reaction planner.** Done (`bots/shared/labs.lua`): picks the next reaction toward
   the first boost compound the colony is short of, working back through `REACTIONS` to
   reagents it holds; trading's stock of every base mineral supplies the rest; the hub creep
   loads the input labs and empties the outputs, and every free output lab reacts
   (`bots/scenarios/labs.lua`, `TestIntegrationStarterReacts` on the industry preset). Market prices
   play no part in the choice: NPCs price every compound above its reagents, so any reaction
   pays.
9. **`starter` boosts.** Done: haulers are boosted with `KH` and upgraders with `XGH2O`, `GH2O` or
   `GH` when the compound is in stock and the creep has 1,200 ticks ahead, at the boost lab the hub
   loads (`bots/scenarios/labs.lua`). `TestIntegrationStarterBoosts` (`cmd/sim-bench`) checks Phase 2's Done
   when on the industry preset: both colonies react KH and boost their haulers within 5,000 ticks,
   and every loaded step of a boosted hauler costs the fatigue `movement.js` gives. The reaction
   chain past KH (UL and ZK, ghodium, GH) is checked by scenario.
10. **Benchmarks.** Done: `ColonyOutput` counts the compound units each player's labs react
    (`CompoundsReacted`) and the creep parts they boost (`PartsBoosted`); `sim-bench -outcomes`
    reports them as a `labs` line, and `TestIntegrationStarterBoosts` checks them against what each colony
    holds.
11. **Viewer.** Done: the lab's selection card (UC-10.3), the lab model and reaction visuals (UC-10.8),
    lab pipelines (the Labs card, UC-10.7), reaction and boost events (the lab event kind,
    UC-10.6), sandbox labs (the lab's Sandbox menu, UC-10.9) and the Resources layer for every
    resource (UC-10.5).

The later phases follow what each needs, as in the game: a factory above level 0 needs a Power
Creep's `OPERATE_FACTORY`, a Power Creep needs Global Power Level, and power comes from power banks
in highway rooms ([world.md](world.md) generates those). Phases 3 and 4 each need only the highway
rooms and can go in either order; Phase 5 needs both.

## Phase 3 — Deposits and level-0 factories

- **Engine.** `Deposit` (`silicon`, `metal`, `biomass`, `mist`) in highway rooms, with harvest
  cooldown `ceil(0.001 * harvested^1.2)` and decay; `StructureFactory` (1 at RCL 7–8, 50,000
  store, `level`, `cooldown`), the `COMMODITIES` table and `produce` for the recipes with no level:
  bars, the compressed and decompressed minerals, and the first step of each deposit chain. A
  factory stays at level 0 until a power creep operates it (Phase 4).
- **Lua API.** `Deposit`, `StructureFactory`, `FIND_DEPOSITS`, `LOOK_DEPOSITS`, `DEPOSIT_*`,
  `COMMODITIES`.
- **Bots.** `starter` harvests highway deposits, with scouts to find them, and runs level-0
  recipes; an economic rival bot (a `merchant`) competes on the market, claims mineral rooms,
  contests deposits and undercuts orders, so combat becomes optional defence or late disruption.
- **Viewer.** UC-10.3 (factory, deposit), UC-10.7 (factory pipelines), UC-10.8 (factory and
  deposit models, production visuals); `sim-bench` reports compounds reacted, commodities produced
  and boost uptime.
- **Parity fixes it brings.** `CostMatrix` serialisation and `Memory._move` for hauling across
  rooms (parity §1); `db.json` import of factories and deposits. After this phase, re-check the
  intent CPU charge (parity C6) against industrial bots' many transfers and market calls.
- **Done when** `starter` on the industry preset harvests a highway deposit and turns what it
  brings home into a level-0 commodity it sells, and a `merchant` rival contests the same
  deposits and orders.

**Tasks, in order.** Each lists what it depends on and how it is tested.

1. **Deposits in the engine.** Done (`internal/engine/deposits.go`): `TypeDeposit` with
   `DepositType`, `Harvested`, `CooldownTime` and `DecayTime`; each highway room's type repeats the
   reference default map's layout (`RoomDepositType`); `genDeposits` every 300 ticks with the
   reference's throughput test, sector halves, spot search and early end of the run; harvesting at 1
   a WORK part with the exhaustion cooldown and decay; saved, imported from `db.json`, and on the
   minimap. A match on the default world gets its first deposit at tick 300
   (`internal/engine/deposits_test.go`). [engine.md](engine.md#deposits) has the rules.
2. **Deposit Lua API.** Done: `Deposit` (`depositType`, `cooldown`, `lastCooldown`,
   `ticksToDecay`) as `game/deposits.js` gives them; `FIND.DEPOSITS`, `LOOK.DEPOSITS` (and in
   `lookAt`), `screeps.DEPOSIT` (`EXHAUST_MULTIPLY`, `EXHAUST_POW`, `DECAY_TIME`) and
   `screeps.POWER.HARVEST_DEPOSIT`; `harvest` on a deposit gives `game/creeps.js`'s range and
   cooldown codes (`internal/lua/deposits_test.go`). The type stubs in `bots/types/library` have
   them.
3. **Factory structure.** Done: `StructureFactory`, 1 at RCL 7–8 for 100,000 energy, 1,000 hits
   and a 50,000 store that is 0 below RCL 7 or out of its owner's hands, as `common/constants.js`
   and `factories/tick.js` have them. In Lua, `cooldown`, and `level` undefined until a power
   creep sets it, as in `game/structures.js`; `STRUCTURE.FACTORY` and `screeps.FACTORY`
   (`CAPACITY`, `HITS`). Buildable, saved, imported, on the minimap and in the sandbox's Place menu
   (`internal/engine/factory_test.go`, `internal/lua/factory_test.go`).
4. **Commodities and `produce`.** Done: `screeps.COMMODITIES` is the reference table, checked
   against a dump of `common/constants.js` (`TestCommoditiesMatchReference`); `factory:produce`
   with `game/structures.js`'s codes and order and `factories/produce.js`'s effect and cooldown
   (`internal/engine/factory.go`). A recipe with a level gets `ERR_INVALID_TARGET` from a
   level-0 factory, as in the reference. NPCs buy the bars and the commodities with no level at
   their components' worth times 1.2, as compounds are priced, and levelled commodities at their
   components' worth times 1.5, so each step of a chain pays, energy counting for nothing
   (`withCommodityPrices`; the battery keeps its own price). `ColonyOutput` and `sim-bench` count
   the units factories make.
5. **Cross-room hauling parity.** Done: `moveTo` keeps its path in `creep.memory._move` as
   `game/creeps.js` does (`{dest, time, path, room}`, serialized unless `serializeMemory` is false,
   `reusePath` no longer capped at 50), and reads back what the bot leaves there; `CostMatrix:serialize`
   and `PathFinder.CostMatrix.deserialize` as `game/path-finder.js` has them
   (`internal/lua/move_memory_test.go`, `internal/engine/costmatrix_test.go`). The viewer's path for a
   creep is read from its `_move`.
6. **`starter` deposits.** Done: the `deposits` module (`bots/shared/mod/deposits.lua`,
   `bots/shared/deposits.lua`) scouts the highway rooms within 10 rooms by route, records their
   deposits in `Memory.deposits`, and works the one whose harvester would bring home the most over
   its life (at least 1,000 units) with a harvester and 1–3 haulers, routed round keeper and foreign
   rooms, until it no longer pays; it starts once the room's own mineral is being mined. Scenarios
   in `bots/scenarios/deposits.lua` (with `sim.deposit`), rules in `bots/deposits_test.go`. On the
   industry preset (seed 42) the two colonies harvest 5,260 and 3,580 units from deposits in 20,000
   ticks.
   [bots.md](bots.md#starter) has the rules.
7. **`starter` factory.** Done (`bots/shared/factory.lua`): the planner places the factory beside
   the storage at RCL 7; the colony turns deposit resources into their first commodity (making the
   bar first from its base mineral), compresses its own mineral beyond 3,000 while the bar sells for
   more, and the terminal sells products beyond what it keeps. Scenarios in
   `bots/scenarios/factory.lua` (with `sim.order` for fixed-price buyers), rules in
   `bots/factory_test.go`; `TestIntegrationIndustryDoneWhen` runs it on the preset. The factory works while
   the storage and terminal hold 10,000 energy between them, as the colony's workers spend the
   storage down. [bots.md](bots.md#starter) has the rules.
8. **`merchant`.** Done (`bots/merchant/main.lua`, `bots/shared/mod/market.lua`,
   `bots/shared/market.lua`): the starter's modules without assault, plus a market module. It holds
   sell orders a step under every other seller's, so the starter buys from it the base minerals it is
   short of. It claims rooms for minerals it does not own yet, and works deposits beside unarmed rivals.
   The starter places no orders of its own, so the merchant undercuts the NPCs' asks and any player's.
   `sim-bench -home-bot`/`-rival-bot`, `-round-robin`, scenarios and the New World dialog take it as a
   composition. Scenarios in `bots/scenarios/merchant.lua` (with `sim.credits`), rules in
   `bots/market_test.go`. [bots.md](bots.md#merchant) has the rules.
9. **Benchmarks and Done when.** Done: `ColonyOutput` counts the units a player's creeps harvest
   from deposits (`DepositsHarvested`) and the deposit commodities its deals sell (`CommoditiesSold`,
   `engine.IsDepositCommodity`: wire, cell, alloy, condensate and everything made from them), beside
   `CommoditiesProduced`; `sim-bench -outcomes` reports them as a `deposits` line. The industry
   preset is at RCL 7, so its colonies have their factory. `TestIntegrationIndustryDoneWhen` (`cmd/sim-bench`)
   checks Phase 3's Done when there, starter against merchant (seed 42, 15,000 ticks). The starter
   harvests 5,520 units from deposits, makes 1,400 commodity units and sells 700 deposit
   commodities. The merchant harvests 4,920 from a deposit the starter also worked, and the starter
   buys 1,300 units from the merchant's sell orders.
10. **Viewer.** Done: factory and deposit cards (UC-10.3), the Factory layer's pipeline card
    (UC-10.7; the Labs card runs top to bottom like it), factory and deposit models with production
    beams and a chimney puff (UC-10.8, `objects.hlsl` kinds 19 and 20), factory events under the
    Industry filter (UC-10.6) and sandbox deposits (UC-10.9). Each resource has one colour and, for
    the deposit chains and bars, an icon (`icons/resources`). [ui.md](ui.md#world) has the details.

## Phase 4 — Power

- **Engine.** Power banks in highway rooms, with their hits, the damage they return to attackers,
  their power and their decay; `StructurePowerSpawn` (RCL 8) and `processPower`, which turns power
  and energy into Global Power Level; `StructureObserver` (RCL 8) and `observeRoom`, so bots scan
  highways for banks and deposits without parked scouts. `PowerCreep`: created against free GPL
  levels, spawned at a power spawn, renewed there or at a power bank, moving and acting as the
  reference's power creeps do, with the `ops` resource. Powers come as something needs them:
  `GENERATE_OPS` and `OPERATE_FACTORY` (the effect Phase 5 needs) first.
- **Lua API.** `StructurePowerBank`, `StructurePowerSpawn`, `StructureObserver`, `PowerCreep` and
  `Game.powerCreeps`, `Game.gpl`, `FIND_POWER_CREEPS`, `POWER_INFO` and the `PWR_*` constants for
  the powers built.
- **Bots.** `starter` sends a bank party (attackers and healers, then haulers) to a bank it can
  crack before it decays, processes power at RCL 8 and keeps a power creep that generates ops.
- **Viewer.** Power bank, power spawn, observer and power creep models; power creeps in the
  selection card and the Bots rail; GPL beside GCL.
- **Parity fixes it brings.** The power creep movement and road wear rows, `EVENT_POWER`, and
  the powers' effects on sources, minerals and storage as each power is built.
- **Done when** `starter` on the industry preset at RCL 8 cracks a power bank, brings its power
  home, processes it to GPL 2, and keeps a power creep generating ops (GPL 1 pays only for the
  power creep; its first power takes the second level).

**Tasks, in order.** Each lists what it depends on and how it is tested.

1. **Power banks in the engine.** Done (`internal/engine/powerbanks.go`): `RESOURCE_POWER`;
   `powerBank` with 2,000,000 hits, 500–5,000 power (30% of banks get 5,000 more) and a 5,000-tick
   decay; `genPowerBanks` every 300 ticks gives each highway room a bank every 37,500–62,500 ticks,
   on a wall tile with open ground beside it. Any attack on a bank returns half its damage to the
   attacker, an odd half owed until the next (`Entity.HalfHit`); ranged mass attack hits it;
   withdraw is refused; destroyed, it leaves a ruin holding its power for 10 ticks. Saved, imported
   from `db.json`, an obstacle, and on the minimap (`internal/engine/powerbanks_test.go`).
   [engine.md](engine.md#power) has the rules.
2. **Power bank Lua API.** Done: `StructurePowerBank` (`power`, `ticksToDecay`, never `my`, owner
   `Power Bank`) as `game/structures.js` gives it; `STRUCTURE.POWER_BANK`, `RESOURCE.POWER` and
   `screeps.POWER_BANK` (`HITS`, `CAPACITY_MAX`, `CAPACITY_MIN`, `CAPACITY_CRIT`, `DECAY`, `HIT_BACK`,
   `RESPAWN_TIME`); `withdraw` from a bank is `ERR_INVALID_TARGET`. NPCs buy power at 10 credits and
   do not sell it. `sim.powerBank` places one in scenarios (`internal/lua/powerbanks_test.go`). The
   type stubs in `bots/types/library` have them.
3. **Power spawn and GPL.** Done (`internal/engine/powerspawn.go`): `StructurePowerSpawn`, 1 at
   RCL 8 for 100,000 energy, 5,000 hits, holding 5,000 energy and 100 power; `processPower` takes 1
   power and 50 energy into its owner's power total, with `game/structures.js`'s codes. `Game.gpl`
   (`level`, `progress`, `progressTotal`) as `game.js` works it out; the total is saved and imported
   from `db.json`. In Lua, `energy`, `energyCapacity`, `power`, `powerCapacity`,
   `STRUCTURE.POWER_SPAWN`, `screeps.POWER_SPAWN` and `screeps.POWER_LEVEL`. Buildable, an obstacle,
   on the minimap and in the sandbox's Place menu (`internal/engine/powerspawn_test.go`,
   `internal/lua/powerspawn_test.go`). [engine.md](engine.md#power) has the rules.
4. **Observer.** Done (`internal/engine/observer.go`): `StructureObserver`, 1 at RCL 8 for 8,000
   energy, 500 hits; `observeRoom` with `game/structures.js`'s codes and range, and the room in
   `Game.rooms` on the next turn only. `STRUCTURE.OBSERVER` and `screeps.OBSERVER`; buildable, an
   obstacle, saved, imported, on the minimap and in the Place menu
   (`internal/engine/observer_test.go`, `internal/lua/observer_test.go`).
   [engine.md](engine.md#power) has the rules.
5. **Power creeps.** Done (`internal/engine/powercreeps.go`, `internal/lua/powercreeps.go`):
   `PowerCreep.create` against free GPL levels, `upgrade`, `spawn` at a power spawn, `renew` at one
   or at a power bank, 5,000 ticks of life, `suicide`, `delete`, `rename`; moving (road wear 100),
   carrying, `transfer`, `withdraw`, `pickup`, `drop`, `say`; `Game.powerCreeps`,
   `Memory.powerCreeps`, `FIND.*POWER_CREEPS`, `LOOK.POWER_CREEPS`, `screeps.PWR`,
   `POWER_CLASS`; tombstones; NPCs attack them (`internal/engine/powercreeps_test.go`,
   `internal/lua/powercreeps_test.go`).
6. **First powers.** Done (`internal/engine/powers.go`): `usePower` with the API's codes,
   ops, cooldowns and `EVENT_POWER`; `GENERATE_OPS`; `OPERATE_FACTORY`, which sets a factory's
   level once and lets it make that level's commodities while the effect lasts; `enableRoom` and
   `isPowerEnabled`; `RESOURCE.OPS` (NPCs buy it); effects with `power` and `level`;
   `screeps.POWER_INFO` for every power. The other powers get `ERR_INVALID_ARGS`
   (`internal/engine/powers_test.go`, `TestPowersAPI`).
7. **`starter` bank party.** Done (`bots/shared/powerbanks.lua`, `mod/powerbanks.lua`): every
   creep's and observer's highway room is recorded in `Memory.powerBanks`; a colony ready for banks
   looks at the highways every 1,000 ticks, by observer when it has one, else by scout. It goes after
   the bank with the most power that the fewest attacker and healer pairs it can build crack before it
   decays, worth more at 50 energy a unit than the party; haulers follow once an attacker is out and
   the bank is near breaking, and the attackers hold the last blow until the haulers can carry the
   power. [bots.md](bots.md#starter) has the rules (`bots/powerbanks_test.go`,
   `bots/scenarios/powerbanks.lua`).
8. **`starter` power.** Done (`bots/shared/power.lua`): the planner puts the power spawn beside the
   storage and the observer near it at RCL 8; the hub stocks the power spawn while the colony holds
   50,000 energy, and it processes a unit a tick; free GPL levels make an operator and teach it
   `GENERATE_OPS`, and it enables powers in its room, generates ops into the storage and renews at
   the power spawn. `sim.power` sets a bot's GPL in scenarios. [bots.md](bots.md#starter) has the
   rules (`bots/power_test.go`, `bots/scenarios/power.lua`).
9. **Benchmarks and Done when.** Done: `ColonyOutput` counts the power a player's creeps take from
   a bank's ruin or pick up in a highway room (`PowerHarvested`) and the units its power spawns
   process (`PowerProcessed`); `sim-bench -outcomes` prints both with the GPL. The preset stays at
   RCL 7, so `TestIntegrationPowerDoneWhen` (`cmd/sim-bench`) develops it to RCL 8 with 500,000 energy in the
   storage, places a 4,500-power bank in the highway room beside home, and runs starter against
   merchant (seed 42) until the starter has harvested power, reached GPL 2 and holds ops, within
   12,000 ticks (about 8,800). For it the planner builds the second and third spawns near the
   storage at RCL 8, a colony goes after banks from RCL 8, and once its bank is hit the party's
   replacements are needs.
10. **Viewer.** Done: power bank, power spawn, observer and power creep cards (UC-10.3), their
    models with a processing beam, ops sparks, a power creep's level badge and an observer's scan
    (UC-10.8, `objects.hlsl` kinds 21 to 24, `iso/power.go`), power creeps in the Bots rail and GPL
    beside GCL. `bots/scenarios/power.lua`'s "Power bank and operator" scene shows them. See
    [ui.md](ui.md).

## Phase 5 — Factory levels and full commodity chains

- **Engine.** Nothing further: factories take their level from `OPERATE_FACTORY`, and the
  effect gates their level's recipes (Phase 4, task 6).
- **Bots.** `starter` and `merchant` run the chains past their first step: a power creep keeps
  the factory operated, and the bot plans which commodities to make from what it harvests and
  what the market pays.
- **Viewer.** The factory's level and operated effect in its card and model; UC-10.7 shows the
  levelled recipes.
- **Factory level.** A factory takes its level from the first `OPERATE_FACTORY` on it and keeps
  it, and makes only the levelled recipes of that level (`common/constants.js` COMMODITIES). Raising
  `OPERATE_FACTORY` to level 2 needs an operator at level 2 and the power at level 2, so GPL 4 and a
  factory never yet operated; level 5 needs GPL 24. `starter` operates its factory at level 1 as soon
  as it has the levels for it (GPL 3), so its colonies make level 0 and level 1 commodities. The
  chain planner works from a factory's level, so a factory of a higher level, placed in a scenario,
  runs its own chains.
- **Done when** `starter` on the industry preset at RCL 8 and GPL 3 operates its factory at level 1
  and sells a level-1 commodity made from deposit resources it harvested.

**Tasks, in order.**

1. **Operator operates the factory.** Done (`bots/shared/power.lua`, `Factory.wantsOperating`):
   `starter`'s operator learns `OPERATE_FACTORY` with its second level (GPL 3), then puts further
   levels into `GENERATE_OPS`. It keeps 100 ops, taking them from the storage or terminal when its
   own fall short, and operates the factory when the colony holds the components of a recipe of the
   factory's level and the effect has under 50 ticks left. At `GENERATE_OPS` level 1 an operator
   makes 2 ops in 100 ticks, so its own ops pay for one operation in 5,000 ticks. Rules in
   [bots.md](bots.md#starter) (`bots/power_test.go`, `test_starter_operates_its_factory` in
   `bots/scenarios/power.lua`).
2. **Commodity chains.** Done (`bots/shared/factory.lua`): `Factory.target` plans, from the
   factory's level, the commodity the market pays most for over its components that the colony can
   make from what it holds, levelled ones while it can operate the factory; `Factory.choose` makes the
   first piece of it the colony lacks, down to bars from minerals; the factory waits for the operator
   before a levelled run; trade sells levelled products and keeps every piece of the chain. NPCs price
   levelled commodities from their components (times 1.5), so a chain pays at each step. Rules in
   [bots.md](bots.md#starter) (`TestFactoryChains`, `test_starter_makes_a_level_1_commodity` and
   `test_starter_keeps_its_chain_from_trade` in `bots/scenarios/power.lua`).
3. **Done when.** Done: `TestIntegrationFactoryLevelDoneWhen` (`cmd/sim-bench`) develops the industry preset
   to RCL 8 with 500,000 energy in the storage, gives the starter 9,000 power processed (GPL 3) and
   1,000 ops in its storage, and runs starter against merchant (seed 42) over the whole sector until
   the starter has harvested from deposits and sold a level-1 deposit commodity, within 15,000 ticks
   (about 9,800: phlegm from biomass). `ColonyOutput` counts levelled commodities made
   (`LevelledProduced`) and levelled deposit commodities sold (`LevelledSold`). Trade sells a
   levelled commodity in lots paying 1,000 credits, since a factory makes them a few at a time.
4. **Viewer.** Done: the factory's selection card shows its level and a gold bar of the operated
   effect's ticks left, and the chain's target; the model shows its level on a diamond over its roof
   and a gold ring round its base emptying as the operation runs out; the Factory layer's card leads
   to the chain's target (`Memory.rooms[room].chain.target`) with its level and operated time, each
   input held against a run of it and the one being made now marked. The snapshot gives a power
   effect's power, level and length, and what a factory has made of each product (`madeOf`). See
   [ui.md](ui.md#world) and UC-10.3, UC-10.7 and UC-10.8; scene `scene_levelled_factory`.

## Open

- **Default launch.** Whether `./go-screeps -local` starts an industrial preset or keeps
  `Hivemind vs Raider` beside the industrial presets in the New World dialog. Recommended: keep it
  until `starter` runs an industrial economy.
