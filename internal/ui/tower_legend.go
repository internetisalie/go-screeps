package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

type towerLegend struct{ core.StatelessBase }

func (towerLegend) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	danger := sty.Danger
	var stops []core.Widget
	for _, color := range []geom.Color{danger.High, danger.Medium, danger.Low, danger.Safe} {
		stops = append(stops, basic.SizedBox{Width: 44, Height: theme.Space6, Child: basic.Container{Color: color, Radius: theme.Space2}})
	}
	title := basic.Text{Content: "Tower DPS: 600 (r≤5) → 150 (r≥20)", Style: th.Text.Caption.WithColor(danger.Text)}
	scale := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: theme.Space2, Children: stops}
	labels := basic.Text{Content: "600       450       300       150", Style: th.Text.Caption.WithColor(sty.Text.Secondary)}
	return basic.Container{Color: danger.Surface, Padding: geom.All(theme.Space8), Radius: 6, Border: paint.Stroke{Width: 1, Color: danger.Border}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: theme.Space4, Children: []core.Widget{title, scale, labels}}}
}
