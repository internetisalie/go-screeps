package lua

import (
	"sync"

	"go-screeps/internal/engine"
)

// TrafficWindow is the most ticks Traffic counts over.
const TrafficWindow = 1000

// trafficVisit is one creep standing on one tile at the end of a tick.
type trafficVisit struct {
	room string
	tile uint16 // y*RoomSize + x
}

// trafficLog holds where every creep stood after each of the last TrafficWindow ticks,
// in every room, for the viewer's traffic heatmap: it is counted here, every tick, as the
// viewer sees only some ticks at high speed.
type trafficLog struct {
	mu    sync.Mutex
	ticks [TrafficWindow][]trafficVisit
	next  int   // the slot the next tick goes in
	count int   // how many slots hold a tick
	last  int64 // the tick recorded last
}

// recordTrafficLocked notes where every creep stands after a tick. Callers hold stepMu.
func (r *LocalRunner) recordTrafficLocked() {
	r.world.RLock()
	tick := r.world.GameTime
	t := &r.traffic
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.count > 0 && tick <= t.last {
		t.count, t.next = 0, 0 // another world, or an earlier one loaded: start again
	}
	visits := t.ticks[t.next][:0]
	for name, room := range r.world.Rooms {
		for _, e := range room.Entities {
			if e.Type == engine.TypeCreep && e.X >= 0 && e.Y >= 0 && e.X < engine.RoomSize && e.Y < engine.RoomSize {
				visits = append(visits, trafficVisit{room: name, tile: uint16(e.Y*engine.RoomSize + e.X)})
			}
		}
	}
	r.world.RUnlock()
	t.ticks[t.next] = visits
	t.next = (t.next + 1) % TrafficWindow
	t.count = min(t.count+1, TrafficWindow)
	t.last = tick
}

// Traffic counts, for each tile of room, the ticks a creep stood on it over the last ticks
// ticks, and how many ticks it had to count: fewer than asked just after a start or a load.
func (r *LocalRunner) Traffic(room string, ticks int) (counts [engine.RoomSize * engine.RoomSize]uint16, span int) {
	t := &r.traffic
	t.mu.Lock()
	defer t.mu.Unlock()
	span = min(max(ticks, 0), t.count)
	for i := 1; i <= span; i++ {
		for _, v := range t.ticks[(t.next-i+TrafficWindow)%TrafficWindow] {
			if v.room == room && counts[v.tile] < ^uint16(0) {
				counts[v.tile]++
			}
		}
	}
	return counts, span
}
