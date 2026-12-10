# Shifting go-screeps from combat to industry

Proposal for moving the centre of gravity of go-screeps from combat (`starter` vs. `raider`, raids,
strongholds) to industry: multi-resource harvesting, chemical and commodity production, inter-room
logistics, and market trading. Covers what already exists, the work required across the engine, Lua
runtime, bots, renderer and viewer, the remaining engine parity gaps that become relevant once
industry is active, and a phased rollout.

**Status (2026-12-10):** Proposal. Not implemented; reflects the codebase as of commit `d4fa5ca` and
the audit in [engine-parity.md](engine-parity.md).

## What already exists

The repository already has a substantial economic foundation; the gap is that nothing currently
consumes minerals or commodities, and the default match setup centres on fighting `raider` and NPC
threats.

- **Energy & mineral extraction.** `internal/engine/minerals.go` (`tickMineral`, `tickExtractor`,
  `mineralHarvestCode`) implements mineral densities, 50,000-tick regeneration, and
  `StructureExtractor` cooldowns. The starter bot plans extractors and mineral containers
  (`bots/starter/planner.lua`) and mines minerals into storage (`bots/starter/roles.lua`
  `mineralHarvester`).
- **Multi-resource stores.** `Entity.Store` (`internal/engine/world.go`) and `AddStore`/`SubStore`
  (`internal/engine/resources.go`) handle arbitrary resource keys on creeps, containers, storage,
  tombstones and ruins.
- **Boost math and commodity constants.** `internal/engine/boosts.go` (`Boosts`,
  `CalcBodyEffectiveness`, `workBoostBonus`) already implements every industrial and combat boost
  multiplier (`harvest`, `build`, `repair`, `upgradeController`, `capacity`, `fatigue`, plus combat).
  `internal/engine/commodities.go` already defines the four deposit types, bars and all four
  commodity chains (currently used only as stronghold ruin loot).
- **Renderer head start.** `internal/iso/renderer.go` (`sdfModels`) and
  `internal/iso/shaders/objects.go` (`kindNames`) already include 3D SDF shaders for `mineral`,
  `extractor`, `storage` and `terminal` (kind `15`), with `factory` temporarily aliased to `storage`
  (kind `7`).
- **Energy telemetry.** `EnergyLedger` (`internal/engine/outcomes.go`) and `EnergyFlows`
  (`internal/engine/energy_flows.go`) already track and visualise room-level energy flows in the
  viewer (`internal/ui/energy_layer.go`).

## Engine work (`internal/engine`)

### Terminals (`StructureTerminal`)

- Add `StructureTerminal` to `internal/engine/structures.go`, `ControllerStructures` (1 at RCL 6–8),
  `ConstructionCost`, `StructureHits`/`StructureHitsMax` (`internal/engine/construction.go`), and
  `db.json` import (`internal/engine/world.go` `install`).
- 300,000 shared store capacity, 10-tick cooldown (`TerminalCooldown`), `room.terminal` binding.
- `Terminal.send(resourceType, amount, destination, description)` intent with the Screeps transfer
  energy cost formula `ceil(amount * (1 - exp(-dist / 30)))` based on linear room distance.
- Unlocks inter-colony resource balancing and market order settlement.

### Global tick phase and market (`Game.market`)

- `World.Step` (`internal/engine/processor.go`) currently runs per-room phases only; add a global
  phase after per-room ticks (matching Screeps `processor/global.js`) to process market intents and
  cross-room terminal transfers.
- Add per-user `Credits` and an order book (`Order`: buy/sell, resource, price, amount,
  remainingAmount, roomName, active state, creation tick) plus rolling `incomingTransactions` /
  `outgoingTransactions` and daily/windowed price history to `World` (`internal/engine/world.go`)
  and `WorldState` (`internal/engine/persist.go`).
- Implement `createOrder`, `cancelOrder`, `changeOrderPrice`, `extendOrder`, `deal`,
  `calcTransactionCost`, `getAllOrders`, `getOrderById`, and `getHistory`, including the 5% market
  fee and terminal cooldown rules.
