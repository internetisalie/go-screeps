// Package htn implements ordered, first-feasible task decomposition, adapted
// from sim/internal/activity. The caller owns time, CPU and execution policy.
package htn

import (
	"context"
	"errors"
	"maps"
	"math"
)

type Facts map[string]int64

// Task represents a primitive action (Methods is nil) or a compound task.
// Each method is an ordered sequence of subtasks. The planner tries methods in
// order until it finds one that also lets it complete the remaining tasks.
type Task struct {
	Name           string
	Minimum, Delta Facts
	Args           Facts // immutable execution arguments, exported only for a complete plan
	Methods        [][]*Task
}

type Stats struct{ Nodes, Methods uint64 }

var ErrGraphLimit = errors.New("HTN search exceeded structural limit")

// Plan returns nil when no complete plan is available (inspect ctx for
// cancellation). A non-nil empty slice is a successful empty decomposition.
func Plan(ctx context.Context, goal *Task, facts Facts, charge func(uint64), stats *Stats) ([]*Task, error) {
	if facts == nil {
		facts = Facts{}
	}
	var walk func(Facts, []*Task, []*Task, int) ([]*Task, error)
	walk = func(s Facts, todo []*Task, steps []*Task, depth int) ([]*Task, error) {
		if ctx.Err() != nil {
			return nil, nil
		}
		stats.Nodes++
		charge(16)
		if stats.Nodes > 1000 || depth > 100 {
			return nil, ErrGraphLimit
		}
		if len(todo) == 0 {
			return steps, nil
		}
		task, rest := todo[0], todo[1:]
		if task.Methods != nil {
			for _, method := range task.Methods {
				if ctx.Err() != nil {
					return nil, nil
				}
				stats.Methods++
				charge(uint64(8 + len(method) + len(rest)))
				next := make([]*Task, 0, len(method)+len(rest))
				next = append(next, method...)
				next = append(next, rest...)
				plan, err := walk(s, next, steps, depth+1)
				if err != nil || plan != nil {
					return plan, err
				}
			}
			return nil, nil
		}
		charge(uint64(len(task.Minimum) + len(task.Delta) + len(s) + len(steps) + 1))
		for k, v := range task.Minimum {
			if s[k] < v {
				return nil, nil
			}
		}
		next, err := applyEffects(s, task.Delta)
		if err != nil {
			return nil, err
		}
		return walk(next, rest, append(steps, task), depth+1)
	}
	plan, err := walk(facts, []*Task{goal}, []*Task{}, 0)
	if ctx.Err() != nil {
		return nil, nil
	}
	return plan, err
}

func applyEffects(s, delta Facts) (Facts, error) {
	next := maps.Clone(s)
	for k, v := range delta {
		old := next[k]
		if (v > 0 && old > math.MaxInt64-v) || (v < 0 && old < math.MinInt64-v) {
			return nil, errors.New("HTN fact overflow")
		}
		next[k] = old + v
	}
	return next, nil
}
