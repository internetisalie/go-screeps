package ui

import (
	"fmt"
	"path/filepath"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// untitledWorld is the title of a world never saved.
const untitledWorld = "Untitled world"

// docTitle is the local world's title: the snapshot or file it was opened from or saved to.
func (s *viewerState) docTitle() string {
	if s.doc.Name == "" {
		return untitledWorld
	}
	return s.doc.Name
}

// unsavedTicks are the ticks the local world has run since it was opened or last saved.
func (s *viewerState) unsavedTicks() int64 {
	return max(0, s.snap.GameTime-s.doc.SavedTick)
}

// unsaved is whether the local world differs from its save: it ran since, or went back to a
// checkpoint.
func (s *viewerState) unsaved() bool { return s.doc.WentBack || s.unsavedTicks() > 0 }

// savable is whether Save writes the world back without asking for a name.
func (s *viewerState) savable() bool { return s.doc.Slot != "" || s.doc.File != "" }

// docTitleBar is the top bar's title of the local world, which opens its checkpoints, with a dot while it has unsaved ticks.
func (s *viewerState) docTitleBar(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var dot core.Widget
	if s.unsaved() {
		label := ticksUnsaved(s.unsavedTicks())
		if s.doc.WentBack {
			label = "Went back to a checkpoint, unsaved"
		}
		// The dot marks unsaved ticks and its tooltip says which, leaving the bar's room to the
		// empire's counts.
		mark := basic.Container{Width: 7, Height: 7, Radius: 3.5, Color: sty.Status.Warning}
		dot = overlay.Tooltip{Message: label, Child: interact.Semantics{Label: label, Child: mark}}
	}
	// The title is capped so the empire's counts keep their room, a long one ending in an
	// ellipsis, whole in its tooltip; a narrow window shows the dot alone.
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		var row []core.Widget
		if basic.WindowSizeOf(ctx).W >= docTitleMinWindow {
			row = append(row, widgets.TitleButton(th, s.docTitle(), s.docTitle()+": checkpoints", docTitleWidth, s.openCheckpoints))
		}
		if dot != nil {
			row = append(row, dot)
		}
		return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: row}
	}}
}

// docTitleMinWindow is the narrowest window whose top bar shows the title.
const docTitleMinWindow = 1200

// docTitleWidth is the most the top bar's title takes.
const docTitleWidth = 120

func ticksUnsaved(n int64) string {
	return ticks(n) + " unsaved"
}

// ticks is n ticks in words.
func ticks(n int64) string {
	if n == 1 {
		return "1 tick"
	}
	return groupDigits(float64(n)) + " ticks"
}

// saveDoc is the toolbar's Save: the world back where it came from, or Save As for one never
// saved.
func (s *viewerState) saveDoc() {
	if !s.savable() {
		s.openSaveAs(nil)
		return
	}
	message, err := s.saveBack()
	if err != nil {
		message = err.Error()
	}
	overlay.ShowToast(s.Context(), overlay.Toast{Message: message})
}

// saveBack writes the world to the snapshot or file it came from.
func (s *viewerState) saveBack() (string, error) {
	if s.doc.Slot != "" {
		store, err := lua.DefaultSnapshotStore()
		if err != nil {
			return "", err
		}
		info, err := s.saveSnapshot(store, s.doc.Slot, s.doc.Name)
		if err != nil {
			return "", err
		}
		s.openedSlot(info)
		return savedMessage(info), nil
	}
	s.syncViewerState()
	tick := s.snap.GameTime
	if err := s.session.localRunner.SaveState(s.doc.File); err != nil {
		return "", err
	}
	s.SetState(func() { s.doc.SavedTick, s.doc.WentBack = tick, false })
	s.syncViewerState()
	return fmt.Sprintf("Saved %s at tick %d", s.doc.Name, tick), nil
}

// openedSlot makes the world the document of snapshot info, saved at its tick.
func (s *viewerState) openedSlot(info lua.SnapshotInfo) {
	s.SetState(func() { s.doc = lua.WorldDocument{Slot: info.ID, Name: info.Name, SavedTick: info.Tick} })
	s.syncViewerState()
}

// openedFile makes the world the document of the file at path, saved at tick.
func (s *viewerState) openedFile(path string, tick int64) {
	s.SetState(func() { s.doc = lua.WorldDocument{File: path, Name: filepath.Base(path), SavedTick: tick} })
	s.syncViewerState()
}

// startedUntitled makes a world just started a document never saved, which Save As offers to
// name suggested.
func (s *viewerState) startedUntitled(suggested string) {
	s.SetState(func() { s.doc = lua.NewUntitled(suggested, s.snap.GameTime) })
	s.syncViewerState()
}

