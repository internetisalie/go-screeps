package lua

import (
	"context"
	"errors"
	"fmt"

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
	ctx    context.Context
	cancel context.CancelCauseFunc
	cpu    uint64
}

func (vm *BotVM) newPlanningScope(t *rt.Thread, b planningBudget) *planningScope {
	if vm.tickContext == nil {
		panic("planning requires an active tick")
	}
	remaining := t.UnusedCPU()
	// Keep the child limit strictly inside the parent limit. In particular,
	// zero is golua's spelling for unlimited, not an empty slice.
	b.reserveCPU = max(b.reserveCPU, 1)
	var cpu uint64
	if remaining > b.reserveCPU {
		cpu = min(b.maxCPU, remaining-b.reserveCPU)
	}
	ctx, cancel := context.WithCancelCause(vm.tickContext)
	s := &planningScope{ctx: ctx, cancel: cancel, cpu: cpu}
	if cpu == 0 {
		cancel(ErrPlanningBudget)
	}
	return s
}

func (s *planningScope) close() { s.cancel(nil) }

func (s *planningScope) run(t *rt.Thread, fn func(context.Context) error) error {
	if s.ctx.Err() != nil {
		return nil
	}
	// PushContext inherits the active sandbox permissions and memory ceiling;
	// PopContext charges the child to the parent, even on child termination.
	child, err := t.CallContext(rt.RuntimeContextDef{HardLimits: rt.RuntimeResources{Cpu: s.cpu}}, func() error { return fn(s.ctx) })
	var term rt.ContextTerminationError
	if child.Status() == rt.StatusKilled && errors.As(err, &term) {
		// golua exposes a typed termination but only its message identifies
		// the resource. Fail closed for inherited memory/other kills.
		if term.Error() == fmt.Sprintf("CPU limit of %d exceeded", child.HardLimits().Cpu) {
			s.cancel(ErrPlanningBudget)
			return nil
		}
		t.TerminateContext("%s", term.Error())
	}
	return err
}
