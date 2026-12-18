package widgets

import (
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/motion"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/ui/style"
)

// StateDuration and StateCurve ease a control from one state to the next:
// hovered, pressed, chosen. Every control uses this pair, so they move alike.
// They change colour only, which gowaku eases even when the OS asks for
// reduced motion: that setting stops movement and resizing, not fades.
const StateDuration = 120 * time.Millisecond

// StateCurve is the shape of StateDuration's motion.
var StateCurve motion.Curve = motion.Standard

// PressFill is fill lit for the pointer or the keyboard: a little of ink over
// it while hovered or focused, more while pressed.
func PressFill(fill, ink geom.Color, s interact.PressState) geom.Color {
	switch {
	case s.Pressed:
		return theme.Over(fill, ink, .16)
	case s.Hovered || s.FocusVisible:
		return theme.Over(fill, ink, .08)
	}
	return fill
}

// Eased is a box whose fill, border, padding and corners ease to new values
// on the viewer's state motion, for a control's face.
type Eased struct {
	Width, Height float32
	Padding       geom.Insets
	Color         geom.Color
	Radius        float32
	Border        paint.Stroke
	Child         core.Widget
}

// Widget is the AnimatedContainer that draws e.
func (e Eased) Widget() core.Widget {
	return basic.AnimatedContainer{
		Duration: StateDuration, Curve: StateCurve,
		Width: e.Width, Height: e.Height, Padding: e.Padding, Color: e.Color, Radius: e.Radius, Border: e.Border, Child: e.Child,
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
	}, true)
}

// IconPill is a Pill that shows only its icon, for a narrow bar; its label is
// its name to assistive tech and its tooltip.
func IconPill(th *theme.Theme, icon *paint.Path, label string, active bool, onTap func()) core.Widget {
	return overlay.Tooltip{Message: label, Child: pill(th, label, active, onTap, func(ink geom.Color) core.Widget {
		return basic.Icon{Path: icon, Size: 14, Color: ink}
	}, false)}
}

// PillWith is a Pill led by a widget of the caller's, such as an entity's
// icon, in place of a glyph.
func PillWith(th *theme.Theme, leading core.Widget, label string, active bool, onTap func()) core.Widget {
	return pill(th, label, active, onTap, func(geom.Color) core.Widget { return leading }, true)
}

func pill(th *theme.Theme, label string, active bool, onTap func(), leading func(ink geom.Color) core.Widget, showLabel bool) core.Widget {
	sty := style.Of(th)
	p := sty.Pill(active, sty.Text.Primary)
	face := func(s interact.PressState) core.Widget {
		var row []core.Widget
		if w := leading(p.Ink); w != nil {
			row = append(row, w)
		}
		if showLabel {
			row = append(row, basic.Text{Content: label, Style: th.Text.Caption.WithColor(p.Ink)})
		}
		return interact.FocusRing{Visible: s.FocusVisible, Radius: sty.Metrics.PillRadius, Child: Eased{
			Color: PressFill(p.Surface, p.Ink, s), Padding: sty.Metrics.PillPadding, Radius: sty.Metrics.PillRadius, Border: paint.Stroke{Width: 1, Color: p.Border},
			Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: row},
		}.Widget()}
	}
	if onTap == nil {
		return face(interact.PressState{})
	}
	var state semantics.State
	if active {
		state = semantics.Checked
	}
	return clickAndRelease(onTap, func(press func()) core.Widget {
		return interact.Pressable{Label: label, State: state, OnPress: press, Build: face}
	})
}

// SegmentGroup sets segments in one recessed track, so they read as a choice
// of one.
func SegmentGroup(th *theme.Theme, segments ...core.Widget) core.Widget {
	sty := style.Of(th)
	return basic.Container{
		Color: sty.Control.Track, Padding: geom.All(2), Radius: 6, Border: paint.Stroke{Width: 1, Color: sty.Control.IdleBorder},
		Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 1, Children: segments},
	}
}

// CompactSegment narrows a segment that shares a line, such as the Events
// header's filter.
var CompactSegment = geom.Symmetric(5, 4)

// TextSegment is a labelled choice in a SegmentGroup, padded by pad (zero for
// the usual pill padding).
func TextSegment(th *theme.Theme, label string, active bool, onTap func(), pad geom.Insets) core.Widget {
	if pad == (geom.Insets{}) {
		pad = style.Of(th).Metrics.PillPadding
	}
	return segment(th, label, active, onTap, pad, func(ink geom.Color) core.Widget {
		return basic.Text{Content: label, Style: th.Text.Caption.WithColor(ink)}
	})
}

