# Code quality

The engineering state of go-screeps across the engine, the Lua runtime and strategies, the viewer and
renderer, tooling and tests: known defects with their reproductions, the coverage and complexity
baseline, and where the code should be separated to compose. The [Roadmap](README.md#roadmap) orders
the work in [Open](#open) with the features.

**Status (2026-12-14):** no reproduced defect is open; one suspected mismatch in picking is unchecked
(CQ-11). Lint and vet are clean and no function exceeds the complexity limit. Go statement coverage is
72.8%; the renderer is the largest gap.

## Suspected defects

### Picking against drawing on a stack (CQ-11)

`internal/iso/renderer.go` `pickExtrusionBounds` adds each object's full height to a tile's stack;
`drawItems` and `drawRaisedCreep` raise the next object by 65% of each height. Picking also takes the
wall height without the per-tile variation `wallTopPx` (`internal/iso/wall_lift.go`) draws, at most
0.45 px per unit of zoom. Whether either is a visible selection error is not checked: click the top and
sides of a stack on a wall tile in the running viewer before changing it.

## Baseline

Line counts include comments and blank lines; test counts are function declarations, not subtests run.

| Source | Files | Lines |
| --- | ---: | ---: |
| Go excluding `_test.go` | 238 | 58,571 |
| Go tests | 192 | 27,517 |
| Lua outside scenarios | 46 | 13,412 |
| Lua scenarios | 14 | 2,252 |
| **Total** | **490** | **101,752** |

There are 677 Go tests, 62 Lua scenario tests, three Go benchmarks and no Go fuzz tests. Over 2,564
non-test Go functions and methods, counting branches, cases and short-circuit operators, the median
complexity is 4, the 95th percentile 12 and the maximum 15 (41 functions), the `gocyclo` limit in
`.golangci.yml`.

| Largest files | Lines | Responsibilities to separate |
| --- | ---: | --- |
| `internal/lua/api.go` | 3,129 | Values, API registration, game state, rooms, actions and pathfinding |
| `internal/iso/renderer.go` | 3,113 | Projection, picking, visibility, animation and drawing |
| `bots/shared/roles.lua` | 2,506 | Creep roles, navigation and intelligence |
| `bots/shared/planner.lua` | 1,992 | Layout, road planning and construction placement |
| `internal/engine/world.go` | 1,705 | World lifecycle, players and entities |
| `bots/shared/combat.lua` | 1,288 | Coordination and individual execution |
| `internal/engine/creep_requests.go` | 1,133 | Validation and application by intent family |
| `internal/lua/api_portability.go` | 948 | Compatibility bindings |

These eight hold about 22% of non-test, non-scenario Go and Lua lines. Size points at mixed
responsibilities; moving code between files alone does not make it compose.

**Targets:** lint and vet clean and complexity at most 15 (enforced); a 95th percentile of 10, Go
coverage of at least 80% overall and 90% each in the engine and runtime, and two or fewer files over
1,000 lines (aims, not build rules).

## Coverage

**Go statement coverage is 18,930 of 26,006 statements (72.8%)**, each package counted once from its
own profile. Coverage of embedding and shader-support Go does not measure Lua or HLSL execution.

| Package | Coverage | Package | Coverage |
| --- | ---: | --- | ---: |
| `bots` | 96.4% | `internal/iso/shaders` | 96.3% |
| `internal/ui/icons` | 94.2% | `internal/htn` | 93.3% |
| `internal/behave` | 93.3% | `internal/presets` | 92.2% |
| `internal/desktop` | 88.5% | `internal/engine` | 84.7% |
| `internal/lua` | 82.0% | `internal/ui` | 74.3% |
| `internal/screeps` | 51.7% | `cmd/sim-bench` | 36.5% |
| `internal/ui/widgets` | 32.3% | `internal/iso` | 19.0% |
| `cmd/go-screeps` | 0% | `cmd/scenario` | 0% |

The most uncovered statements are in `internal/iso/renderer.go` (1,433, a fifth of all),
`internal/lua/api.go` (268), `cmd/sim-bench/main.go` (233), `internal/engine/world.go` (185),
`internal/screeps/client.go` (175), `internal/ui/snapshot_dialog.go` (149) and `internal/ui/app.go`
(141).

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
| CQ-11 | Should | M | Renderer geometry, depth order, picking (the stack mismatch above) and cross-room visibility tested. |
| CQ-12 | Could | M | Fuzzing of save and Memory round trips, coordinates, paths and composition parsing; failing inputs kept. |
| CQ-13 | Should | M | Lua API bindings split by capability; API behaviour and benchmarks unchanged. |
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
