# Code quality

The engineering state of go-screeps across the engine, the Lua runtime and strategies, the viewer and
renderer, tooling and tests: known defects with their reproductions, the coverage and complexity
baseline, and where the code should be separated to compose. The [Roadmap](README.md#roadmap) orders
the work in [Open](#open) with the features.

**Status (2026-12-17):** no reproduced defect is open. Lint and vet are clean and no function exceeds the complexity limit, but 78 sit at 14 or 15. Go statement
coverage is 75.2% by the unit and UI tests (`make coverage`, run by CI on every push); the renderer is the largest gap.

## Baseline

Line counts include comments and blank lines; test counts are function declarations, not subtests run.

| Source | Files | Lines |
| --- | ---: | ---: |
| Go excluding `_test.go` | 247 | 61,249 |
| Go tests | 208 | 30,212 |
| Lua outside scenarios | 49 | 14,560 |
| Lua scenarios | 16 | 2,525 |
| **Total** | **520** | **108,546** |

There are 746 Go tests, 72 Lua scenario tests, eight Go benchmarks and no Go fuzz tests. Over 2,689
non-test Go functions and methods, counting branches, cases and short-circuit operators, the median
complexity is 4, the 95th percentile 12 and the maximum 15 (44 functions, 81 at 14 or 15), the
`gocyclo` limit in `.golangci.yml`.

| Largest files | Lines | Responsibilities to separate |
| --- | ---: | --- |
| `internal/iso/renderer.go` | 3,053 | Projection, picking, visibility, animation and drawing |
| `bots/shared/planner.lua` | 2,031 | Layout, road planning and construction placement |
| `internal/engine/world.go` | 1,786 | World lifecycle, players, entities and snapshots |
| `bots/shared/roles.lua` | 1,352 | Creep roles other than haulers and builders |
| `bots/shared/combat.lua` | 1,291 | Coordination and individual execution |
| `internal/engine/creep_requests.go` | 1,137 | Validation and application by intent family |

These six hold about 15% of non-test, non-scenario Go and Lua lines. Size points at mixed
responsibilities; moving code between files alone does not make it compose.

**The Lua API** has a file per capability, `internal/lua/*_api.go`: each holds its objects' methods and
registers them (`init…MT`, or a builder such as `newMap`), and `api.go` only puts them together. A new method
goes in its capability's file. `values.go` has what they share: argument checks, `selfID` for the object a
method was called on, and `pushCode`, the one way to return a result code.

**Targets:** lint and vet clean and complexity at most 15 (enforced); a 95th percentile of 10, Go
coverage of at least 80% overall and 90% each in the engine and runtime, and two or fewer files over
1,000 lines (aims, not build rules).

## Coverage

**Go statement coverage is 75.3% (2026-12-22)** by the unit and UI tests; the integration tests are not
counted. `make test-unit` and `make test-ui` always run with coverage, into `coverage-unit.out` and
`coverage-ui.out`, and write their results as `go test -json` to `test-unit.json` and `test-ui.json`
(`make test-integration` writes `test-integration.json`); `cmd/test-output` prints them as plain
`go test` would. `make coverage` runs no tests: it joins the two profiles, which cover disjoint packages,
into `coverage.out`, and writes `coverage.txt`, a line a package and the total; a package with no tests
counts at 0%. In CI each test job uploads its files, and the `coverage` job, after all three, merges
them, keeps `coverage.out` and `coverage.txt` as an artifact, and sends every job's results and the
coverage to UniTrack (`unitrack.internetisalie.net`, project `internetisalie/go-screeps`), failed runs
included. Coverage of embedding and shader-support Go does not measure HLSL execution.

**Lua line coverage of the bots is 84.3% (2026-12-22)**, the scenarios and type definitions not counted:
the lines run by the unit tests, the Lua scenario tests among them, but not the UI or integration tests.
The largest gaps are `combat.lua` (44.1%), `mod/raid.lua` (66.7%), `defense.lua` (69.9%) and `roles.lua`
(75.4%). Under `make test-unit` the `TestMain` of `bots`, `internal/lua`, `internal/presets` and
`cmd/sim-bench` records each line that runs through golua's debugger (`internal/luacover`), into
`coverage-lua/`; it charges the bots no CPU. `make coverage` joins them (`cmd/lua-coverage`) into
`coverage-lua.lcov`, against the lines golua compiles code for, and adds a line a file and the total to
`coverage.txt`; UniTrack gets the report with the Go one.

**The coverage gate** is the `coverage` job's last step: `make coverage-gate` prints UniTrack's verdict on the
run just sent, and the job fails when the gate does. The rules are UniTrack's defaults: line coverage, Go and
Lua together, at most 1 point below the last run on `main`, and no test failing that passed there. With no
verdict to read, as when UniTrack is down, the step says so and passes. CI reads the verdict without a token,
so the project is public in UniTrack.

| Package | Coverage | Package | Coverage |
| --- | ---: | --- | ---: |
| `bots` | 96.4% | `internal/screeps` | 51.7% |
| `internal/iso/shaders` | 96.3% | `internal/ui/widgets` | 35.4% |
| `internal/ui/icons` | 94.2% | `internal/iso` | 31.1% |
| `internal/htn` | 93.3% | `cmd/sim-bench` | 29.9% |
| `internal/behave` | 93.3% | `internal/ui/style` | 0.0% |
| `internal/presets` | 92.2% | `internal/screeps/screepstest` | 0.0% |
| `internal/desktop` | 88.5% | `cmd/type-spacing` | 0.0% |
| `internal/engine` | 85.5% | `cmd/scenario` | 0.0% |
| `internal/lua` | 84.0% | `cmd/go-screeps` | 0.0% |
| `internal/ui` | 75.2% | `bots/shared` | 0.0% |
| `cmd/test-output` | 72.3% | | |

The most uncovered statements are in `internal/iso/renderer.go` (1,243), `cmd/sim-bench/main.go` (240),
`internal/screeps/client.go` (175), `internal/engine/world.go` (174), `internal/ui/app.go` (152) and
`internal/ui/world_surface.go` (111).

The factory and deposit cards' rows and the shared `heroRow` and `resourceTable` have no coverage; the
power cards beside them are covered.

The UI tests set text in the Go fonts (`testFonts` in `internal/ui/main_test.go` and
`internal/ui/widgets/fonts_test.go`), so they pass on a machine with no fonts installed.

### Renderer

A frame is prepared before it is drawn (`renderFrame.prepare`): the rooms in view, each tile's objects
and the objects standing up from the ground in drawing order, with each creep raised onto the stack it
stands on. Tests check that order at three yaws, which neighbouring rooms are prepared, and where their
objects go (`internal/iso/frame_test.go`). Each type's model and box are one row of `objectModels`
(`internal/iso/models.go`): the quad the shader draws in, and the model's drawn height and width,
measured in the viewer. Picking, stacking and the bars over objects read the box through one stack
calculation (`internal/iso/stack.go`), and picking takes a wall's drawn top, so a click is on a tile up to
its drawn top and not above (`internal/iso/pick_test.go`, and by mouse on a creep on a container).

The measured heights are checked only against the quad they are drawn in; a change to a model in
`objects.hlsl` needs its row measured again. A moving creep is drawn between tiles but picked on the tile
its snapshot gives. Drawing itself (`drawGround`, `drawItems`, the shaders) is still checked only by eye,
and the projection's zoom limits and terrain cache invalidation have no tests.

### Bot behaviour and performance

`cmd/sim-bench/behaviour_test.go` `TestIntegrationBotBehaviour` covers five generated matches and ten late-game
saves. Besides the oscillation, idle and wandering checks, it fails on any turn that ends in a Lua
error or is cut short for CPU, and on a player whose energy harvested or spent per 1,000 ticks falls
under 80% of `cmd/sim-bench/testdata/behaviour-baseline.json`. The replays repeat exactly, so the 80% is
the regression allowed, not a spread of runs; a change meant to trade output away rewrites the baseline
with `-update-behaviour`. Skipping a third of creep turns drops every replay to 30–70% of its baseline;
one Lua error or one runaway turn in 3,000 fails it. Missing essential roles, defensive response and
survival are not checked, and HTN calls are not recorded.

Where a local tick's time goes (`sim-bench -preset industry -ticks 3000 -tick-timings 1000`, 20 cores,
2026-12-17): 2.7–3.5 ms a tick, of which the bots take 2.0–2.7 ms, the engine (`world`, `World.Step`)
0.54–0.63 ms, the runner's monitoring (`monitor`: world events into the bot logs, energy, finance,
manufacturing, traffic and flows) 110–145 µs, the viewer summaries 77–91 µs, and 3–5 µs is unaccounted
(`between`). The runner's phases sum to each tick's elapsed time (`TickSample`). Monitoring is about a
fifth of the engine's time, most of it manufacturing. Inside `World.Step`, the outcome recorders and the
room event log are under 1% of the engine. The 300 TPS goal at World Max is not confirmed by a sustained runner measurement; a
headless result alone does not establish it.

