package ui

import (
	"fmt"
	"math"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// labSection is a lab's reaction, drawn as reagents feeding the product, and what its
// compound boosts. The mineral, energy and cooldown gauges are rows of their own.
type labSection struct {
	lab *labDetails
	th  *theme.Theme
}

func (s labSection) rows() []core.Widget {
	th := s.th
	var rows []core.Widget
	if r := s.lab.reaction; r != nil {
		rows = append(rows, widgets.Muted(th, "Reaction"), basic.Row{
			Cross: layout.CrossCenter, Main: layout.MainCenter, Spacing: theme.Space8,
			Children: []core.Widget{
				s.chip(r.a, fmt.Sprintf("(%d, %d)", r.ax, r.ay)),
				s.sign("+"),
				s.chip(r.b, fmt.Sprintf("(%d, %d)", r.bx, r.by)),
				s.sign("→"),
				s.dial(r.product, s.lab.amount),
			},
		})
	}
	if l := s.lab; len(l.boosts) > 0 {
		cost := fmt.Sprintf("%d %s + %d energy per part", engine.LabBoostMineral, l.mineral, engine.LabBoostEnergy)
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Boosts with %s: %s · %s", l.mineral, strings.Join(l.boosts, " · "), cost),
			Style:   widgets.MutedStyle(th).WithMaxLines(2),
		})
	}
	return rows
}

// chip is a resource in a box of its colour, with the lab position holding it underneath.
func (s labSection) chip(res, where string) core.Widget {
	sty, th := styleOf(s.th), s.th
	ink := sty.ResourceColor(res)
	box := basic.Container{
		Radius: 6, Padding: geom.Symmetric(10, 5),
		Color:  theme.Over(sty.Surface.Card, ink, .12),
		Border: paint.Stroke{Width: 1, Color: theme.Over(sty.Surface.Card, ink, .6)},
		Child:  basic.Text{Content: res, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
	}
	children := []core.Widget{box}
	if where != "" {
		children = append(children, basic.Text{Content: where, Style: widgets.MutedStyle(th)})
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 3, Children: children}
}

// sign is the + or → between chips, level with the chips rather than their captions.
func (s labSection) sign(text string) core.Widget {
	th := s.th
	return basic.Padding{Insets: geom.Insets{Bottom: 16}, Child: basic.Text{Content: text, Style: th.Text.Body.WithColor(styleOf(th).Text.Secondary)}}
}

// labDialSize is the product dial's side in pixels.
const labDialSize = 76

// dial is the product inside a ring that fills with what the lab holds of it, out of
// LAB_MINERAL_CAPACITY.
func (s labSection) dial(res string, amount int) core.Widget {
	sty, th := styleOf(s.th), s.th
	ink := sty.ResourceColor(res)
	return basic.SizedBox{Width: labDialSize, Height: labDialSize, Child: basic.Stack{
		Alignment: layout.AlignCenter,
		Fit:       layout.StackExpand,
		Children: []core.Widget{
			control.CustomPaint{Painter: ringGauge{
				fraction: float32(amount) / engine.LabMineralCapacity,
				track:    theme.Over(sty.Surface.Card, sty.Text.Secondary, .1),
				fill:     ink,
			}},
			basic.Center{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{
				basic.Text{Content: res, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
				basic.Text{Content: fmt.Sprintf("%d / %d", amount, engine.LabMineralCapacity), Style: widgets.MutedStyle(th).WithSize(10)},
			}}},
		},
	}}
}

// ringGauge is a circular track with an arc over it from twelve o'clock, clockwise, for
// fraction of a turn.
type ringGauge struct {
	fraction    float32
	track, fill geom.Color
}

func (g ringGauge) Paint(c *paint.Canvas, sz geom.Size) {
	const width = 4
	if r := min(sz.W, sz.H)/2 - width; r > 0 {
		g.paintAt(c, geom.Offset{X: sz.W / 2, Y: sz.H / 2}, r, width)
	}
}

// paintAt draws the gauge as a ring of radius r around center, width wide.
func (g ringGauge) paintAt(c *paint.Canvas, center geom.Offset, r, width float32) {
	var track paint.Path
	track.AddArc(center, r, 0, 2*math.Pi)
	c.DrawPath(&track, paint.Paint{Stroke: &paint.Stroke{Width: width, Color: g.track}})
	if f := min(max(g.fraction, 0), 1); f > 0 {
		var arc paint.Path
		arc.AddArc(center, r, -math.Pi/2, f*2*math.Pi)
		c.DrawPath(&arc, paint.Paint{Stroke: &paint.Stroke{Width: width, Color: g.fill}})
	}
}
