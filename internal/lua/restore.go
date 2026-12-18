package lua

import (
	"fmt"
	"io/fs"

	"go-screeps/internal/engine"
)

type botSource struct {
	user, dir, subdir string
	fsys              fs.FS
}

func (r *LocalRunner) botSources() []botSource {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	sources := make([]botSource, 0, len(r.bots))
	for _, vm := range r.bots {
		sources = append(sources, botSource{vm.Username, vm.dirPath, vm.subdir, vm.fsys})
	}
	return sources
}

// PrepareRestore builds a stopped runner with this runner's scripts. The caller
// activates it only after every VM and its memory have been restored successfully.
func (r *LocalRunner) PrepareRestore(sf *SaveFile, home string) (*LocalRunner, error) {
	if sf == nil || len(sf.World.Rooms) == 0 {
		return nil, fmt.Errorf("snapshot has no rooms")
	}
	world := engine.NewWorld()
	if err := world.ImportState(sf.World); err != nil {
		return nil, err
	}
	if sf.Viewer != nil && sf.Viewer.Room != "" {
		home = sf.Viewer.Room
	}
	if world.GetRoom(home) == nil {
		return nil, fmt.Errorf("snapshot has no room %q", home)
	}
	next := NewLocalRunner(world, home)
	next.SetLineage(sf.Lineage)
	r.stateMu.RLock()
	next.embedded = r.embedded
	r.stateMu.RUnlock()
	for _, src := range r.restoreSources(sf) {
		if err := next.restoreBot(src, sf); err != nil {
			next.Close()
			return nil, err
		}
	}
	return next, nil
}

func (r *LocalRunner) restoreBot(src botSource, sf *SaveFile) error {
	id := sf.World.UserByName[src.user]
	if id == "" {
		return fmt.Errorf("snapshot does not contain bot %q", src.user)
	}
	vm := NewBotVM(src.user, id)
	var err error
	switch {
	case src.dir != "":
		err = vm.LoadDir(src.dir)
	case src.fsys != nil:
		err = vm.LoadFS(src.fsys, src.subdir)
	default:
		err = fmt.Errorf("no configured script source")
	}
	if err != nil {
		vm.Close()
		return fmt.Errorf("restore bot %q: %w", src.user, err)
	}
	if mem, ok := sf.Memories[src.user]; ok {
		vm.ImportMemory(mem)
	}
	if b, ok := sf.Buckets[src.user]; ok {
		vm.Bucket = b
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()
	return nil
}

// restoreSources are the bots a snapshot was saved with, or, for a save from before bots could
// change, this runner's bots.
func (r *LocalRunner) restoreSources(sf *SaveFile) []botSource {
	current := r.botSources()
	if sf.Bots == nil {
		return current
	}
	out := make([]botSource, 0, len(sf.Bots))
	for _, b := range sf.Bots {
		src := botSource{user: b.Name, dir: b.Dir, subdir: b.Embedded}
		if b.Dir == "" {
			src.fsys = r.resolve(BotScript{Embedded: b.Embedded}).FS
			for _, c := range current {
				if src.fsys == nil && c.dir == "" && c.subdir == b.Embedded {
					src.fsys = c.fsys
				}
			}
		}
		out = append(out, src)
	}
	return out
}
