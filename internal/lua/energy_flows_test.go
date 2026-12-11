package lua

import (
	"maps"
	"math/rand/v2"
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
	ore := haul
	ore.Resource, ore.Amount = engine.ResourceKeanium, 10
	for tick := int64(1); tick <= 4; tick++ {
		l.record(tick, []engine.EnergyFlow{haul, haul, other, ore}, map[string]map[string]int{"W1N1": {"energy": int(tick) * 100, "K": 5}})
	}
	got := l.window("W1N1", 3)
	sums := map[string]int{}
	for _, f := range got.Flows {
		sums[f.ResourceType()] += f.Amount
	}
	if got.Span != 3 || len(got.Flows) != 2 || sums["energy"] != 300 || sums["K"] != 30 {
		t.Fatalf("window: %+v", got)
	}
	if start, end := got.Stored("energy"); !got.HasStorage || start != 200 || end != 400 {
		t.Errorf("storage %+v", got)
	}
	if _, k := got.Stored("K"); k != 5 {
		t.Errorf("storage K %d, want 5", k)
	}
	if all := l.window("W1N1", TrafficWindow); all.Span != 4 {
		t.Errorf("span %d, want 4", all.Span)
	}
	l.record(2, nil, nil)
	if again := l.window("W1N1", 300); again.Span != 1 || len(again.Flows) != 0 {
		t.Errorf("after an earlier tick: %+v", again)
	}
}

// The kept sums of the room and window read last always equal the window
// added up tick by tick, as ticks come in and leave it, and after the log
// starts over; reading another room or window starts keeping that one.
func TestFlowLogKeptSums(t *testing.T) {
	rooms := []string{"W1N1", "W2N1", "W3N1"}
	kinds := []string{engine.FlowMove, engine.FlowHarvest, engine.FlowUpgrade}
	for _, window := range []int{100, 300, TrafficWindow} {
		var l flowLog
		rng := rand.New(rand.NewPCG(7, 11))
		tick := int64(0)
		for step := range 2500 {
			tick++
			if step == 1800 {
				tick = 5 // an earlier save loaded
			}
			var flows []engine.EnergyFlow
			for range rng.IntN(6) {
				flows = append(flows, engine.EnergyFlow{
					Room: rooms[rng.IntN(len(rooms))], Kind: kinds[rng.IntN(len(kinds))],
					From:   engine.FlowEnd{X: rng.IntN(3), Y: 1, Type: engine.StructureContainer},
					To:     engine.FlowEnd{X: rng.IntN(3), Y: 9, Type: engine.StructureStorage},
					Amount: 1 + rng.IntN(50),
				})
			}
			l.record(tick, flows, nil)
			room := rooms[0]
			if step > 2000 {
				room = rooms[1] // reading another room
			}
			got := map[flowKey]flowSum{}
			for _, f := range l.window(room, window).Flows {
				got[flowKey{f.Room, f.Kind, f.ResourceType(), f.From, f.To}] = flowSum{f.Amount, f.Last}
			}
			if want := l.addedUp(room, min(window, l.count)); !maps.Equal(got, want) {
				t.Fatalf("window %d, tick %d, %s: kept %v, added up %v", window, tick, room, got, want)
			}
		}
	}
}
