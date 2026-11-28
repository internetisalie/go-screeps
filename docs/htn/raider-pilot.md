# Using the budgeted planner

`require('htn')` provides immutable Go-backed task handles in a bot VM. Define them when loading a module. Call `plan` during a tick, using a fresh snapshot of integer facts. Methods are ordered task arrays. Preconditions are inclusive minimums (absent facts start at zero); effects add to a speculative copy. The interface is declarative, so a method cannot issue game intents during search.

```lua
local htn = require('htn')
local large = htn.primitive('spawn', {energy=400}, {energy=-400}, {budget=400})
local small = htn.primitive('spawn', {energy=250}, {energy=-250}, {budget=250})
local replacement = htn.primitive('reserve', {energy=200}, {})
local goal = htn.compound('prepare', {large, replacement}, {small, replacement})
-- In the tick loop:
local steps = htn.plan(goal, {energy=500}) -- spawn(budget=250), reserve
```

Only complete sequences of `{name, args}` records are exported. `nil` means there is nothing new to commit. Exhausting the slice cancels the child context; Lua does not need to decode a budget error. A structural limit or malformed definition raises an error. `internal/lua/htn.go` sets the per-call ceilings (50,000 CPU units, 8 ms) and execution reserves (20,000 units, 2 ms). Each call uses what remains of the tick, not a fresh tick budget.

## Raider pilot (retired)

The raider no longer uses the planner: its two-squad choice is a fixed affordability rule in `bots/raider/raid.lua` with the same results. The comparison below is historical.

`bots/raider/raid.lua` compares a supported three-creep squad with a cheaper two-creep squad across two forecast spawn-energy refills. It records a complete composition in room memory. Colony spawning checks current energy and prioritizes a replacement when a harvester is near expiry; combat launches when the required members are observed. A changed target or spendable capacity invalidates the cached choice.

Compare the policies under the same starting conditions:

```sh
go run ./cmd/sim-bench -seed 42 -known-raid-target -ticks 3000 -report 3000
go run ./cmd/sim-bench -seed 42 -known-raid-target -ticks 3000 -report 3000 -legacy-raid
```

Observed 3,000-tick runs:

| Seed | Policy | Waves launched | Harvester shortfalls | HTN calls / methods | Planning CPU units | Budget stops |
|---|---|---:|---:|---:|---:|---:|
| 42 | Legacy | 3 | 2 | — | — | — |
| 42 | HTN pilot | 2 | 0 | 8 / 16 | 1,172 | 0 |
| 43 | Legacy | 4 | 1 | — | — | — |
| 43 | HTN pilot | 4 | 0 | 7 / 14 | 925 | 0 |

A shortfall counts a transition below an already-established harvester target, excluding bootstrap. These are whole-policy comparisons, including the pilot's earlier replacement timing. Waves launched measure assembly, not combat wins. Matching the terrain seed does not guarantee identical trajectories.
