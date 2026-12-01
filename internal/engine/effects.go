package engine

import "slices"

// Effect kinds (EFFECT_*). Power effects are not modelled.
const (
	EffectInvulnerability = 1001
	EffectCollapseTimer   = 1002
)

// Effect is one of an object's effects: kind until EndTime, a reference tick (the
// reference's gameTime, GameTime-1 while Go processes a turn).
type Effect struct {
	Effect   int   `json:"effect"`
	EndTime  int64 `json:"endTime"`
	Duration int64 `json:"duration,omitempty"`
}

// EffectEnd is the end time of e's effect of kind, or 0 when it has none.
func (e *Entity) EffectEnd(kind int) int64 {
	for _, f := range e.Effects {
		if f.Effect == kind {
			return f.EndTime
		}
	}
	return 0
}

// SetEffect gives e an effect of kind ending at endTime, replacing any it had.
func (e *Entity) SetEffect(kind int, endTime, duration int64) {
	e.Effects = slices.DeleteFunc(e.Effects, func(f Effect) bool { return f.Effect == kind })
	e.Effects = append(e.Effects, Effect{Effect: kind, EndTime: endTime, Duration: duration})
}

// invulnerableFor is what the game API checks: an invulnerability effect with ticks
// remaining (endTime - Game.time > 0), seen by an intent queued at tick w.GameTime.
func (e *Entity) invulnerableFor(w *World) bool {
	return e.EffectEnd(EffectInvulnerability) > w.GameTime
}

// invulnerableAt reports an invulnerability effect whose endTime is past now (the processor's
// gameTime); inclusive also counts one ending at now, as rangedMassAttack.js and
// dismantle.js do with endTime >= gameTime.
func (e *Entity) invulnerableAt(now int64, inclusive bool) bool {
	end := e.EffectEnd(EffectInvulnerability)
	return end > now || (inclusive && end != 0 && end == now)
}

// collapsed reports a collapse timer that has run out by now (processor.js: endTime <= gameTime).
func (e *Entity) collapsed(now int64) bool {
	end := e.EffectEnd(EffectCollapseTimer)
	return end != 0 && end <= now
}

func cloneEffects(src []Effect) []Effect {
	if len(src) == 0 {
		return nil
	}
	return slices.Clone(src)
}
