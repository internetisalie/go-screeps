package lua

import (
	"sync"
	"time"
)

// MetricsCapacity is the longest profiler window, in ticks. The ring keeps one
// more tick so a full window has MetricsCapacity tick-to-tick intervals.
const (
	MetricsCapacity = 1000
	ringSize        = MetricsCapacity + 1
)

// TickSample is the engine's wall-clock timing of one simulation tick.
type TickSample struct {
	Tick int64
	// Start is when the step began waiting for the step lock; End is when it
	// finished. The gap from one End to the next Start is time between ticks.
	Start, End time.Time
	// World is the engine's step; Monitor is the runner's recording of what the step did (the
	// bot logs' world events, energy, finance, manufacturing, traffic and flows) for the viewer.
	Lock, Bots, World, Monitor, Summaries, Autosave time.Duration
}

// TurnSample is one bot turn as metered by the engine.
type TurnSample struct {
	Tick                          int64
	CPU, Limit, TickLimit, Bucket float64
	BucketMax                     float64
	Wall                          time.Duration
	Interrupted, Failed           bool
	// Alloc is the bytes the turn allocated (CPUTurn.Alloc).
	Alloc uint64
	// Memory is the size of the bot's Memory as saved, in bytes, measured at most every
	// memorySizeEvery; -1 for an NPC script, which has none.
	Memory int
	// Rooms is how many rooms an NPC script's tick ran in; Limit is theirs summed.
	Rooms int
}

// BotMetrics holds one bot's recent turns, oldest first. An NPC script's turn is a tick:
// its calls for every room summed, under their summed limits, with no bucket.
type BotMetrics struct {
	Username string
	NPC      bool
	Turns    []TurnSample
}

// Metrics is a copy of the runner's recent ticks and bot turns, oldest first.
type Metrics struct {
	Ticks []TickSample
	Bots  []BotMetrics
}

type ring[T any] struct {
	buf  []T
	next int
}

func (r *ring[T]) push(v T) {
	if len(r.buf) < ringSize {
		r.buf = append(r.buf, v)
		return
	}
	r.buf[r.next] = v
	r.next = (r.next + 1) % ringSize
}

// last copies up to n of the newest entries, oldest first.
func (r *ring[T]) last(n int) []T {
	total := len(r.buf)
	n = min(max(n, 0), total)
	out := make([]T, 0, n)
	for i := total - n; i < total; i++ {
		out = append(out, r.buf[(r.next+i)%total])
	}
	return out
}

type runnerMetrics struct {
	mu    sync.Mutex
	ticks ring[TickSample]
	turns map[string]*ring[TurnSample]
	order []BotMetrics      // names in runner order, without turns
	seen  map[string]uint64 // last recorded CPUTurn.Seq per bot, NPCTurn.Seq per NPC script
	// memory is each bot's last measured Memory size, and when it was measured.
	memory map[string]memorySize
}

type memorySize struct {
	bytes int
	at    time.Time
}

// memorySizeEvery is how often a bot's Memory is encoded to measure it.
const memorySizeEvery = time.Second

// memorySize is the size of vm's Memory as saved, measured again when the last is older than
// memorySizeEvery. The step lock is held, so the bot is between turns.
func (m *runnerMetrics) memorySize(vm *BotVM, now time.Time) int {
	last, ok := m.memory[vm.Username]
	if ok && now.Sub(last.at) < memorySizeEvery {
		return last.bytes
	}
	last = memorySize{bytes: vm.MemorySize(), at: now}
	m.memory[vm.Username] = last
	return last.bytes
}

func (m *runnerMetrics) record(tick TickSample, bots []*BotVM, npcs []*NPCScript) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ticks.push(tick)
	if m.turns == nil {
		m.turns, m.seen, m.memory = map[string]*ring[TurnSample]{}, map[string]uint64{}, map[string]memorySize{}
	}
	m.order = m.order[:0]
	for _, vm := range bots {
		if vm == nil {
			continue
		}
		m.order = append(m.order, BotMetrics{Username: vm.Username})
		turn := vm.Turn()
		if turn.Seq == 0 || turn.Seq == m.seen[vm.Username] {
			continue // no metered turn this tick
		}
		m.seen[vm.Username] = turn.Seq
		wall, errText := vm.Stats()
		cfg := vm.CPU.normalized()
		m.push(vm.Username, TurnSample{Tick: tick.Tick, CPU: turn.Used, Limit: vm.cpuLimit(), TickLimit: turn.TickLimit, Bucket: turn.Bucket, BucketMax: cfg.BucketMax, Wall: wall, Interrupted: turn.Interrupted, Failed: errText != "", Alloc: turn.Alloc, Memory: m.memorySize(vm, tick.End)})
	}
	for _, s := range npcs {
		name := s.Name()
		m.order = append(m.order, BotMetrics{Username: name, NPC: true})
		turn := s.Turn()
		if turn.Seq == 0 || turn.Seq == m.seen[name] {
			continue
		}
		m.seen[name] = turn.Seq
		limit := s.CPU * float64(turn.Calls)
		m.push(name, TurnSample{Tick: turn.Tick, CPU: turn.Used, Limit: limit, TickLimit: limit, Wall: turn.Wall, Interrupted: turn.Interrupted, Failed: turn.Failed, Rooms: turn.Calls, Alloc: turn.Alloc, Memory: -1})
	}
}

