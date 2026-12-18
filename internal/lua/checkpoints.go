package lua

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// MaxCheckpoints is how many checkpoints a world keeps of each kind, the player's own and the
// automatic ones, so neither pushes out the other.
const MaxCheckpoints = 10

// HistoryID names the folder of the world's checkpoints: its slot, its file, or the ID a world
// never saved was given (NewUntitled).
func (d WorldDocument) HistoryID() string {
	switch {
	case d.Slot != "":
		return d.Slot
	case d.File != "":
		path := d.File
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		sum := sha256.Sum256([]byte(path))
		return hex.EncodeToString(sum[:16])
	}
	return d.Untitled
}

// NewUntitled is the document of a world never saved, with no checkpoints yet.
func NewUntitled(suggested string, savedTick int64) WorldDocument {
	return WorldDocument{Untitled: newSnapshotID(), Suggested: suggested, SavedTick: savedTick}
}

// Checkpoints is the store of the checkpoints of history id: a folder of save files beside the
// saved worlds.
func (s SnapshotStore) Checkpoints(id string) (SnapshotStore, error) {
	if _, err := s.path(id); err != nil {
		return SnapshotStore{}, err
	}
	return SnapshotStore{Dir: filepath.Join(s.Dir, "checkpoints", id)}, nil
}

// Lineage are the checkpoints the world came from, the latest first. Every save keeps them, so a
// world opened from one, or gone back to a checkpoint, goes on from there.
func (r *LocalRunner) Lineage() []string {
	if l := r.lineage.Load(); l != nil {
		return *l
	}
	return nil
}

// SetLineage says which checkpoints the world came from: Lineage of the one just made of it.
func (r *LocalRunner) SetLineage(ids []string) { r.lineage.Store(&ids) }

// Lineage is that of the world a checkpoint holds: the checkpoint, then its ancestors.
func (i SnapshotInfo) Lineage() []string { return append([]string{i.ID}, i.Ancestors...) }

// AddCheckpoint keeps d as a checkpoint of history id, dropping the oldest of its kind past
// MaxCheckpoints. what describes it. An automatic one is not made of a
// world unchanged since the checkpoint it came from, which is returned instead. The caller has the runner d was captured from go on
// from the checkpoint (SetLineage).
func (s SnapshotStore) AddCheckpoint(id string, d SnapshotDraft, what string, auto bool) (SnapshotInfo, error) {
	c, err := s.Checkpoints(id)
	if err != nil {
		return SnapshotInfo{}, err
	}
	d.Info.Auto = auto
	d.Info.Ancestors = nil
	for _, a := range d.state.Lineage {
		// One deleted, or of another world's history, is nobody's parent again.
		if p, err := c.path(a); err == nil {
			if _, err := os.Stat(p); err == nil {
				d.Info.Ancestors = append(d.Info.Ancestors, a)
			}
		}
	}
	if auto && len(d.Info.Ancestors) > 0 {
		if sf, err := c.Load(d.Info.Ancestors[0]); err == nil && sf.Snapshot != nil && sameWorld(&d.state, sf) {
			return *sf.Snapshot, nil
		}
	}
	d.Info.ID = newSnapshotID()
	d.state.Lineage = d.Info.Lineage()
	info, err := c.SaveDraft(d, d.Info.ID, what)
	if err != nil {
		return SnapshotInfo{}, err
	}
	return info, c.pruneCheckpoints(auto)
}

// pruneCheckpoints deletes the oldest checkpoints of a kind past MaxCheckpoints.
func (s SnapshotStore) pruneCheckpoints(auto bool) error {
	all, err := s.List()
	if err != nil {
		return err
	}
	kept := 0
	for _, p := range all { // newest first
		if p.Problem != "" || p.Auto != auto {
			continue
		}
		if kept++; kept > MaxCheckpoints {
			err = errors.Join(err, s.Delete(p.ID))
		}
	}
	return err
}

// sameWorld is whether a and b hold the same world, bots and memories. The viewer's state does
// not count.
func sameWorld(a, b *SaveFile) bool {
	if a.World.GameTime != b.World.GameTime {
		return false
	}
	content := func(sf *SaveFile) []byte {
		data, err := json.Marshal(SaveFile{World: sf.World, Memories: sf.Memories, Buckets: sf.Buckets, Bots: sf.Bots})
		if err != nil {
			return nil
		}
		return data
	}
	x := content(a)
	return x != nil && bytes.Equal(x, content(b))
}

// CountCheckpoints is how many checkpoints history id has.
func (s SnapshotStore) CountCheckpoints(id string) int {
	c, err := s.Checkpoints(id)
	if err != nil {
		return 0
	}
	files, _ := filepath.Glob(filepath.Join(c.Dir, "*.json"))
	return len(files)
}

// DropCheckpoints deletes every checkpoint of history id.
func (s SnapshotStore) DropCheckpoints(id string) error {
	c, err := s.Checkpoints(id)
	if err != nil {
		return err
	}
	return os.RemoveAll(c.Dir)
}

// MoveCheckpoints makes the checkpoints of history from those of history to, in place of any it
// had.
func (s SnapshotStore) MoveCheckpoints(from, to string) error {
	if from == to {
		return nil
	}
	src, err := s.Checkpoints(from)
	if err != nil {
		return err
	}
	dst, err := s.Checkpoints(to)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dst.Dir); err != nil {
		return err
	}
	if err := os.Rename(src.Dir, dst.Dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Document is where the captured world was opened from or last saved to, as the viewer last
// said (SetViewerState).
func (d SnapshotDraft) Document() WorldDocument {
	if d.state.Viewer == nil || d.state.Viewer.Document == nil {
		return WorldDocument{}
	}
	return *d.state.Viewer.Document
}

// SetBeforeEdit has keep called with the world as it was before each edit that is hard to undo:
// adding or removing a bot, changing its script, and the sandbox edits, of which only the first
// of a tick counts. what says which edit. keep runs on the goroutine that edits, once the edit is
// made, and must not call the runner.
func (r *LocalRunner) SetBeforeEdit(keep func(d SnapshotDraft, what string)) {
	r.stateMu.Lock()
	r.beforeEdit = keep
	r.stateMu.Unlock()
}

// beforeEditLocked captures the world for SetBeforeEdit's keep, which the function it returns
// calls once the edit is made. The caller holds stepMu.
func (r *LocalRunner) beforeEditLocked(what string) (edited func()) {
	r.stateMu.RLock()
	keep := r.beforeEdit
	r.stateMu.RUnlock()
	if keep == nil {
		return func() {}
	}
	d := r.captureSnapshotLocked()
	return func() { keep(d, what) }
}

// beforeSandboxLocked is beforeEditLocked for a sandbox edit: only the first of a tick is kept,
// so a run of edits while paused makes one checkpoint. The caller holds stepMu.
func (r *LocalRunner) beforeSandboxLocked() (edited func()) {
	r.world.RLock()
	tick := r.world.GameTime
	r.world.RUnlock()
	if r.sandboxTick == tick && tick != 0 {
		return func() {}
	}
	keep := r.beforeEditLocked("Before sandbox edits")
	return func() {
		r.sandboxTick = tick
		keep()
	}
}
