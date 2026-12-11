package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// mapLabel is a chip pinned to a point on the map, for any mark or layer that
// names a place: a range ring, a path's end, a ruler, an exit, a basin. It
// lets the pointer through, so the map under it still hovers and pans.
type mapLabel struct {
	at   geom.Offset // the point it labels, on screen (worldPaneState.tilePoint)
	text string
	// icon, when set, comes before the text, in ink.
	icon *paint.Path
	// ink colours the text, the icon, the border and an above label's stem;
	// zero leaves the plain look, a neutral border round primary text.
	ink   geom.Color
	place labelPlace
	// nudge moves the chip on screen from where place puts it.
	nudge geom.Offset
}

// labelPlace is where a label's chip sits against its point.
type labelPlace int

const (
	// labelBeside puts the chip's left edge at the point, centred on it
	// across.
	labelBeside labelPlace = iota
	// labelCentred centres the chip on the point.
	labelCentred
	// labelAbove raises the chip over the point on a stem, with a dot on the
	// point.
	labelAbove
)

// Label geometry: the box a chip is laid out in, so it can be centred on a
// point before its own size is known; and an above label's stem and dot.
const (
	labelBoxW = 360
	labelBoxH = 120
	labelStem = 22
	labelDot  = 6
)

// tilePoint is where tile point (x, y) of the room in view is on screen.
func (s *worldPaneState) tilePoint(x, y float32) geom.Offset {
	return s.cam.TileToScreen(x, y, s.painter.LastSize)
}

// mapLabelLayer lays labels out over the map: a layer above it that lets the
// pointer through, or nil when none is on screen.
func mapLabelLayer(th *theme.Theme, view geom.Size, labels []mapLabel) core.Widget {
	var children []core.Widget
	for _, l := range labels {
		p := l.at.Add(l.nudge)
		const margin = labelBoxW / 2
		if p.X < -margin || p.Y < -margin || p.X > view.W+margin || p.Y > view.H+margin {
			continue
		}
		children = append(children, l.positioned(th, p))
	}
	if len(children) == 0 {
		return nil
	}
	return basic.PositionedFill{Child: basic.ClipRect{Child: basic.IgnorePointer{Child: basic.Stack{Children: children}}}}
}

// positioned is the label laid out at screen point p.
func (l mapLabel) positioned(th *theme.Theme, p geom.Offset) core.Widget {
	chip := l.chip(th)
	switch l.place {
	case labelCentred:
		return basic.Positioned{
			Left: p.X - labelBoxW/2, Top: p.Y - labelBoxH/2, Width: labelBoxW, Height: labelBoxH,
			Child: basic.Center{Child: chip},
		}
	case labelAbove:
		ink := l.lineInk(th)
		return basic.Positioned{
			Left: p.X - labelBoxW/2, Top: p.Y + labelDot/2 - labelBoxH, Width: labelBoxW, Height: labelBoxH,
			Child: basic.Align{Alignment: layout.AlignBottomCenter, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{
				chip,
				basic.Container{Width: 1.5, Height: labelStem, Color: ink},
				basic.Container{Width: labelDot, Height: labelDot, Radius: labelDot / 2, Color: ink},
			}}},
		}
	default:
		return basic.Positioned{
			Left: p.X, Top: p.Y - labelBoxH/2, Width: labelBoxW, Height: labelBoxH,
			Child: basic.Align{Alignment: layout.AlignCenterLeft, Child: chip},
		}
	}
}

// lineInk is the colour of the label's border and stem.
func (l mapLabel) lineInk(th *theme.Theme) geom.Color {
	if l.ink.A == 0 {
		return styleOf(th).Surface.Border
	}
	return l.ink
}

func (l mapLabel) chip(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	text := sty.Text.Primary
	if l.ink.A > 0 {
		text = l.ink
	}
	var content core.Widget = basic.Text{Content: l.text, Style: th.Text.Caption.WithColor(text).WithMaxLines(1)}
	if l.icon != nil {
		content = basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
			basic.Icon{Path: l.icon, Size: 12, Color: text}, content,
		}}
	}
	return basic.Container{
		Color: theme.Over(sty.Surface.Panel, sty.Surface.Background, .1), Radius: 4,
		Border:  paint.Stroke{Width: 1, Color: l.lineInk(th)},
		Padding: geom.Symmetric(5, 2),
		Child:   content,
	}
}
