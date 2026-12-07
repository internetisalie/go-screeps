// Package widgets is the viewer's shared look: panels, boxes, cards, rows,
// tags, icon buttons, muted text, and the parts of dialogs and banners. Each takes its colours and metrics from
// package style, so a page that builds from these matches the others. The
// widgets hold no viewer state; callers wire taps and selection.
package widgets

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/ui/style"
)

// Column stacks children, stretched across, at the viewer's 6px gap.
func Column(children ...core.Widget) core.Widget {
	return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: children}
}

// Heading is an icon in muted ink before a title that fills the row.
func Heading(th *theme.Theme, icon *paint.Path, size float32, title basic.Text) core.Widget {
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.Icon{Path: icon, Size: size, Color: style.Of(th).Text.Secondary}, basic.Expanded{Child: title}}}
}

// Panel is a page's titled region: a heading with an optional trailing
// control at its right, then children in a Column. Wrap a child in
// basic.Expanded to give it the panel's spare height.
func Panel(th *theme.Theme, icon *paint.Path, title string, trailing core.Widget, children ...core.Widget) core.Widget {
	sty := style.Of(th)
	heading := []core.Widget{basic.Icon{Path: icon, Size: 16, Color: sty.Text.Secondary}, basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Title}}}
	if trailing != nil {
		heading = append(heading, trailing)
	}
	header := basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: heading}
	return basic.Container{
		Color: sty.Surface.Panel, Radius: sty.Metrics.CardRadius, Border: paint.Stroke{Color: sty.Surface.Border, Width: 1}, Padding: sty.Metrics.PanelPadding,
		Child: Column(append([]core.Widget{header}, children...)...),
	}
}

// Box frames a group inside a panel, such as a legend or a preview, in fill
// with a border outline.
func Box(th *theme.Theme, fill, border geom.Color, child core.Widget) basic.Container {
	sty := style.Of(th)
	return basic.Container{Color: fill, Radius: sty.Metrics.CardRadius, Padding: sty.Metrics.BoxPadding, Border: paint.Stroke{Width: 1, Color: border}, Child: child}
}

// Card is a card that can be selected, such as a bot or colony in a list.
// The caller wraps it in whatever takes the tap.
func Card(th *theme.Theme, selected bool, padding geom.Insets, child core.Widget) basic.Container {
	sty := style.Of(th)
	p := sty.Card(selected)
	return basic.Container{Color: p.Surface, Radius: sty.Metrics.CardRadius, Padding: padding, Border: paint.Stroke{Width: 1, Color: p.Border}, Child: child}
}

// Row is a line of a tree or list: bare until the pointer is over it, then
// lit, and painted as a selected card when selected.
func Row(th *theme.Theme, selected, hovered bool, padding geom.Insets, child core.Widget) basic.Container {
	sty := style.Of(th)
	row := basic.Container{Radius: sty.Metrics.RowRadius, Padding: padding, Child: child}
	switch {
	case selected:
		p := sty.Card(true)
		row.Color, row.Border = p.Surface, paint.Stroke{Width: 1, Color: p.Border}
	case hovered:
		row.Color = sty.Surface.Hover
	}
	return row
}

// IconButton is a small button that shows only its icon, with tip (or label
// when tip is empty) as its tooltip. An active one is drawn as primary.
func IconButton(label, tip string, icon *paint.Path, active bool, press func()) core.Widget {
	look := control.ButtonQuiet
	if active {
		look = control.ButtonPrimary
	}
	if tip == "" {
		tip = label
	}
	return overlay.Tooltip{Message: tip, Child: control.Button{Label: label, HideLabel: true, Icon: icon, Style: look, Size: control.ButtonSmall, OnPress: press}}
}

// Tag is a short label on a badge, such as a room name or an RCL, in ink
// with a border outline.
func Tag(th *theme.Theme, label string, ink, border geom.Color) core.Widget {
	sty := style.Of(th)
	return basic.Container{
		Color: sty.Surface.RoomBadge, Padding: sty.Metrics.TagPadding, Radius: sty.Metrics.TagRadius, Border: paint.Stroke{Width: 1, Color: border},
		Child: basic.Text{Content: label, Style: th.Text.Caption.WithMaxLines(1).WithColor(ink)},
	}
}

