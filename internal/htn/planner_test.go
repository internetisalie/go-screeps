package htn

import (
	"context"
	"errors"
	"testing"
)

func TestReopenChoiceOnDownstreamFailure(t *testing.T) {
	expensive := &Task{Name: "large", Delta: Facts{"energy": -400}}
	cheap := &Task{Name: "small", Delta: Facts{"energy": -250}}
	choice := &Task{Methods: [][]*Task{{expensive}, {cheap}}}
	reserve := &Task{Name: "replacement", Minimum: Facts{"energy": 200}}
	root := &Task{Methods: [][]*Task{{choice, reserve}}}
	for _, stop := range []bool{false, true} {
		ctx, cancel := context.WithCancelCause(context.Background())
		cause := errors.New("test budget")
		var stats Stats
		initial := Facts{"energy": 500}
		plan, err := Plan(ctx, root, initial, func(uint64) {
			if stop && stats.Nodes == 4 {
				cancel(cause)
			}
		}, &stats)
		if err != nil || initial["energy"] != 500 {
			t.Fatalf("err=%v state=%v", err, initial)
		}
		if stop {
			if plan != nil || stats.Methods != 2 || !errors.Is(context.Cause(ctx), cause) {
				t.Fatal("cancellation reopened choice or published partial plan")
			}
		} else if len(plan) != 2 || plan[0] != cheap || plan[1] != reserve {
			t.Fatal("did not reopen failed choice")
		}
		cancel(nil)
	}
}

func TestCycleBound(t *testing.T) {
	task := &Task{}
	task.Methods = [][]*Task{{task}}
	p, err := Plan(context.Background(), task, nil, func(uint64) {}, &Stats{})
	if p != nil || !errors.Is(err, ErrGraphLimit) {
		t.Fatalf("plan=%v err=%v", p, err)
	}
}
