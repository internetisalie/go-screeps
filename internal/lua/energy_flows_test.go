package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

// The window sums each flow over its ticks, keeps to the room asked for, and
// reads the storage at its first and last tick; an earlier tick starts over.
func TestFlowLogWindow(t *testing.T) {
	var l flowLog
	box := engine.FlowEnd{X: 5, Y: 5, Type: engine.StructureContainer}
	store := engine.FlowEnd{X: 9, Y: 9, Type: engine.StructureStorage}
	haul := engine.EnergyFlow{Room: "W1N1", Kind: engine.FlowMove, From: box, To: store, Amount: 50}
	other := engine.EnergyFlow{Room: "W2N1", Kind: engine.FlowMove, From: box, To: store, Amount: 7}
	for tick := int64(1); tick <= 4; tick++ {
		l.record(tick, []engine.EnergyFlow{haul, haul, other}, map[string]int{"W1N1": int(tick) * 100})
	}
	got := l.window("W1N1", 3)
	if got.Span != 3 || len(got.Flows) != 1 || got.Flows[0].Amount != 300 {
		t.Fatalf("window: %+v", got)
	}
	if !got.HasStorage || got.StorageStart != 200 || got.StorageEnd != 400 {
		t.Errorf("storage %+v", got)
	}
	if all := l.window("W1N1", TrafficWindow); all.Span != 4 {
		t.Errorf("span %d, want 4", all.Span)
	}
	l.record(2, nil, nil)
	if again := l.window("W1N1", 300); again.Span != 1 || len(again.Flows) != 0 {
		t.Errorf("after an earlier tick: %+v", again)
	}
}
