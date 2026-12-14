package ui

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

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
	tile := func(label, value string, ink geom.Color, now, prev int) core.Widget {
		line := []core.Widget{basic.Flexible{Child: basic.Text{Content: value, Style: th.Text.Title.WithWeight(700).WithColor(ink).WithMaxLines(1)}}}
		if change, ok := windowChange(now, prev, t.hasPrev); ok {
			changeInk := sty.Status.Success
			if now < prev {
				changeInk = sty.Status.Danger
			}
			line = append(line, overlay.Tooltip{Message: "against the window before", Child: basic.Text{Content: "(" + change + ")", Style: th.Text.Caption.WithWeight(600).WithColor(changeInk)}})
		}
		return basic.Expanded{Child: widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Column{Size: layout.MainMin, Spacing: 2, Children: []core.Widget{
			widgets.Note(th, label),
			basic.Row{Spacing: 6, Cross: layout.CrossCenter, Children: line},
		}})}
	}
	return basic.Row{Spacing: 10, Children: []core.Widget{
		tile("Commodities made", groupThousands(t.commodities), sty.Text.Primary, t.commodities, t.prevCommodities),
		tile("Compounds reacted", groupThousands(t.compounds), sty.Text.Primary, t.compounds, t.prevCompounds),
		tile("Deposits harvested", harvested, sty.Text.Primary, total(t.harvested), t.prevHarvested),
		tile("Utilisation", util, ink, 0, 0),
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

// producerTable is a table of the producers, a row each; pressing one shows it in detail below.
func (s *coloniesPaneState) producerTable(th *theme.Theme, sums []producerSummary, picked *producerSummary) core.Widget {
	sty := styleOf(th)
	names := []string{"Structure", "Room", "Making", "Output", "Inputs used", "Utilisation", "Idle because"}
	header := make([]core.Widget, len(names))
	for i, n := range names {
		header[i] = basic.Text{Content: n, Style: th.Text.Caption.WithWeight(600).WithColor(sty.Text.Secondary)}
	}
	rows := []core.Widget{basic.Padding{Insets: geom.Symmetric(10, 8), Child: tableRow(producerColumns, header...)}}
	for _, p := range sums {
		rows = append(rows, widgets.Divider(th), core.Keyed(p.Key, s.producerRow(th, p, picked != nil && picked.Key == p.Key)))
	}
	if len(sums) == 0 {
		rows = append(rows, widgets.Divider(th), basic.Padding{
			Insets: geom.All(10),
			Child:  widgets.Empty(th, "No factories, labs or worked deposits yet; the table fills as the bot builds and runs them."),
		})
	}
	table := basic.Container{
		Color: sty.Surface.Card, Radius: sty.Metrics.CardRadius, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Padding: geom.All(1),
		Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows},
	}
	return widgets.Column(chartTitle(th, "Producers", "pick one for its detail"), table)
}

// producerRow is one producer in the table, outlined when picked.
func (s *coloniesPaneState) producerRow(th *theme.Theme, p producerSummary, picked bool) core.Widget {
	sty := styleOf(th)
	making := p.Making
	if making == "" {
		making = "—"
	}
	inputs := countsText(p.used, 2)
	if p.Kind == engine.ProducerDeposit {
		inputs = crewText(p.Crew)
	}
	row := tableRow(producerColumns,
		basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Icon{Path: producerIcon(p.Kind), Size: 16, Color: sty.Text.Secondary},
			basic.Expanded{Child: basic.Text{Content: producerName(p.ProducerStatus), Style: th.Text.Caption.WithWeight(600).WithMaxLines(1)}},
		}},
		basic.Text{Content: p.Room, Style: th.Text.Caption},
		basic.Text{Content: making, Style: th.Text.Caption.WithMaxLines(1)},
		basic.SizedBox{Height: 22, Child: control.CustomPaint{Painter: outputSpark(sty, p)}},
		basic.Text{Content: inputs, Style: th.Text.Caption.WithMaxLines(1)},
		utilisationCell(th, p.utilisation()),
		basic.Text{Content: p.idleText(), Style: th.Text.Caption.WithColor(sty.Text.Secondary).WithMaxLines(1)},
	)
	key := p.Key
	fill, border := geom.Color{}, geom.Color{}
	if picked {
		fill, border = sty.Surface.Selected, sty.Surface.Focus
	}
	state := semantics.State(0)
	if picked {
		state = semantics.Selected
	}
	return interact.Pressable{
		Label: producerName(p.ProducerStatus) + " " + p.Room, State: state,
		OnPress: func() { s.SetState(func() { s.manufacturingPick = key }) },
		Build: func(ps interact.PressState) core.Widget {
			return interact.FocusRing{Visible: ps.FocusVisible, Radius: sty.Metrics.RowRadius, Child: widgets.Eased{
				Color: widgets.PressFill(fill, sty.Text.Primary, ps), Radius: sty.Metrics.RowRadius, Padding: geom.Symmetric(9, 6),
				Border: paint.Stroke{Width: 1, Color: border}, Child: row,
			}.Widget()}
		},
	}
}

