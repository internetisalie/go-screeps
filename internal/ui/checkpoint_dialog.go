package ui

import (
	"fmt"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// checkpointDialog is the open world's checkpoints as a timeline, newest first, beside the one
// picked, its map and bots.
type checkpointDialog struct {
	core.StatefulBase
	viewer *viewerState
	close  func()
}

func (d checkpointDialog) CreateState() core.State { return &checkpointDialogState{dialog: d} }

type checkpointDialogState struct {
	core.StateBase
	dialog   checkpointDialog
	store    lua.SnapshotStore
	all      []lua.SnapshotInfo
	selected string
	read     worldReader
	deleting bool // Delete awaits a second press
	message  string
}

func (d *checkpointDialogState) InitState() {
	d.dialog.viewer.onTick = func() {
		if d.Mounted() {
			d.SetState(func() {})
		}
	}
	d.refresh()
}

func (d *checkpointDialogState) Dispose() { d.dialog.viewer.onTick = nil }

// refresh lists the checkpoints again, keeping the one picked if it is still there.
func (d *checkpointDialogState) refresh() {
	store, all, err := d.dialog.viewer.checkpoints()
	if err != nil {
		d.message = err.Error()
		return
	}
	d.store, d.all = store, all
	if _, ok := d.picked(); !ok {
		d.selected = ""
		if len(all) > 0 {
			d.pick(all[0])
		}
	}
}

func (d *checkpointDialogState) picked() (lua.SnapshotInfo, bool) {
	for _, p := range d.all {
		if p.ID == d.selected {
			return p, true
		}
	}
	return lua.SnapshotInfo{}, false
}

func (d *checkpointDialogState) pick(p lua.SnapshotInfo) {
	d.selected, d.deleting, d.message = p.ID, false, ""
	if p.Problem == "" {
		d.read.read(d.store, p.ID, d.Poster(), d.SetState)
	}
}

// add keeps the world as it is now and picks it.
func (d *checkpointDialogState) add() {
	info, err := d.dialog.viewer.checkpoint("Checkpoint", false)
	d.SetState(func() {
		d.deleting, d.message = false, ""
		if err != nil {
			d.message = err.Error()
			return
		}
		d.refresh()
		d.pick(info)
	})
}

func (d *checkpointDialogState) deletePicked() {
	if !d.deleting {
		d.SetState(func() { d.deleting, d.message = true, "" })
		return
	}
	err := d.store.Delete(d.selected)
	d.SetState(func() {
		d.deleting = false
		if err != nil {
			d.message = err.Error()
			return
		}
		d.refresh()
	})
}

func (d *checkpointDialogState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	v := d.dialog.viewer
	body := []core.Widget{
		widgets.DialogHeader(th, icons.Glyph("history"), "Checkpoints", d.dialog.close, widgets.Muted(th, v.docTitle())),
		basic.SizedBox{Height: snapshotBodyHeight, Child: basic.Row{Spacing: 20, Cross: layout.CrossStretch, Children: []core.Widget{
			basic.Expanded{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: d.rows(th)}}},
			basic.SizedBox{Width: newWorldColumn, Child: d.detail(th)},
		}}},
	}
	if p, ok := d.picked(); ok && d.deleting {
		body = append(body, basic.Text{Content: fmt.Sprintf("Delete the checkpoint at tick %s? This can't be undone.", groupDigits(float64(p.Tick))), Style: th.Text.Body.WithColor(sty.Status.Danger)})
	}
	if d.message != "" {
		body = append(body, basic.Text{Content: d.message, Style: th.Text.Caption.WithColor(sty.Status.Danger).WithMaxLines(2)})
	}
	body = append(body, widgets.Divider(th), d.buttons(th))
	add := interact.Action{Label: "Add checkpoint", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: d.add}
	return interact.Actions{Actions: []interact.Action{add}, Child: widgets.WideDialog(th, "Checkpoints", newWorldWidth,
		basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: body})}
}

// The kinds of dot on the timeline: the world now, a checkpoint of the player's and an automatic
// one.
type timelineDot int

const (
	dotNow timelineDot = iota
	dotOwn
	dotAuto
)

const timelineRow = 42

// rows are the timeline: the world now, then its checkpoints.
func (d *checkpointDialogState) rows(th *theme.Theme) []core.Widget {
	sty := styleOf(th)
	now := basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: timelineText(th, d.dialog.viewer.snap.GameTime, "Now", "", sty.Text.Primary)}
	out := []core.Widget{timelineItem(th, dotNow, true, len(d.all) == 0, basic.Padding{Insets: geom.Symmetric(12, 0), Child: now})}
	for i, p := range d.all {
		dot, ink, what := dotOwn, sty.Text.Primary, p.Name
		if p.Auto {
			dot, ink = dotAuto, sty.Text.Secondary
		}
		if p.Problem != "" {
			ink, what = sty.Status.Danger, p.Problem
		}
		selected := p.ID == d.selected
		look, fill := sty.Card(true), th.Color.Raised
		border := paint.Stroke{}
		var state semantics.State
		if selected {
			state, fill, border = semantics.Selected, look.Surface, paint.Stroke{Width: 1, Color: look.Border}
		}
		text := timelineText(th, p.Tick, what, shortTime(p.Created, time.Now()), ink)
		card := interact.Pressable{
			Label: fmt.Sprintf("Tick %s: %s", groupDigits(float64(p.Tick)), what), State: state,
			OnPress: func() { d.SetState(func() { d.pick(p) }) },
			Build: func(s interact.PressState) core.Widget {
				return interact.FocusRing{Visible: s.FocusVisible, Radius: sty.Metrics.CardRadius, Child: widgets.Eased{
					Height: timelineRow - 6, Color: widgets.PressFill(fill, sty.Text.Primary, s), Radius: sty.Metrics.CardRadius, Border: border, Padding: geom.Symmetric(12, 0),
					Child: basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: text},
				}.Widget()}
			},
		}
		out = append(out, timelineItem(th, dot, false, i == len(d.all)-1, card))
	}
	if len(d.all) == 0 {
		out = append(out, basic.Padding{Insets: geom.Insets{Left: 44, Top: 8}, Child: widgets.Muted(th, "No checkpoints yet. F5 adds one.")})
	}
	return out
}

