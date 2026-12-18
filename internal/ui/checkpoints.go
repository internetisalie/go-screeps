package ui

import (
	"fmt"
	"log"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
)

// addCheckpoint is F5: the world as it is now, kept with its checkpoints. It does not change
// where Save writes.
func (s *viewerState) addCheckpoint() {
	info, err := s.checkpoint("Checkpoint", false)
	s.report(fmt.Sprintf("Checkpoint at tick %s", groupDigits(float64(info.Tick))), err)
}

// checkpoint keeps the world as it is now with its checkpoints, described by what.
func (s *viewerState) checkpoint(what string, auto bool) (lua.SnapshotInfo, error) {
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		return lua.SnapshotInfo{}, err
	}
	s.syncViewerState()
	draft, err := s.session.localRunner.CaptureSnapshot()
	if err != nil {
		return lua.SnapshotInfo{}, err
	}
	info, err := store.AddCheckpoint(s.doc.HistoryID(), draft, what, auto)
	if err == nil {
		s.session.localRunner.SetLineage(info.Lineage())
	}
	return info, err
}

// keepBeforeEdit keeps d, runner's world before an edit hard to undo, with its checkpoints
// (lua.LocalRunner.SetBeforeEdit). It may run off the UI goroutine, so it takes the world's
// history from d and not from the viewer.
func (s *viewerState) keepBeforeEdit(runner *lua.LocalRunner, d lua.SnapshotDraft, what string) {
	store, err := lua.DefaultSnapshotStore()
	if err == nil {
		var info lua.SnapshotInfo
		if info, err = store.AddCheckpoint(d.Document().HistoryID(), d, what, true); err == nil {
			runner.SetLineage(info.Lineage())
		}
	}
	if err != nil {
		log.Printf("checkpoint %q: %v", what, err)
		gowaku.Post(func() { s.toast("No checkpoint was made: " + err.Error()) })
	}
}

// checkpoints lists the checkpoints of the open world, newest first, and their store.
func (s *viewerState) checkpoints() (lua.SnapshotStore, []lua.SnapshotInfo, error) {
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		return store, nil, err
	}
	if store, err = store.Checkpoints(s.doc.HistoryID()); err != nil {
		return store, nil, err
	}
	all, err := store.List()
	return store, all, err
}

// goBackToLatest is F9: back to the player's latest checkpoint, so pressing it again tries again
// from the same place.
func (s *viewerState) goBackToLatest() {
	store, all, err := s.checkpoints()
	if err != nil {
		s.toast(err.Error())
		return
	}
	for _, p := range all {
		if !p.Auto && p.Problem == "" {
			s.goBack(store, p)
			return
		}
	}
	s.toast("No checkpoint yet. Press F5 to add one.")
}

// goBack returns the world to checkpoint p, keeping the world as it is now as a checkpoint
// first, so going back can be undone. The world stays the same document, so Save still writes
// where it did.
func (s *viewerState) goBack(store lua.SnapshotStore, p lua.SnapshotInfo) {
	tick := groupDigits(float64(p.Tick))
	sf, err := store.Load(p.ID)
	if err == nil {
		_, err = s.checkpoint("Before going back to "+tick, true)
	}
	if err != nil {
		s.toast(err.Error())
		return
	}
	doc := s.doc
	if _, err := s.restoreSnapshot(sf); err != nil {
		s.toast(err.Error())
		return
	}
	doc.WentBack = true
	s.SetState(func() { s.doc = doc })
	s.syncViewerState()
	s.toast("Went back to tick " + tick)
}

// branch opens checkpoint p as a world of its own, never saved and with no checkpoints, once
// the current world's unsaved ticks are saved or let go.
func (s *viewerState) branch(store lua.SnapshotStore, p lua.SnapshotInfo) {
	sf, err := store.Load(p.ID)
	if err != nil {
		s.toast(err.Error())
		return
	}
	tick := groupDigits(float64(p.Tick))
	name := fmt.Sprintf("%s from %s", s.docTitle(), tick)
	s.replaceWorld("opening tick "+tick+" as a new world", func() {
		message, err := s.restoreSnapshot(sf)
		if err == nil {
			s.startedUntitled(name)
		}
		s.report(message, err)
	})
}

// openCheckpoints shows the Checkpoints dialog.
func (s *viewerState) openCheckpoints() {
	overlay.ShowDialog(s.Context(), func(close func()) core.Widget {
		return checkpointDialog{viewer: s, close: close}
	})
}

// dropUntitled deletes the checkpoints of old, a world never saved that is no longer open.
func (s *viewerState) dropUntitled(old lua.WorldDocument) {
	if old.Untitled == "" || old.HistoryID() != old.Untitled || s.doc.HistoryID() == old.Untitled {
		return
	}
	if store, err := lua.DefaultSnapshotStore(); err == nil {
		if err := store.DropCheckpoints(old.Untitled); err != nil {
			log.Printf("drop checkpoints: %v", err)
		}
	}
}

// savedAs moves the checkpoints of a world never saved to the saved world it became; one saved
// under another name starts with none, and neither keeps those of a world it replaced.
func savedAs(store lua.SnapshotStore, old lua.WorldDocument, id string) error {
	switch {
	case old.Slot == "" && old.File == "":
		return store.MoveCheckpoints(old.HistoryID(), id)
	case old.Slot != id:
		return store.DropCheckpoints(id)
	}
	return nil
}