`make bench` runs the Go benchmarks six times each into `bench.txt` and prints benchstat's median and
spread; two commits compare with `benchstat old.txt bench.txt`. Over repeated runs on one machine the
times vary by 1–9% and the allocation counts not at all. Intent queuing, world stepping and generation
run on generated worlds; the hot paths (`internal/lua/hot_path_bench_test.go`) start from a committed
late-game save, seed 1's starter 50,000 ticks in, with its bots and Memory:

| Benchmark | What one op is | Median (20 cores) | Allocations |
|---|---|---|---|
| `Ticks` | 100 local ticks, with each phase's time per tick as a metric | 374 ms: bots 2.9 ms, engine 0.53 ms, monitoring 0.15 ms a tick | 639k |
| `EngineSteps` | 100 engine steps with no bots | 33 ms | 56k |
| `RefreshGame` | the starter's Game table, built at the start of each turn | 391 µs | 1,389 |
| `SearchPath` | a path in the home room from the spawn to the controller or a source | 10–39 µs | 3–6 |
| `RoomFind` | 5,000 `room:find` calls from Lua through the console | 380–1,500 ns a call | 2.5–4.6 a call |

Cached movement, save capture, room snapshots, render preparation and spawn arbitration have none.

## Composability

- **Bot lifecycle.** `internal/lua/bot_slots.go` (`BotScript`, `PlaceBot`, `AttachBot`) is the common
  vocabulary, and the source-specific methods in `runner.go` share one checked path (`addBot`).
  When new simulations, restores, imports and benchmarks may create
  players or substitute scripts is one policy, shared by the viewer and `sim-bench`, with warnings and
  CLI output left at the entry points.