// replaceWorld does then, which replaces the local world, once its unsaved ticks are saved or
// let go: with none, at once; otherwise after asking whether to save them. doing names what
// replaces it ("opening Low TPS").
func (s *viewerState) replaceWorld(doing string, then func()) {
	replace := func() {
		old := s.doc
		then()
		s.dropUntitled(old)
	}
	if s.session.localRunner == nil || !s.unsaved() {
		replace()
		return
	}
	overlay.ShowDialog(s.Context(), func(dismiss func()) core.Widget {
		return s.saveChangesAlert(doing, dismiss, replace)
	})
}

// saveChangesAlertWidth is the width of the alert that asks to save before the world is
// replaced.
const saveChangesAlertWidth = 520

// saveChangesQuestion is what the alert asks before doing replaces the world.
func (s *viewerState) saveChangesQuestion(doing string) string {
	return fmt.Sprintf("Save changes to %s before %s?", s.docTitle(), doing)
}

// saveChangesAlert asks whether to save the world before then replaces it: Don't Save, Cancel
// (which holds the keyboard) and Save, or Save… for a world never saved, which asks its name
// first.
func (s *viewerState) saveChangesAlert(doing string, dismiss, then func()) core.Widget {
	th := basic.ThemeOf(s.Context())
	sty := styleOf(th)
	detail := ticks(s.unsavedTicks()) + " since it was saved."
	if s.doc.WentBack {
		detail = "It went back to a checkpoint since it was saved."
	}
	if !s.savable() {
		detail = "It has never been saved."
	}
	save, label := func() {
		dismiss()
		message, err := s.saveBack()
		if err != nil {
			overlay.ShowToast(s.Context(), overlay.Toast{Message: err.Error()})
			return
		}
		overlay.ShowToast(s.Context(), overlay.Toast{Message: message})
		then()
	}, "Save"
	if !s.savable() {
		save, label = func() { dismiss(); s.openSaveAs(then) }, "Save…"
	}
	button := func(label string, primary bool, press func()) core.Widget {
		return basic.SizedBox{Width: 112, Child: widgets.WideButton(th, interact.Action{Label: label, OnInvoke: press}, nil, primary)}
	}
	icon := basic.Container{
		Width: 40, Height: 40, Radius: 8, Color: sty.Surface.Background, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Center{Child: basic.Icon{Path: icons.Glyph("save"), Size: 20, Color: sty.Text.Primary}},
	}
	// Escape and a click beside the alert cancel, as Cancel does.
	return widgets.WideDialog(th, "Save changes", saveChangesAlertWidth, basic.Column{
		Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
			basic.Row{Cross: layout.CrossStart, Spacing: 14, Children: []core.Widget{
				icon,
				basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 4, Children: []core.Widget{
					basic.Text{Content: s.saveChangesQuestion(doing), Style: th.Text.Title},
					widgets.Muted(th, detail),
				}}},
			}},
			widgets.Divider(th),
			basic.Row{Cross: layout.CrossCenter, Spacing: 10, Children: []core.Widget{
				button("Don't Save", false, func() { dismiss(); then() }),
				basic.Expanded{Child: basic.SizedBox{}},
				widgets.FocusFirst{Child: button("Cancel", false, dismiss)},
				button(label, true, save),
			}},
		},
	})
}

// docGroup is the toolbar's Open and Save: the Open World dialog, and Save with a menu of Save
// As…, Add checkpoint and Checkpoints…. Both work on the local world, so both are off with a server.
func (s *viewerState) docGroup() []core.Widget {
	var open, save func()
	if s.session.localRunner != nil {
		open, save = s.openSnapshots, s.saveDoc
	}
	tip := "Save " + s.docTitle()
	if !s.savable() {
		tip = "Save As…"
	}
	return []core.Widget{
		widgets.IconButton("Open world", "Open a saved world", icons.Glyph("load"), false, open),
		widgets.SplitIconButton("Save world", tip, icons.Glyph("save"), false, save, "Save options", func() []overlay.MenuItem {
			var saveAs, add, list func()
			if s.session.localRunner != nil {
				saveAs, add, list = func() { s.openSaveAs(nil) }, s.addCheckpoint, s.openCheckpoints
			}
			return []overlay.MenuItem{
				{Action: interact.Action{Label: "Save As…", OnInvoke: saveAs}},
				{Separator: true},
				{Action: interact.Action{Label: "Add checkpoint", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: add}},
				{Action: interact.Action{Label: "Checkpoints…", OnInvoke: list}},
			}
		}),
	}
}
