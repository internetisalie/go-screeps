package main

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"slices"
	"sync"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// The replays repeat exactly: the same seed or save, bots and ticks give the same energy every run.
// So the floor is not a spread of runs. It is how far a bot change may lower a replay's output
// before the test calls it a regression. A change meant to trade output away rewrites the baseline:
//
//	go test ./cmd/sim-bench -run TestIntegrationBotBehaviour -update-behaviour
const (
	productivityFloor     = 0.8
	behaviourBaselineFile = "testdata/behaviour-baseline.json"
)

var updateBehaviour = flag.Bool("update-behaviour", false, "rewrite "+behaviourBaselineFile+" from this run")

// output is one player's energy per 1,000 ticks over a replay, from the engine's ledger: harvested
// from sources, and spent on spawning, building, repairing, upgrading and towers.
type output struct {
	Harvested int64 `json:"harvested"`
	Spent     int64 `json:"spent"`
}

// behaviourBaseline is each replay's output per player, by replay name ("seed1", "seed1/tick-50000").
type behaviourBaseline struct {
	mu      sync.Mutex
	replays map[string]map[string]output
}

func loadBehaviourBaseline(t *testing.T) *behaviourBaseline {
	t.Helper()
	b := &behaviourBaseline{replays: map[string]map[string]output{}}
	if *updateBehaviour {
		return b
	}
	data, err := os.ReadFile(behaviourBaselineFile)
	if err != nil {
		t.Fatalf("%v: run with -update-behaviour to write it", err)
	}
	if err := json.Unmarshal(data, &b.replays); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *behaviourBaseline) save(t *testing.T) {
	t.Helper()
	data, err := json.MarshalIndent(b.replays, "", "  ")
	if err == nil {
		err = os.WriteFile(behaviourBaselineFile, append(data, '\n'), 0o644)
	}
	if err != nil {
		t.Error(err)
	}
}

// replayOutput is each bot's output over ticks, by player name.
func replayOutput(world *engine.World, bots []*lua.BotVM, ticks int) map[string]output {
	got := map[string]output{}
	for _, vm := range bots {
		l := world.EnergyLedger(vm.UserID)
		got[vm.Username] = output{Harvested: l.Harvested * 1000 / int64(ticks), Spent: l.Spent * 1000 / int64(ticks)}
	}
	return got
}

// check fails a player whose energy harvested or spent fell below productivityFloor of the
// baseline, or who is missing; with -update-behaviour it records got instead.
func (b *behaviourBaseline) check(t *testing.T, replay string, got map[string]output) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if *updateBehaviour {
		b.replays[replay] = got
		return
	}
	want, ok := b.replays[replay]
	if !ok {
		t.Errorf("no baseline for %s: run with -update-behaviour", replay)
		return
	}
	for _, player := range slices.Sorted(maps.Keys(want)) {
		w, g := want[player], got[player]
		if _, ok := got[player]; !ok {
			t.Errorf("%s: no player %s", replay, player)
			continue
		}
		if float64(g.Harvested) < productivityFloor*float64(w.Harvested) || float64(g.Spent) < productivityFloor*float64(w.Spent) {
			t.Errorf("%s: %s harvested %d and spent %d energy per 1,000 ticks, under %.0f%% of the baseline's %d and %d",
				replay, player, g.Harvested, g.Spent, 100*productivityFloor, w.Harvested, w.Spent)
		}
		t.Logf("%s: harvested %d (baseline %d), spent %d (baseline %d) per 1,000 ticks", player, g.Harvested, w.Harvested, g.Spent, w.Spent)
	}
}

// turnErrors counts each bot's failed turns over a replay: Lua errors, and turns cut short for CPU.
type turnErrors struct {
	lua, cpu map[string]int
	first    map[string]string // each bot's first Lua error
}

func newTurnErrors() *turnErrors {
	return &turnErrors{lua: map[string]int{}, cpu: map[string]int{}, first: map[string]string{}}
}

// observe reads each bot's last turn, after a tick.
func (e *turnErrors) observe(bots []*lua.BotVM) {
	for _, vm := range bots {
		_, msg := vm.Stats()
		switch {
		case msg == "":
		case vm.Turn().Interrupted:
			e.cpu[vm.Username]++
		default:
			if e.lua[vm.Username] == 0 {
				e.first[vm.Username] = msg
			}
			e.lua[vm.Username]++
		}
	}
}

// check fails on any failed turn: the bundled bots run without errors and within their CPU.
func (e *turnErrors) check(t *testing.T) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(e.lua)) {
		t.Errorf("%s: %d turns failed with a Lua error, the first: %s", name, e.lua[name], e.first[name])
	}
	for _, name := range slices.Sorted(maps.Keys(e.cpu)) {
		t.Errorf("%s: %d turns cut short for CPU", name, e.cpu[name])
	}
}
