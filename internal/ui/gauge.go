package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

type gaugeLayout uint8

const (
	stacked gaugeLayout = iota
	compact
)

type gauge struct {
	core.StatelessBase
	label, valueText string
	value, capacity  int
	fill             geom.Color
	mode             gaugeLayout
	th               *theme.Theme
}

func (mode gaugeLayout) gauge(label, valueText string, value, capacity int, fill geom.Color, th *theme.Theme) gauge {
	return gauge{label: label, valueText: valueText, value: value, capacity: capacity, fill: fill, mode: mode, th: th}
}

func (g gauge) Build(core.BuildContext) core.Widget {
	sty := styleOf(g.th)
	ratio := float32(0)
	if g.capacity > 0 {
		ratio = geom.Clamp32(float32(g.value)/float32(g.capacity), 0, 1)
	}
	track := basic.SizedBox{Height: sty.Metrics.GaugeHeight, Child: control.CustomPaint{Painter: gaugeTrack{ratio, g.fill, sty.Gauge.Track}}}
	caption := g.th.Text.Caption.WithMaxLines(1)
	label := basic.Text{Content: g.label, Style: caption.WithColor(sty.Text.Secondary)}
	ink := sty.Text.Primary
	if g.value == 0 && g.mode == compact {
		ink = sty.Text.Secondary
	}
	value := basic.Text{Content: g.valueText, Style: caption.WithColor(ink)}
	if g.mode == compact && g.valueText == "" {
		return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.SizedBox{Width: sty.Metrics.GaugeLabelWidth, Child: label}, basic.Expanded{Child: track}}}
	}
	if g.mode == compact {
		return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.SizedBox{Width: sty.Metrics.GaugeLabelWidth, Child: label}, basic.Expanded{Child: track}, basic.Expanded{Child: basic.Align{Alignment: layout.AlignCenterRight, Child: value}}}}
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: []core.Widget{basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: label}, value}}, track}}
}

type gaugeTrack struct {
	ratio       float32
	fill, track geom.Color
}

func (g gaugeTrack) Paint(c *paint.Canvas, sz geom.Size) {
	r := geom.Rect{W: sz.W, H: sz.H}
	c.DrawRRect(geom.RRectAll(r, sz.H/2), paint.Paint{Color: g.track})
	r.W *= g.ratio
	if r.W > 0 {
		c.DrawRRect(geom.RRectAll(r, sz.H/2), paint.Paint{Color: g.fill})
	}
}
