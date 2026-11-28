package main

import (
	"fmt"
	"sync"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

type creepProbe struct {
	mu                                                       sync.Mutex
	name, room                                               string
	x, y, seen, moved, searches, fallback, empty, incomplete int
	actions                                                  map[string]int
}

func startProbe(r *lua.LocalRunner, name string) *creepProbe {
	if name == "" {
		return nil
	}
	p := &creepProbe{name: name}
	for _, vm := range r.Bots() {
		vm.MoveTrace = p.search
	}
	return p
}

func (p *creepProbe) search(s lua.MoveSample) {
	if s.Name != p.name {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.searches++
	if s.Fallback {
		p.fallback++
	}
	if s.Incomplete {
		p.incomplete++
	}
	if s.Steps == 0 {
		p.empty++
	}
}

func (p *creepProbe) observe(w *engine.World) {
	if p == nil {
		return
	}
	w.RLock()
	defer w.RUnlock()
	for _, r := range w.Rooms {
		for _, e := range r.Entities {
			if e.Type != engine.TypeCreep || e.Name != p.name {
				continue
			}
			if p.seen > 0 && (p.room != r.Name || p.x != e.X || p.y != e.Y) {
				p.moved++
			}
			p.seen++
			p.room, p.x, p.y = r.Name, e.X, e.Y
			if p.actions == nil {
				p.actions = map[string]int{}
			}
			for a := range e.ActionLog {
				p.actions[a]++
			}
			return
		}
	}
}

func (p *creepProbe) report() {
	if p == nil {
		return
	}
	fmt.Printf("creep=%s observed=%d moved=%d route_attempts=%d fallback_searches=%d incomplete_after_fallback=%d empty_after_fallback=%d actions=%v\n", p.name, p.seen, p.moved, p.searches, p.fallback, p.incomplete, p.empty, p.actions)
}
