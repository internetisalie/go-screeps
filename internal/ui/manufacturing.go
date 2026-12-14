package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// manufacturingOverview is the Manufacturing page: the players, and for the one picked its
// totals over the window, a table of its factories, labs and deposits, and the one picked in
// the table in detail.
func (s *coloniesPaneState) manufacturingOverview(th *theme.Theme, bot *lua.BotVM, bots []*lua.BotVM, rooms []dashboardRoom) core.Widget {
	rail := s.financeRail(th, bot, bots, rooms)
	if bot == nil {
		return widgets.Page(th, rail, basic.Expanded{Child: widgets.Empty(th, "No bots.")})
	}
	window := manufacturingWindows[min(s.manufacturingWindow, len(manufacturingWindows)-1)]
	sums := summarizeProducers(s.Widget().runner.ManufacturingHistory(bot.UserID), window)
	var picked *producerSummary
	for i := range sums {
		if sums[i].Key == s.manufacturingPick {
			picked = &sums[i]
		}
	}
	if picked == nil && len(sums) > 0 {
		picked = &sums[0]
	}
	content := []core.Widget{manufacturingTiles(th, totalManufacturing(sums)), s.producerTable(th, sums, picked)}
	if picked != nil {
		content = append(content, producerDetail(th, *picked))
	}
	list := basic.Scroll{Controller: &s.manufacturingScroll, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: content}}
	return widgets.Page(th, rail, basic.Expanded{Child: widgets.Panel(th, icons.Glyph("factory"), "Manufacturing · "+bot.Username,
		s.manufacturingWindowControl(th), basic.Expanded{Child: list})})
}

// manufacturingWindowControl picks the span the page sums over.
func (s *coloniesPaneState) manufacturingWindowControl(th *theme.Theme) core.Widget {
	segs := make([]core.Widget, len(manufacturingWindows))
	for i, w := range manufacturingWindows {
		label := groupThousands(int(w)) + " ticks"
		if i == 0 {
			label = "Last " + label
		}
		segs[i] = widgets.TextSegment(th, label, s.manufacturingWindow == i, func() {
			s.SetState(func() { s.manufacturingWindow = i })
		}, geom.Symmetric(10, 4))
	}
	return widgets.SegmentGroup(th, segs...)
}

// manufacturingTiles are the totals over the window.
func manufacturingTiles(th *theme.Theme, t manufacturingTotals) core.Widget {
	sty := styleOf(th)
	harvested := "—"
	if len(t.harvested) > 0 {
		harvested = countsText(t.harvested, 2)
	}
	util, ink := "—", sty.Text.Primary
	if t.utilisation >= 0 {
		util, ink = sharePercent(t.utilisation), utilisationInk(sty, t.utilisation)
	}
	tile := func(label, value string, ink geom.Color) core.Widget {
		return basic.Expanded{Child: widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Column{Size: layout.MainMin, Spacing: 2, Children: []core.Widget{
			widgets.Note(th, label),
			basic.Text{Content: value, Style: th.Text.Title.WithWeight(700).WithColor(ink).WithMaxLines(1)},
		}})}
	}
	return basic.Row{Spacing: 10, Children: []core.Widget{
		tile("Commodities made", groupThousands(t.commodities), sty.Text.Primary),
		tile("Compounds reacted", groupThousands(t.compounds), sty.Text.Primary),
		tile("Deposits harvested", harvested, sty.Text.Primary),
		tile("Utilisation", util, ink),
	}}
}

// utilisationInk is green from 75%, amber from 40%, red below.
func utilisationInk(sty *viewerStyle, u float64) geom.Color {
	switch {
	case u >= .75:
		return sty.Status.Success
	case u >= .4:
		return sty.Status.Warning
	}
	return sty.Status.Danger
}

// stateInk is a state's colour in the time bar.
func stateInk(sty *viewerStyle, st engine.ProducerState) geom.Color {
	switch st {
	case engine.ProducerWorking:
		return sty.Status.Success
	case engine.ProducerNoInput, engine.ProducerUnworked:
		return sty.Status.Warning
	case engine.ProducerNoEnergy, engine.ProducerOutputFull:
		return sty.Status.Danger
	}
	return sty.Text.Watermark
}

var producerColumns = []int{4, 2, 3, 4, 5, 4, 6}

