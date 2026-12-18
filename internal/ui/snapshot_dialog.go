package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bankai-tensei/gowaku"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
)

// quickSnapshot is F5 and F9, and Quicksave and Quickload: the quick slot, a checkpoint that
// does not change which world the document is. Quickload asks first to save unsaved ticks.
func (s *viewerState) quickSnapshot(load bool) {
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		s.toast(err.Error())
		return
	}
	if !load {
		info, err := s.saveSnapshot(store, lua.QuickSlot, "Quicksave")
		if err != nil {
			s.toast(err.Error())
			return
		}
		s.toast(savedMessage(info))
		return
	}
	s.openSlot(store, lua.QuickSlot)
}

func (s *viewerState) toast(message string) {
	overlay.ShowToast(s.Context(), overlay.Toast{Message: message})
}

func savedMessage(info lua.SnapshotInfo) string {
	return fmt.Sprintf("Saved %s at tick %d", info.Name, info.Tick)
}

// saveSnapshot writes the world to slot id under name; it leaves the document as it is.
func (s *viewerState) saveSnapshot(store lua.SnapshotStore, id, name string) (lua.SnapshotInfo, error) {
	s.syncViewerState()
	return store.Save(s.session.localRunner, id, name)
}

// openSlot opens snapshot id as the world, once the current world's unsaved ticks are saved or
// let go.
func (s *viewerState) openSlot(store lua.SnapshotStore, id string) {
	sf, err := store.Load(id)
	if errors.Is(err, os.ErrNotExist) && id == lua.QuickSlot {
		s.toast("No quicksave yet. Press F5 to save.")
		return
	}
	if err != nil {
		s.toast(err.Error())
		return
	}
	info := lua.SnapshotInfo{ID: id, Name: id, Tick: sf.World.GameTime}
	if sf.Snapshot != nil {
		info = *sf.Snapshot
	}
	s.replaceWorld("opening "+info.Name, func() {
		message, err := s.restoreSnapshot(sf)
		if err == nil {
			s.openedSlot(info)
		}
		s.report(message, err)
	})
}

// openFile opens the save file at path as the world, once the current world's unsaved ticks
// are saved or let go. A snapshot of the store's opens as that snapshot.
func (s *viewerState) openFile(store lua.SnapshotStore, path string) {
	sf, err := lua.LoadSaveFile(path)
	if err != nil {
		s.toast(err.Error())
		return
	}
	s.replaceWorld("opening "+filepath.Base(path), func() {
		message, err := s.restoreSnapshot(sf)
		if err == nil {
			if sf.Snapshot != nil && filepath.Clean(filepath.Dir(path)) == filepath.Clean(store.Dir) {
				s.openedSlot(*sf.Snapshot)
			} else {
				s.openedFile(path, sf.World.GameTime)
			}
		}
		s.report(message, err)
	})
}

func (s *viewerState) report(message string, err error) {
	if err != nil {
		message = err.Error()
	}
	s.toast(message)
}

func (s *viewerState) restoreSnapshot(sf *lua.SaveFile) (string, error) {
	next, err := s.session.localRunner.PrepareRestore(sf, s.launchRoom)
	if err != nil {
		return "", err
	}
	s.SetState(func() {
		s.session.stopLocal(true)
		s.session.localRunner = next
		s.session.provider = next
		next.SetTickTimingWindow(s.localConfig.timingWindow)
		next.SetStatePath(s.localConfig.statePath, 100)
		s.activateLocal(next, sf.Viewer)
	})
	s.signal.Notify()
	return fmt.Sprintf("Loaded tick %d", sf.World.GameTime), nil
}

// startLaunched discards the local simulation and its autosave and starts the
// world the flags set up again, a generated one from seed.
func (s *viewerState) startLaunched(seed int64, title string) {
	s.SetState(func() {
		cfg := s.launched
		cfg.seed = seed
		s.localConfig = &cfg
		s.startLocalSim(true)
	})
	s.startedUntitled(title)
	s.signal.Notify()
}

// startMatch discards the local simulation and its autosave and runs the
// world a preset built.
func (s *viewerState) startMatch(m builtMatch, title string) {
	s.SetState(func() {
		cfg := s.launched
		cfg.source, cfg.bots, cfg.seed = generatedWorld{}, embeddedBots{}, m.seed
		s.localConfig = &cfg
		s.launchRoom, s.initRoom = m.home, m.home
		s.activateLocal(s.session.openMatch(cfg, m), nil)
	})
	s.startedUntitled(title)
	s.signal.Notify()
}

// sceneZoom is the zoom a scene opens at, close enough to see its structures' models.
const sceneZoom = 2.5

// startScene runs scene e as the local world, paused or running, and shows it in World.
func (s *viewerState) startScene(e sceneEntry, paused bool) {
	s.SetState(func() {
		cfg := s.launched
		s.localConfig = &cfg
		s.runScene(e, paused)
	})
	s.startedUntitled(e.Title)
	s.showPage(worldPage)
	s.signal.Notify()
}

