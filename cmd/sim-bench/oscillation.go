package main

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/behave"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// startOscillation watches for creeps that keep moving and get nowhere (behave.Watcher), and
// notes each one's Memory when an episode begins.
func startOscillation(r *lua.LocalRunner, enabled bool) *behave.Watcher {
	if !enabled {
		return nil
	}
	return &behave.Watcher{Describe: func(user, creep string) string { return creepNote(r, user, creep) }}
}

// creepNote is a creep's Memory, top-level keys sorted, with a job reduced to its action,
// target and room.
func creepNote(r *lua.LocalRunner, user, creep string) string {
	for _, vm := range r.Bots() {
		if vm.Username != user {
			continue
		}
		creeps, _ := vm.ExportMemory()["creeps"].(map[string]any)
		mem, _ := creeps[creep].(map[string]any)
		keys := make([]string, 0, len(mem))
		for k := range mem {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			v := mem[k]
			if job, ok := v.(map[string]any); ok && k == "job" {
				v = fmt.Sprintf("%v→%v@%v", job["action"], job["id"], job["room"])
			}
			s := fmt.Sprint(v)
			if len(s) > 40 {
				s = s[:40] + "…"
			}
			parts = append(parts, k+"="+s)
		}
		return strings.Join(parts, " ")
	}
	return ""
}

func observeOscillation(w *behave.Watcher, world *engine.World) {
	if w != nil {
		w.Observe(world)
	}
}

func reportOscillation(w *behave.Watcher, limit int) {
	if w == nil {
		return
	}
	fmt.Print(behave.Report(w.Episodes(), limit))
}

// startIdle watches for workers that stop working (behave.IdleWatcher).
func startIdle(r *lua.LocalRunner, enabled bool) *behave.IdleWatcher {
	if !enabled {
		return nil
	}
	return &behave.IdleWatcher{Describe: func(user, creep string) string { return creepNote(r, user, creep) }}
}

func observeIdle(w *behave.IdleWatcher, world *engine.World) {
	if w != nil {
		w.Observe(world)
	}
}

func reportIdle(w *behave.IdleWatcher, limit int) {
	if w == nil {
		return
	}
	fmt.Print(behave.IdleReport(w.Episodes(), limit))
}
