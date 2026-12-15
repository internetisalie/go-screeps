package lua

import "slices"

// heldBot is a saved bot that is not running: its script did not load when the save was opened.
// What the save holds for it is written back into every later save, so a start without its
// script loses nothing, and a bot of that name registered later takes it up.
type heldBot struct {
	// pos is where it stood in the save's bots, so it keeps its place there; -1 for a bot only
	// a save from before bots could change names, by its Memory.
	pos       int
	saved     SavedBot
	memory    map[string]any
	bucket    float64
	hasBucket bool
}

// registerLocked adds vm to the bots, with any held state of its name. The caller holds stepMu.
func (r *LocalRunner) registerLocked(vm *BotVM) {
	if h, ok := r.held[vm.Username]; ok {
		if h.memory != nil {
			vm.ImportMemory(h.memory)
		}
		if h.hasBucket {
			vm.Bucket = h.bucket
		}
		delete(r.held, vm.Username)
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()
}

// holdSavedLocked keeps what sf holds for each bot it names that is not running. The caller
// holds stepMu.
func (r *LocalRunner) holdSavedLocked(sf *SaveFile) {
	hold := func(name string, h heldBot) {
		if r.botLocked(name) != nil {
			return
		}
		if _, ok := r.held[name]; ok {
			return
		}
		h.memory = sf.Memories[name]
		h.bucket, h.hasBucket = sf.Buckets[name]
		if r.held == nil {
			r.held = make(map[string]heldBot)
		}
		r.held[name] = h
	}
	for i, b := range sf.Bots {
		hold(b.Name, heldBot{pos: i, saved: b})
	}
	names := make([]string, 0, len(sf.Memories))
	for name := range sf.Memories {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		hold(name, heldBot{pos: -1})
	}
}

// HeldBots names the saved bots that are not running, whose saved state every save keeps.
func (r *LocalRunner) HeldBots() []string {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	out := make([]string, 0, len(r.held))
	for name := range r.held {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// addHeldLocked writes the held bots into sf: their Memory and bucket, and each listed bot in its
// saved place among the running ones. The caller holds stepMu.
func (r *LocalRunner) addHeldLocked(sf *SaveFile) {
	names := make([]string, 0, len(r.held))
	for name := range r.held {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int { return r.held[a].pos - r.held[b].pos })
	for _, name := range names {
		h := r.held[name]
		if h.memory != nil {
			sf.Memories[name] = h.memory
		}
		if h.hasBucket {
			sf.Buckets[name] = h.bucket
		}
		if h.pos >= 0 {
			sf.Bots = slices.Insert(sf.Bots, min(h.pos, len(sf.Bots)), h.saved)
		}
	}
}