// runScene runs scene e on the local launch, paused or running, with the camera where the scene
// says.
func (s *viewerState) runScene(e sceneEntry, paused bool) {
	cfg := *s.localConfig
	cfg.source, cfg.bots = generatedWorld{}, embeddedBots{}
	s.localConfig = &cfg
	runner, attached, _ := s.session.openScene(cfg, e)
	room, x, y := sceneCamera(e.Scene, attached, runner.World())
	if room != "" && runner.World().GetRoom(room) != nil {
		runner.SwitchRoom(room)
		s.launchRoom, s.initRoom = room, room
	}
	s.activateLocal(runner, nil)
	runner.SetPaused(paused)
	s.cam.Zoom = sceneZoom
	s.cam.CenterOnTile(x, y)
	s.cam.Fitted = true
	s.syncViewerState()
}

// openSnapshots shows the Open World dialog.
func (s *viewerState) openSnapshots() { s.showSnapshotDialog(modeOpen, nil) }

// openSaveAs shows the Save World As dialog; then, if set, runs once the world is saved.
func (s *viewerState) openSaveAs(then func()) { s.showSnapshotDialog(modeSaveAs, then) }

func (s *viewerState) showSnapshotDialog(mode snapshotMode, then func()) {
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		s.toast(err.Error())
		return
	}
	overlay.ShowDialog(s.Context(), func(close func()) core.Widget {
		return snapshotDialog{viewer: s, store: store, close: close, mode: mode, then: then}
	})
}

// snapshotMode is what the snapshot dialog is for: opening a saved world, or saving this one
// under a name.
type snapshotMode int

const (
	modeOpen snapshotMode = iota
	modeSaveAs
)

// snapshotDialog is Open World (the saved worlds beside the one picked, its map and bots) and
// Save World As (the same list beside the world being saved, named).
type snapshotDialog struct {
	core.StatefulBase
	viewer *viewerState
	store  lua.SnapshotStore
	close  func()
	mode   snapshotMode
	then   func() // Save As's: what to do once the world is saved
}

func (d snapshotDialog) CreateState() core.State { return &snapshotDialogState{dialog: d} }

type snapshotDialogState struct {
	core.StateBase
	dialog snapshotDialog
	slots  []lua.SnapshotInfo // the named saved worlds, newest first
	quick  lua.SnapshotInfo   // the quick slot; its ID is "" when there is none
	// selected is the saved world picked in Open World; worlds are those read for its map
	// and bots, reading those being read.
	selected string
	worlds   map[string]savedWorld
	reading  map[string]bool
	// name is the Save As or Rename field.
	name     field.InputController
	nameText string
	renaming bool
	filePath field.InputController
	browsing bool // the path field stands in for a system file dialog
	// draft is the world Save As saves, captured when the dialog opened, and draftWorld its
	// map and bots.
	draft      *lua.SnapshotDraft
	draftWorld savedWorld
	confirm    string // "delete" or "overwrite", awaiting a second press
	message    string
	newWorld   bool // the dialog shows the New World dialog
}

func (d *snapshotDialogState) InitState() {
	d.worlds, d.reading = map[string]savedWorld{}, map[string]bool{}
	d.refresh()
	if d.dialog.mode == modeSaveAs {
		d.beginSaveAs()
	}
}

// refresh lists the saved worlds again, keeping the one picked if it is still there.
func (d *snapshotDialogState) refresh() {
	slots, err := d.dialog.store.List()
	if err != nil {
		d.message = err.Error()
		return
	}
	d.slots, d.quick = nil, lua.SnapshotInfo{}
	for _, slot := range slots {
		if slot.ID == lua.QuickSlot {
			d.quick = slot
			continue
		}
		d.slots = append(d.slots, slot)
	}
	if _, ok := d.slot(d.selected); !ok {
		d.selected = ""
		if d.dialog.mode == modeOpen && len(d.slots) > 0 {
			d.pick(d.slots[0].ID)
		}
	}
	d.confirm = ""
}

// slot is the saved world id.
func (d *snapshotDialogState) slot(id string) (lua.SnapshotInfo, bool) {
	for _, s := range d.slots {
		if s.ID == id {
			return s, true
		}
	}
	return lua.SnapshotInfo{}, false
}

// pick selects saved world id, reading its map and bots the first time off the UI goroutine.
func (d *snapshotDialogState) pick(id string) {
	d.selected, d.confirm, d.message, d.renaming = id, "", "", false
	info, ok := d.slot(id)
	if !ok || info.Problem != "" || d.reading[id] {
		return
	}
	if _, ok := d.worlds[id]; ok {
		return
	}
	d.reading[id] = true
	store, post := d.dialog.store, d.Poster()
	go func() {
		w := readSavedWorld(store, id)
		post(func() {
			d.SetState(func() {
				d.worlds[id] = w
				delete(d.reading, id)
			})
		})
	}()
}

// open closes the dialog and opens the saved world picked.
func (d *snapshotDialogState) open() {
	d.dialog.close()
	d.dialog.viewer.openSlot(d.dialog.store, d.selected)
}

