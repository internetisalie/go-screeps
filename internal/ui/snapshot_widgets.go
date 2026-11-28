package ui

import (
	"fmt"
	"strconv"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

var (
	saveGlyph = mustSVGPath("M3 3 H17 L21 7 V21 H3 Z M5 5 V19 H7 V13 H17 V19 H19 V8 L16 5 V10 H7 V5 Z M9 5 V8 H14 V5 Z M9 15 V19 H15 V15 Z")
	loadGlyph = mustSVGPath("M2 5 H9 L11 7 H21 V10 H23 L20 20 H2 Z M4 7 V15 L6 10 H19 V9 H10 L8 7 Z M5 18 H18.5 L20.5 12 H7 Z")
)

func (d *snapshotDialogState) quickActions(th *theme.Theme) core.Widget {
	var quickload func()
	for _, s := range d.slots {
		if s.ID == lua.QuickSlot && s.Problem == "" {
			quickload = func() { d.loadID(lua.QuickSlot) }
			break
		}
	}
	save := interact.Action{Label: "Quicksave", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: func() { d.save(lua.QuickSlot, "Quicksave") }}
	load := interact.Action{Label: "Quickload", Shortcut: interact.Shortcut{Key: input.KeyF9}, OnInvoke: quickload}
	quick := basic.Row{Spacing: 8, Children: []core.Widget{basic.Expanded{Child: snapshotButton(th, save, saveGlyph, true)}, basic.Expanded{Child: snapshotButton(th, load, loadGlyph, false)}}}
	saveAs := interact.Action{Label: "Save As…", OnInvoke: d.beginSaveAs}
	files := basic.Row{Spacing: 8, Children: []core.Widget{basic.Expanded{Child: snapshotButton(th, saveAs, saveGlyph, false)}, basic.Expanded{Child: snapshotButton(th, interact.Action{Label: "Load…", OnInvoke: d.browseSnapshot}, loadGlyph, false)}}}
	return interact.Actions{Actions: []interact.Action{save, load}, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{quick, files}}}
}

// The keycap is part of the button's single click and focus target.
func snapshotButton(th *theme.Theme, action interact.Action, icon *paint.Path, primary bool) core.Widget {
	sty := styleOf(th)
	key := action.Shortcut.String()
	return interact.Pressable{Label: action.Label, Value: key, OnPress: action.OnInvoke, Build: func(s interact.PressState) core.Widget {
		look := sty.pill(primary, sty.Text.Primary)
		switch {
		case !s.Enabled:
			look = controlPaint{sty.Control.Track, sty.Surface.Border, th.Color.Ink3}
		case s.Pressed:
			look.surface = theme.Over(look.surface, look.ink, .18)
		case s.Hovered:
			look.surface = theme.Over(look.surface, look.ink, .08)
		}
		var label core.Widget = basic.Text{Content: action.Label, Style: th.Text.Control.WithColor(look.ink)}
		if icon != nil {
			label = basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.Icon{Path: icon, Color: look.ink, Size: 16}, label}}
		}
		var title core.Widget = basic.Center{Child: label}
		if key != "" {
			cap := basic.Container{Color: sty.Control.Track, Radius: 3, Padding: geom.Symmetric(5, 1), Border: paint.Stroke{Width: 1, Color: look.border}, Child: basic.Text{Content: key, Style: th.Text.Caption.WithColor(look.ink)}}
			// Balance the keycap so the icon and label stay centered as a pair.
			const endWidth = 30
			title = basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.SizedBox{Width: endWidth}, basic.Expanded{Child: title}, basic.SizedBox{Width: endWidth, Child: basic.Align{Alignment: layout.AlignCenterRight, Child: cap}}}}
		}
		body := basic.Container{Height: 30, Radius: sty.Metrics.PillRadius, Padding: geom.Symmetric(10, 0), Color: look.surface, Border: paint.Stroke{Width: 1, Color: look.border}, Child: title}
		return interact.FocusRing{Visible: s.FocusVisible, Radius: body.Radius, Child: body}
	}}
}

type snapshotRow struct{ name, tick, size, date string }

var snapshotCloseIcon = mustSVGPath("M5 6.4 L6.4 5 L12 10.6 L17.6 5 L19 6.4 L13.4 12 L19 17.6 L17.6 19 L12 13.4 L6.4 19 L5 17.6 L10.6 12 Z")

