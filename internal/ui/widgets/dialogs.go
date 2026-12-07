package widgets

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/style"
)

// DialogHeader is the top row of a dialog the viewer lays out itself: its
// icon, the title, any trailing widgets (a connection state), and a close
// button named "Close <title>".
func DialogHeader(th *theme.Theme, icon *paint.Path, title string, close func(), trailing ...core.Widget) core.Widget {
	row := []core.Widget{
		basic.Icon{Path: icon, Size: 20, Color: style.Of(th).Status.Info},
		basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Title.WithMaxLines(1)}},
	}
	row = append(row, trailing...)
	row = append(row, IconButton("Close "+title, "Close (Esc)", icons.Glyph("close"), false, close))
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: row}
}

// DialogButtons is a dialog's button row of WideButtons: the others at even
// widths, then the primary one, lit and twice as wide, at the right. Each
// button gives only its Label, Icon and OnPress.
func DialogButtons(th *theme.Theme, primary control.Button, others ...control.Button) core.Widget {
	return dialogButtons(th, false, primary, others)
}

// GuardedDialogButtons is DialogButtons with the keyboard on the first of
// the others, such as Cancel, so a stray Enter or Space doesn't press the
// primary one.
func GuardedDialogButtons(th *theme.Theme, primary control.Button, others ...control.Button) core.Widget {
	return dialogButtons(th, true, primary, others)
}

func dialogButtons(th *theme.Theme, guarded bool, primary control.Button, others []control.Button) core.Widget {
	wide := func(b control.Button, lit bool) core.Widget {
		return WideButton(th, interact.Action{Label: b.Label, OnInvoke: b.OnPress}, b.Icon, lit)
	}
	var row []core.Widget
	for i, b := range others {
		w := wide(b, false)
		if guarded && i == 0 {
			w = FocusFirst{Child: w}
		}
		row = append(row, basic.Expanded{Child: w})
	}
	row = append(row, basic.Expanded{Flex: 2, Child: wide(primary, true)})
	return basic.Row{Spacing: 12, Children: row}
}

// WideButton is the viewer's button for a row of them, filling the width it
// is given with its icon and label centred: primary is lit. A shortcut on
// action shows as a keycap at the right, part of the button's single click
// and focus target.
func WideButton(th *theme.Theme, action interact.Action, icon *paint.Path, primary bool) core.Widget {
	sty := style.Of(th)
	key := action.Shortcut.String()
	return interact.Pressable{Label: action.Label, Value: key, OnPress: action.OnInvoke, Build: func(s interact.PressState) core.Widget {
		look := sty.Pill(primary, sty.Text.Primary)
		switch {
		case !s.Enabled:
			look = style.Paint{Surface: sty.Control.Track, Border: sty.Surface.Border, Ink: th.Color.Ink3}
		case s.Pressed:
			look.Surface = theme.Over(look.Surface, look.Ink, .18)
		case s.Hovered:
			look.Surface = theme.Over(look.Surface, look.Ink, .08)
		}
		var label core.Widget = basic.Text{Content: action.Label, Style: th.Text.Control.WithColor(look.Ink)}
		if icon != nil {
			label = basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.Icon{Path: icon, Color: look.Ink, Size: 16}, label}}
		}
		var title core.Widget = basic.Center{Child: label}
		if key != "" {
			cap := basic.Container{Color: sty.Control.Track, Radius: 3, Padding: geom.Symmetric(5, 1), Border: paint.Stroke{Width: 1, Color: look.Border}, Child: basic.Text{Content: key, Style: th.Text.Caption.WithColor(look.Ink)}}
			// Balance the keycap so the icon and label stay centered as a pair.
			const endWidth = 30
			title = basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.SizedBox{Width: endWidth}, basic.Expanded{Child: title}, basic.SizedBox{Width: endWidth, Child: basic.Align{Alignment: layout.AlignCenterRight, Child: cap}}}}
		}
		body := Eased{Height: 30, Radius: sty.Metrics.PillRadius, Padding: geom.Symmetric(10, 0), Color: look.Surface, Border: paint.Stroke{Width: 1, Color: look.Border}, Child: title}
		return interact.FocusRing{Visible: s.FocusVisible, Radius: body.Radius, Child: body.Widget()}
	}}
}

// StatusBox says how something a dialog drives stands, such as a connection:
// a one-line title in ink on a tint of it, and an optional muted detail.
func StatusBox(th *theme.Theme, ink geom.Color, title, detail string) core.Widget {
	lines := []core.Widget{basic.Text{Content: title, Style: th.Text.Body.WithColor(ink).WithMaxLines(1)}}
	if detail != "" {
		lines = append(lines, Muted(th, detail))
	}
	return basic.Container{
		Color: ink.WithAlpha(.08), Radius: th.Radius.Control, Padding: geom.Symmetric(14, 10),
		Border: paint.Stroke{Width: 1, Color: ink.WithAlpha(.6)},
		Child:  basic.Column{Size: layout.MainMin, Spacing: 2, Children: lines},
	}
}

// Banner is a full-width strip under the top bar about something that needs
// attention: an icon in iconInk, lines of text, and actions at the right, on
// fill with a border outline.
func Banner(fill, border geom.Color, icon *paint.Path, iconInk geom.Color, lines []core.Widget, actions ...core.Widget) core.Widget {
	return basic.Container{
		Color: fill, Border: paint.Stroke{Width: 1, Color: border}, Padding: geom.Symmetric(12, 6),
		Child: basic.Row{Cross: layout.CrossStart, Spacing: 10, Children: []core.Widget{
			basic.Padding{Insets: geom.Insets{Top: 2}, Child: basic.Icon{Path: icon, Size: 16, Color: iconInk}},
			basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: lines}},
			basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: actions},
		}},
	}
}

// WideDialog is the card of a dialog wider than overlay.Dialog allows (560):
// the same card, for ShowDialog, labelled title for assistive tech.
func WideDialog(th *theme.Theme, title string, width float32, content core.Widget) core.Widget {
	return interact.Semantics{Role: semantics.RoleDialog, Label: title, Child: basic.Container{
		Width: width, Color: th.Color.Raised, Radius: th.Radius.Dialog,
		Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
		Padding: geom.All(theme.Space24),
		Shadows: th.Color.Shadows(theme.LiftFloat),
		Child:   content,
	}}
}