- **NPC market maker (local-sim requirement).** A 2–4 bot local world will not sustain an active
  peer-to-peer market on its own. Add an NPC market controller that posts buy orders for commodities
  (mirroring Screeps' NPC commodity buyers) and optionally provides dynamic liquidity for energy and
  base minerals so trading strategies, arbitrage and production targets work out of the box. Keep
  random draws deterministic (hashed by key and tick, as in `internal/engine/minerals.go`
  `mineralRandom`) so replays stay reproducible.

### Labs and chemistry (`StructureLab`)

- Add `StructureLab` (3/6/10 at RCL 6/7/8), split store capacity (2,000 energy + 3,000 of a single
  mineral/compound), `mineralType` and `cooldown`.
- Add the `REACTIONS` and `REACTION_TIME` tables, plus `runReaction`, `reverseReaction`,
  `boostCreep` and `unboostCreep` intents with range-2 reaction geometry and lab cooldown ticking.
- Because `internal/engine/boosts.go` already executes boost effects, labs immediately let bots
  convert mined minerals into industrial multipliers (`XUHO2` harvesting, `XGH2O` upgrading,
  `XLH2O` building/repairing, `XKH2O` carry capacity, `XZHO2` fatigue).

### Factories and commodity chains (`StructureFactory`)

- Add `StructureFactory` (1 at RCL 7–8, 50,000 store, `level`, `cooldown`), the `COMMODITIES`
  recipe table (compressed bars, batteries, regional chains tiers 0–5), and `produce(commodity)`.
- **Factory levels without Power Creeps.** In Screeps, tier 1–5 factory recipes require a Power
  Creep using `PWR_OPERATE_FACTORY`. Decide between:
  - implementing Power Spawns, Power Banks and Power Creeps as well (largest scope), or
  - introducing a deliberate local-sim rule for factory levels (for example upgrading a factory's
    level with energy/credits or tying available tiers to RCL), documented alongside the existing
    deliberate scalings in [engine-parity.md](engine-parity.md).

### World generation: highways, deposits and mineral diversity

- `World.GenerateRoom` (`internal/engine/room_generation.go`) currently generates 2-source ordinary
  rooms and keeper/sector-centre rooms in a 5×5 neighbourhood (`internal/ui/session.go`
  `ensureNeighborhood`), with no highway rooms and no deposits.
- Add highway rooms (`x % 10 == 0 || y % 10 == 0`, no controller, no sources) and `Deposit`
  entities (`silicon`, `metal`, `biomass`, `mist`) with escalating harvest cooldown
  (`ceil(0.001 * harvested^1.2)`) and decay timers. Without highways and deposits, raw commodity
  inputs exist only as stronghold loot, pulling gameplay back toward combat.
- Guarantee mineral diversity across generated neighbourhoods: `placeResources`
  (`internal/engine/room_generation.go`) currently draws uniformly from all seven base minerals per
  room, which on a small map can leave key elements (`H`, `O`, `X`, etc.) unreachable.
- Optionally add `StructureObserver` (`observeRoom`) so bots can scan highway rooms for fresh
  deposits without keeping scouts parked in every corridor.

## Lua runtime and API (`internal/lua`, `bots/types`)

- Bind `StructureLab`, `StructureTerminal`, `StructureFactory`, `Deposit` (and `StructureObserver` /
  `StructurePowerSpawn` if included) in `internal/lua/api.go` (`initMetatables`) and
  `internal/lua/entity_wrap.go`.
- Expose `Game.market` and `room.terminal` in `refreshGame` (`internal/lua/api.go`).
- Export missing constants in `buildScreepsModule` (`internal/lua/api.go`): `STRUCTURE_*`,
  `RESOURCE_*` (ghodium, lab compounds, power/ops if added), `FIND_DEPOSITS`, `LOOK_DEPOSITS`,
  `REACTIONS`, `REACTION_TIME`, `COMMODITIES`, `LAB_*`, `TERMINAL_*`, `MARKET_*`, `DEPOSIT_*`,
  `CONTROLLER_STRUCTURES`, and `CONSTRUCTION_COST`.
- Bind `Game.map.getRoomLinearDistance` (`internal/lua/api.go` — currently missing per parity row
  D15), which bots need to evaluate terminal transfer costs and market spreads.
- Add metered CPU charges in `internal/lua/cpu.go` for market queries (especially `getAllOrders`),
  deals, terminal sends, lab reactions and factory production.
- Update LuaLS stubs in `bots/types/library/` and `sim.*` scenario helpers in
  `internal/lua/scenario.go` (for placing labs, terminals, factories, deposits, credits and market
  orders in scenario tests).

## Bots, presets and benchmarks (`bots/`, `cmd/sim-bench`)

- **Upgrade `starter` (or add an `industrialist` bot):**
  - Extend `bots/starter/planner.lua` to place `terminal` and `factory` in the storage hub and a
    10-lab stamp (2 input labs within range 2 of 8 output labs).
  - Add a hub manager / multi-resource hauler moving minerals, compounds, bars and energy among
    storage, terminal, factory and labs.
  - Add production schedulers (lab reaction queue, factory recipe queue), inter-room terminal
    balancing, market trading (selling surpluses, buying missing base minerals), and highway
    deposit harvesting.
- **Economic rival bots.** Complement or replace `raider` with an economic competitor (e.g. a
  `merchant` or `syndicate` bot) that competes on the same market, claims scarce mineral rooms,
  contests highway deposits and undercuts orders. Combat shifts from the default objective to
  optional defense or late-game disruption.
- **Match presets.** Add industry-first presets to `internal/ui/match_presets.go` (`matchPresets`)
  with invaders and strongholds off by default, guaranteed mineral diversity, highway access, and
  optional mid-game starts (e.g. RCL 5–6 starter colonies) so production and trading begin quickly.
- **Benchmarks.** Extend `ColonyOutput` (`internal/engine/outcomes.go`) and `cmd/sim-bench`
  reporting beyond energy/spawns/raid waves to measure credits earned, minerals extracted,
  compounds reacted, commodities produced, market volume and boost uptime.

## Renderer and viewer UI (`internal/iso`, `internal/ui`)

The viewer's part is tracked as use cases UC-10.1 to UC-10.10 in
[ui-use-cases.md](ui-use-cases.md), each with its priority and the phase it waits for.

- **3D shaders.** Author and compile (`make shaders`) distinct SDF models in
  `internal/iso/shaders/objects.hlsl` and `internal/iso/shaders/objects.go` for `lab`, `factory`
  (currently reusing `storage` kind `7`), and `deposit` (plus `observer` if added). Add action
  visuals for lab reactions, factory production ticks and terminal transfers.
- **Market & Industry page/panel.** Add a view showing the live order book, price history, bot
  credit/net-worth leaderboard, empire-wide resource and commodity inventory, and active lab and
  factory pipelines.
- **Generalised resource flows.** Extend the Energy layer (`internal/ui/energy_layer.go`,
  `internal/iso/energy.go`) to display mineral and commodity flows inside a room and inter-room
  terminal shipments on the minimap and Colonies sector map.
- **De-emphasise combat chrome:**
  - Add industrial `WorldEvent` kinds (`trade`, `produce`, `extract`) alongside `"combat"`,
    `"raid"`, `"build"`, `"rcl"` and `"danger"` in `internal/engine/world.go`.
  - Surface Credits (+/tick) and key stockpiles in the top bar (`internal/ui/tactical.go`) and
    Colonies cards (`internal/ui/dashboard_card.go`) instead of Threat and Raid Target.
  - Extend `internal/ui/entity_card.go` for lab, factory, terminal and deposit properties.
  - Add industrial sandbox tools (seed resource stockpiles, spawn deposits, inject NPC market
    orders/shocks) to `internal/ui/sandbox_menu.go` alongside `Send test raid`.

## Remaining engine parity gaps relevant to industry

From [engine-parity.md](engine-parity.md), several gaps that are currently marked `low` impact
because nothing uses minerals or boosts become important once industry is the main loop:

| Gap | Reference / current Go location | Why it matters for industry |
| --- | --- | --- |
| Absent production & trade subsystems | `StructureLab`, `StructureTerminal`, `StructureFactory`, `Game.market`, `Deposit`, `StructureObserver`, `StructurePowerSpawn`, `PowerCreep`, global phase (`internal/engine/processor.go` `Step`, `internal/engine/structures.go`) | Core missing mechanics: no mineral sinks, no player boosting, no inter-room transport, no market, no highway deposits. |
| `store[res]` returns `nil` for absent resources | `internal/lua/entity_wrap.go` `fillStore` (parity §3) | Reference JS `Store` returns `0` for any known resource. Multi-resource bots checking `store[RESOURCE_H] > 0` will hit Lua nil-comparison errors unless fixed. |
| `Store` capacity methods return `0` instead of `nil` for unsupported resources | `internal/engine/resources.go` `Capacity`/`UsedCapacity`/`FreeCapacity`, `internal/lua/api.go` (parity §3) | Split-capacity structures like `StructureLab` (energy vs. one mineral) rely on distinguishing "0 free right now" from "cannot hold this resource". |
| Boosted `CARRY` fatigue calculation | `internal/engine/movement.go` `creepHeavyParts` (parity §1) | Currently assumes flat 50 capacity per CARRY part (and counts dead CARRY parts). Harmless while only NPCs had boosts; becomes a live bug once players boost haulers with `KH`/`KH2O`/`XKH2O`. |
| `transfer`, `withdraw` and `drop` edge-case validation | `internal/engine/creep_requests.go`, `internal/lua/api.go` (parity §3) | Missing `resourceType` defaults to `energy` instead of `ERR_INVALID_ARGS`; explicit amounts above store or free capacity clamp and return `OK` instead of `ERR_NOT_ENOUGH_RESOURCES` / `ERR_FULL`; `withdraw` checks `NOT_ENOUGH_RESOURCES` before `FULL` and `pickup` checks `NOT_IN_RANGE` before `FULL`. Multi-resource haulers that pass exact batch amounts or branch on return codes behave differently from Screeps. |
| `Game.map.getRoomLinearDistance` missing | `internal/lua/api.go` (parity D15) | Required by bots to compute `Terminal.send` energy costs and compare market orders across rooms. |
| Missing `RESOURCE_*` and tuning constants | `internal/lua/api.go` `buildScreepsModule` (parity K6, K8) | `G` (ghodium), all lab compounds, `power`, `ops`, `REACTIONS`, `REACTION_TIME`, `COMMODITIES`, `CONTROLLER_STRUCTURES` and `CONSTRUCTION_COST` are absent from the exported `screeps` module. |
| `StructureStorage` tick handler missing | `internal/engine/processor.go` `tickRoomEntity` (parity §7.4) | Storage keeps 1,000,000 capacity even if its room drops below RCL 4 or loses controller ownership; reference `storages/tick.js` sets capacity to 0. |
| Link transfer edge cases & tick stage | `internal/engine/links.go`, `internal/engine/processor.go` (parity §7.1) | Links run after all creep intents (a creep cannot withdraw energy received by a link in the same tick), clamp explicit amounts instead of returning `ERR_NOT_ENOUGH_ENERGY`/`ERR_FULL`, keep the first transfer on double-call rather than the last, and emit no `actionLog` transfer beam. |
| `db.json` import drops industrial entities | `internal/engine/world.go` `install` (parity §7.7) | Importing a Screeps server dump silently drops labs, terminals, factories, observers, deposits, power banks and power spawns. |
| `CostMatrix` serialisation & `Memory._move` | `internal/lua/api.go`, `internal/lua/move_route.go` (parity §1) | Minor, but relevant for multi-room logistics bots that cache room cost matrices across highway/remote hauling routes. |
| Intent CPU charging (`chargeIntent` = 20 units vs. 0.2 CPU) | `internal/lua/cpu.go` (parity C6, deliberate divergence) | Industry-heavy empires issue many per-tick transfers, reactions and market calls; calibrated charges will need a fresh check once industrial bots are running. |

## Recommended phases

1. **Phase 1 — Terminal, Market and Industrial Presets.** Implement `StructureTerminal`, the global
   tick phase, `Game.market` with an NPC market maker, `Game.map.getRoomLinearDistance`, `store[res]`
   zero-defaulting, mineral-diverse room generation, and an industry-focused preset. Gives mined
   minerals immediate value and enables trading without waiting for full production chains.
2. **Phase 2 — Labs and Boosted Economy.** Implement `StructureLab` (`runReaction`,
   `reverseReaction`, `boostCreep`, `unboostCreep`), fix boosted `CARRY` fatigue, add the lab SDF
   shader, and extend `starter` with a lab cluster planner, hub hauler and boosted economy roles.
3. **Phase 3 — Highways, Deposits, Factories and UI.** Add highway rooms, `Deposit` harvesting,
   `StructureFactory` and commodity chains, factory/deposit SDF shaders, an economic rival bot,
   industrial `sim-bench` metrics, and the Market & Industry UI page.
4. **Phase 4 (optional) — Late-game Screeps Parity.** Add `StructureObserver`, Power Banks,
   `StructurePowerSpawn` and `PowerCreep` if full vanilla Screeps factory-level and power mechanics
   are desired.

## Open

- **Pacing / time to RCL 6–8.** Minerals and terminals unlock at RCL 6 and factories at RCL 7,
  requiring tens of thousands of ticks from RCL 1. Decide whether to rely on mid-game start presets
  (pre-built RCL 5–6 colonies), scale RCL upgrade costs (as `GCLMultiply` is already scaled 20× in
  `internal/engine/controllers.go`), or both.
- **Factory tiers vs. Power Creeps.** Decide whether factory levels 1–5 wait for Power Creeps or
  adopt a deliberate local-sim progression rule.
- **NPC market design.** Decide how aggressive NPC liquidity should be (commodity-only sinks like
  Screeps MMO vs. full bid/ask curves for energy and raw minerals) and whether market prices respond
  to player supply/demand.
- **Combat as opt-in.** Decide whether default launch (`./go-screeps -local`) switches to an
  industrial preset or keeps `Hivemind vs Raider` alongside new industrial presets in the New World
  dialog.