func (d *snapshotDialogState) header(th *theme.Theme) core.Widget {
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		basic.SizedBox{Width: 20, Height: 20, Child: control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconMemory, color: styleOf(th).Status.Info}}},
		basic.Expanded{Child: basic.Text{Content: "Simulation Snapshots", Style: th.Text.Title}},
		overlay.Tooltip{Message: "Close (Esc)", Child: control.Button{Label: "Close Simulation Snapshots", Icon: snapshotCloseIcon, HideLabel: true, Style: control.ButtonQuiet, OnPress: d.dialog.close}},
	}}
}

func (d *snapshotDialogState) deleteButton(del func()) core.Widget {
	th := basic.ThemeOf(d.Context())
	sty := styleOf(th)
	border := sty.Danger.Border
	if del == nil {
		border = sty.Surface.Border
	}
	label := "Delete"
	if d.confirm == "delete" {
		label = "Confirm delete"
	}
	// Reserve the confirmation label's width so arming Delete never moves Load Selected.
	return basic.Container{Width: 126, Radius: th.Radius.Control, Border: paint.Stroke{Color: border, Width: 1}, Child: interact.Pressable{Label: label, OnPress: del, Build: func(s interact.PressState) core.Widget {
		ink, fill := sty.Danger.Text, sty.Danger.Surface
		if d.confirm == "delete" {
			ink, fill = sty.Surface.Background, sty.Status.Danger
		}
		if !s.Enabled {
			ink, fill = th.Color.Ink3, sty.Control.Track
		} else if s.Hovered || s.Pressed {
			fill = theme.Over(fill, ink, .12)
		}
		return interact.FocusRing{Visible: s.FocusVisible, Radius: th.Radius.Control, Child: basic.Container{Height: 30, Radius: th.Radius.Control, Color: fill, Child: basic.Center{Child: basic.Text{Content: label, Style: th.Text.Control.WithColor(ink)}}}}
	}}}
}

func (d *snapshotDialogState) snapshotList() core.Widget {
	rows := make([]snapshotRow, len(d.slots))
	for i, p := range d.slots {
		rows[i] = snapshotRow{p.Name, strconv.FormatInt(p.Tick, 10), fmt.Sprintf("%.0f KiB", float64(p.Size)/1024), p.Created.Local().Format("Jan 02 15:04")}
	}
	const rowHeight = 30
	return basic.SizedBox{Height: 38 + rowHeight*5, Child: collection.Table[snapshotRow]{Rows: rows, Label: "Saved snapshots", RowHeight: rowHeight, Controller: &d.table, Select: collection.TableSelectSingle, Columns: []collection.TableColumn[snapshotRow]{{Title: "Snapshot", Width: 180, Text: func(r snapshotRow) string { return r.name }}, {Title: "Tick", Width: 82, Text: func(r snapshotRow) string { return r.tick }}, {Title: "Size", Width: 78, Text: func(r snapshotRow) string { return r.size }}, {Title: "Created", Width: 120, Text: func(r snapshotRow) string { return r.date }}}, OnSelectionChange: func() {
		d.SetState(func() {
			d.selected = lua.SnapshotInfo{}
			d.table.SelectedRows(func(i int) bool { d.selected = d.slots[i]; return false })
			d.confirm = ""
			d.message = ""
		})
	}}}
}

const defaultSnapshotName = "New snapshot"

func (d *snapshotDialogState) previewCard(th *theme.Theme) core.Widget {
	p := d.selected
	if d.draft != nil {
		p = d.draft.Info
		p.Name = d.draftName
		if p.Name == "" {
			p.Name = defaultSnapshotName
		}
	} else if p.ID == "" {
		return basic.Text{Content: "Select a snapshot to preview it, or use Save As… to create one."}
	}
	sty := styleOf(th)
	details := fmt.Sprintf("Rooms: %d     Creeps: %d     GCL: %d", p.Rooms, p.Creeps, p.GCL)
	if p.Problem != "" {
		details = p.Problem
	}
	return basic.Container{Color: sty.Surface.Bar, Radius: 5, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Padding: geom.All(12), Child: basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{entityIconBadge(screeps.RoomObject{Type: "spawn"}, 48, 32), basic.Expanded{Child: basic.Column{Cross: layout.CrossStart, Spacing: 4, Children: []core.Widget{basic.Text{Content: p.Name, Style: th.Text.Title.WithMaxLines(1)}, basic.Text{Content: details, Style: th.Text.Caption.WithColor(sty.Text.Secondary)}}}}, basic.Text{Content: fmt.Sprintf("t%d", p.Tick), Style: th.Text.Caption.WithColor(sty.Status.Accent)}}}}
}
