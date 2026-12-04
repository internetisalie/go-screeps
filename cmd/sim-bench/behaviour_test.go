package main

import (
	"fmt"
	"testing"

	"go-screeps/internal/behave"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// Behaviour limits for the bundled bots on generated worlds, each well under what the checks
// found before the bots were fixed: raiders bounced on a border for up to 950 ticks, a scout
// dithered in front of walls for its whole life, and workers whose target lay behind a long
// detour stood in a dead end for 1200-1500 ticks. The starter's carrier at controller level
// 2 may wait for energy to move for up to about 1000 ticks; waiting is allowed, wandering is
// not.
const (
	behaviourTicks    = 3000
	maxOscillation    = 60   // ticks; the longest now is 20
	maxIdle           = 1200 // ticks without working
	maxWandering      = 600  // ticks without working while moving on one tick in ten
	maxIdleCreepTicks = 4000 // per match; now under 2000
)

// TestBotBehaviour plays the starter against the raider on several seeds and fails on a creep
// that keeps moving among a few tiles without acting, or a worker that goes a long time
// without working.
func TestBotBehaviour(t *testing.T) {
	if testing.Short() {
		t.Skip("plays whole matches")
	}
	for _, seed := range []int64{1, 2, 3, 4, 5} {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) {
			t.Parallel()
			world := engine.NewWorld()
			loadMatch(world, "", "", "W9N7", "W9N8", seed)
			runner := lua.NewLocalRunner(world, "W9N7")
			defer runner.Close()
			if _, _, err := attachBots(world, runner, "W9N7", "W9N8"); err != nil {
				t.Fatal(err)
			}
			osc := startOscillation(runner, true)
			idle := startIdle(runner, true)
			for range behaviourTicks {
				runner.StepTick()
				osc.Observe(world)
				idle.Observe(world)
			}
			checkBehaviour(t, osc.Episodes(), idle.Episodes())
		})
	}
}

func checkBehaviour(t *testing.T, osc []behave.Episode, idle []behave.IdleEpisode) {
	t.Helper()
	if len(osc) > 0 && osc[0].Ticks() > maxOscillation {
		t.Errorf("a creep oscillated for over %d ticks:\n%s", maxOscillation, behave.Report(osc, 5))
	}
	var total int64
	for _, e := range idle {
		total += e.Ticks()
	}
	bad := total > maxIdleCreepTicks
	for _, e := range idle {
		bad = bad || e.Ticks() > maxIdle || e.Wandering() && e.Ticks() > maxWandering
	}
	if bad {
		t.Errorf("workers idle (limits: %d ticks, %d wandering, %d in all):\n%s", maxIdle, maxWandering, maxIdleCreepTicks, behave.IdleReport(idle, 5))
	}
	t.Logf("oscillation: %d episodes, longest %d; idle: %d episodes, %d creep-ticks", len(osc), longest(osc), len(idle), total)
}

func longest(eps []behave.Episode) int64 {
	if len(eps) == 0 {
		return 0
	}
	return eps[0].Ticks()
}
