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

// DialogButtons is a dialog's button row: the others at even widths, then
// the primary one twice as wide at the right.
func DialogButtons(primary control.Button, others ...control.Button) core.Widget {
	return dialogButtons(false, primary, others)
}

// GuardedDialogButtons is DialogButtons with the keyboard on the first of
// the others, such as Cancel, so a stray Enter or Space doesn't press the
// primary one.
func GuardedDialogButtons(primary control.Button, others ...control.Button) core.Widget {
	return dialogButtons(true, primary, others)
}

func dialogButtons(guarded bool, primary control.Button, others []control.Button) core.Widget {
	var row []core.Widget
	for i, b := range others {
		var w core.Widget = b
		if guarded && i == 0 {
			w = FocusFirst{Child: b}
		}
		row = append(row, basic.Expanded{Child: w})
	}
	primary.Style = control.ButtonPrimary
	row = append(row, basic.Expanded{Flex: 2, Child: primary})
	return basic.Row{Spacing: 12, Children: row}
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
