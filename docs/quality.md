# Code quality

The engineering state of go-screeps across the engine, the Lua runtime and strategies, the viewer and
renderer, tooling and tests: known defects with their reproductions, the coverage and complexity
baseline, and where the code should be separated to compose. The [Roadmap](README.md#roadmap) orders
the work in [Open](#open) with the features.

**Status (2026-12-17):** no reproduced defect is open; one suspected mismatch in picking is unchecked
(CQ-11). Lint and vet are clean and no function exceeds the complexity limit, but 81 sit at 14 or 15,
most of them switches on an object's type that every new structure must extend (CQ-25). Go statement
coverage was 72.8% on 2026-12-14; the renderer is the largest gap.

## Suspected defects

### Picking against drawing on a stack (CQ-11)

`internal/iso/renderer.go` `pickExtrusionBounds` adds each object's full height to a tile's stack;
`drawItems` and `drawRaisedCreep` raise the next object by 65% of each height, a factor each repeats.
Picking also takes the wall height without the per-tile variation `wallTopPx` (`internal/iso/wall_lift.go`)
draws, at most 0.45 px per unit of zoom. Whether either is a visible selection error is not checked: click
the top and sides of a stack on a wall tile in the running viewer before changing it.

Each type's height is set twice: `objectBoxMetrics` (picking, stacking and HP bars) and `sdfModels` (the
model drawn), and the two do not follow one scale (a spawn drawn 1.95 tall stands 10.5 per unit of zoom, a
tower drawn 1.90 tall 14.5). The power bank, power spawn, observer, deposit, link, extractor and keeper
lair are missing from `objectBoxMetrics` and take its 5.5 default, though drawn about as tall as the
controller, which it gives 17. One table for both, with a test that they agree, is part of CQ-11.

## Baseline

Line counts include comments and blank lines; test counts are function declarations, not subtests run.

| Source | Files | Lines |
| --- | ---: | ---: |
| Go excluding `_test.go` | 247 | 61,249 |
| Go tests | 208 | 30,212 |
| Lua outside scenarios | 49 | 14,560 |
| Lua scenarios | 16 | 2,525 |
| **Total** | **520** | **108,546** |

There are 746 Go tests, 72 Lua scenario tests, three Go benchmarks and no Go fuzz tests. Over 2,689
non-test Go functions and methods, counting branches, cases and short-circuit operators, the median
complexity is 4, the 95th percentile 12 and the maximum 15 (44 functions, 81 at 14 or 15), the
`gocyclo` limit in `.golangci.yml`.

| Largest files | Lines | Responsibilities to separate |
| --- | ---: | --- |
| `internal/lua/api.go` | 3,229 | Values, API registration, game state, rooms, actions and pathfinding |
| `internal/iso/renderer.go` | 3,141 | Projection, picking, visibility, animation and drawing |
| `bots/shared/roles.lua` | 2,520 | Creep roles, navigation and intelligence |
| `bots/shared/planner.lua` | 2,031 | Layout, road planning and construction placement |
| `internal/engine/world.go` | 1,790 | World lifecycle, players, entities and snapshots |
| `bots/shared/combat.lua` | 1,288 | Coordination and individual execution |
| `internal/engine/creep_requests.go` | 1,145 | Validation and application by intent family |
| `internal/lua/api_portability.go` | 948 | Compatibility bindings |

These eight hold about 21% of non-test, non-scenario Go and Lua lines. Phase 4's power spawn and
observer bindings went into `api.go`; only the power creep's have a file of their own
(`internal/lua/powercreeps.go`, with its own `pushCode` return helper where the rest of the API repeats
`PushingNext1` 95 times). Size points at mixed
responsibilities; moving code between files alone does not make it compose.

**Targets:** lint and vet clean and complexity at most 15 (enforced); a 95th percentile of 10, Go
coverage of at least 80% overall and 90% each in the engine and runtime, and two or fewer files over
1,000 lines (aims, not build rules).

## Coverage

**Go statement coverage was 18,930 of 26,006 statements (72.8%) on 2026-12-14**, each package counted
once from its own profile; `internal/engine`, `internal/lua`, `internal/iso` and `internal/ui` are as
measured on 2026-12-17. Coverage of embedding and shader-support Go does not measure Lua or HLSL execution.

| Package | Coverage | Package | Coverage |
| --- | ---: | --- | ---: |
| `bots` | 96.4% | `internal/iso/shaders` | 96.3% |
| `internal/ui/icons` | 94.2% | `internal/htn` | 93.3% |
| `internal/behave` | 93.3% | `internal/presets` | 92.2% |
| `internal/desktop` | 88.5% | `internal/engine` | 85.3% |
| `internal/lua` | 82.8% | `internal/ui` | 75.0% |
| `internal/screeps` | 51.7% | `cmd/sim-bench` | 36.5% |
| `internal/ui/widgets` | 32.3% | `internal/iso` | 22.3% |
| `cmd/go-screeps` | 0% | `cmd/scenario` | 0% |

The most uncovered statements are in `internal/iso/renderer.go` (1,420, a fifth of all),
`internal/lua/api.go` (271), `cmd/sim-bench/main.go` (233), `internal/engine/world.go` (183),
`internal/screeps/client.go` (175), `internal/ui/snapshot_dialog.go` (149) and `internal/ui/app.go`
(141).

The factory and deposit cards' rows and the shared `heroRow` and `resourceTable` have no coverage; the
power cards beside them are covered.

The UI tests need fonts: on a machine with none installed, font discovery fails and text layout panics
(CQ-05). Copying the Go TrueType fonts into `$XDG_DATA_HOME/fonts` is enough.

### Renderer

`ScreenToWorldTile` is at 86.3% and `pickExtrusionBounds` at 46.2%; `drawGround`, `drawItems` and
`drawRaisedCreep` have no direct coverage. Separating the calculation of a frame's visible objects,
positions and order from the calls that draw them makes it testable: projection round trips at each
yaw, the zoom limits, neighbouring rooms, occlusion, terrain cache invalidation and movement across
wall heights, building on `internal/iso/wall_lift_test.go`. Visible behaviour is confirmed with
deterministic reference scenes and by mouse in the running viewer.

### Bot behaviour and performance

`cmd/sim-bench/behaviour_test.go` `TestBotBehaviour` covers five generated matches and ten late-game
saves with oscillation, idle and wandering checks. It has no check for unexpected Lua errors and does
not compare work per 1,000 ticks (harvest, delivery, build progress, completions, upgrades, spawns),
missing essential roles, defensive response or survival. HTN calls and budget stops are not recorded
apart from VM failures. Comparable runs pin the save or seed, bot composition and ownership, tick count
and autosave interval; thresholds come from the spread of repeated runs.

The runner's step timing (`internal/lua/runner.go`) includes event logging, energy, finance,
manufacturing, traffic and flow recording inside `World`, so engine and monitoring costs cannot be
told apart. The 300 TPS goal at World Max is not confirmed by a sustained runner measurement; a
headless result alone does not establish it.

The three Go benchmarks cover intent queuing, world stepping and generation. A bot turn,
`refreshGame`, entity wrapping, `room:find`, path search, cached movement, save capture, room
snapshots, render preparation and spawn arbitration have none.

## Composability

- **Bot lifecycle.** `internal/lua/bot_slots.go` (`BotScript`, `PlaceBot`, `AttachBot`) is the common
  vocabulary, and the source-specific methods in `runner.go` share one checked path (`addBot`).
  When new simulations, restores, imports and benchmarks may create
  players or substitute scripts is one policy, shared by the viewer and `sim-bench`, with warnings and
  CLI output left at the entry points.
- **Strategy contracts.** The shared modules, room facts and two arbiters of [strategy.md](strategy.md)
  stay. The composer annotations (`bots/shared/compose.lua`) omit `requests`, `arbiter` and `spawns`
  and describe the earlier priority-based request shape; scoring needs, wants and reservations are not
  documented. `bots/shared/mix.lua` picks `harvester` even for a mix without the economy. Fallback
  roles, required handlers, arbiter names and required against optional facts are not validated at
  load time; the duplicate-role check is.
- **Strategy execution.** Role registry, population counts, arbitration, spawn execution and scheduling
  are one piece; the fixed and scoring arbiters cannot be tested apart from a whole tick. Each creep
  role's transitions belong in their own module, sharing navigation, logistics, targeting and
  intelligence, keeping per-tick state checks and reuse of valid assignments.
- **Lua API.** Bindings split by capability inside `internal/lua`: values, game, rooms, positions,
  creeps, structures, stores, movement, pathfinding and visuals, with registration easy to audit and
  allocations measured before any new abstraction on hot paths.
- **Renderer.** Camera, picking, visibility, terrain, ordered draw lists, objects, animation, overlays
  and effects separate, with frame orchestration left in the renderer and the engine and HTN still
  independent of the desktop framework.
- **Object types.** A new structure means editing 47 switches on an object's type (24 in the engine,
  9 in the viewer's cards, 8 in the renderer, 6 in the Lua API), and the lists have drifted:
  `entityHasStore` (`internal/lua/api.go`) names labs and terminals but finds factories and power
  spawns only through their capacity, and `dbObject.install` (`world.go`) keeps a list of its own. The
  type constants are spread over seven files. One table of structure kinds in the engine (store setup,
  has-store, look type, import class, Lua prototype) for the switches to read keeps them in step
  (CQ-25). The viewer repeats `"creep" || "powerCreep"` 20 times where the engine has
  `Entity.IsCreepLike`, and compares types to string literals 54 times beside 44 uses of the engine's
  constants.
- **Viewer reads of the snapshot.** 59 `Raw[...]` reads and 28 `float64` assertions in `internal/ui` and
  `internal/iso` decode fields by hand; capacities the engine owns are repeated (`iso/power.go` the power
  spawn's 100 and a bank's 5,000-tick decay, `iso/labs.go` a lab's 3,000, `ui/entity_card.go` 50 a CARRY
  part); store capacity is read in two places and the iso one reads `Raw["store"]` though
  `RoomObject.Store` holds it. Typed accessors on `screeps.RoomObject`, with capacities in the
  snapshot, give one reading (CQ-27). A switch on type in `entityDetails` adds a pointer field per
  card; labs are described apart from the other industry cards (`describeIndustryObject`).
- **Highway expeditions.** `bots/shared/powerbanks.lua` repeats `deposits.lua`: `reachBankRoom` is
  `reachDepositRoom` with a flee flag, and both have `stillWorked`, `HOSTILE_TICKS` and the recent-hostile
  check; the two `mod/` files require each other. A creep body is costed three ways: `Colony.bodyCost`,
  a local `bodyCost` in `compose.lua`, and `PowerBanks.cost` from a table of its own rather than
  `screeps.COST`. One expedition module and one body cost (CQ-26).
- **Kept code.** `internal/ui/bot_brain_card.go` and the inspector's `buildInspector` and
  `selectAndCenter` are kept for the dashboard storyboard, unused and excluded from the `unused` linter
  by path in `.golangci.yml`; they are built or deleted with that storyboard.

## Measuring

From the repository root, with fonts available:

```sh
go vet ./...
make lint
go run ./cmd/type-spacing
go test -count=1 -timeout 10m -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Not yet measured: a race-detector run, the picking check by mouse, and a sustained performance run.

## Open

IDs are stable. Effort: S small, M medium, L large. The [Roadmap](README.md#roadmap) places these among
the features; the [UI use cases](ui-use-cases.md) hold the viewer's product priorities.

| ID | Priority | Effort | Work, and how it is checked |
| --- | --- | --- | --- |
| CQ-05 | Must | S | Deterministic test fonts: UI tests pass on a machine with no system fonts. |
| CQ-06 | Should | S | Lua annotations and examples match both arbiters. |
| CQ-07 | Should | S | Package and aggregate Go coverage published in CI with one denominator. |
| CQ-08 | Should | S | Engine and monitoring timed apart; the phases account for the elapsed time. |
| CQ-09 | Should | M | Productivity and Lua-error checks in the controlled replays. |
| CQ-10 | Should | M | Repeatable hot-path benchmarks with allocation counts. |
| CQ-11 | Must | M | Renderer geometry, depth order, picking (the stack mismatch above) and cross-room visibility tested; one table of object heights for picking and drawing. |
| CQ-12 | Could | M | Fuzzing of save and Memory round trips, coordinates, paths and composition parsing; failing inputs kept. |
| CQ-13 | Should | M | Lua API bindings split by capability, with one error-return helper; API behaviour and benchmarks unchanged. |
| CQ-14 | Should | L | Frame preparation separated from drawing; reference scenes unchanged. |
| CQ-15 | Should | L | Creep roles extracted, with scenario tests for their state transitions. |
| CQ-16 | Should | M | Both arbiters extracted; decisions compared on identical room facts and requests. |
| CQ-17 | Should | M | Strategy dependencies validated at load; stock, custom and invalid mixes tested. |
| CQ-18 | Should | L | One simulation setup policy: viewer and benchmark agree on ownership and scripts for each restore mode. |
| CQ-19 | Could | L | Layout generation, road planning and placement separated; save and resume give a valid plan. |
| CQ-20 | Should | S | Coverage regression checks, once CQ-07 gives a stable baseline. |
| CQ-21 | Should | S | Scheduled race-detector runs with failure logs kept. |
| CQ-22 | Should | M | Scheduled benchmark comparisons on the CQ-10 fixtures. |
| CQ-23 | Could | L | Automated graphical comparison with fixed scenes, camera and documented tolerances. |
| CQ-24 | Should | M | Lua static analysis, once CQ-06 aligns the annotations. |
| CQ-25 | Should | M | One table of structure kinds that the engine's, API's and viewer's switches on type read; a test that each kind is in every list it needs. |
| CQ-26 | Should | M | One highway expedition module for deposits and power banks, and one body cost; their scenarios unchanged. |
| CQ-27 | Should | M | Typed snapshot accessors on `screeps.RoomObject`, capacities from the snapshot, and the engine's type constants and creep-like check in the viewer. |
