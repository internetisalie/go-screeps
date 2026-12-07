package lua

import (
	"sync"

	"go-screeps/internal/engine"
)

// flowKey is an energy flow without its amount.
type flowKey struct {
	room, kind string
	from, to   engine.FlowEnd
}

// flowTick is one tick's energy flows, summed by key, and each room's
// storage energy after it.
type flowTick struct {
	flows  map[flowKey]int
	stored map[string]int
}

// flowLog holds the energy flows of the last TrafficWindow ticks, in every
// room, for the viewer's Energy layer: recorded here every tick, as the viewer
// sees only some ticks at high speed.
type flowLog struct {
	mu    sync.Mutex
	ticks [TrafficWindow]flowTick
	next  int
	count int
	last  int64
}

// RoomEnergy is a room's energy over a window of ticks: its flows summed, and
// its storage's energy at the start and end.
type RoomEnergy struct {
	// Span is how many ticks were counted: fewer than asked just after a
	// start or a load.
	Span                     int
	Flows                    []engine.EnergyFlow
	StorageStart, StorageEnd int
	HasStorage               bool
}

// recordFlowsLocked keeps the last tick's energy flows. Callers hold stepMu.
func (r *LocalRunner) recordFlowsLocked() {
	flows := r.world.EnergyFlows()
	r.world.RLock()
	tick := r.world.GameTime
	stored := map[string]int{}
	for name, room := range r.world.Rooms {
		for _, e := range room.Entities {
			if e.Type == engine.StructureStorage {
				stored[name] = e.UsedCapacity(engine.ResourceEnergy)
			}
		}
	}
	r.world.RUnlock()
	r.flows.record(tick, flows, stored)
}

func (l *flowLog) record(tick int64, flows []engine.EnergyFlow, stored map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.count > 0 && tick <= l.last {
		l.count, l.next = 0, 0 // another world, or an earlier one loaded: start again
	}
	slot := &l.ticks[l.next]
	if slot.flows == nil {
		slot.flows = map[flowKey]int{}
	}
	clear(slot.flows)
	for _, f := range flows {
		slot.flows[flowKey{f.Room, f.Kind, f.From, f.To}] += f.Amount
	}
	slot.stored = stored
	l.next = (l.next + 1) % TrafficWindow
	l.count = min(l.count+1, TrafficWindow)
	l.last = tick
}

// EnergyFlows sums room's energy flows over the last ticks ticks.
func (r *LocalRunner) EnergyFlows(room string, ticks int) RoomEnergy {
	return r.flows.window(room, ticks)
}

func (l *flowLog) window(room string, ticks int) RoomEnergy {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := RoomEnergy{Span: min(max(ticks, 0), l.count)}
	sums := map[flowKey]int{}
	for i := out.Span; i >= 1; i-- { // oldest first
		t := &l.ticks[(l.next-i+TrafficWindow)%TrafficWindow]
		for k, n := range t.flows {
			if k.room == room {
				sums[k] += n
			}
		}
		if n, ok := t.stored[room]; ok {
			if !out.HasStorage {
				out.StorageStart, out.HasStorage = n, true
			}
			out.StorageEnd = n
		}
	}
	for k, n := range sums {
		out.Flows = append(out.Flows, engine.EnergyFlow{Room: k.room, Kind: k.kind, From: k.from, To: k.to, Amount: n})
	}
	return out
}
