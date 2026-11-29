package lua

import (
	"errors"
	"math"

	rt "github.com/arnodel/golua/runtime"
)

// CPU accounting follows Screeps. One CPU is one millisecond of metered work:
// Lua instructions as counted by golua plus fixed charges for Go-side API work
// (object preparation, room.find, path searches, Memory snapshots), calibrated
// so metered time tracks wall time on this engine. Metering rather than timing
// makes interruption reproducible: a GC pause or a busy host never decides
// which turn is cut short.
//
//   - Game.cpu.limit is the per-tick allowance. As on the official server with
//     CPU Unlock, it grows with the bot's GCL: Limit + PerGCL per level, up to
//     LimitMax (Screeps: 20 + 10 per GCL level, at most 300). Unused allowance
//     accumulates in Game.cpu.bucket, up to BucketMax.
//   - Game.cpu.tickLimit = min(TickLimitMax, limit + bucket) is the hard budget
//     for this turn; it is never below limit.
//   - A turn that reaches tickLimit is interrupted. Intents it already issued
//     stand; its Memory changes are discarded, as Screeps never serializes
//     Memory for a terminated script.
//   - After each turn, bucket = clamp(bucket + limit - used, 0, BucketMax).
//
// A wall-clock backstop (a multiple of tickLimit) still guards against a Go
// call that stalls without charging CPU.

// CPUConfig sets a bot's Screeps-style CPU allowance, in CPU (metered ms).
type CPUConfig struct {
	Limit        float64 // Game.cpu.limit before GCL (Screeps: 20)
	PerGCL       float64 // added to Limit per GCL level (Screeps CPU Unlock: 10); 0 keeps Limit fixed
	LimitMax     float64 // ceiling on Limit + PerGCL·GCL (Screeps: 300); 0 for none
	TickLimitMax float64 // ceiling on Game.cpu.tickLimit (Screeps: 500)
	BucketMax    float64 // ceiling on Game.cpu.bucket (Screeps: 10,000)
}

const (
	// DefaultCPULimit is the per-bot allowance before GCL, sized for 300
	// simulation ticks per second: 3.33 ms per tick, less engine time outside
	// the bots. It stands for Screeps' base of 20 CPU, so the GCL terms below
	// are Screeps' scaled by the same factor.
	DefaultCPULimit = 2.0
	screepsBaseCPU  = 20.0
	screepsPerGCL   = 10.0
	screepsLimitMax = 300.0
	screepsTickMax  = 500.0
	screepsBucket   = 10000.0
)

// DefaultCPUConfig is the Screeps model for a CPU-unlocked account, scaled to
// the 300 TPS allowance: 2 + 1 per GCL level, at most 30.
func DefaultCPUConfig() CPUConfig {
	scale := DefaultCPULimit / screepsBaseCPU
	return CPUConfig{
		Limit:        DefaultCPULimit,
		PerGCL:       screepsPerGCL * scale,
		LimitMax:     screepsLimitMax * scale,
		TickLimitMax: screepsTickMax,
		BucketMax:    screepsBucket,
	}
}

// limitAt is Game.cpu.limit for an account at GCL level gcl.
func (c CPUConfig) limitAt(gcl int) float64 {
	limit := c.Limit + c.PerGCL*float64(max(gcl, 1))
	if c.LimitMax > 0 {
		limit = min(limit, max(c.LimitMax, c.Limit))
	}
	return limit
}

func (c CPUConfig) normalized() CPUConfig {
	if c.Limit <= 0 {
		c.Limit = DefaultCPULimit
	}
	if c.TickLimitMax < c.Limit {
		c.TickLimitMax = max(c.Limit, screepsTickMax)
	}
	if c.BucketMax < 0 {
		c.BucketMax = 0
	}
	return c
}

// CPUTurn records the metered cost of the bot's last turn.
type CPUTurn struct {
	Seq         uint64  // counts the bot's metered turns, from 1
	Used        float64 // CPU charged to the turn, including Game preparation
	TickLimit   float64 // hard budget the turn ran under
	Bucket      float64 // bucket after the turn
	Interrupted bool    // the turn reached tickLimit (or the wall backstop)
}

// ErrCPULimit marks a turn interrupted at Game.cpu.tickLimit.
var ErrCPULimit = errors.New("CPU limit reached")

func cpuUnits(cpu float64) uint64 {
	return uint64(math.Ceil(cpu * cpuUnitsPerMs))
}

func unitsCPU(u uint64) float64 {
	return float64(u) / cpuUnitsPerMs
}

