package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// pillHeight is the height of a progressPill, a caption line with room round it.
const pillHeight = 18

// Pill fill strengths: under text the fill is faint so the words keep their
// contrast; under an icon it is strong enough to read as a gauge at a glance.
const (
	textPillFill = 0.24
	iconPillFill = 0.6
)

// progressPill is a rounded track filled to ratio in color at alpha, with an
// optional label on top: the bot card's energy bar and its goal.
func progressPill(ratio float32, color geom.Color, alpha float32, track geom.Color, label core.Widget) core.Widget {
	children := []core.Widget{control.CustomPaint{Painter: pillPainter{ratio: geom.Clamp32(ratio, 0, 1), fill: color.WithAlpha(alpha), track: track}}}
	if label != nil {
		children = append(children, basic.Padding{Insets: geom.Insets{Left: 7, Right: 7}, Child: basic.Align{Alignment: layout.AlignCenterLeft, Child: label}})
	}
	return basic.SizedBox{Height: pillHeight, Child: basic.Stack{Fit: layout.StackExpand, Children: children}}
}

type pillPainter struct {
	ratio       float32
	fill, track geom.Color
}

func (p pillPainter) Paint(c *paint.Canvas, sz geom.Size) {
	r := geom.Rect{W: sz.W, H: sz.H}
	c.DrawRRect(geom.RRectAll(r, sz.H/2), paint.Paint{Color: p.track})
	if p.ratio <= 0 {
		return
	}
	// The fill keeps the pill's round left end and a straight leading edge.
	c.Save()
	c.ClipRect(geom.Rect{W: sz.W * p.ratio, H: sz.H})
	c.DrawRRect(geom.RRectAll(r, sz.H/2), paint.Paint{Color: p.fill})
	c.Restore()
}
