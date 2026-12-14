package lua

import (
	"maps"
	"slices"
	"strings"

	"go-screeps/internal/engine"
)

const (
	// manufacturingEvery is how many ticks apart a producer's counters are sampled; its state is
	// counted every tick.
	manufacturingEvery = 10
	// ManufacturingWindow is how many ticks of samples the runner keeps.
	ManufacturingWindow = 10000
)

// ManufacturingSample is one producer's counters at a tick and the ticks it spent in each state
// since the sample before.
type ManufacturingSample struct {
	Tick int64
	// Made and Used are the producer's counters (engine.ProducerStatus), shared: not to be
	// changed.
	Made, Used map[string]int
	States     [engine.ProducerStates]int32
}

// ProducerHistory is one producer of a bot's: how it stood after the last tick, and its samples
// over the last ManufacturingWindow ticks, oldest first.
type ProducerHistory struct {
	engine.ProducerStatus
	Samples []ManufacturingSample
	pending [engine.ProducerStates]int32 // states since the last sample
	seen    int64                        // the last tick the producer was there
}

// recordManufacturingLocked counts each bot's producers' states every tick and samples their
// counters every manufacturingEvery ticks (caller holds stepMu). A tick at or before the last
// sample means the world was replaced, and starts the samples over; a producer gone for a whole
// window is dropped.
func (r *LocalRunner) recordManufacturingLocked() {
	r.world.RLock()
	tick := r.world.GameTime
	r.world.RUnlock()
	sample := tick%manufacturingEvery == 0
	now := make(map[string][]engine.ProducerStatus, len(r.bots))
	for _, vm := range r.bots {
		now[vm.UserID] = r.world.Producers(vm.UserID, sample)
	}
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if r.manufacturing == nil {
		r.manufacturing = map[string]map[string]*ProducerHistory{}
	}
	for user, statuses := range now {
		hist := r.manufacturing[user]
		if hist == nil || anySampledSince(hist, tick) {
			hist = map[string]*ProducerHistory{}
			r.manufacturing[user] = hist
		}
		for _, st := range statuses {
			h := hist[st.Key]
			if h == nil {
				h = &ProducerHistory{}
				hist[st.Key] = h
			}
			made, used := h.Made, h.Used
			h.ProducerStatus, h.seen = st, tick
			if !sample {
				h.Made, h.Used = made, used // keep the last sampled counters
			}
			h.pending[st.State]++
			if sample {
				h.Samples = append(h.Samples, ManufacturingSample{Tick: tick, Made: st.Made, Used: st.Used, States: h.pending})
				h.pending = [engine.ProducerStates]int32{}
				if n := len(h.Samples) - ManufacturingWindow/manufacturingEvery - 1; n > 0 {
					h.Samples = append(h.Samples[:0], h.Samples[n:]...)
				}
			}
		}
		maps.DeleteFunc(hist, func(_ string, h *ProducerHistory) bool { return tick-h.seen > ManufacturingWindow })
	}
}

// anySampledSince reports whether a producer has a sample at or after tick: the world went back.
func anySampledSince(hist map[string]*ProducerHistory, tick int64) bool {
	for _, h := range hist {
		if n := len(h.Samples); n > 0 && h.Samples[n-1].Tick >= tick {
			return true
		}
	}
	return false
}

// ManufacturingHistory is user's producers in the order engine.World.Producers gives them, each
// with a copy of its samples; the counter maps are shared and must not be changed.
func (r *LocalRunner) ManufacturingHistory(user string) []ProducerHistory {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	out := make([]ProducerHistory, 0, len(r.manufacturing[user]))
	for _, h := range r.manufacturing[user] {
		c := *h
		c.Samples = slices.Clone(h.Samples)
		out = append(out, c)
	}
	rank := map[string]int{engine.ProducerFactory: 0, engine.ProducerLabs: 1, engine.ProducerDeposit: 2}
	slices.SortFunc(out, func(a, b ProducerHistory) int {
		if d := rank[a.Kind] - rank[b.Kind]; d != 0 {
			return d
		}
		return strings.Compare(a.Room+a.Key, b.Room+b.Key)
	})
	return out
}
