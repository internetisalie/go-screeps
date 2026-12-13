package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/bankai-tensei/gowaku"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/widgets"
)

func (s *viewerState) snapshotShortcuts(child core.Widget) core.Widget {
	if s.session.localRunner == nil {
		return child
	}
	return interact.Actions{Child: child, Actions: []interact.Action{
		{Label: "World", Shortcut: interact.Shortcut{Key: input.KeyF1}, OnInvoke: func() { s.showPage(worldPage) }},
		{Label: "Colonies", Shortcut: interact.Shortcut{Key: input.KeyF2}, OnInvoke: func() { s.showPage(coloniesPage) }},
		{Label: "Profiler", Shortcut: interact.Shortcut{Key: input.KeyF3}, OnInvoke: func() { s.showPage(profilerPage) }},
		{Label: "Logs", Shortcut: interact.Shortcut{Key: input.KeyF4}, OnInvoke: func() { s.showPage(logsPage) }},
		{Label: "Console", Shortcut: interact.Shortcut{Key: input.KeyF6}, OnInvoke: func() { s.showPage(consolePage) }},
		{Label: "Quicksave", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: func() { s.quickSnapshot(false) }},
		{Label: "Quickload", Shortcut: interact.Shortcut{Key: input.KeyF9}, OnInvoke: func() { s.quickSnapshot(true) }},
	}}
}

func (s *viewerState) quickSnapshot(load bool) {
	store, err := lua.DefaultSnapshotStore()
	var message string
	if err == nil {
		if load {
			message, err = s.loadSnapshot(store, lua.QuickSlot)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
				message = "No quicksave yet. Press F5 to save."
			}
		} else {
			message, err = s.saveSnapshot(store, lua.QuickSlot, "Quicksave")
		}
	}
	if err != nil {
		message = err.Error()
	}
	overlay.ShowToast(s.Context(), overlay.Toast{Message: message})
}

func (s *viewerState) saveSnapshot(store lua.SnapshotStore, id, name string) (string, error) {
	s.syncViewerState()
	info, err := store.Save(s.session.localRunner, id, name)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Saved %s at tick %d", info.Name, info.Tick), nil
}

