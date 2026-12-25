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
	cpu     map[string][]float64
	cuts    map[string]int
	bucket  map[string]float64 // lowest bucket seen
	errors  map[string]int
	actions map[string]map[string]int
}

func startOutcomes(r *lua.LocalRunner, enabled bool) *outcomeProbe {
	if !enabled {
		return nil
	}
	r.World().TrackOutput()
	return &outcomeProbe{world: r.World(), bots: r.Bots(), turns: map[string][]time.Duration{}, cpu: map[string][]float64{}, cuts: map[string]int{}, bucket: map[string]float64{}, errors: map[string]int{}, actions: map[string]map[string]int{}}
}

func (p *outcomeProbe) observe(w *engine.World) {
	if p == nil {
		return
	}
	for _, vm := range p.bots {
		elapsed, err := vm.Stats()
		p.turns[vm.Username] = append(p.turns[vm.Username], elapsed)
		turn := vm.Turn()
		p.cpu[vm.Username] = append(p.cpu[vm.Username], turn.Used)
		if turn.Interrupted {
			p.cuts[vm.Username]++
		}
		if b, ok := p.bucket[vm.Username]; !ok || turn.Bucket < b {
			p.bucket[vm.Username] = turn.Bucket
		}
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

// formatCredits shows millicredits as credits.
func formatCredits(milli int64) string {
	return fmt.Sprintf("%.3f", float64(milli)/1000)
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
		out := p.world.ColonyOutput(vm.UserID)
		fmt.Printf("bot=%q output=%+v\n", name, out)
		fmt.Printf("bot=%q market credits=%s extracted=%d sold=%d bought=%d volume=%s\n", name,
			formatCredits(p.world.Credits(vm.UserID)), out.MineralsExtracted, out.MineralsSold, out.MineralsBought, formatCredits(out.MarketVolume))
		fmt.Printf("bot=%q labs reacted=%d boosted_parts=%d factories produced=%d\n", name, out.CompoundsReacted, out.PartsBoosted, out.CommoditiesProduced)
		fmt.Printf("bot=%q deposits harvested=%d commodities sold=%d\n", name, out.DepositsHarvested, out.CommoditiesSold)
		p.world.RLock()
		gpl, _, _ := p.world.UserGPLInfoLocked(vm.UserID)
		p.world.RUnlock()
		fmt.Printf("bot=%q power harvested=%d processed=%d gpl=%d\n", name, out.PowerHarvested, out.PowerProcessed, gpl)
		percentile := func(n int) time.Duration { return d[(len(d)*n+99)/100-1] }
		fmt.Printf("bot=%q turns=%d errors=%d p50=%v p95=%v p99=%v applied_actions=%v\n", name, len(d), p.errors[name], percentile(50), percentile(95), percentile(99), p.actions[name])
		for _, plans := range vm.PlanCounts() {
			fmt.Printf("bot=%q %s plans made=%v ended=%v\n", name, plans.Role, plans.Made, plans.Ended)
		}
		c := p.cpu[name]
		slices.Sort(c)
		q := func(n int) float64 { return c[(len(c)*n+99)/100-1] }
		var sum float64
		for _, v := range c {
			sum += v
		}
		fmt.Printf("bot=%q cpu mean=%.2f p50=%.2f p95=%.2f p99=%.2f max=%.2f interrupted=%d bucket min=%.0f end=%.0f\n", name, sum/float64(len(c)), q(50), q(95), q(99), c[len(c)-1], p.cuts[name], p.bucket[name], vm.Turn().Bucket)
	}
}
