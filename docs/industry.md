# Shifting go-screeps from combat to industry

Plan for moving the centre of gravity of go-screeps from combat (`starter` vs. `raider`, raids,
strongholds) to industry: multi-resource harvesting, chemical and commodity production, inter-room
logistics, and market trading. Each phase carries the engine, Lua API, bot and viewer work it needs,
the [engine parity](engine-parity.md) fixes its features are the first to exercise, and the tests
that show it works. Phase 1 is broken down into ordered tasks; later phases are broken down when they
start.

**Status (2026-12-10):** Planned; nothing built. The viewer's part is use cases UC-10.1 to UC-10.10 in
[ui-use-cases.md](ui-use-cases.md). Four decisions are open (see Open); Phase 1 tasks name the one
they wait for.

## What already exists

The repository already has a substantial economic foundation; the gap is that nothing consumes
minerals or commodities, and the default match setup centres on fighting `raider` and NPC threats.

- **Energy & mineral extraction.** `internal/engine/minerals.go` (`tickMineral`, `tickExtractor`,
  `mineralHarvestCode`) implements mineral densities, 50,000-tick regeneration, and
  `StructureExtractor` cooldowns. The starter bot plans extractors and mineral containers
  (`bots/starter/planner.lua`) and mines minerals into storage (`bots/starter/roles.lua`
  `mineralHarvester`).
- **Multi-resource stores.** `Entity.Store` (`internal/engine/world.go`) and `AddStore`/`SubStore`
  (`internal/engine/resources.go`) handle arbitrary resource keys on creeps, containers, storage,
  tombstones and ruins.
- **Boost math and commodity constants.** `internal/engine/boosts.go` (`Boosts`,
  `CalcBodyEffectiveness`, `workBoostBonus`) implements every industrial and combat boost multiplier.
  `internal/engine/commodities.go` defines the four deposit types, bars and all four commodity
  chains (used only as stronghold ruin loot).
- **Renderer head start.** `internal/iso/renderer.go` (`sdfModels`) and
  `internal/iso/shaders/objects.go` (`kindNames`) include SDF models for `mineral`, `extractor`,
  `storage` and `terminal` (kind `15`), with `factory` aliased to `storage` (kind `7`).
- **Energy telemetry.** `EnergyLedger` (`internal/engine/outcomes.go`) and `EnergyFlows`
  (`internal/engine/energy_flows.go`) track room energy flows, drawn by the Energy layer
  (`internal/ui/energy_layer.go`).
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
  inventory); UC-10.5's minimap shipments.
- **Parity fixes it brings** (from [engine-parity.md](engine-parity.md)):
  - `store[res]` gives 0 for any known resource, not nil (`internal/lua/entity_wrap.go` `fillStore`
    sets only present keys, and the store metatable has only the capacity methods).
  - `transfer`, `withdraw` and `drop` return codes: an explicit amount above the store or the free
    space is ERR_NOT_ENOUGH_RESOURCES / ERR_FULL rather than OK clamped; a missing or unknown
    `resourceType` is ERR_INVALID_ARGS; a negative amount is ERR_INVALID_ARGS; withdraw by a full
    creep is ERR_FULL first (`internal/engine/creep_requests.go`, `internal/lua/api.go`).
  - `Game.map.getRoomLinearDistance` (parity D15).
  - A storage tick that sets its capacity by the room's RCL and ownership (parity §7.4).
  - `CONTROLLER_STRUCTURES`, `CONSTRUCTION_COST` and the terminal's constants (parity K7, K8).
  - `db.json` import of terminals (parity §7.7).

**Tasks, in order.** Each lists what it depends on, how it is tested, and the decision it waits for.

1. **Store and transfer parity.** `store[res]` gives 0 for every `RESOURCES_ALL` name; the
   `transfer`/`withdraw`/`drop` codes above. Tests: Lua scenario tests (`internal/lua/scenario.go`)
   for each code and for `store.H` on a container without H; the stock bots' behaviour tests
   (`cmd/sim-bench`) still pass. Depends on nothing.
2. **Room distance and constants.** `Game.map.getRoomLinearDistance`, `CONTROLLER_STRUCTURES`,
   `CONSTRUCTION_COST`, `STRUCTURE_TERMINAL`, `TERMINAL_*`, `MARKET_*`; LuaLS stubs in
   `bots/types/library/`. Tests: values against `@screeps/common` constants; distance across the
   W/E and N/S seams. Depends on nothing.
3. **Storage tick.** Capacity 0 below RCL 4 or without an owned controller, as
   `storages/tick.js`. Test: engine test downgrading a room with a full storage. Depends on nothing.
4. **Terminal structure.** `StructureTerminal` in `internal/engine/structures.go`,
   `ControllerStructures` (1 at RCL 6–8), `ConstructionCost`, hits, 300,000 store, cooldown,
   `db.json` import, `room.terminal`, Lua binding and stub. Tests: build at RCL 6 and not before;
   store limits; import round trip. Depends on 2.
5. **Global phase and `Terminal.send`.** A phase after every room's tick in `World.Step`
   (`internal/engine/processor.go`); `send(resourceType, amount, destination, description)` with the
   energy cost `ceil(amount * (1 - exp(-dist / 30)))`, cooldown and incoming/outgoing transactions;
   state in `WorldState` (`internal/engine/persist.go`). Tests: cost and cooldown against the
   reference formula; a send arrives the same tick in both orders of the two rooms; save and load
   keep transactions. Depends on 2 and 4.