func producerIcon(kind string) *paint.Path {
	switch kind {
	case engine.ProducerLabs:
		return icons.Glyph("flask")
	case engine.ProducerDeposit:
		if p, ok := icons.Entity("deposit"); ok {
			return p
		}
	}
	return icons.Glyph("factory")
}

// outputSpark is a producer's output per column, all products together, in its product's colour
// as the viewer shows it (a compound's as the labs' drums do).
func outputSpark(sty *viewerStyle, p producerSummary) sparkline {
	values := p.bucketTotals()
	var top float32
	for _, v := range values {
		top = max(top, v)
	}
	return sparkline{values: values, top: top * 1.1, style: sty, line: resourceInkOf(sty, p.Making)}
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
// beside it, how its time went, what it made and what it used.
func producerDetail(th *theme.Theme, p producerSummary) core.Widget {
	sty := styleOf(th)
	madeLabel := "Made"
	if p.Kind == engine.ProducerDeposit {
		madeLabel = "Harvested"
	}
	side := []core.Widget{
		stateLine(th, p.shares()),
		basic.SizedBox{Height: 22, Child: stateBar(th, p.shares())},
		basic.SizedBox{Height: 4},
		detailLine(th, madeLabel, countsText(p.made, 4)),
	}
	if p.Kind == engine.ProducerDeposit {
		side = append(side, detailLine(th, "Crew", crewText(p.Crew)))
	} else {
		side = append(side, detailLine(th, "Inputs", countsText(p.used, 4)))
	}
	return widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
		widgets.Heading(th, producerIcon(p.Kind), 16, basic.Text{Content: producerName(p.ProducerStatus) + " · " + p.Room, Style: th.Text.Title}),
		basic.Row{Spacing: 20, Cross: layout.CrossStart, Children: []core.Widget{
			basic.Expanded{Flex: 3, Child: outputChart(th, p)},
			widgets.VDivider(th, outputChartHeight+40),
			basic.Expanded{Flex: 2, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: side}},
		}},
	}})
}

// outputChartHeight is the plot's height in the detail's output chart.
const outputChartHeight = 150

// outputChart is a producer's output per product over the window, stacked, against an axis of
// units per column, with the products' legend and the window's first and last tick.
func outputChart(th *theme.Theme, p producerSummary) core.Widget {
	sty := styleOf(th)
	title := widgets.Note(th, "Output per product ("+groupThousands(int(p.to-max(p.from, 0)))+" ticks)")
	products := p.products()
	if len(products) == 0 {
		return widgets.Column(title, widgets.Empty(th, "Nothing made in this window."))
	}
	series := make([][]float32, len(products))
	colors := make([]geom.Color, len(products))
	legend := []core.Widget{}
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
	top := axisTop(slices.Max(p.bucketTotals()))
	labels := []core.Widget{}
	for k := 4; k >= 0; k-- {
		if k < 4 {
			labels = append(labels, basic.Expanded{Child: basic.SizedBox{}})
		}
		labels = append(labels, widgets.Note(th, groupThousands(top*k/4)))
	}
	const axisWidth = 40
	plot := basic.SizedBox{Height: outputChartHeight, Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{
		basic.SizedBox{Width: axisWidth, Child: basic.Column{Cross: layout.CrossEnd, Children: labels}},
		basic.Expanded{Child: control.CustomPaint{Painter: stackedArea{series: series, colors: colors, top: float32(top), grid: sty.Chart.Grid, fill: sty.Surface.Card}}},
	}}}
	ticks := basic.Row{Children: []core.Widget{
		basic.SizedBox{Width: axisWidth + 6},
		widgets.Note(th, "t"+strconv.FormatInt(max(p.from, 0), 10)),
		basic.Expanded{Child: basic.SizedBox{}},
		widgets.Note(th, "t"+strconv.FormatInt(p.to, 10)),
	}}
	return widgets.Column(title, basic.Row{Spacing: 12, Cross: layout.CrossStart, Children: []core.Widget{
		basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: []core.Widget{plot, ticks}}},
		basic.Column{Size: layout.MainMin, Spacing: 4, Children: legend},
	}})
}

