package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
)

func (s *viewerState) snapshotShortcuts(child core.Widget) core.Widget {
	if s.localConfig == nil {
		return child
	}
	return interact.Actions{Child: child, Actions: []interact.Action{{Label: "Quicksave", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: func() { s.quickSnapshot(false) }}, {Label: "Quickload", Shortcut: interact.Shortcut{Key: input.KeyF9}, OnInvoke: func() { s.quickSnapshot(true) }}}}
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
	confirm, message string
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
	d.confirm = ""
}

func (d *snapshotDialogState) Build(core.BuildContext) core.Widget {
	rows := []core.Widget{}
	for _, slot := range d.slots {
		label := fmt.Sprintf("%s  ·  t%d  ·  %.1f KiB  ·  %s", slot.Name, slot.Tick, float64(slot.Size)/1024, slot.Created.Local().Format("Jan 02 15:04"))
		rows = append(rows, control.Button{Label: label, OnPress: func() { d.SetState(func() { d.selected = slot; d.confirm = ""; d.message = "" }) }})
	}
	if len(rows) == 0 {
		rows = append(rows, basic.Text{Content: "No snapshots yet."})
	}
	quick := basic.Row{Spacing: 6, Children: []core.Widget{control.Button{Label: "Quicksave (F5)", OnPress: func() { d.save(lua.QuickSlot, "Quicksave") }}, control.Button{Label: "Quickload (F9)", OnPress: func() { d.loadID(lua.QuickSlot) }}}}
	body := []core.Widget{quick, basic.SizedBox{Height: 140, Child: basic.Scroll{Child: basic.Column{Cross: layout.CrossStretch, Children: rows}}}, basic.Text{Content: d.preview()}, field.Input{Placeholder: "Snapshot name", Label: "Save As", Controller: &d.name}, basic.Text{Content: d.message}}
	return overlay.Dialog{Title: "Simulation Snapshots", Width: 560, Content: basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: body}, Actions: d.actions()}
}

func (d *snapshotDialogState) preview() string {
	p := d.selected
	if p.ID == "" {
		return "Select a snapshot to preview it."
	}
	if p.Problem != "" {
		return p.Problem
	}
	return fmt.Sprintf("%s · Tick %d · %d rooms · %d creeps · GCL %d", p.Name, p.Tick, p.Rooms, p.Creeps, p.GCL)
}

func (d *snapshotDialogState) actions() []core.Widget {
	if d.confirm != "" {
		return []core.Widget{control.Button{Label: "Cancel", OnPress: func() { d.SetState(func() { d.confirm = ""; d.message = "" }) }}, control.Button{Label: "Confirm " + d.confirm, OnPress: d.confirmAction}}
	}
	var load, del func()
	if d.selected.ID != "" {
		del = func() { d.ask("delete") }
		if d.selected.Problem == "" {
			load = d.load
		}
	}
	return []core.Widget{control.Button{Label: "Close", OnPress: d.dialog.close}, control.Button{Label: "Delete", OnPress: del}, control.Button{Label: "Save As…", OnPress: d.saveAs}, control.Button{Label: "Load Selected", OnPress: load}}
}

func (d *snapshotDialogState) ask(action string) {
	d.SetState(func() { d.confirm = action; d.message = fmt.Sprintf("Confirm %s of %q?", action, d.selected.Name) })
}

func (d *snapshotDialogState) saveAs() {
	name := strings.TrimSpace(d.name.Text())
	for _, slot := range d.slots {
		if slot.Name == name {
			d.selected = slot
			d.ask("overwrite")
			return
		}
	}
	d.save("", name)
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
		d.refresh()
	})
}

func (d *snapshotDialogState) confirmAction() {
	if d.confirm == "overwrite" {
		d.save(d.selected.ID, d.selected.Name)
		return
	}
	d.result("Snapshot deleted", d.dialog.store.Delete(d.selected.ID))
}

func (d *snapshotDialogState) load() {
	d.loadID(d.selected.ID)
}

func (d *snapshotDialogState) loadID(id string) {
	message, err := d.dialog.viewer.loadSnapshot(d.dialog.store, id)
	if err != nil {
		d.result("", err)
		return
	}
	d.dialog.close()
	overlay.ShowToast(d.dialog.viewer.Context(), overlay.Toast{Message: message})
}
