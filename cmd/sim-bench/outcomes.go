package main

import (
	"fmt"
	"slices"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// Replay-only counters. Read the engine's applied action log after each step;
// attempted Lua actions (including rejected ones) do not count as work.
type outcomeProbe struct {
	world   *engine.World
	bots    []*lua.BotVM
	turns   map[string][]time.Duration
	errors  map[string]int
	actions map[string]map[string]int
}

func startOutcomes(r *lua.LocalRunner, enabled bool) *outcomeProbe {
	if !enabled {
		return nil
	}
	r.World().TrackOutput()
	return &outcomeProbe{world: r.World(), bots: r.Bots(), turns: map[string][]time.Duration{}, errors: map[string]int{}, actions: map[string]map[string]int{}}
}

func (p *outcomeProbe) observe(w *engine.World) {
	if p == nil {
		return
	}
	for _, vm := range p.bots {
		elapsed, err := vm.Stats()
		p.turns[vm.Username] = append(p.turns[vm.Username], elapsed)
		if err != "" {
			p.errors[vm.Username]++
		}
	}
	w.RLock()
	defer w.RUnlock()
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.Type != engine.TypeCreep || len(e.ActionLog) == 0 {
				continue
			}
			name := w.Users[e.User]
			if p.actions[name] == nil {
				p.actions[name] = map[string]int{}
			}
			for act := range e.ActionLog {
				p.actions[name][act]++
			}
		}
	}
}

func (p *outcomeProbe) report() {
	if p == nil {
		return
	}
	for _, vm := range p.bots {
		name := vm.Username
		d := p.turns[name]
		if len(d) == 0 {
			continue
		}
		slices.Sort(d)
		fmt.Printf("bot=%q output=%+v\n", name, p.world.ColonyOutput(vm.UserID))
		percentile := func(n int) time.Duration { return d[(len(d)*n+99)/100-1] }
		fmt.Printf("bot=%q turns=%d errors=%d p50=%v p95=%v p99=%v applied_actions=%v\n", name, len(d), p.errors[name], percentile(50), percentile(95), percentile(99), p.actions[name])
	}
}