// timelineText is a row's tick, what it is and when.
func timelineText(th *theme.Theme, tick int64, what, when string, ink geom.Color) []core.Widget {
	return []core.Widget{
		basic.SizedBox{Width: 76, Child: basic.Text{Content: "t" + groupDigits(float64(tick)), Style: th.Text.Control.WithWeight(600).WithMaxLines(1)}},
		basic.Expanded{Child: basic.Text{Content: what, Style: th.Text.Body.WithColor(ink).WithMaxLines(1)}},
		widgets.Muted(th, when),
	}
}

// timelineItem is a row of the timeline: its dot on the line that joins the rows, then child.
func timelineItem(th *theme.Theme, dot timelineDot, first, last bool, child core.Widget) core.Widget {
	sty := styleOf(th)
	const size = 11
	mark := basic.Container{Width: size, Height: size, Radius: size / 2., Color: sty.Status.Info}
	switch dot {
	case dotNow:
		mark.Color = sty.Status.Warning
	case dotAuto:
		mark.Color, mark.Border = th.Color.Raised, paint.Stroke{Width: 2, Color: sty.Text.Secondary}
	}
	line := func(none bool) core.Widget {
		half := basic.SizedBox{Width: 2, Height: (timelineRow - size) / 2.}
		if !none {
			half.Child = basic.Container{Color: sty.Surface.Border}
		}
		return half
	}
	return basic.SizedBox{Height: timelineRow, Child: basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.SizedBox{Width: 20, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{line(first), mark, line(last)}}},
		basic.Expanded{Child: child},
	}}}
}

// shortTime is t's time of day, with its date when that is not now's.
func shortTime(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Jan 02 15:04")
}

// ticksAgo says where tick is from now.
func ticksAgo(tick, now int64) string {
	switch n := now - tick; {
	case n == 0:
		return "now"
	case n < 0:
		return ticks(-n) + " ahead"
	default:
		return ticks(n) + " ago"
	}
}

// detail is the checkpoint picked: its tick, what it is, when, what it holds, its map and its
// bots.
func (d *checkpointDialogState) detail(th *theme.Theme) core.Widget {
	p, ok := d.picked()
	if !ok {
		return basic.Center{Child: widgets.Muted(th, "A checkpoint keeps the world to go back to.")}
	}
	head := []core.Widget{
		basic.Text{Content: "Tick " + groupDigits(float64(p.Tick)), Style: th.Text.Title},
		widgets.Muted(th, p.Name),
	}
	if p.Problem != "" {
		return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: append(head[:1], basic.Text{Content: p.Problem, Style: th.Text.Body.WithColor(styleOf(th).Status.Danger)})}
	}
	head = append(head,
		widgets.Muted(th, p.Created.Local().Format("Jan 02 15:04")+" · "+ticksAgo(p.Tick, d.dialog.viewer.snap.GameTime)),
		widgets.Muted(th, holds(p.Rooms, p.Creeps, p.GCL)))
	w, read := d.read.worlds[p.ID]
	return worldDetail(th, head, w, read)
}

// buttons are the dialog's foot: Add checkpoint, Delete, Open as new world and Go back, or the
// answers to Delete's question.
func (d *checkpointDialogState) buttons(th *theme.Theme) core.Widget {
	if d.deleting {
		return confirmDelete(th, func() { d.SetState(func() { d.deleting = false }) }, d.deletePicked)
	}
	var del, branch, back func()
	label := "Go back"
	if p, ok := d.picked(); ok {
		del = d.deletePicked
		label = "Go back to " + groupDigits(float64(p.Tick))
		if p.Problem == "" && d.read.worlds[p.ID].err == nil {
			branch = func() { d.dialog.close(); d.dialog.viewer.branch(d.store, p) }
			back = func() { d.dialog.close(); d.dialog.viewer.goBack(d.store, p) }
		}
	}
	return basic.Row{Spacing: 12, Children: []core.Widget{
		basic.SizedBox{Width: 200, Child: widgets.WideButton(th, interact.Action{Label: "Add checkpoint", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: d.add}, nil, false)},
		basic.Expanded{Child: basic.SizedBox{}},
		dangerButton(th, "Delete", false, del),
		basic.SizedBox{Width: 190, Child: widgets.WideButton(th, interact.Action{Label: "Open as new world", OnInvoke: branch}, icons.Glyph("load"), false)},
		basic.SizedBox{Width: 220, Child: widgets.WideButton(th, interact.Action{Label: label, OnInvoke: back}, icons.Glyph("history"), true)},
	}}
}
