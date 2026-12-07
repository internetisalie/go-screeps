package lua

import (
	"context"
	"errors"
	"fmt"
	"time"

	rt "github.com/internetisalie/golua/runtime"
)

var ErrPlanningBudget = errors.New("planning slice exhausted")

// planningBudget is a slice of the turn's metered CPU, in golua units. The
// bot chooses the slice; the engine only meters it and cancels at the end.
type planningBudget struct {
	maxCPU, reserveCPU uint64
}

// A one-shot scope, created immediately before use on the VM thread. Inspect
// context.Cause(ctx) after run and before close. Only ordinary callback errors
// are returned; a parent hard-limit violation terminates the calling tick.
type planningScope struct {
	ctx       context.Context
	cancel    context.CancelCauseFunc
	stopTimer context.CancelFunc
	cpu       uint64
}

func (vm *BotVM) newPlanningScope(t *rt.Thread, b planningBudget) *planningScope {
	tickEnd, ok := vm.tickContext.Deadline()
	if !ok {
		panic("planning requires a bounded tick")
	}
	now := time.Now()
	remaining := t.UnusedCPU()
	// Keep the child limits strictly inside the parent limits. In particular,
	// zero is golua's spelling for unlimited, not an empty slice.
	b.reserveCPU = max(b.reserveCPU, 1)
	var cpu uint64
	if remaining > b.reserveCPU {
		cpu = min(b.maxCPU, remaining-b.reserveCPU)
	}
	// Wall time only backstops the slice, as it does the turn.
	wall := tickEnd.Sub(now)
	deadline, stop := context.WithDeadlineCause(vm.tickContext, now.Add(max(wall, 0)), ErrPlanningBudget)
	ctx, cancel := context.WithCancelCause(deadline)
	s := &planningScope{ctx: ctx, cancel: cancel, stopTimer: stop, cpu: cpu}
	if cpu == 0 || wall < time.Millisecond {
		cancel(ErrPlanningBudget)
	}
	return s
}

func (s *planningScope) close() { s.cancel(nil); s.stopTimer() }

func (s *planningScope) run(t *rt.Thread, fn func(context.Context) error) error {
	end, _ := s.ctx.Deadline()
	ms := time.Until(end).Milliseconds()
	if ms <= 0 {
		s.cancel(ErrPlanningBudget)
	}
	if s.ctx.Err() != nil {
		return nil
	}
	// PushContext inherits the active sandbox permissions and memory ceiling;
	// PopContext charges the child to the parent, even on child termination.
	child, err := t.CallContext(rt.RuntimeContextDef{HardLimits: rt.RuntimeResources{Cpu: s.cpu, Millis: uint64(ms)}}, func() error { return fn(s.ctx) })
	var term rt.ContextTerminationError
	if child.Status() == rt.StatusKilled && errors.As(err, &term) {
		// golua v0.4.1 exposes a typed termination but only its message
		// identifies the resource. Fail closed for inherited memory/other kills.
		limits := child.HardLimits()
		switch term.Error() {
		case fmt.Sprintf("CPU limit of %d exceeded", limits.Cpu), fmt.Sprintf("time limit of %d exceeded", limits.Millis):
			s.cancel(ErrPlanningBudget)
			return nil
		default:
			t.TerminateContext("%s", term.Error())
		}
	}
	if !time.Now().Before(end) {
		s.cancel(ErrPlanningBudget)
	}
	return err
}