func (s *viewerState) loadSnapshot(store lua.SnapshotStore, id string) (string, error) {
	sf, err := store.Load(id)
	if err != nil {
		return "", err
	}
	return s.restoreSnapshot(sf)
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
func (s *viewerState) startLaunched(seed int64) {
	s.SetState(func() {
		cfg := s.launched
		cfg.seed = seed
		s.localConfig = &cfg
		s.startLocalSim(true)
	})
	s.signal.Notify()
}

// startMatch discards the local simulation and its autosave and runs the
// world a preset built.
func (s *viewerState) startMatch(m builtMatch) {
	s.SetState(func() {
		cfg := s.launched
		cfg.source, cfg.bots, cfg.seed = generatedWorld{}, embeddedBots{}, m.seed
		s.localConfig = &cfg
		s.launchRoom, s.initRoom = m.home, m.home
		s.activateLocal(s.session.openMatch(cfg, m), nil)
	})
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

func (s *viewerState) openSnapshots() {
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		overlay.ShowToast(s.Context(), overlay.Toast{Message: err.Error()})
		return
	}
	overlay.ShowDialog(s.Context(), func(close func()) core.Widget { return snapshotDialog{viewer: s, store: store, close: close} })
}

type snapshotDialog struct {
	core.StatefulBase
	viewer *viewerState
	store  lua.SnapshotStore
	close  func()
}

func (d snapshotDialog) CreateState() core.State { return &snapshotDialogState{dialog: d} }

type snapshotDialogState struct {
	core.StateBase
	dialog           snapshotDialog
	slots            []lua.SnapshotInfo
	selected         lua.SnapshotInfo
	name             field.InputController
	filePath         field.InputController
	browsing         bool
	table            collection.TableController
	draft            *lua.SnapshotDraft
	draftName        string
	confirm, message string
	newWorld         bool // the dialog shows the New World dialog
}

func (d *snapshotDialogState) InitState() { d.refresh() }
func (d *snapshotDialogState) refresh() {
	slots, err := d.dialog.store.List()
	if err != nil {
		d.message = err.Error()
		return
	}
	d.slots = slots
	d.selected = lua.SnapshotInfo{}
	d.table.ClearSelection()
	if len(slots) > 0 {
		d.table.Select(0)
		d.selected = slots[0]
	}
	d.confirm = ""
}

func (d *snapshotDialogState) Build(ctx core.BuildContext) core.Widget {
	if d.newWorld {
		return newWorldDialog{viewer: d.dialog.viewer, close: d.dialog.close}
	}
	th := basic.ThemeOf(ctx)
	body := []core.Widget{d.header(th), d.quickActions(th), d.snapshotList(), basic.SizedBox{Height: 74, Child: d.previewCard(th)}}
	if d.draft != nil {
		body = append(body, field.Input{Value: d.draftName, Placeholder: "Snapshot name", Label: "Save a named snapshot", Controller: &d.name, OnChange: func(name string) { d.SetState(func() { d.draftName = name; d.confirm = ""; d.message = "" }) }, OnSubmit: func(string) { d.saveAs() }})
	}
	if d.browsing {
		body = append(body, field.Input{Label: "Snapshot file path", Placeholder: "/path/to/world_state.json", Controller: &d.filePath, OnSubmit: d.loadPath})
	}
	if warning, _, _ := d.confirmation(); warning != "" {
		body = append(body, basic.Text{Content: warning, Style: th.Text.Body.WithColor(styleOf(th).Status.Danger)})
	}
	body = append(body, basic.Row{Spacing: 8, Children: d.actions()}, basic.Text{Content: d.message, Style: th.Text.Caption.WithMaxLines(1)})
	return overlay.Dialog{Width: 560, Content: basic.Column{Cross: layout.CrossStretch, Spacing: 10, Children: body}}
}

func (d *snapshotDialogState) actions() []core.Widget {
	if d.browsing {
		return []core.Widget{control.Button{Label: "Cancel", OnPress: func() { d.SetState(func() { d.browsing = false; d.message = "" }) }}, control.Button{Label: "Load file", Style: control.ButtonPrimary, OnPress: func() { d.loadPath(d.filePath.Text()) }}}
	}
	var load, del func()
	if d.selected.ID != "" {
		del = d.deleteSelected
		if d.selected.Problem == "" {
			load = d.load
		}
	}
	if d.draft != nil {
		label := "Save snapshot"
		if d.confirm == "overwrite" {
			label = "Overwrite snapshot"
		}
		return []core.Widget{control.Button{Label: "Cancel", OnPress: func() { d.SetState(func() { d.draft = nil; d.confirm = ""; d.message = "" }) }}, basic.SizedBox{Width: 160, Child: widgets.WideButton(basic.ThemeOf(d.Context()), interact.Action{Label: label, OnInvoke: d.saveAs}, nil, true)}}
	}
	if _, verb, act := d.confirmation(); act != nil {
		// Cancel takes the focus, so a stray Enter or Space keeps what is at stake.
		return []core.Widget{
			basic.Expanded{Child: basic.SizedBox{}},
			widgets.FocusFirst{Child: control.Button{Label: "Cancel", OnPress: func() { d.SetState(func() { d.confirm = "" }) }}},
			d.dangerButton(verb, true, act),
		}
	}
	return []core.Widget{basic.Expanded{Child: widgets.WideButton(basic.ThemeOf(d.Context()), interact.Action{Label: "Load Selected", OnInvoke: load}, nil, true)}, d.dangerButton("Delete", false, del)}
}

// confirmation is the step awaiting confirmation, if any: what it loses, its
// button's label and what the button does.
func (d *snapshotDialogState) confirmation() (warning, verb string, act func()) {
	if d.confirm == "delete" {
		return fmt.Sprintf("Delete %s? This can't be undone.", d.selected.Name), "Delete", d.deleteSelected
	}
	return "", "", nil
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
	d.result("Snapshot deleted", d.dialog.store.Delete(d.selected.ID))
}

func (d *snapshotDialogState) beginSaveAs() {
	s := d.dialog.viewer
	s.syncViewerState()
	draft, err := s.session.localRunner.CaptureSnapshot()
	if err != nil {
		d.SetState(func() { d.message = err.Error() })
		return
	}
	d.SetState(func() {
		d.draft = &draft
		d.draftName = defaultSnapshotName
		d.browsing = false
		d.confirm = ""
		d.message = ""
	})
	d.name.SelectAll()
	d.name.Focus()
}

func (d *snapshotDialogState) saveAs() {
	name := strings.TrimSpace(d.name.Text())
	for _, slot := range d.slots {
		if slot.Name == name {
			if d.confirm == "overwrite" {
				d.saveDraft(slot.ID, slot.Name)
			} else {
				d.SetState(func() { d.confirm = "overwrite"; d.message = "" })
			}
			return
		}
	}
	d.saveDraft("", name)
}

func (d *snapshotDialogState) saveDraft(id, name string) {
	info, err := d.dialog.store.SaveDraft(*d.draft, id, name)
	d.result(fmt.Sprintf("Saved %s at tick %d", info.Name, info.Tick), err)
	if err == nil {
		for i, p := range d.slots {
			if p.ID == info.ID {
				d.table.Select(i)
				d.selected = p
				break
			}
		}
	}
}

func (d *snapshotDialogState) save(id, name string) {
	message, err := d.dialog.viewer.saveSnapshot(d.dialog.store, id, name)
	d.result(message, err)
}

func (d *snapshotDialogState) result(message string, err error) {
	d.SetState(func() {
		d.confirm = ""
		if err != nil {
			d.message = err.Error()
			return
		}
		d.message = message
		d.draft = nil
		d.refresh()
	})
}

func (d *snapshotDialogState) load() {
	d.loadID(d.selected.ID)
}

func (d *snapshotDialogState) loadID(id string) {
	message, err := d.dialog.viewer.loadSnapshot(d.dialog.store, id)
	d.finishLoad(message, err)
}

func (d *snapshotDialogState) browseSnapshot() {
	d.SetState(func() { d.draft = nil; d.confirm = ""; d.message = "" })
	gowaku.ShowFileDialog(d.Context(), gowaku.FileDialog{Title: "Load simulation snapshot", Filters: []gowaku.FileFilter{{Name: "Simulation snapshots", Patterns: []string{"*.json"}}, {Name: "All files", Patterns: []string{"*"}}}}, func(paths []string, err error) {
		if !d.Mounted() {
			return
		}
		if errors.Is(err, gowaku.ErrNoFileDialog) {
			d.SetState(func() { d.browsing = true })
			d.filePath.Focus()
			return
		}
		if err != nil {
			d.result("", err)
			return
		}
		if len(paths) > 0 {
			d.loadPath(paths[0])
		}
	})
}

func (d *snapshotDialogState) loadPath(path string) {
	sf, err := lua.LoadSaveFile(path)
	if err != nil {
		d.result("", err)
		return
	}
	d.finishLoad(d.dialog.viewer.restoreSnapshot(sf))
}

func (d *snapshotDialogState) finishLoad(message string, err error) {
	if err != nil {
		d.result("", err)
		return
	}
	d.dialog.close()
	overlay.ShowToast(d.dialog.viewer.Context(), overlay.Toast{Message: message})
}