// producerTable is a row per producer; pressing one shows it in detail below.
func (s *coloniesPaneState) producerTable(th *theme.Theme, sums []producerSummary, picked *producerSummary) core.Widget {
	sty := styleOf(th)
	rows := []core.Widget{tableHeader(th, producerColumns, "Structure", "Room", "Making", "Output", "Inputs used", "Utilisation", "Idle because")}
	for _, p := range sums {
		making := core.Widget(widgets.Note(th, "—"))
		if p.Making != "" {
			making = basic.Row{Size: layout.MainMin, Children: []core.Widget{resourceChip(th, p.Making)}}
		}
		inputs := countsText(p.used, 2)
		if p.Kind == engine.ProducerDeposit {
			inputs = "—"
		}
		key := p.Key
		row := tableRow(producerColumns,
			basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
				basic.Icon{Path: producerIcon(p.Kind), Size: 16, Color: sty.Text.Secondary},
				basic.Expanded{Child: basic.Text{Content: producerName(p.ProducerStatus), Style: th.Text.Caption.WithWeight(600).WithMaxLines(1)}},
			}},
			basic.Text{Content: p.Room, Style: th.Text.Caption},
			making,
			basic.SizedBox{Height: 22, Child: control.CustomPaint{Painter: outputSpark(sty, p)}},
			basic.Text{Content: inputs, Style: th.Text.Caption.WithMaxLines(1)},
			utilisationCell(th, p.utilisation()),
			basic.Text{Content: p.idleText(), Style: th.Text.Caption.WithColor(sty.Text.Secondary).WithMaxLines(1)},
		)
		rows = append(rows, core.Keyed(key, widgets.PressableCard(th, producerName(p.ProducerStatus)+" "+p.Room, picked != nil && picked.Key == key,
			geom.Symmetric(8, 6), func() { s.SetState(func() { s.manufacturingPick = key }) }, row)))
	}
	if len(sums) == 0 {
		rows = append(rows, widgets.Empty(th, "No factories, labs or worked deposits yet; the table fills as the bot builds and runs them."))
	}
	return widgets.Column(chartTitle(th, "Producers", "pick one for its detail"),
		basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: rows})
}

func producerIcon(kind string) *paint.Path {
	switch kind {
	case engine.ProducerLabs:
		return icons.Glyph("flask")
	case engine.ProducerDeposit:
		return icons.Glyph("resources")
	}
	return icons.Glyph("factory")
}

// outputSpark is a producer's output per column, all products together, in its product's colour.
func outputSpark(sty *viewerStyle, p producerSummary) sparkline {
	values := p.bucketTotals()
	var top float32
	for _, v := range values {
		top = max(top, v)
	}
	return sparkline{values: values, top: top * 1.1, style: sty, line: sty.ResourceColor(p.Making)}
}

// utilisationCell is a bar of the share worked and the share as a percent.
func utilisationCell(th *theme.Theme, u float64) core.Widget {
	sty := styleOf(th)
	if u < 0 {
		return widgets.Note(th, "—")
	}
	bar := timeBar{parts: []timePart{{u, utilisationInk(sty, u)}}, track: sty.Gauge.Track}
	return basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Expanded{Child: basic.SizedBox{Height: 8, Child: control.CustomPaint{Painter: bar}}},
		basic.SizedBox{Width: 34, Child: basic.Text{Content: sharePercent(u), Style: th.Text.Caption}},
	}}
}

// producerDetail is the picked producer: its output per product over the window, stacked, and
// how its time went, what it made and what it used.
func producerDetail(th *theme.Theme, p producerSummary) core.Widget {
	sty := styleOf(th)
	products := p.products()
	series := make([][]float32, len(products))
	legend := []core.Widget{}
	colors := make([]geom.Color, len(products))
	for i, res := range products {
		series[i] = make([]float32, len(p.buckets))
		for b, m := range p.buckets {
			series[i][b] = float32(m[res])
		}
		colors[i] = seriesColor(sty, res, colors[:i])
		legend = append(legend, basic.Row{Size: layout.MainMin, Spacing: 6, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Container{Width: 10, Height: 10, Radius: 2, Color: colors[i]},
			basic.Text{Content: res, Style: th.Text.Caption},
		}})
	}
	chart := widgets.Empty(th, "Nothing made in this window.")
	if len(products) > 0 {
		chart = basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: []core.Widget{
			basic.Row{Spacing: 10, Cross: layout.CrossStart, Children: []core.Widget{
				basic.Expanded{Child: basic.SizedBox{Height: 140, Child: control.CustomPaint{Painter: stackedArea{series: series, colors: colors, grid: sty.Chart.Grid, fill: sty.Surface.Panel}}}},
				basic.Column{Size: layout.MainMin, Spacing: 4, Children: legend},
			}},
			basic.Row{Children: []core.Widget{
				widgets.Note(th, "t"+strconv.FormatInt(max(p.from, 0), 10)), basic.Expanded{Child: basic.SizedBox{}}, widgets.Note(th, "t"+strconv.FormatInt(p.to, 10)),
			}},
		}}
	}
	var parts []timePart
	var split []string
	for _, sh := range p.shares() {
		parts = append(parts, timePart{sh.share, stateInk(sty, sh.state)})
		split = append(split, upperFirst(sh.state.String())+" "+sharePercent(sh.share))
	}
	timeLine := "No ticks yet."
	if len(split) > 0 {
		timeLine = strings.Join(split, " · ")
	}
	madeLabel := "Made"
	if p.Kind == engine.ProducerDeposit {
		madeLabel = "Harvested"
	}
	side := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: []core.Widget{
		basic.Text{Content: timeLine, Style: th.Text.Caption.WithWeight(600)},
		basic.SizedBox{Height: 12, Child: control.CustomPaint{Painter: timeBar{parts: parts, track: sty.Gauge.Track}}},
		detailLine(th, madeLabel, countsText(p.made, 4)),
		detailLine(th, "Inputs", countsText(p.used, 4)),
	}}
	if p.Kind == engine.ProducerDeposit {
		side.Children = side.Children[:3]
	}
	return widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
		widgets.Heading(th, producerIcon(p.Kind), 16, basic.Text{Content: producerName(p.ProducerStatus) + " · " + p.Room, Style: th.Text.Title}),
		basic.Row{Spacing: 20, Cross: layout.CrossStart, Children: []core.Widget{
			basic.Expanded{Flex: 3, Child: widgets.Column(widgets.Note(th, "Output per product"), chart)},
			basic.Expanded{Flex: 2, Child: side},
		}},
	}})
}