6. **`Game.market`.** Per-user credits; orders (`createOrder`, `cancelOrder`, `changeOrderPrice`,
   `extendOrder`, `deal`) with the 5% fee and terminal cooldown; queries (`getAllOrders` with
   filters, `getOrderById`, `getHistory`, `calcTransactionCost`, `incomingTransactions`,
   `outgoingTransactions`); CPU charges in `internal/lua/cpu.go`, `getAllOrders` priced by orders
   returned. Tests: deal settles credits, resources and energy cost in the global phase; fee; an
   order with too little stock cannot deal; history rolls by day of ticks. Depends on 5.
7. **NPC market maker.** Buy orders for minerals and commodities, and sell orders for the base
   minerals, at prices that drift deterministically by resource and tick (hashed, as `mineralRandom`
   in `internal/engine/minerals.go`). Tests: same seed, same orders; orders refill after deals.
   Depends on 6. **Waits for the NPC market decision.**
8. **Mineral diversity.** `placeResources` (`internal/engine/room_generation.go`) guarantees every
   base mineral in each generated 5×5 area. Test: every seed in a sample of 200 gives all seven.
   Depends on nothing.
9. **Industry preset.** A New World preset (`internal/ui/match_presets.go`): invaders and
   strongholds off, colonies started mid-game with the structures `starter`'s planner would have
   built and a seeded storage. Tests: the preset's world has the RCL, structures and storage it
   says; `sim-bench` runs it. Depends on 4 and 8. **Waits for the pacing decision.**
10. **`starter` trades.** Plans the terminal in the storage hub; a hub hauler keeps the terminal's
    energy and minerals at targets; sells mineral surplus to the best buy order within an energy
    budget, and buys base minerals it lacks. Tests: `cmd/sim-bench` behaviour test on the industry
    preset in which `starter` earns credits and its terminal never stalls on energy. Depends on 1,
    6, 7 and 9.
11. **Benchmarks.** `ColonyOutput` (`internal/engine/outcomes.go`) and `sim-bench` report credits,
    minerals extracted and sold, market volume. Depends on 6.
12. **Viewer.** UC-10.1, 10.2, 10.3 (terminal), 10.4, 10.6, 10.9, 10.10 and the minimap shipments of
    10.5, each from mockups first. Depends on the engine task each shows.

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
- **Parity fixes it brings.** Boosted CARRY fatigue: `creepHeavyParts`
  (`internal/engine/movement.go`) counts 50 per loaded CARRY part and counts dead parts; with boosts
  a part holds more. Store capacity methods give nil rather than 0 for a resource a store cannot
  hold, which the lab's split store relies on (parity §3). Link timing and edge cases, for the hub
  hauler that uses links (parity §7.1). `db.json` import of labs.
- **Done when** `starter` runs a reaction chain and boosts creeps on the industry preset, and the
  boosted hauler's fatigue matches the reference.

## Phase 3 — Highways, deposits and factories

- **Engine.** Highway rooms (`x % 10 == 0 || y % 10 == 0`, no controller, no sources) in
  `World.GenerateRoom` (`internal/engine/room_generation.go`); `Deposit` (`silicon`, `metal`,
  `biomass`, `mist`) with harvest cooldown `ceil(0.001 * harvested^1.2)` and decay;
  `StructureFactory` (1 at RCL 7–8, 50,000 store, `level`, `cooldown`), the `COMMODITIES` table and
  `produce`. Factory levels 1–5 wait for the factory-tier decision.
- **Lua API.** `Deposit`, `StructureFactory`, `FIND_DEPOSITS`, `LOOK_DEPOSITS`, `DEPOSIT_*`,
  `COMMODITIES`.
- **Bots.** `starter` harvests highway deposits and runs factory recipes; an economic rival bot
  (a `merchant`) competes on the market, claims mineral rooms, contests deposits and undercuts
  orders, so combat becomes optional defence or late disruption.
- **Viewer.** UC-10.3 (factory, deposit), UC-10.7 (factory pipelines), UC-10.8 (factory and
  deposit models, production visuals); `sim-bench` reports compounds reacted, commodities produced
  and boost uptime.
- **Parity fixes it brings.** `CostMatrix` serialisation and `Memory._move` for hauling across
  rooms (parity §1); `db.json` import of factories and deposits. After this phase, re-check the
  intent CPU charge (parity C6) against industrial bots' many transfers and market calls.

## Phase 4 (optional) — Late-game parity

`StructureObserver` (`observeRoom`, so bots scan highways without parked scouts), Power Banks,
`StructurePowerSpawn` and `PowerCreep`, if full factory levels and power are wanted.

## Open

- **Pacing (blocks Phase 1 task 9).** Terminals need RCL 6 and factories RCL 7, tens of thousands
  of ticks from RCL 1. Choose mid-game start presets (pre-built RCL 5–6 colonies), scaled RCL
  upgrade costs (as `GCLMultiply` is scaled 20× in `internal/engine/controllers.go`), or both.
  Recommended: presets, which keep the engine's rules those of Screeps.
- **NPC market (blocks Phase 1 task 7).** How much liquidity NPCs give: commodity and mineral buyers
  only, as on the MMO; full bid and ask for energy and minerals; and whether prices respond to
  players' supply. Recommended: NPC buyers for minerals and commodities plus NPC sellers of the base
  minerals, at deterministically drifting prices; supply-driven prices later.
- **Factory tiers (blocks Phase 3).** Whether factory levels 1–5 wait for Power Creeps or follow a
  local rule (for example tiers by RCL), documented with the deliberate scalings in
  [engine-parity.md](engine-parity.md). Recommended: decide when Phase 3 starts.
- **Default launch.** Whether `./go-screeps -local` starts an industrial preset or keeps
  `Hivemind vs Raider` beside the industrial presets in the New World dialog. Recommended: keep it
  until `starter` runs an industrial economy.
