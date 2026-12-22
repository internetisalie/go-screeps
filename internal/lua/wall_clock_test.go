package lua

import (
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

// Wall-clock time limits nothing: a turn and a load that wait far longer than
// their CPU limits, without spending CPU, finish and report the wait as Wall. The waits are on synctest's clock.
func TestWallClockLimitsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := engine.NewWorld()
		w.GenerateRoom("W1N1", 101)
		if _, err := w.SpawnBot("Alice", "W1N1"); err != nil {
			t.Fatal(err)
		}
		vm := NewBotVM("Alice", w.EnsureUser("Alice"))
		defer vm.Close()
		vm.loadCPU = 5
		wait := vm.newGoFunc("wait", func(th *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
			time.Sleep(40 * time.Millisecond)
			return c.Next(), nil
		}, 0, false)
		vm.R.GlobalEnv().Set(rt.StringValue("wait"), rt.FunctionValue(wait))
		// golua reads the clock only as CPU is charged, so each waits and then
		// spends some CPU: a wall-clock limit, if there were one, would fire.
		const src = `local function spin() local x = 0 for i = 1, 20000 do x = x + i end end
for _ = 1, 3 do wait() end spin()
return function() for _ = 1, 3 do wait() end spin() end`
		if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": {Data: []byte(src)}}, "bot"); err != nil {
			t.Fatalf("load waiting 120 ms under a %g CPU limit: %v", vm.loadCPU, err)
		}
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn waiting 120 ms: %v", err)
		}
		turn := vm.Turn()
		if turn.Interrupted || turn.Used >= turn.TickLimit {
			t.Fatalf("turn = %+v, want it to finish within its CPU", turn)
		}
		if wall, _ := vm.Stats(); wall != 120*time.Millisecond {
			t.Fatalf("turn wall %v, want the 120 ms it waited", wall)
		}
	})
}
