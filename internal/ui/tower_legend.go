package ui

import (
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// towerLegend keys the Tower DPS layer's rings. A tower's attack falls from
// 600 within range 5 to 150 at range 20 and beyond; the rings are drawn at
// ranges 5, 10, 15 and 20, and each swatch is labelled with the damage at its
// ring's edge. Screeps damage is per tick, which the title says.
type towerLegend struct{ core.StatelessBase }

func (towerLegend) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	danger := styleOf(th).Danger
	steps := []struct {
		color  geom.Color
		damage string
	}{{danger.High, "600"}, {danger.Medium, "450"}, {danger.Low, "300"}, {danger.Safe, "150"}}
	var scale []core.Widget
	for _, st := range steps {
		scale = append(scale, basic.SizedBox{Width: 44, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: theme.Space4, Children: []core.Widget{
			basic.SizedBox{Width: 44, Height: theme.Space6, Child: basic.Container{Color: st.color, Radius: theme.Space2}},
			widgets.Muted(th, st.damage),
		}}})
	}
	title := basic.Text{Content: "Tower damage per tick", Style: th.Text.Caption.WithColor(danger.Text)}
	row := basic.Row{Size: layout.MainMin, Spacing: theme.Space2, Children: scale}
	return basic.SizedBox{Width: viewportCardWidth, Child: widgets.Box(th, danger.Surface, danger.Border, basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: theme.Space4, Children: []core.Widget{title, row}})}
}