func (d *snapshotDialogState) quickload() {
	d.dialog.close()
	d.dialog.viewer.quickSnapshot(true)
}

// beginNewWorld turns this dialog into the New World dialog.
func (d *snapshotDialogState) beginNewWorld() {
	d.SetState(func() { d.newWorld = true })
}

func (d *snapshotDialogState) deleteSelected() {
	if d.confirm != "delete" {
		d.SetState(func() { d.confirm = "delete"; d.message = "" })
		return
	}
	id := d.selected
	err := d.dialog.store.Delete(id)
	if err == nil {
		d.dialog.viewer.forgetSlot(id)
	}
	d.done(err)
}

// beginRename puts the picked world's name in a field to change it.
func (d *snapshotDialogState) beginRename() {
	info, _ := d.slot(d.selected)
	d.SetState(func() { d.renaming, d.nameText, d.confirm, d.message = true, info.Name, "", "" })
	d.name.SelectAll()
	d.name.Focus()
}

func (d *snapshotDialogState) rename() {
	name := strings.TrimSpace(d.name.Text())
	for _, s := range d.slots {
		if s.Name == name && s.ID != d.selected {
			d.SetState(func() { d.message = name + " already exists." })
			return
		}
	}
	info, err := d.dialog.store.Rename(d.selected, name)
	if err == nil {
		d.dialog.viewer.renamedSlot(info)
		d.SetState(func() { d.renaming = false })
	}
	d.done(err)
}

// beginSaveAs captures the world now, for Save As to name and save.
func (d *snapshotDialogState) beginSaveAs() {
	v := d.dialog.viewer
	v.syncViewerState()
	draft, err := v.session.localRunner.CaptureSnapshot()
	if err != nil {
		d.message = err.Error()
		return
	}
	d.draft = &draft
	d.draftWorld = savedWorld{preview: previewOf(v.session.localRunner.World()), bots: currentBots(v.session.localRunner)}
	d.nameText = v.doc.Name
	if d.nameText == "" {
		d.nameText = cmp.Or(v.doc.Suggested, untitledWorld)
	}
	d.name.SelectAll()
	d.name.Focus()
}

// saveAs saves the world under the name typed, asking first to replace a world of that name;
// the world is then that saved world.
func (d *snapshotDialogState) saveAs() {
	if d.draft == nil {
		return
	}
	name := strings.TrimSpace(d.name.Text())
	id := ""
	for _, slot := range d.slots {
		if slot.Name == name {
			if d.confirm != "overwrite" {
				d.SetState(func() { d.confirm = "overwrite"; d.message = "" })
				return
			}
			id = slot.ID
		}
	}
	info, err := d.dialog.store.SaveDraft(*d.draft, id, name)
	if err != nil {
		d.done(err)
		return
	}
	v := d.dialog.viewer
	v.openedSlot(info)
	d.dialog.close()
	v.toast(savedMessage(info))
	if d.dialog.then != nil {
		d.dialog.then()
	}
}

// done shows err, or lists the saved worlds again after a change.
func (d *snapshotDialogState) done(err error) {
	d.SetState(func() {
		d.confirm, d.message = "", ""
		if err != nil {
			d.message = err.Error()
			return
		}
		d.refresh()
	})
}

// browseFile opens any save file, from the system file dialog or, where there is none, a path
// typed.
func (d *snapshotDialogState) browseFile() {
	d.SetState(func() { d.confirm = ""; d.message = "" })
	gowaku.ShowFileDialog(d.Context(), gowaku.FileDialog{Title: "Open a saved world", Filters: []gowaku.FileFilter{{Name: "Saved worlds", Patterns: []string{"*.json"}}, {Name: "All files", Patterns: []string{"*"}}}}, func(paths []string, err error) {
		if !d.Mounted() {
			return
		}
		if errors.Is(err, gowaku.ErrNoFileDialog) {
			d.SetState(func() { d.browsing = true })
			d.filePath.Focus()
			return
		}
		if err != nil {
			d.done(err)
			return
		}
		if len(paths) > 0 {
			d.openPath(paths[0])
		}
	})
}

func (d *snapshotDialogState) openPath(path string) {
	path = strings.TrimSpace(path)
	if _, err := os.Stat(path); err != nil {
		d.done(err)
		return
	}
	d.dialog.close()
	d.dialog.viewer.openFile(d.dialog.store, path)
}

// renamedSlot keeps the title when the world's own snapshot is renamed.
func (s *viewerState) renamedSlot(info lua.SnapshotInfo) {
	if s.doc.Slot != info.ID {
		return
	}
	s.SetState(func() { s.doc.Name = info.Name })
	s.syncViewerState()
}

// forgetSlot makes the world a document never saved when its own snapshot is deleted, offering
// its old name to Save As.
func (s *viewerState) forgetSlot(id string) {
	if s.doc.Slot != id {
		return
	}
	s.SetState(func() { s.doc = lua.WorldDocument{Suggested: s.doc.Name} })
	s.syncViewerState()
}
