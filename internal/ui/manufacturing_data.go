package ui

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// manufacturingWindows are the spans the Manufacturing page sums over, in ticks.
var manufacturingWindows = []int64{1000, lua.ManufacturingWindow}

// manufacturingBuckets is how many columns a producer's output is charted in.
const manufacturingBuckets = 50

// producerSummary is one producer over the Manufacturing page's window: what it made and used,
// the ticks it spent in each state, and its output per product in manufacturingBuckets
// columns, oldest first.
type producerSummary struct {
	engine.ProducerStatus
	made, used map[string]int
	states     [engine.ProducerStates]int32
	buckets    []map[string]int
	from, to   int64 // the window's first and last tick
}

// summarizeProducers sums each producer's samples over the window ticks up to the newest
// sample. Counters are taken against the last sample at or before the window's start, or the
// first sample when the history starts later; states are summed over the samples inside it.
func summarizeProducers(hist []lua.ProducerHistory, window int64) []producerSummary {
	var to int64
	for _, h := range hist {
		if n := len(h.Samples); n > 0 {
			to = max(to, h.Samples[n-1].Tick)
		}
	}
	from := to - window
	out := make([]producerSummary, 0, len(hist))
	for _, h := range hist {
		s := h.Samples
		if len(s) == 0 || s[len(s)-1].Tick <= from {
			continue
		}
		base := s[0]
		for _, x := range s {
			if x.Tick > from {
				break
			}
			base = x
		}
		last := s[len(s)-1]
		sum := producerSummary{
			ProducerStatus: h.ProducerStatus, from: from, to: to,
			made: countsSince(last.Made, base.Made), used: countsSince(last.Used, base.Used),
			buckets: make([]map[string]int, manufacturingBuckets),
		}
		for i, x := range s {
			if x.Tick <= from {
				continue
			}
			for k, v := range x.States {
				sum.states[k] += v
			}
			if i == 0 {
				continue
			}
			b := min(int((x.Tick-from-1)*manufacturingBuckets/window), manufacturingBuckets-1)
			for res, n := range countsSince(x.Made, s[i-1].Made) {
				if sum.buckets[b] == nil {
					sum.buckets[b] = map[string]int{}
				}
				sum.buckets[b][res] += n
			}
		}
		out = append(out, sum)
	}
	return out
}

// countsSince is what each counter in now gained over then; counters that did not grow are left
// out.
func countsSince(now, then map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range now {
		if d := v - then[k]; d > 0 {
			out[k] = d
		}
	}
	return out
}

// ticks is how many ticks of states the summary holds.
func (s producerSummary) ticks() int64 {
	var n int64
	for _, v := range s.states {
		n += int64(v)
	}
	return n
}

// utilisation is the share of the window the producer worked, or -1 before a tick of states.
func (s producerSummary) utilisation() float64 {
	n := s.ticks()
	if n == 0 {
		return -1
	}
	return float64(s.states[engine.ProducerWorking]) / float64(n)
}

// stateShare is one state and its share of the ticks.
type stateShare struct {
	state engine.ProducerState
	share float64
}

// shares are the states the producer spent ticks in, working first, then the idle ones from
// the most ticks.
func (s producerSummary) shares() []stateShare {
	n := s.ticks()
	if n == 0 {
		return nil
	}
	var out []stateShare
	for st, v := range s.states {
		if v > 0 {
			out = append(out, stateShare{engine.ProducerState(st), float64(v) / float64(n)})
		}
	}
	slices.SortStableFunc(out, func(a, b stateShare) int {
		if (a.state == engine.ProducerWorking) != (b.state == engine.ProducerWorking) {
			if a.state == engine.ProducerWorking {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.share, a.share)
	})
	return out
}

// idleText is why the producer stood idle, with each reason's share: "no input 52% · no energy
// 8%", or "—" when it never did.
func (s producerSummary) idleText() string {
	var parts []string
	for _, sh := range s.shares() {
		if sh.state != engine.ProducerWorking {
			parts = append(parts, fmt.Sprintf("%s %s", sh.state, sharePercent(sh.share)))
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

// sharePercent is a share as a whole percent, "<1%" for a share that rounds to nothing.
func sharePercent(share float64) string {
	p := int(share*100 + 0.5)
	if p == 0 && share > 0 {
		return "<1%"
	}
	return fmt.Sprintf("%d%%", p)
}

// countsText is the n largest counts, largest first then by name: "500 U · 200 energy"; "—"
// when there are none.
func countsText(m map[string]int, n int) string {
	keys := slices.SortedFunc(maps.Keys(m), func(a, b string) int {
		if d := cmp.Compare(m[b], m[a]); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	if len(keys) == 0 {
		return "—"
	}
	parts := make([]string, 0, n)
	for _, k := range keys[:min(n, len(keys))] {
		parts = append(parts, groupThousands(m[k])+" "+k)
	}
	return strings.Join(parts, " · ")
}

// total is the sum of a count map.
func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// manufacturingTotals are the page's tiles: units the factories made, units the labs
// reacted, what deposits gave by resource, and the share of ticks the factories and labs
// worked (-1 before any).
type manufacturingTotals struct {
	commodities, compounds int
	harvested              map[string]int
	utilisation            float64
}

func totalManufacturing(sums []producerSummary) manufacturingTotals {
	t := manufacturingTotals{harvested: map[string]int{}, utilisation: -1}
	var working, ticks int64
	for _, s := range sums {
		switch s.Kind {
		case engine.ProducerFactory:
			t.commodities += total(s.made)
		case engine.ProducerLabs:
			t.compounds += total(s.made)
		case engine.ProducerDeposit:
			for k, v := range s.made {
				t.harvested[k] += v
			}
			continue
		}
		working += int64(s.states[engine.ProducerWorking])
		ticks += s.ticks()
	}
	if ticks > 0 {
		t.utilisation = float64(working) / float64(ticks)
	}
	return t
}

// producerName is a producer's name in the table: Factory, Labs ×3, Deposit.
func producerName(p engine.ProducerStatus) string {
	switch p.Kind {
	case engine.ProducerLabs:
		return fmt.Sprintf("Labs ×%d", p.Labs)
	case engine.ProducerDeposit:
		return "Deposit"
	}
	return "Factory"
}

// bucketTotals are a summary's output per column, all products together.
func (s producerSummary) bucketTotals() []float32 {
	out := make([]float32, len(s.buckets))
	for i, b := range s.buckets {
		out[i] = float32(total(b))
	}
	return out
}

// products are the products in the summary's columns, most made first.
func (s producerSummary) products() []string {
	sums := map[string]int{}
	for _, b := range s.buckets {
		for k, v := range b {
			sums[k] += v
		}
	}
	return slices.SortedFunc(maps.Keys(sums), func(a, b string) int {
		if d := cmp.Compare(sums[b], sums[a]); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
}
