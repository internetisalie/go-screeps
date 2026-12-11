package lua

import (
	"maps"
	"sync"

	"go-screeps/internal/engine"
)

// flowKey is a resource flow without its amount.
type flowKey struct {
	room, kind, res string
	from, to        engine.FlowEnd
}

// flowTick is one tick's resource flows, and each room's storage after it:
// what it held of each resource.
type flowTick struct {
	tick   int64
	flows  []engine.EnergyFlow
	stored map[string]map[string]int
}

// flowSum is a flow's energy over a window, and the last tick it moved any.
type flowSum struct {
	amount int
	last   int64
}

// WindowFlow is a flow summed over a window: Amount is its energy, and Last
// the last tick of the window it moved any.
type WindowFlow struct {
	engine.EnergyFlow
	Last int64
}

// flowLog holds the energy flows of the last TrafficWindow ticks, in every
// room, for the viewer's Energy layer: recorded here every tick, as the viewer
// sees only some ticks at high speed. The room and window read last are kept
// summed as ticks come in and leave, so a read costs the room's flows, not
// the window's ticks; reading another room or window adds that one up once.
type flowLog struct {
	mu    sync.Mutex
	ticks [TrafficWindow]flowTick
	next  int
	count int
	last  int64
	watch flowWatch
}

// flowWatch is the room and window kept summed, when valid.
type flowWatch struct {
	valid  bool
	room   string
	window int
	sums   map[flowKey]flowSum
}

// add adds the room's flows of tick to the sums, or takes away those of the
// window's oldest tick: a flow's last tick then stays, as it is newer.
func (w *flowWatch) add(t *flowTick, sign int) {
	for _, f := range t.flows {
		if f.Room != w.room {
			continue
		}
		k := flowKey{f.Room, f.Kind, f.ResourceType(), f.From, f.To}
		s := w.sums[k]
		s.amount += sign * f.Amount
		if sign > 0 {
			s.last = t.tick
		}
		if s.amount == 0 {
			delete(w.sums, k)
		} else {
			w.sums[k] = s
		}
	}
}

// RoomEnergy is a room's resources over a window of ticks: its flows of each
// resource summed, and what its storage held at the start and end.
type RoomEnergy struct {
	// Span is how many ticks were counted: fewer than asked just after a
	// start or a load.
	Span  int
	Flows []WindowFlow
	// End is the window's last tick.
	End                      int64
	StorageStart, StorageEnd map[string]int
	HasStorage               bool
}

// Stored is the storage's res at the window's start and end.
func (r RoomEnergy) Stored(res string) (start, end int) {
	return r.StorageStart[res], r.StorageEnd[res]
}

// recordFlowsLocked keeps the last tick's energy flows. Callers hold stepMu.
func (r *LocalRunner) recordFlowsLocked() {
	flows := r.world.EnergyFlows()
	r.world.RLock()
	tick := r.world.GameTime
	stored := map[string]map[string]int{}
	for name, room := range r.world.Rooms {
		for _, e := range room.Entities {
			if e.Type == engine.StructureStorage {
				stored[name] = maps.Clone(e.Store)
			}
		}
	}
	r.world.RUnlock()
	r.flows.record(tick, flows, stored)
}

// slot is the tick ago ticks back, 1 being the newest.
func (l *flowLog) slot(ago int) *flowTick {
	return &l.ticks[(l.next-ago+TrafficWindow)%TrafficWindow]
}

func (l *flowLog) record(tick int64, flows []engine.EnergyFlow, stored map[string]map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.count > 0 && tick <= l.last {
		l.count, l.next = 0, 0 // another world, or an earlier one loaded: start again
		l.watch.valid = false
	}
	// A full window loses its oldest tick before the new one goes in; for the
	// longest window that is the slot about to be overwritten.
	if w := &l.watch; w.valid && l.count >= w.window {
		w.add(l.slot(w.window), -1)
	}
	slot := &l.ticks[l.next]
	slot.tick = tick
	slot.flows = append(slot.flows[:0], flows...)
	slot.stored = stored
	if w := &l.watch; w.valid {
		w.add(slot, 1)
	}
	l.next = (l.next + 1) % TrafficWindow
	l.count = min(l.count+1, TrafficWindow)
	l.last = tick
}

// EnergyFlows sums room's energy flows over the last ticks ticks.
func (r *LocalRunner) EnergyFlows(room string, ticks int) RoomEnergy {
	return r.flows.window(room, ticks)
}

// LastFlowTick is the tick the energy flows were last recorded after.
func (r *LocalRunner) LastFlowTick() int64 {
	r.flows.mu.Lock()
	defer r.flows.mu.Unlock()
	return r.flows.last
}

func (l *flowLog) window(room string, ticks int) RoomEnergy {
	l.mu.Lock()
	defer l.mu.Unlock()
	ticks = min(max(ticks, 0), TrafficWindow)
	out := RoomEnergy{Span: min(ticks, l.count), End: l.last}
	if w := &l.watch; !w.valid || w.room != room || w.window != ticks {
		*w = flowWatch{valid: true, room: room, window: ticks, sums: l.addedUp(room, out.Span)}
	}
	for k, s := range l.watch.sums {
		out.Flows = append(out.Flows, WindowFlow{engine.EnergyFlow{Room: k.room, Kind: k.kind, Resource: k.res, From: k.from, To: k.to, Amount: s.amount}, s.last})
	}
	// The storage at the window's first and last tick that had one: one
	// slot each unless the storage was built or lost inside the window.
	for ago := out.Span; ago >= 1; ago-- {
		if n, ok := l.slot(ago).stored[room]; ok {
			out.StorageStart, out.HasStorage = n, true
			break
		}
	}
	for ago := 1; ago <= out.Span; ago++ {
		if n, ok := l.slot(ago).stored[room]; ok {
			out.StorageEnd = n
			break
		}
	}
	return out
}

// addedUp is room's flows over the span newest ticks, added up tick by tick.
func (l *flowLog) addedUp(room string, span int) map[flowKey]flowSum {
	w := flowWatch{room: room, sums: map[flowKey]flowSum{}}
	for ago := span; ago >= 1; ago-- {
		w.add(l.slot(ago), 1)
	}
	return w.sums
}
