package lua

import (
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
)

// The ring keeps the newest ringSize entries, oldest first.
func TestMetricsRingKeepsNewest(t *testing.T) {
	var r ring[int]
	for i := range ringSize + 7 {
		r.push(i)
	}
	got := r.last(3)
	if len(got) != 3 || got[0] != ringSize+4 || got[2] != ringSize+6 {
		t.Fatalf("last(3) = %v", got)
	}
	all := r.last(2 * ringSize)
	if len(all) != ringSize || all[0] != 7 || all[len(all)-1] != ringSize+6 {
		t.Fatalf("last(all) = [%d .. %d] len %d", all[0], all[len(all)-1], len(all))
	}
}

// Each stepped tick records its phases and one turn per bot, with the CPU
// and bucket the engine metered for that turn.
func TestRunnerRecordsTickAndTurnMetrics(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	runner := NewLocalRunner(w, "W3N3")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Meter", "W3N3", cpuTestFS(`
local n = 0
return function(game, memory)
    n = n + 1
    if n == 2 then while true do end end
end
`), "bot"); err != nil {
		t.Fatal(err)
	}
	vm := runner.Bots()[0]
	vm.CPU.Limit, vm.CPU.PerGCL, vm.Bucket = 5, 0, 0

	for range 3 {
		runner.StepTick()
	}
	m := runner.Metrics(MetricsCapacity)
	if len(m.Ticks) != 3 || len(m.Bots) != 1 || len(m.Bots[0].Turns) != 3 {
		t.Fatalf("metrics = %d ticks, %+v", len(m.Ticks), m.Bots)
	}
	checkTicksMatchTurns(t, m)
	checkInterruptedTurn(t, m.Bots[0].Turns)
}

// checkTicksMatchTurns checks that each tick sample lines up with the bot's
// turn for that tick, spent time on bots, the engine and monitoring apart, and
// that its phases account for all of it.
func checkTicksMatchTurns(t *testing.T, m Metrics) {
	t.Helper()
	for i, tk := range m.Ticks {
		if tk.Tick != m.Bots[0].Turns[i].Tick || tk.Bots <= 0 || tk.World <= 0 || tk.Monitor <= 0 {
			t.Fatalf("tick %d = %+v, turn %+v", i, tk, m.Bots[0].Turns[i])
		}
		if sum := tk.Lock + tk.Bots + tk.World + tk.Monitor + tk.Summaries + tk.Autosave; sum != tk.End.Sub(tk.Start) {
			t.Fatalf("tick %d phases sum to %v, elapsed %v", i, sum, tk.End.Sub(tk.Start))
		}
	}
}

// checkInterruptedTurn checks TestRunnerRecordsTickAndTurnMetrics's three
// turns: only the second is interrupted, it is charged its whole tickLimit and
// empties the bucket, and the summary counts it.
func checkInterruptedTurn(t *testing.T, turns []TurnSample) {
	t.Helper()
	if turns[0].Interrupted || !turns[1].Interrupted || !turns[1].Failed || turns[2].Interrupted {
		t.Fatalf("turns = %+v; want only the second interrupted", turns)
	}
	// Turn 1 banks limit minus its cost, so turn 2 may run past the limit.
	if want := 5 + turns[0].Bucket; turns[1].TickLimit != want || turns[1].CPU != want || turns[1].Limit != 5 || turns[1].Bucket != 0 {
		t.Fatalf("interrupted turn = %+v; want the whole tickLimit %v charged and an empty bucket", turns[1], want)
	}
	if s := SummarizeTurns(turns); s.Interrupted != 1 || s.Peak != turns[1].CPU || s.Turns != 3 || s.BucketMin != 0 {
		t.Fatalf("summary = %+v", s)
	}
}

// A bot whose turn never reached the meter (here, a closed VM) adds no turn.
func TestMetricsSkipUnmeteredTurns(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	runner := NewLocalRunner(w, "W3N3")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Meter", "W3N3", cpuTestFS(`return function() end`), "bot"); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	runner.Bots()[0].Close()
	runner.StepTick()
	m := runner.Metrics(MetricsCapacity)
	if len(m.Ticks) != 2 || len(m.Bots[0].Turns) != 1 {
		t.Fatalf("ticks %d, turns %d; want 2 ticks and 1 turn", len(m.Ticks), len(m.Bots[0].Turns))
	}
}

func TestSummarizeTicks(t *testing.T) {
	t0 := time.Unix(1000, 0)
	ms := time.Millisecond
	// Three ticks ending 4 ms apart, each busy 3 ms: 1 ms between ticks.
	var ticks []TickSample
	for i := range 3 {
		end := t0.Add(time.Duration(i) * 4 * ms)
		ticks = append(ticks, TickSample{Tick: int64(i), Start: end.Add(-3 * ms), End: end, Bots: ms, World: ms / 2, Monitor: ms / 2})
	}
	s := SummarizeTicks(ticks)
	if s.Ticks != 2 || s.Wall != 4*ms || s.Between != ms || s.Bots != ms || s.World != ms/2 || s.Monitor != ms/2 || s.TPS != 250 {
		t.Fatalf("summary = %+v", s)
	}
	if got := TicksPerSecond(ticks, t0.Add(8*ms)); got != 250 {
		t.Fatalf("TicksPerSecond = %v, want 250", got)
	}
	if got := TicksPerSecond(ticks, t0.Add(3*time.Second)); got != 0 {
		t.Fatalf("TicksPerSecond after a stall = %v, want 0", got)
	}
}

func cpuTestFS(src string) fstest.MapFS {
	return fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}
}

// A turn's sample carries what it allocated and the size of Memory as saved; the size is
// measured again only after memorySizeEvery.
func TestMetricsAllocAndMemorySize(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	runner := NewLocalRunner(w, "W3N3")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Hoarder", "W3N3", cpuTestFS(`
local n = 0
return function(game, memory)
    n = n + 1
    if n == 1 then memory.big = string.rep("x", 20000) end
    if n == 2 then memory.big = nil end
end
`), "bot"); err != nil {
		t.Fatal(err)
	}
	runner.StepTick()
	turns := runner.Metrics(MetricsCapacity).Bots[0].Turns
	first := turns[0]
	if first.Alloc < 20000 || first.Memory < 20000 {
		t.Fatalf("first turn = %+v; want 20000 bytes allocated and in Memory", first)
	}
	runner.StepTick()
	if s := SummarizeTurns(runner.Metrics(MetricsCapacity).Bots[0].Turns); s.AllocPeak != float64(first.Alloc) || s.Memory != first.Memory {
		t.Errorf("summary = %+v; want the first turn's peak, and Memory not measured again within a second", s)
	}

	m, vm := &runner.metrics, runner.Bots()[0]
	m.mu.Lock()
	defer m.mu.Unlock()
	at := m.memory["Hoarder"].at
	if got := m.memorySize(vm, at.Add(memorySizeEvery)); got >= 20000 {
		t.Errorf("Memory measured after a second = %d bytes; want it without big", got)
	}
}
