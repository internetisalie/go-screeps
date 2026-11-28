package ui

import (
	"fmt"
	"strconv"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

func (d *snapshotDialogState) quickActions() core.Widget {
	var quickload func()
	for _, s := range d.slots {
		if s.ID == lua.QuickSlot && s.Problem == "" {
			quickload = func() { d.loadID(lua.QuickSlot) }
			break
		}
	}
	return basic.Row{Spacing: 8, Children: []core.Widget{control.Button{Label: "Quicksave  F5", OnPress: func() { d.save(lua.QuickSlot, "Quicksave") }}, control.Button{Label: "Quickload  F9", OnPress: quickload}, control.Button{Label: "Save As…", OnPress: func() { d.SetState(func() { d.naming = true; d.confirm = ""; d.message = "" }); d.name.Focus() }}}}
}

type snapshotRow struct{ name, tick, size, date string }

var snapshotCloseIcon = mustSVGPath("M5 6.4 L6.4 5 L12 10.6 L17.6 5 L19 6.4 L13.4 12 L19 17.6 L17.6 19 L12 13.4 L6.4 19 L5 17.6 L10.6 12 Z")

func (d *snapshotDialogState) header(th *theme.Theme) core.Widget {
	return basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: basic.Column{Cross: layout.CrossStart, Spacing: 4, Children: []core.Widget{basic.Text{Content: "Simulation Snapshots", Style: th.Text.Title}, basic.Text{Content: "LOCAL SIMULATION", Style: th.Text.Caption.WithColor(th.Color.AccentInk)}}}}, overlay.Tooltip{Message: "Close (Esc)", Child: control.Button{Label: "Close Simulation Snapshots", Icon: snapshotCloseIcon, HideLabel: true, Style: control.ButtonQuiet, OnPress: d.dialog.close}}}}
}

func (d *snapshotDialogState) deleteButton(del func()) core.Widget {
	th := basic.ThemeOf(d.Context())
	sty := styleOf(th)
	border := sty.Danger.Border
	if del == nil {
		border = sty.Surface.Border
	}
	return basic.Container{Radius: th.Radius.Control, Border: paint.Stroke{Color: border, Width: 1}, Child: control.Button{Label: "Delete", Style: control.ButtonDanger, OnPress: del}}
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

func (d *snapshotDialogState) previewCard(th *theme.Theme) core.Widget {
	p := d.selected
	if p.ID == "" {
		return basic.Text{Content: "Select a snapshot to preview it, or use Save As… to create one."}
	}
	sty := styleOf(th)
	details := fmt.Sprintf("Rooms: %d     Creeps: %d     GCL: %d", p.Rooms, p.Creeps, p.GCL)
	if p.Problem != "" {
		details = p.Problem
	}
	return basic.Container{Color: sty.Surface.Bar, Radius: 5, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Padding: geom.All(12), Child: basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{entityIconBadge(screeps.RoomObject{Type: "spawn"}, 48, 32), basic.Expanded{Child: basic.Column{Cross: layout.CrossStart, Spacing: 4, Children: []core.Widget{basic.Text{Content: p.Name, Style: th.Text.Title.WithMaxLines(1)}, basic.Text{Content: details, Style: th.Text.Caption.WithColor(sty.Text.Secondary)}}}}, basic.Text{Content: fmt.Sprintf("t%d", p.Tick), Style: th.Text.Caption.WithColor(sty.Status.Accent)}}}}
}