// IconSegment is a choice in a SegmentGroup shown by its icon, named by tip.
// With no onTap it is disabled and drawn faint.
func IconSegment(th *theme.Theme, icon *paint.Path, tip string, active bool, onTap func(), pad geom.Insets) core.Widget {
	if pad == (geom.Insets{}) {
		pad = style.Of(th).Metrics.IconPadding
	}
	return overlay.Tooltip{Message: tip, Child: segment(th, tip, active, onTap, pad, func(ink geom.Color) core.Widget {
		return basic.Icon{Path: icon, Size: 14, Color: ink}
	})}
}

func segment(th *theme.Theme, label string, active bool, onTap func(), pad geom.Insets, content func(ink geom.Color) core.Widget) core.Widget {
	sty := style.Of(th)
	p := sty.Segment(active)
	if onTap == nil {
		p.Ink = sty.Text.Watermark
	}
	var state semantics.State
	if active {
		state = semantics.Selected
	}
	return clickAndRelease(onTap, func(press func()) core.Widget {
		return interact.Pressable{Label: label, State: state, OnPress: press, Build: func(s interact.PressState) core.Widget {
			return interact.FocusRing{Visible: s.FocusVisible, Radius: sty.Metrics.SegmentRadius, Child: Eased{
				Color: PressFill(p.Surface, p.Ink, s), Padding: pad, Radius: sty.Metrics.SegmentRadius, Child: content(p.Ink),
			}.Widget()}
		}}
	})
}

// clickAndRelease builds a control whose press runs onTap and then takes the keyboard off it, as
// buttons on macOS never take it from a click: a control left focused keeps Space and Enter, so
// Space after a click would press it again instead of playing or pausing (the viewer's shortcuts).
// A nil onTap builds the control disabled.
func clickAndRelease(onTap func(), build func(press func()) core.Widget) core.Widget {
	if onTap == nil {
		return build(nil)
	}
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		return build(func() {
			onTap()
			interact.Unfocus(ctx)
		})
	}}
}

// TitleButton is a title in the top bar that opens something when pressed: at most width wide,
// ending in an ellipsis past it, then a chevron.
func TitleButton(th *theme.Theme, title, tip string, width float32, press func()) core.Widget {
	sty := style.Of(th)
	return overlay.Tooltip{Message: tip, Child: clickAndRelease(press, func(press func()) core.Widget {
		return interact.Pressable{Label: title, OnPress: press, Build: func(s interact.PressState) core.Widget {
			return interact.FocusRing{Visible: s.FocusVisible, Radius: sty.Metrics.PillRadius, Child: Eased{
				Height: 24, Radius: sty.Metrics.PillRadius, Color: PressFill(sty.Surface.Bar, sty.Text.Primary, s), Padding: geom.Symmetric(4, 0),
				Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 2, Children: []core.Widget{
					basic.ConstrainedBox{MaxWidth: width, Child: basic.Text{Content: title, Style: th.Text.Caption.WithColor(sty.Text.Primary).WithWeight(600).WithMaxLines(1)}},
					basic.Icon{Path: gicons.ChevronDown(), Size: 12, Color: sty.Text.Secondary},
				}},
			}.Widget()}
		}}
	})}
}

// PressableCard is a Card that does something when pressed: it tints on hover
// and press like the pills, shows the focus ring, and reports selected to
// assistive tech. A nil onPress gives the plain Card.
func PressableCard(th *theme.Theme, label string, selected bool, padding geom.Insets, onPress func(), child core.Widget) core.Widget {
	if onPress == nil {
		return Card(th, selected, padding, child)
	}
	sty := style.Of(th)
	p := sty.Card(selected)
	var state semantics.State
	if selected {
		state = semantics.Selected
	}
	return interact.Pressable{Label: label, State: state, OnPress: onPress, Build: func(s interact.PressState) core.Widget {
		return interact.FocusRing{Visible: s.FocusVisible, Radius: sty.Metrics.CardRadius, Child: Eased{
			Color: PressFill(p.Surface, sty.Text.Primary, s), Radius: sty.Metrics.CardRadius, Padding: padding,
			Border: paint.Stroke{Width: 1, Color: p.Border}, Child: child,
		}.Widget()}
	}}
}