// axisTop is the top of an axis a tenth above v, in four equal steps: 4, 8, 12, 16, 20, 40,
// 60, 80, 120, …
func axisTop(v float32) int {
	for step := 1; ; step *= 10 {
		for _, m := range []int{4, 6, 8, 12, 16} {
			if top := m * step; top%4 == 0 && float32(top) >= v*1.1 {
				return top
			}
		}
	}
}

// stateLine is each state's share in its colour: "Working 57% · No input 43%".
func stateLine(th *theme.Theme, shares []stateShare) core.Widget {
	sty := styleOf(th)
	if len(shares) == 0 {
		return widgets.Note(th, "No ticks yet.")
	}
	var spans []text.Span
	for i, sh := range shares {
		if i > 0 {
			spans = append(spans, text.Span{Text: " · ", Style: text.Style{Color: sty.Text.Secondary}})
		}
		spans = append(spans, text.Span{Text: upperFirst(sh.state.String()) + " " + sharePercent(sh.share), Style: text.Style{Color: stateInk(sty, sh.state)}})
	}
	return basic.RichText{Spans: spans, Style: th.Text.Body.WithWeight(600)}
}

// stateBar is the states' shares side by side in their colours, each wide enough labelled with
// its percent.
func stateBar(th *theme.Theme, shares []stateShare) core.Widget {
	sty := styleOf(th)
	if len(shares) == 0 {
		return basic.Container{Radius: 4, Color: sty.Gauge.Track}
	}
	parts := make([]core.Widget, 0, len(shares))
	for _, sh := range shares {
		flex := max(int(math.Round(sh.share*1000)), 1)
		var label core.Widget = basic.SizedBox{}
		if sh.share >= .1 {
			label = basic.Center{Child: basic.Text{Content: sharePercent(sh.share), Style: th.Text.Caption.WithWeight(700).WithColor(sty.Surface.Background).WithMaxLines(1)}}
		}
		parts = append(parts, basic.Expanded{Flex: flex, Child: basic.Container{Color: stateInk(sty, sh.state), Child: label}})
	}
	return basic.ClipRRect{Radius: 4, Child: basic.Row{Cross: layout.CrossStretch, Children: parts}}
}

// seriesColor is res's colour as the viewer shows it, or when an earlier series has it already,
// the first status colour none has, so stacked products stay apart.
func seriesColor(sty *viewerStyle, res string, taken []geom.Color) geom.Color {
	ink := resourceInkOf(sty, res)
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

// stackedArea draws series stacked from the bottom, each in its colour, over a grid at the
// axis' quarters.
type stackedArea struct {
	series [][]float32
	colors []geom.Color
	top    float32 // the axis' top, a stack's height at the plot's top
	grid   geom.Color
	fill   geom.Color
}

func (p stackedArea) Paint(c *paint.Canvas, sz geom.Size) {
	if sz.W <= 0 || sz.H <= 0 || len(p.series) == 0 {
		return
	}
	for i := range 5 {
		c.DrawRect(geom.Rect{Y: (sz.H - 1) * float32(i) / 4, W: sz.W, H: 1}, paint.Paint{Color: p.grid})
	}
	n := len(p.series[0])
	if n < 2 || p.top <= 0 {
		return
	}
	base := make([]float32, n)
	x := func(i int) float32 { return sz.W * float32(i) / float32(n-1) }
	y := func(v float32) float32 { return sz.H - sz.H*min(v, p.top)/p.top }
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
		c.DrawPath(&area, paint.Paint{Color: theme.Over(p.fill, p.colors[k], .85)})
		for i := range n {
			base[i] += s[i]
		}
	}
}
