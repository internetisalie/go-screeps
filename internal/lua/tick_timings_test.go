package lua

import (
	"fmt"
	"strings"
	"testing"
)

// The timing line carries what the engine metered, not just wall time: CPU
// per turn, the worst turn, the bucket after the window and its low point,
// and turns cut off at tickLimit.
func TestTimingLineReportsMeteredCPU(t *testing.T) {
	vm, w := newCPUTestBot(t, `
local calls = 0
return function(game, memory)
    calls = calls + 1
    if calls == 1 then while true do end end
end
`)
	vm.CPU.Limit = 5
	vm.Bucket = 20

	var s botSample
	s.run(vm, w) // runs to tickLimit and is interrupted
	first := vm.LastTurn
	s.run(vm, w) // cheap turn: the bucket gains limit - used
	second := vm.LastTurn
	if !first.Interrupted || second.Interrupted {
		t.Fatalf("turns = %+v, %+v; want only the first interrupted", first, second)
	}

	line := s.line()
	want := []string{
		fmt.Sprintf("cpu/run=%.2f", (first.Used+second.Used)/2),
		fmt.Sprintf("cpu_max=%.2f", first.Used),
		fmt.Sprintf("bucket=%.0f", second.Bucket),
		fmt.Sprintf("bucket_min=%.0f", min(first.Bucket, second.Bucket)),
		"interrupted=1",
	}
	for _, field := range want {
		if !strings.Contains(line, field) {
			t.Errorf("line %q lacks %q", line, field)
		}
	}
	if second.Bucket <= first.Bucket {
		t.Fatalf("cheap turn did not refill the bucket: %v -> %v", first.Bucket, second.Bucket)
	}
}

// A turn that never reached the meter (closed VM) counts as a run but adds
// no CPU figures.
func TestTimingLineSkipsUnmeteredTurns(t *testing.T) {
	vm, w := newCPUTestBot(t, `return function() end`)
	vm.Close()
	var s botSample
	s.run(vm, w)
	if line := s.line(); s.runs != 1 || strings.Contains(line, "cpu/run") {
		t.Fatalf("runs=%d line=%q", s.runs, line)
	}
}
