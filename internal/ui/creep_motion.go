package ui

import (
	"math"
	"time"

	"go-screeps/internal/screeps"
)

type creepAnim struct {
	prevX, prevY float32
	curX, curY   float32
}

type creepMotion struct {
	anims      map[string]creepAnim
	creepPos   map[string][2]float32
	lastTick   int64
	tickAt     time.Time
	tickPeriod time.Duration
}

func newCreepMotion(period time.Duration) creepMotion {
	return creepMotion{tickPeriod: period, creepPos: make(map[string][2]float32)}
}

func (s *creepMotion) reset() {
	clear(s.creepPos)
	s.anims = nil
	s.tickAt = time.Time{}
	s.lastTick = 0
}

func (s *creepMotion) observe(newSnap screeps.RoomSnapshot, neighbors []*screeps.RoomSnapshot, now time.Time) {
	if newSnap.GameTime != s.lastTick && newSnap.GameTime > 0 {
		estimateTickPeriod(s, newSnap, now)
		s.tickAt = now
		s.lastTick = newSnap.GameTime

		nextAnims := make(map[string]creepAnim, len(newSnap.Objects))
		addRoomCreeps := func(objs []screeps.RoomObject) {
			for _, obj := range objs {
				if obj.Type != "creep" && obj.Type != "powerCreep" {
					continue
				}
				nx, ny := float32(obj.X), float32(obj.Y)
				if old, ok := s.anims[obj.ID]; ok && math.Abs(float64(nx-old.curX)) <= 1 && math.Abs(float64(ny-old.curY)) <= 1 {
					nextAnims[obj.ID] = creepAnim{prevX: old.curX, prevY: old.curY, curX: nx, curY: ny}
				} else {
					nextAnims[obj.ID] = creepAnim{prevX: nx, prevY: ny, curX: nx, curY: ny}
				}
			}
		}
		addRoomCreeps(newSnap.Objects)
		for _, nb := range neighbors {
			if nb != nil {
				addRoomCreeps(nb.Objects)
			}
		}
		s.anims = nextAnims
		for id := range s.creepPos {
			if _, alive := nextAnims[id]; !alive {
				delete(s.creepPos, id)
			}
		}
	}
}

func estimateTickPeriod(s *creepMotion, newSnap screeps.RoomSnapshot, now time.Time) {
	if !s.tickAt.IsZero() && s.lastTick > 0 && newSnap.GameTime > s.lastTick {
		deltaTicks := newSnap.GameTime - s.lastTick
		dt := now.Sub(s.tickAt)
		perTick := dt / time.Duration(deltaTicks)
		if perTick >= 500*time.Microsecond && perTick <= 2*time.Second {
			s.tickPeriod = (s.tickPeriod*3 + perTick) / 4
		}
	}
}

func (s *creepMotion) advance(now time.Time) bool {
	if len(s.anims) == 0 || s.tickAt.IsZero() {
		return false
	}
	rawT := float32(now.Sub(s.tickAt)) / float32(s.tickPeriod)
	if rawT > 1 {
		rawT = 1
	}
	// Smoothstep easing
	ease := rawT * rawT * (3 - 2*rawT)
	moving := false
	for id, a := range s.anims {
		if a.prevX != a.curX || a.prevY != a.curY {
			if rawT < 1 {
				moving = true
			}
			s.creepPos[id] = [2]float32{
				a.prevX + (a.curX-a.prevX)*ease,
				a.prevY + (a.curY-a.prevY)*ease,
			}
		} else {
			s.creepPos[id] = [2]float32{a.curX, a.curY}
		}
	}
	return moving
}

// Beam pulses run a beam's length every flowTicks ticks, but never more than flowMaxRate times
// a second, past which they would strobe.
const (
	flowTicks   = 5
	flowMaxRate = 2.5
)

// flowRate is how many times a second the map's beam pulses run their beams: with the tick rate,
// and not at all while the simulation is paused or stopped.
func (s *worldScene) flowRate() float32 {
	if r := s.session.localRunner; r != nil && (r.Paused() || r.DebugStatus().Stop != nil) {
		return 0
	}
	if s.motion.tickPeriod <= 0 {
		return 0
	}
	return float32(min(1/s.motion.tickPeriod.Seconds()/flowTicks, flowMaxRate))
}