- **Strategy contracts.** The shared modules, room facts and two arbiters of [strategy.md](strategy.md)
  stay. The annotations at the top of `bots/shared/compose.lua` are the contract for both arbiters,
  each module is typed `StrategyModule`, `docs/strategy.md` quotes the annotations verbatim and every
  fact a bot uses is a field of `RoomFacts` (`bots/annotations_test.go`). LuaLS and luacheck check all
  the bots' Lua in CI, LuaLS against its annotations (`make lint-lua`).
  `Compose.bot` checks a composition against them before building it
  (`bots/shared/compose_check.lua`): field types, unknown role and composition fields, each role's
  body and run (and priority under the fixed order), the arbiter's name, a default role some module
  owns, one owner per role and one provider per fact, and every fact or role a module `needs` in the
  mix. All problems come in one error when the bot loads (`bots/compose_check_test.go`).
- **Strategy execution.** The fixed and scoring arbiters decide apart from the bot
  (`bots/shared/arbiter.lua`): each takes a room's situation and returns its spawns and status, and
  `bots/arbiter_test.go` compares their decisions on the same situations; `compose.lua` keeps the
  role registry, population counts, spawn execution and scheduling. Each creep
  role's transitions belong in their own module, sharing navigation, logistics, targeting and
  intelligence, keeping per-tick state checks and reuse of valid assignments.
- **Lua API.** Bindings split by capability inside `internal/lua`: values, game, rooms, positions,
  creeps, structures, stores, movement, pathfinding and visuals, with registration easy to audit and
  allocations measured before any new abstraction on hot paths.