func (m *runnerMetrics) push(name string, t TurnSample) {
	r := m.turns[name]
	if r == nil {
		r = &ring[TurnSample]{}
		m.turns[name] = r
	}
	r.push(t)
}

func (m *runnerMetrics) snapshot(n int) Metrics {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Metrics{Ticks: m.ticks.last(n)}
	for _, b := range m.order {
		if r := m.turns[b.Username]; r != nil {
			b.Turns = r.last(n)
		}
		out.Bots = append(out.Bots, b)
	}
	return out
}

// Metrics returns up to the last n ticks (at most MetricsCapacity+1) and each
// bot's turns over them. It copies; call it when the UI rebuilds, not per tick.
func (r *LocalRunner) Metrics(n int) Metrics { return r.metrics.snapshot(n) }

// MeasuredTPS reports the simulation rate over about the last second, or 0
// when no tick has finished in the last two seconds.
func (r *LocalRunner) MeasuredTPS(now time.Time) float64 {
	m := &r.metrics
	m.mu.Lock()
	defer m.mu.Unlock()
	// About a second of ticks is enough; at most the whole ring.
	return TicksPerSecond(m.ticks.last(tpsCopyHint), now)
}

// tpsCopyHint bounds the ticks MeasuredTPS copies: a second at 600 t/s.
const tpsCopyHint = 600

// TicksPerSecond is the rate of the newest ticks spanning about one second.
func TicksPerSecond(ticks []TickSample, now time.Time) float64 {
	if len(ticks) < 2 {
		return 0
	}
	newest := ticks[len(ticks)-1].End
	if now.Sub(newest) > 2*time.Second {
		return 0
	}
	i := len(ticks) - 2
	for i > 0 && newest.Sub(ticks[i].End) < time.Second {
		i--
	}
	span := newest.Sub(ticks[i].End)
	if span <= 0 {
		return 0
	}
	return float64(len(ticks)-1-i) / span.Seconds()
}

// TurnStats summarizes a bot's turns.
type TurnStats struct {
	Turns, Interrupted, Failed int
	Mean, Peak, Min            float64 // metered CPU per turn
	Limit, Bucket, BucketMin   float64
	BucketMax                  float64
	WallMean                   time.Duration
	AllocMean, AllocPeak       float64 // bytes allocated per turn
	Memory                     int     // the newest Memory size, in bytes; -1 for an NPC script
}

// SummarizeTurns reduces turns (oldest first) to their CPU and bucket figures.
func SummarizeTurns(turns []TurnSample) TurnStats {
	var s TurnStats
	if len(turns) == 0 {
		return s
	}
	last := turns[len(turns)-1]
	s.Turns, s.Limit, s.Bucket, s.BucketMax, s.Memory = len(turns), last.Limit, last.Bucket, last.BucketMax, last.Memory
	s.Min, s.BucketMin = turns[0].CPU, turns[0].Bucket
	var cpu, alloc float64
	var wall time.Duration
	for _, t := range turns {
		cpu += t.CPU
		alloc += float64(t.Alloc)
		s.AllocPeak = max(s.AllocPeak, float64(t.Alloc))
		wall += t.Wall
		s.Peak, s.Min = max(s.Peak, t.CPU), min(s.Min, t.CPU)
		s.BucketMin = min(s.BucketMin, t.Bucket)
		if t.Interrupted {
			s.Interrupted++
		}
		if t.Failed {
			s.Failed++
		}
	}
	s.Mean = cpu / float64(len(turns))
	s.AllocMean = alloc / float64(len(turns))
	s.WallMean = wall / time.Duration(len(turns))
	return s
}

// TickStats is the mean wall time per tick and where it went.
type TickStats struct {
	Ticks                                                 int
	TPS                                                   float64
	Wall, Lock, Bots, World, Monitor, Summaries, Autosave time.Duration
	Between                                               time.Duration // outside the step: tick pacing, the UI, a pause
}

// SummarizeTicks averages ticks (oldest first). Wall time per tick is the
// span between consecutive tick ends, so it includes time between ticks.
func SummarizeTicks(ticks []TickSample) TickStats {
	var s TickStats
	if len(ticks) < 2 {
		return s
	}
	timed := ticks[1:] // each has a predecessor to measure from
	s.Ticks = len(timed)
	n := time.Duration(s.Ticks)
	span := ticks[len(ticks)-1].End.Sub(ticks[0].End)
	s.Wall = span / n
	if span > 0 {
		s.TPS = float64(s.Ticks) / span.Seconds()
	}
	var busy time.Duration
	for _, t := range timed {
		s.Lock += t.Lock
		s.Bots += t.Bots
		s.World += t.World
		s.Monitor += t.Monitor
		s.Summaries += t.Summaries
		s.Autosave += t.Autosave
		busy += t.End.Sub(t.Start)
	}
	s.Lock, s.Bots, s.World, s.Monitor = s.Lock/n, s.Bots/n, s.World/n, s.Monitor/n
	s.Summaries, s.Autosave = s.Summaries/n, s.Autosave/n
	s.Between = max(span-busy, 0) / n
	return s
}