// seriesColor is res's colour, or when an earlier series has it already (compounds share a
// grey), the first status colour none has, so stacked products stay apart.
func seriesColor(sty *viewerStyle, res string, taken []geom.Color) geom.Color {
	ink := sty.ResourceColor(res)
	if !slices.Contains(taken, ink) {
		return ink
	}
	for _, c := range []geom.Color{sty.Status.Accent, sty.Status.Info, sty.Status.Success, sty.Status.Warning, sty.Status.Raid, sty.Status.Danger} {
		if !slices.Contains(taken, c) {
			return c
		}
	}
	return ink
}

func detailLine(th *theme.Theme, label, value string) core.Widget {
	return basic.Row{Spacing: 8, Children: []core.Widget{
		basic.SizedBox{Width: 70, Child: basic.Text{Content: label + ":", Style: th.Text.Caption.WithWeight(600)}},
		basic.Expanded{Child: basic.Text{Content: value, Style: th.Text.Caption}},
	}}
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// timePart is a share of a time bar in a colour.
type timePart struct {
	share float64
	ink   geom.Color
}

// timeBar is a rounded track filled left to right with its parts.
type timeBar struct {
	parts []timePart
	track geom.Color
}

func (p timeBar) Paint(c *paint.Canvas, sz geom.Size) {
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	r := sz.H / 2
	c.DrawRRect(geom.RRectAll(geom.Rect{W: sz.W, H: sz.H}, r), paint.Paint{Color: p.track})
	x := float32(0)
	for _, part := range p.parts {
		w := sz.W * float32(geom.Clamp32(float32(part.share), 0, 1))
		if w <= 0 {
			continue
		}
		c.DrawRRect(geom.RRectAll(geom.Rect{X: x, W: min(w, sz.W-x), H: sz.H}, r), paint.Paint{Color: part.ink})
		x += w
	}
}

// stackedArea draws series stacked from the bottom, each in its colour, over a grid; the top is
// the tallest stack.
type stackedArea struct {
	series [][]float32
	colors []geom.Color
	grid   geom.Color
	fill   geom.Color
}

func (p stackedArea) Paint(c *paint.Canvas, sz geom.Size) {
	if sz.W <= 0 || sz.H <= 0 || len(p.series) == 0 {
		return
	}
	gridLines(c, sz, p.grid)
	n := len(p.series[0])
	if n < 2 {
		return
	}
	base := make([]float32, n)
	var top float32
	for i := range n {
		var sum float32
		for _, s := range p.series {
			sum += s[i]
		}
		top = max(top, sum)
	}
	if top <= 0 {
		return
	}
	x := func(i int) float32 { return sz.W * float32(i) / float32(n-1) }
	y := func(v float32) float32 { return sz.H - sz.H*v/(top*1.05) }
	for k, s := range p.series {
		var area paint.Path
		area.MoveTo(x(0), y(base[0]+s[0]))
		for i := 1; i < n; i++ {
			area.LineTo(x(i), y(base[i]+s[i]))
		}
		for i := n - 1; i >= 0; i-- {
			area.LineTo(x(i), y(base[i]))
		}
		area.Close()
		c.DrawPath(&area, paint.Paint{Color: theme.Over(p.fill, p.colors[k], .75)})
		for i := range n {
			base[i] += s[i]
		}
	}
}
