# Handoff: go-screeps, roadmap step 1

Written 2026-12-22. Code state: `991218c` on `main`, plus the docs commit that adds this file; pushed to
`origin` (Gitea) and `github`. The working tree is clean but for `skills/`, which stays untracked.

Read first: `docs/README.md` (Roadmap: goal, order of work), `docs/quality.md` (Open: the `CQ-` items),
`docs/htn.md` and `docs/strategy.md` for step 2.

## Needs the user's decision

| Question | Recommendation given | What waits on it |
|---|---|---|
| Record conformance results (SARIF, CTRF) from CI with `loom-cli`? | Yes. Until the runner has `loom-cli` and object-store credentials, keep the reports as build artifacts | The recording half of the contract bullet in step 1 |
| golua's `Millis` limit is wall-clock, and the contract wants deterministic tests | A generous limit (seconds, far above any real turn), as a backstop against hangs only | Nothing else |

Neither has been answered. Do not start on them as if they had.

## Where step 1 stands

| Item | State |
|---|---|
| loom contract | `.loom.yml` composes it; the wall-clock test bounds are gone. Recording results is not started |
| Sleeps in tests | 10 `time.Sleep` calls in `_test.go` files, in `internal/lua`, `internal/ui` and `internal/screeps`. Those that order events need an injected clock in the runner and the frame clock |
| CQ-20 coverage gate | Not started. CI already reports to UniTrack; the gate is UniTrack configuration, an indicator until seen to fail |
| CQ-24 Lua static analysis | Partly covered: `TestBotTypesMatchTheAPI` holds the definitions' names to the API. LuaLS does not run in CI, and types are unchecked |
| CQ-28 Lua coverage | Not started |
| CQ-18 one simulation setup policy | Not started |
| CQ-13 Lua API split | Not started |

Suggested next: CQ-24, because it needs no decision, the definitions were just corrected, and steps 2
to 4 are mostly Lua. CQ-20 is the smallest. Step 2 (builders and haulers planned with the HTN planner)
has no design yet, and no bot uses the planner.

## Finished on 2026-12-22

- `b6d09de`: `internal/lua/bot_types_test.go` compares `bots/types/library` with the running API by name,
  both ways. A class the API returns only from a new kind of call needs a sample in the test.
- gowaku fork PR 12 merged and tagged `v0.3.0-internetisalie.8`.
- `991218c`: go-screeps uses `.8` and the fork's autofocus, fitting scroll, wide dialog and split button.
  `widgets.FocusFirst` stays for `WideButton`: `interact.Pressable` has no autofocus.

## Rules that are easy to break

- Technical debt is reduced as work of its own, never inside a feature. No count files, exclusion
  lists or census lines kept by hand; the user rejected each.
- Check loom-base and UniTrack before inventing a process.
- gowaku comes through a `replace` in `go.mod`, the one accepted exception. The fork takes no Claude
  attribution, and its branches are rebased, never merged with `main`. Run go-screeps' tests against a
  fork branch before every push to its PR.
- Never write to `/tmp`. Before any Go command:
  `export GOTMPDIR=~/.cache/claude-scratch/gotmp TMPDIR=~/.cache/claude-scratch/gotmp`
- Long simulations and benchmarks run on a leased VM (`loom-cli vm acquire`, release it after).
- Docs hold current state and an Open section, no history.
- New viewer UI starts from mockups. The user checks Metal shaders on a Mac.

## Checking a change

`make fmt`, `make lint` (0 issues), `go vet ./...`, `go test ./...`. Run `internal/lua`, `bots`,
`cmd/sim-bench` and the rest as four parallel commands; `cmd/sim-bench` is the slowest, at about three
minutes uncached. Break the code on purpose to prove a new test can fail. Then commit and push to both
remotes without asking.

## Not established

- CI on `b6d09de` and `991218c` was not looked at; both passed lint and every test locally.
- The type definitions were not opened in an editor or run through LuaLS.
- The figures in `docs/quality.md` (coverage, file sizes, test counts) are from 2026-12-17 and were not
  measured again.
- Known, not fixed: after a split button's menu closes, Space reopens it (`docs/ui.md`, Open).