- **Renderer.** Camera, picking, visibility, terrain, ordered draw lists, objects, animation, overlays
  and effects separate, with frame orchestration left in the renderer and the engine and HTN still
  independent of the desktop framework.
- **Object types.** Each structure type is a row of `StructureKinds` (`internal/engine/structure_kinds.go`):
  its STRUCTURE_ constant, cost, hits, controller limits, store, decay, whether the world places it,
  whether it is an obstacle and whether building or losing it is logged. The engine's cost, hits and
  limit maps, store set-up on building and import, obstacle checks, imports and the energy field read
  it, as do the Lua API's `STRUCTURE` constants, has-store check and default prototype, and the viewer's
  tile costs. Tests check the table against the reference's obstacle list, that each type has a Lua
  prototype, a model and an icon, and that building and importing give the same store. What a type
  does each tick, its snapshot fields, its Lua fields and its card are still switches on its type,
  since each is behaviour of its own. The viewer repeats `"creep" || "powerCreep"` 20 times where the
  engine has `Entity.IsCreepLike`, and compares types to string literals beside the engine's
  constants (CQ-27).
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

From the repository root, as CI runs them:

```sh
make vet lint fmt-check
make test-unit test-ui test-integration   # each writes test-<kind>.json; unit and UI also coverage
make coverage   # after test-unit and test-ui: coverage.out, and coverage.txt by package
make race       # every test under the race detector, test-race.json; CI runs it nightly
```

**Every lint, vet and test result is a report** in `reports/`, SARIF for the linters and CTRF for the tests,
under the names `loom-cli` gives them (`lint.luacheck.sarif.json`, `unit.ui.ctrf.json`). golangci-lint writes
its own; `cmd/lint-sarif` runs the linters that cannot, and `cmd/test-output` writes the tests'. A linter that
could not run is recorded as an unsuccessful invocation, and a package that does not compile or a test that
never ended as a failure, so a broken run never reads as clean. CI's `conformance` job keeps all eight as the
artifact `go-screeps-conformance-<commit>`, failed runs included, and fails when one is missing
(`make conformance`). On main, `scripts/store-conformance.sh` also puts them in loom's object store, where
`loom-cli artifact resolve --commit <commit>` finds them; a commit's first record stays. Use `make -k` to have every linter run when an earlier one has findings.

**Tests do not wait on the real clock.** A test of code that runs on time goes in a `testing/synctest`
bubble, where `time.Sleep` moves a fake clock and `synctest.Wait` lets what is due finish (the runner's loop,
the frame clock). One with a real network or window waits for the event itself: the client's or the
debugger's change callback, or `gowakutest`'s `WaitUntil`. A real timeout only fails a hung test. The viewer's
live refresh does not run under `gowakutest` (it uses `gowaku.Post`), so a UI test steps the ticks it needs.

Not yet measured: the picking check by mouse, and a sustained performance run.

## Open

IDs are stable. Effort: S small, M medium, L large. The [Roadmap](README.md#roadmap) places these among
the features; the [UI use cases](ui-use-cases.md) hold the viewer's product priorities.

| ID | Priority | Effort | Work, and how it is checked |
| --- | --- | --- | --- |
| CQ-12 | Could | M | Fuzzing of save and Memory round trips, coordinates, paths and composition parsing; failing inputs kept. |
| CQ-14 | Should | L | Frame preparation separated from drawing; reference scenes unchanged. |
| CQ-15 | Should | L | Creep roles extracted, with scenario tests for their state transitions. |
| CQ-19 | Could | L | Layout generation, road planning and placement separated; save and resume give a valid plan. |
| CQ-22 | Should | M | Scheduled benchmark comparisons (`make bench`) against a kept baseline. |
| CQ-23 | Could | L | Automated graphical comparison with fixed scenes, camera and documented tolerances. |
| CQ-26 | Should | M | One highway expedition module for deposits and power banks, and one body cost; their scenarios unchanged. |
| CQ-27 | Should | M | Typed snapshot accessors on `screeps.RoomObject`, capacities from the snapshot, and the engine's type constants and creep-like check in the viewer. |
