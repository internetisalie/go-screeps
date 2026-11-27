package lua

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"

	rt "github.com/arnodel/golua/runtime"
)

func TestPlanningCallbackInTick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget planningBudget
	}{
		{"cpu", planningBudget{maxCPU: 2000, maxTime: time.Second}},
		{"time", planningBudget{maxCPU: 1 << 40, maxTime: 8 * time.Millisecond}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := engine.NewWorld()
			w.GenerateRoom("W1N1", 101)
			if _, err := w.SpawnBot("Alice", "W1N1"); err != nil {
				t.Fatal(err)
			}
			vm := NewBotVM("Alice", w.EnsureUser("Alice"))
			defer vm.Close()
			vm.CPULimit = time.Second
			var cause error
			probe := vm.newGoFunc("probe", func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
				s := vm.newPlanningScope(th, tc.budget)
				defer s.close()
				err := s.run(th, func(ctx context.Context) error {
					for i := range 2 {
						if ctx.Err() != nil {
							break
						}
						if _, err := rt.Call1(th, c.Arg(i)); err != nil {
							return err
						}
					}
					return nil
				})
				cause = context.Cause(s.ctx)
				return c.Next(), err
			}, 2, false)
			vm.R.GlobalEnv().Set(rt.StringValue("probe"), rt.FunctionValue(probe))
			const src = `local s=require('screeps'); return function(Game,Memory)
	  local sibling=false
	  probe(function() while true do end end, function() sibling=true end)
	  assert(not sibling)
	  assert(Game.spawns.Spawn1:spawnCreep({s.PART.WORK,s.PART.CARRY,s.PART.MOVE}, 'worker', {})==s.OK)
	end`
			if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
				t.Fatal(err)
			}
			if err := vm.RunTick(w); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(cause, ErrPlanningBudget) {
				t.Fatalf("planning cause: %v", cause)
			}
		})
	}
}

func TestPlanningPreservesErrors(t *testing.T) {
	vm := NewBotVM("Alice", "a")
	defer vm.Close()
	var cancel context.CancelFunc
	vm.tickContext, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	th := vm.R.MainThread()
	budget := planningBudget{maxCPU: 500, maxTime: time.Second}
	outer, err := th.CallContext(rt.RuntimeContextDef{HardLimits: rt.RuntimeResources{Cpu: 1000, Memory: 10000, Millis: 1000}}, func() error {
		s := vm.newPlanningScope(th, budget)
		defer s.close()
		failure := errors.New("callback failed")
		if got := s.run(th, func(context.Context) error { return failure }); !errors.Is(got, failure) || context.Cause(s.ctx) != nil {
			t.Fatalf("callback error: %v, cause: %v", got, context.Cause(s.ctx))
		}
		s2 := vm.newPlanningScope(th, budget)
		defer s2.close()
		return s2.run(th, func(context.Context) error { th.RequireMem(10000); return nil })
	})
	if err == nil || outer.Status() != rt.StatusKilled {
		t.Fatalf("inherited memory limit: status=%v err=%v", outer.Status(), err)
	}
}

func TestPlanningAccounting(t *testing.T) {
	vm := NewBotVM("A", "a")
	defer vm.Close()
	var cancel context.CancelFunc
	vm.tickContext, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	th := vm.R.MainThread()
	_, err := th.CallContext(rt.RuntimeContextDef{HardLimits: rt.RuntimeResources{Cpu: 1000, Millis: 1000}}, func() error {
		budget := planningBudget{maxCPU: 1000, reserveCPU: 400, maxTime: time.Second}
		for _, want := range []uint64{600, 300} {
			s := vm.newPlanningScope(th, budget)
			defer s.close()
			if s.cpu != want {
				t.Fatalf("allowance %d, want %d", s.cpu, want)
			}
			charge := min(want-1, 300)
			if err := s.run(th, func(context.Context) error { th.RequireCPU(charge); return nil }); err != nil {
				return err
			}
		}
		th.RequireCPU(1)
		s := vm.newPlanningScope(th, budget)
		defer s.close()
		if err := s.run(th, func(context.Context) error { t.Fatal("entered with empty allowance"); return nil }); err != nil {
			return err
		}
		if !errors.Is(context.Cause(s.ctx), ErrPlanningBudget) {
			t.Fatal(context.Cause(s.ctx))
		}
		th.RequireCPU(400) // the parent hard limit is still enforced
		return nil
	})
	if _, ok := errors.AsType[rt.ContextTerminationError](err); !ok {
		t.Fatalf("expected parent termination; got %v", err)
	}
}
