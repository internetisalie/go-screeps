package lua

import (
	"strings"
	"testing"
	"time"

	rt "github.com/internetisalie/golua/runtime"
)

// A Go panic in a binding fails the bot's turn like a Lua error, discards its
// Memory changes, and releases the world lock the binding held, so the next
// tick still runs.
func TestBotTurnSurvivesGoPanic(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
return function(game, memory)
    memory.turns = (memory.turns or 0) + 1
    boom()
end
`})
	calls := 0
	vm.R.GlobalEnv().Set(rt.StringValue("boom"), rt.FunctionValue(vm.newGoFunc("boom", func(_ *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		calls++
		vm.rlockWorld()
		if calls == 2 {
			panic("binding bug") // with the world lock held
		}
		vm.runlockWorld()
		return c.Next(), nil
	}, 0, false)))

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 3 {
			runner.StepTick()
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		vm.releaseWorld() // unstick the runner so cleanup can close it
		<-done
		t.Fatal("ticks after the panic did not finish: world lock left held")
	}

	f := vm.Failure()
	if f.Count != 1 || !strings.Contains(f.Entry.Message, "Go panic in host API") {
		t.Fatalf("failure = %+v", f)
	}
	if !strings.Contains(strings.Join(f.Entry.Trace, "\n"), "main.lua:") {
		t.Fatalf("failure trace does not show the Lua caller: %q", f.Entry.Trace)
	}
	if f.Ongoing {
		t.Fatal("the turn after the panic did not succeed")
	}
	// Three turns, of which the second's increment was discarded.
	out, err := runner.EvalConsole("Con", "return Memory.turns")
	if err != nil || out != "2" {
		t.Fatalf("Memory after panic = %q, %v; want the failed turn's changes discarded", out, err)
	}
}