// RoomTag is a room's name as a Tag, the same wherever a room is named.
func RoomTag(th *theme.Theme, room string) core.Widget {
	sty := style.Of(th)
	return Tag(th, room, sty.Status.Accent, sty.Control.IdleBorder)
}

// Muted is secondary text: captions, counts, hints.
func Muted(th *theme.Theme, s string) basic.Text {
	return basic.Text{Content: s, Style: MutedStyle(th)}
}

// MutedStyle is Muted's style, for text that sets more than its content: a
// line limit, a smaller size.
func MutedStyle(th *theme.Theme) text.Style {
	return th.Text.Caption.WithColor(style.Of(th).Text.Secondary)
}

// Note is Muted a size smaller: a footnote under a chart or a card's figures.
func Note(th *theme.Theme, s string) basic.Text {
	return basic.Text{Content: s, Style: NoteStyle(th)}
}

// NoteStyle is Note's style.
func NoteStyle(th *theme.Theme) text.Style { return MutedStyle(th).WithSize(11) }

// Divider is a 1px rule across a column, between groups.
func Divider(th *theme.Theme) core.Widget {
	return basic.Container{Height: 1, Color: style.Of(th).Surface.Border}
}

// VDivider is a 1px upright rule height tall, between groups in a row.
func VDivider(th *theme.Theme, height float32) core.Widget {
	return basic.Container{Width: 1, Height: height, Color: style.Of(th).Surface.Border}
}

// Page is a page's frame: the background, a 6px margin, and children side
// by side at full height with a 6px gap. Wrap a child in basic.Expanded to
// share the width.
func Page(th *theme.Theme, children ...core.Widget) core.Widget {
	return basic.Container{Color: style.Of(th).Surface.Background, Padding: geom.All(6), Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: children}}
}

// Empty says a list or pane has nothing to show, and what to do about it.
func Empty(th *theme.Theme, msg string) core.Widget {
	return basic.Padding{Insets: geom.Symmetric(0, 4), Child: Muted(th, msg)}
}

// Bar is a strip across a page, such as the top bar or the World page's
// playback controls: children in a row on the bar fill, outlined.
func Bar(th *theme.Theme, children ...core.Widget) core.Widget {
	sty := style.Of(th)
	return basic.Container{
		Color: sty.Surface.Bar, Padding: geom.Symmetric(10, 5), Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space8, Children: children},
	}
}

// Pill is a toggle or a tappable label: its label after an optional icon, lit
// while active. With no onTap it only shows.
func Pill(th *theme.Theme, icon *paint.Path, label string, active bool, onTap func()) core.Widget {
	return pill(th, label, active, onTap, func(ink geom.Color) core.Widget {
		if icon == nil {
			return nil
		}
		return basic.Icon{Path: icon, Size: 14, Color: ink}
	})
}

// PillWith is a Pill led by a widget of the caller's, such as an entity's
// icon, in place of a glyph.
func PillWith(th *theme.Theme, leading core.Widget, label string, active bool, onTap func()) core.Widget {
	return pill(th, label, active, onTap, func(geom.Color) core.Widget { return leading })
}

func pill(th *theme.Theme, label string, active bool, onTap func(), leading func(ink geom.Color) core.Widget) core.Widget {
	sty := style.Of(th)
	p := sty.Pill(active, sty.Text.Primary)
	var row []core.Widget
	if w := leading(p.Ink); w != nil {
		row = append(row, w)
	}
	row = append(row, basic.Text{Content: label, Style: th.Text.Caption.WithColor(p.Ink)})
	var w core.Widget = basic.Container{
		Color: p.Surface, Padding: sty.Metrics.PillPadding, Radius: sty.Metrics.PillRadius, Border: paint.Stroke{Width: 1, Color: p.Border},
		Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: row},
	}
	if onTap != nil {
		w = interact.GestureDetector{OnTap: onTap, Child: w}
	}
	return w
}
