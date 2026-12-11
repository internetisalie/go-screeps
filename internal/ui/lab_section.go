package ui

import (
	"fmt"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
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
			Cross: layout.CrossStart, Main: layout.MainCenter, Spacing: theme.Space8,
			Children: []core.Widget{
				s.chip(r.a, fmt.Sprintf("(%d, %d)", r.ax, r.ay)),
				s.sign("+"),
				s.chip(r.b, fmt.Sprintf("(%d, %d)", r.bx, r.by)),
				s.sign("→"),
				s.chip(r.product, ""),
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
	return basic.Padding{Insets: geom.Insets{Top: 5}, Child: basic.Text{Content: text, Style: th.Text.Body.WithColor(styleOf(th).Text.Secondary)}}
}