// charge bills Go-side work to the running turn. It may interrupt the turn,
// so callers must not hold the world lock.
func (vm *BotVM) charge(units uint64) {
	if vm.R != nil {
		vm.R.MainThread().RequireCPU(units)
	}
}

// cpuLimit is Game.cpu.limit for the current turn: the limit at the GCL read
// when the turn began, or the base limit before the first turn.
func (vm *BotVM) cpuLimit() float64 {
	if vm.limit > 0 {
		return vm.limit
	}
	return vm.CPU.normalized().Limit
}

// tickLimit is this turn's hard budget under the current bucket. It is never
// below Game.cpu.limit.
func (vm *BotVM) tickLimit() float64 {
	c := vm.CPU.normalized()
	limit := vm.cpuLimit()
	return max(limit, min(c.TickLimitMax, limit+max(vm.Bucket, 0)))
}

// settleBucket charges a finished turn to the bucket.
func (vm *BotVM) settleBucket(used float64) {
	c := vm.CPU.normalized()
	vm.Bucket = min(max(vm.Bucket+vm.cpuLimit()-used, 0), c.BucketMax)
}

// usedCPU reports CPU charged so far in the running turn.
func (vm *BotVM) usedCPU() float64 {
	if vm.R == nil {
		return 0
	}
	return unitsCPU(vm.R.MainThread().RuntimeContext().UsedResources().Cpu)
}

// Fixed charges for Go-side work, in golua units (cpuUnitsPerMs per CPU).
// Calibrated on 2,000-tick replays of the three reference saves by fitting
// per-turn wall time to the metered quantities: metered mean CPU is within
// 9% of mean wall time for both stock bots on each save. Per-turn wall time
// is noisy (GC, scheduling), so individual turns can differ much more.
const (
	chargeTurn       = 5_000 // Game table, cpu/map helpers
	chargeEntityWrap = 100   // first lookup of a game object in a turn; ~45 measured warm
	chargeRoomWrap   = 400   // first lookup of a room in a turn; ~330 measured
	chargeFindCall   = 500
	chargeFindID     = 10
	chargeMoveCall   = 800 // moveTo or PathFinder.search, before node expansions
	chargePathOp     = 15  // per A* node expansion
	chargeRouteRoom  = 100 // per room expanded by a room route search
	chargeMemValue   = 4   // per Memory value snapshotted
)

// memSnapshot records Memory's contents table by table so a terminated turn
// can be rolled back in place. Table identity is preserved: a bot holding a
// reference to a Memory subtable sees the restored contents.
type memSnapshot struct {
	root   rt.Value
	tables []*rt.Table
	spans  []int // spans[i] is the end of tables[i]'s pairs in kv
	kv     []rt.Value
	seen   map[*rt.Table]bool
	values int
}

func (s *memSnapshot) take(root rt.Value) {
	s.root = root
	s.tables = s.tables[:0]
	s.spans = s.spans[:0]
	s.kv = s.kv[:0]
	s.values = 0
	if s.seen == nil {
		s.seen = make(map[*rt.Table]bool, 256)
	} else {
		clear(s.seen)
	}
	if t, ok := root.TryTable(); ok {
		s.walk(t)
	}
}

func (s *memSnapshot) walk(t *rt.Table) {
	if s.seen[t] {
		return
	}
	s.seen[t] = true
	start := len(s.kv)
	for k, v, ok := t.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = t.Next(k) {
		s.kv = append(s.kv, k, v)
		s.values++
	}
	end := len(s.kv)
	s.tables = append(s.tables, t)
	s.spans = append(s.spans, end)
	// This table's pairs are complete; children append after them.
	for j := start + 1; j < end; j += 2 {
		if sub, isTbl := s.kv[j].TryTable(); isTbl {
			s.walk(sub)
		}
	}
}

// restore puts every snapshotted table back to its recorded contents and
// returns the recorded root value.
func (s *memSnapshot) restore() rt.Value {
	var keys []rt.Value
	start := 0
	for i, t := range s.tables {
		keys = keys[:0]
		for k, _, ok := t.Next(rt.NilValue); ok && !k.IsNil(); k, _, ok = t.Next(k) {
			keys = append(keys, k)
		}
		for _, k := range keys {
			t.Set(k, rt.NilValue)
		}
		end := s.spans[i]
		for j := start; j < end; j += 2 {
			t.Set(s.kv[j], s.kv[j+1])
		}
		start = end
	}
	return s.root
}
