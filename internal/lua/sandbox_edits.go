package lua

import "go-screeps/internal/engine"

// SandboxEdit is one of the viewer's sandbox edits to a creep: set exactly one
// field.
type SandboxEdit struct {
	// Energy fills the creep's energy (+1) or empties it (-1).
	Energy int
	// HitsPercent sets the creep's hits to that share of its most.
	HitsPercent int
	Kill        bool
}

// Sandbox applies edit to the creep id now, between ticks, and tells the
// viewer, so the change shows while the simulation is paused.
func (r *LocalRunner) Sandbox(id string, edit SandboxEdit) error {
	if err := r.lockStep(); err != nil {
		return err
	}
	edited := r.beforeSandboxLocked()
	var err error
	switch w := r.world; {
	case edit.Kill:
		err = w.SandboxKill(id)
	case edit.HitsPercent > 0:
		err = w.SandboxHits(id, edit.HitsPercent)
	case edit.Energy != 0:
		err = w.SandboxEnergy(id, edit.Energy > 0)
	}
	if err == nil {
		edited()
	}
	r.stepMu.Unlock()
	if err == nil {
		r.notifyDebug()
	}
	return err
}

// SandboxRaid sends invaders of kinds into room from its open edge nearest
// (x, y) now, between ticks, and tells the viewer; see engine.SandboxRaid.
func (r *LocalRunner) SandboxRaid(room string, x, y int, kinds []string, boosted bool) (int, error) {
	if err := r.lockStep(); err != nil {
		return 0, err
	}
	edited := r.beforeSandboxLocked()
	n, err := r.world.SandboxRaid(room, x, y, kinds, boosted)
	if err == nil {
		edited()
	}
	r.stepMu.Unlock()
	if err == nil {
		r.notifyDebug()
	}
	return n, err
}

// SandboxDo runs edit on the world now, between ticks, and tells the viewer
// when it succeeds; edit calls one of the engine's Sandbox edits.
func (r *LocalRunner) SandboxDo(edit func(*engine.World) error) error {
	if err := r.lockStep(); err != nil {
		return err
	}
	edited := r.beforeSandboxLocked()
	err := edit(r.world)
	if err == nil {
		edited()
	}
	r.stepMu.Unlock()
	if err == nil {
		r.notifyDebug()
	}
	return err
}
