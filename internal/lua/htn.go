package lua

import (
	"context"
	"errors"

	"go-screeps/internal/htn"

	rt "github.com/internetisalie/golua/runtime"
)

type PlanningStats struct{ Calls, Units, Methods, BudgetStops uint64 }

func factsArg(t *rt.Thread, v rt.Value) (htn.Facts, error) {
	tbl, ok := v.TryTable()
	if !ok {
		return nil, errors.New("expected HTN fact table")
	}
	out := htn.Facts{}
	for k, v, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = tbl.Next(k) {
		t.RequireCPU(16)
		t.RequireMem(96)
		name, ok := k.TryString()
		n, isInt := v.TryInt()
		if !ok || !isInt || len(name) > 64 || len(out) >= 64 {
			return nil, errors.New("expected at most 64 named integer facts (keys <=64 bytes)")
		}
		out[name] = n
	}
	return out, nil
}

func taskArg(v rt.Value) (*htn.Task, error) {
	if u, ok := v.TryUserData(); ok {
		if task, ok := u.Value().(*htn.Task); ok {
			return task, nil
		}
	}
	return nil, errors.New("expected HTN task")
}

func (vm *BotVM) htnModule() *rt.Table {
	if vm.htnMod != nil {
		return vm.htnMod
	}
	mod := rt.NewTable()
	primitive := func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		name, err := c.StringArg(0)
		if err != nil || len(name) > 64 {
			return nil, errors.New("expected HTN primitive name (<=64 bytes)")
		}
		pre, err := factsArg(t, c.Arg(1))
		if err != nil {
			return nil, err
		}
		delta, err := factsArg(t, c.Arg(2))
		if err != nil {
			return nil, err
		}
		t.RequireMem(128)
		var args htn.Facts
		if !c.Arg(3).IsNil() {
			args, err = factsArg(t, c.Arg(3))
			if err != nil {
				return nil, err
			}
		}
		return c.PushingNext1(t.Runtime, t.NewUserDataValue(&htn.Task{Name: name, Minimum: pre, Delta: delta, Args: args}, nil)), nil
	}
	for _, f := range []struct {
		name string
		fn   rt.GoFunctionFunc
		args int
		etc  bool
	}{{"primitive", primitive, 4, false}, {"compound", compoundTaskConstructor, 1, true}, {"plan", vm.luaPlan, 3, false}} {
		mod.Set(rt.StringValue(f.name), rt.FunctionValue(vm.newGoFunc(f.name, f.fn, f.args, f.etc)))
	}
	vm.htnMod = mod
	return mod
}

func compoundTaskConstructor(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	name, err := c.StringArg(0)
	if err != nil || len(name) > 64 {
		return nil, errors.New("expected HTN compound name (<=64 bytes)")
	}
	methods := c.Etc()
	if len(methods) == 0 || len(methods) > 32 {
		return nil, errors.New("expected 1..32 HTN methods")
	}
	t.RequireMem(uint64(128 + 32*len(methods)))
	task := &htn.Task{Name: name, Methods: make([][]*htn.Task, len(methods))}
	for i, m := range methods {
		tbl, ok := m.TryTable()
		if !ok {
			return nil, errors.New("expected method task array")
		}
		n := tbl.Len()
		if n > 32 {
			return nil, errors.New("method exceeds 32 tasks")
		}
		t.RequireCPU(uint64(8 + n*4))
		t.RequireMem(uint64(n * 8))
		for j := int64(1); j <= n; j++ {
			sub, err := taskArg(tbl.Get(rt.IntValue(j)))
			if err != nil {
				return nil, err
			}
			task.Methods[i] = append(task.Methods[i], sub)
		}
	}
	return c.PushingNext1(t.Runtime, t.NewUserDataValue(task, nil)), nil
}

const (
	defaultPlanSlice = 0.5    // CPU
	planReserve      = 20_000 // golua units left to the caller after planning

	// Why htn.plan has no plan, its second result.
	planNone   = "none"   // the search ended: no method can be completed from the facts
	planBudget = "budget" // the slice, or the turn, ran out first
)

func (vm *BotVM) luaPlan(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.tickContext == nil {
		return nil, errors.New("htn.plan requires an active tick")
	}
	goal, err := taskArg(c.Arg(0))
	if err != nil {
		return nil, err
	}
	// The third argument is the planning slice in CPU; the bot decides it.
	slice := defaultPlanSlice
	if c.NArgs() > 2 && !c.Arg(2).IsNil() {
		v, ok := rt.ToFloat(c.Arg(2))
		if !ok || v <= 0 {
			return nil, errors.New("htn.plan: slice must be a positive CPU amount")
		}
		slice = v
	}
	budget := planningBudget{maxCPU: cpuUnits(slice), reserveCPU: planReserve}
	scope := vm.newPlanningScope(t, budget)
	defer scope.close()
	var stats htn.Stats
	out, why := rt.NilValue, rt.StringValue(planNone)
	before := t.UsedResources().Cpu
	vm.planning.Calls++
	err = scope.run(t, func(ctx context.Context) error {
		facts, err := factsArg(t, c.Arg(1))
		if err != nil {
			return err
		}
		steps, err := htn.Plan(ctx, goal, facts, t.RequireCPU, &stats)
		if err != nil || steps == nil {
			return err
		}
		t.RequireCPU(uint64(8 + 4*len(steps)))
		tbl := rt.NewTable()
		for i, task := range steps {
			t.RequireCPU(uint64(8 + 4*len(task.Args)))
			step, args := rt.NewTable(), rt.NewTable()
			for k, v := range task.Args {
				t.SetTable(args, rt.StringValue(k), rt.IntValue(v))
			}
			t.SetTable(step, rt.StringValue("name"), rt.StringValue(task.Name))
			t.SetTable(step, rt.StringValue("args"), rt.TableValue(args))
			t.SetTable(tbl, rt.IntValue(int64(i+1)), rt.TableValue(step))
		}
		out, why = rt.TableValue(tbl), rt.NilValue
		return nil
	})
	vm.planning.Units += t.UsedResources().Cpu - before
	vm.planning.Methods += stats.Methods
	if err != nil {
		return nil, err
	}
	if scope.ctx.Err() != nil {
		if errors.Is(context.Cause(scope.ctx), ErrPlanningBudget) {
			vm.planning.BudgetStops++
		}
		out, why = rt.NilValue, rt.StringValue(planBudget)
	}
	return c.PushingNext(t.Runtime, out, why), nil
}
