package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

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

// marketDealsShown is how many of the market's latest deals the Market page lists.
const marketDealsShown = 60

// marketResources is the order the Market page lists resources in: energy, the base minerals,
// then any other resource the market has sold, by name.
func marketResources(w *engine.World) []string {
	out := append([]string{engine.ResourceEnergy}, engine.BaseMinerals...)
	var more []string
	for _, h := range w.MarketHistory("") {
		if !slices.Contains(out, h.ResourceType) && !slices.Contains(more, h.ResourceType) {
			more = append(more, h.ResourceType)
		}
	}
	slices.Sort(more)
	return append(out, more...)
}

// userNames maps the world's user IDs to their names.
func userNames(w *engine.World) map[string]string {
	w.RLock()
	defer w.RUnlock()
	names := make(map[string]string, len(w.Users))
	for id, name := range w.Users {
		names[id] = name
	}
	return names
}

// traderName is a user's name on the Market page, NPC for the market maker.
func traderName(names map[string]string, id string) string {
	if id == "" {
		return "NPC"
	}
	if n := names[id]; n != "" {
		return n
	}
	return id
}

// formatPrice is a price in credits: three decimals under 10, two above.
func formatPrice(credits float64) string {
	if credits < 10 {
		return strconv.FormatFloat(credits, 'f', 3, 64)
	}
	return strconv.FormatFloat(credits, 'f', 2, 64)
}

// marketModel is what the Market page keeps while another page shows: the resource it
// shows and where its lists are scrolled.
type marketModel struct {
	resource  string
	resources basic.ScrollController
	deals     basic.ScrollController
}

// marketPane is the Market page (UC-10.4): the market as a whole. Resources with their price
// down the left; the selected resource's order book and a candle per market day in the
// middle; every recent deal on the right. A player's own finances are on the Colonies page.
type marketPane struct {
	core.StatefulBase
	model  *marketModel
	runner *lua.LocalRunner
}

func (marketPane) CreateState() core.State { return &marketPaneState{} }

type marketPaneState struct {
	core.StateOf[marketPane]
	*marketModel
}

func (s *marketPaneState) InitState()                  { s.marketModel = s.Widget().model }
func (s *marketPaneState) DidUpdateWidget(core.Widget) { s.marketModel = s.Widget().model }

func (s *marketPaneState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	w := s.Widget().runner.World()
	resources := marketResources(w)
	if !slices.Contains(resources, s.resource) {
		s.resource = engine.ResourceOxygen
	}
	names := userNames(w)
	res := s.resource
	center := widgets.Column(
		s.orderBook(th, w.MarketOrders(res), names),
		basic.Expanded{Child: s.priceHistory(th, w.MarketCandles(res), w.GameTime/engine.MarketDayTicks)},
	)
	return widgets.Page(th,
		basic.Expanded{Flex: 19, Child: s.resourceList(th, w, resources)},
		basic.Expanded{Flex: 48, Child: center},
		basic.Expanded{Flex: 33, Child: s.dealList(th, w.MarketDeals(marketDealsShown), names)},
	)
}

// resourceChip is a resource's name on a tag in its colour.
func resourceChip(th *theme.Theme, res string) core.Widget {
	ink := styleOf(th).ResourceColor(res)
	return widgets.Tag(th, res, ink, ink)
}

// priceChange is the change from one day's average to the next as a signed percent, in
// the rise or fall colour.
func priceChange(th *theme.Theme, prev, last float64) basic.Text {
	sty := styleOf(th)
	if prev <= 0 {
		return widgets.Note(th, "")
	}
	d := 100 * (last - prev) / prev
	ink := sty.Market.Rise
	if d < 0 {
		ink = sty.Market.Fall
	}
	return basic.Text{Content: fmt.Sprintf("%+.1f%%", d), Style: th.Text.Caption.WithColor(ink)}
}

func (s *marketPaneState) resourceList(th *theme.Theme, w *engine.World, resources []string) core.Widget {
	sty := styleOf(th)
	today := w.GameTime / engine.MarketDayTicks
	rows := make([]core.Widget, 0, len(resources))
	for _, res := range resources {
		candles := w.MarketCandles(res)
		price, change, volume := widgets.Note(th, "no sales"), widgets.Note(th, ""), "—"
		avgs := make([]float32, len(candles))
		for i, c := range candles {
			avgs[i] = float32(c.Avg)
		}
		if n := len(candles); n > 0 {
			last := candles[n-1]
			price = basic.Text{Content: formatPrice(last.Avg) + " cr", Style: th.Text.Body.WithWeight(600)}
			if n > 1 {
				change = priceChange(th, candles[n-2].Avg, last.Avg)
			}
			if last.Day == today {
				volume = groupDigits(float64(last.Volume))
			}
		}
		figures := basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: []core.Widget{
			basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{resourceChip(th, res), change}},
			price,
			widgets.Note(th, "Vol today "+volume),
		}}
		trend := basic.SizedBox{Width: 72, Height: 30, Child: control.CustomPaint{Painter: trendLine{values: avgs, line: sty.ResourceColor(res)}}}
		body := basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.Expanded{Child: figures}, trend}}
		pick := func() { s.SetState(func() { s.resource = res }) }
		rows = append(rows, core.Keyed(res, widgets.PressableCard(th, "Market "+res, res == s.resource, geom.All(8), pick, body)))
	}
	list := basic.Scroll{Controller: &s.resources, Child: widgets.Column(rows...)}
	return widgets.Panel(th, icons.Glyph("market"), "Resources", nil, basic.Expanded{Child: list})
}

// tableRow lays cells out side by side, each Expanded by its flex.
func tableRow(flex []int, cells ...core.Widget) core.Widget {
	children := make([]core.Widget, len(cells))
	for i, c := range cells {
		children[i] = basic.Expanded{Flex: flex[i], Child: c}
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: children}
}

// tableHeader is a table's column names in muted text over a rule.
func tableHeader(th *theme.Theme, flex []int, names ...string) core.Widget {
	cells := make([]core.Widget, len(names))
	for i, n := range names {
		cells[i] = widgets.Note(th, n)
	}
	return widgets.Column(tableRow(flex, cells...), widgets.Divider(th))
}

var orderColumns = []int{5, 6, 5, 6}

// orderTable lists one side of the order book, best price first.
func orderTable(th *theme.Theme, title string, ink geom.Color, orders []engine.Order, names map[string]string) core.Widget {
	sty := styleOf(th)
	total := 0
	for _, o := range orders {
		total += o.RemainingAmount
	}
	rows := []core.Widget{
		basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
			basic.Text{Content: title, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
			widgets.Note(th, fmt.Sprintf("%s · %s", plural(len(orders), "order"), groupDigits(float64(total)))),
		}},
		tableHeader(th, orderColumns, "Price", "Amount", "Room", "Owner"),
	}
	for _, o := range orders {
		owner := core.Widget(basic.Text{Content: traderName(names, o.User), Style: th.Text.Caption})
		if o.User == "" {
			owner = widgets.Tag(th, "NPC", sty.Text.Secondary, sty.Control.IdleBorder)
		}
		rows = append(rows, core.Keyed(o.ID, tableRow(orderColumns,
			basic.Text{Content: formatPrice(float64(o.Price)/1000) + " cr", Style: th.Text.Caption.WithWeight(600).WithColor(ink)},
			basic.Text{Content: groupDigits(float64(o.RemainingAmount)), Style: th.Text.Caption},
			basic.Text{Content: o.RoomName, Style: th.Text.Caption},
			basic.Row{Size: layout.MainMin, Children: []core.Widget{owner}},
		)))
	}
	if len(orders) == 0 {
		rows = append(rows, widgets.Empty(th, "No orders."))
	}
	return widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 5, Children: rows})
}

func (s *marketPaneState) orderBook(th *theme.Theme, orders []engine.Order, names map[string]string) core.Widget {
	sty := styleOf(th)
	var buy, sell []engine.Order
	for _, o := range orders {
		if o.Type == engine.OrderBuy {
			buy = append(buy, o)
		} else {
			sell = append(sell, o)
		}
	}
	slices.SortStableFunc(buy, func(a, b engine.Order) int { return cmp.Compare(b.Price, a.Price) })
	slices.SortStableFunc(sell, func(a, b engine.Order) int { return cmp.Compare(a.Price, b.Price) })
	tables := basic.Row{Cross: layout.CrossStart, Spacing: 8, Children: []core.Widget{
		basic.Expanded{Child: orderTable(th, "BUY", sty.Market.Buy, buy, names)},
		basic.Expanded{Child: orderTable(th, "SELL", sty.Market.Sell, sell, names)},
	}}
	return widgets.Panel(th, icons.Glyph("logs"), "Order Book · "+s.resource, nil, tables)
}

// legendItem is a mark in ink before a label.
func legendItem(th *theme.Theme, mark string, ink geom.Color, label string) core.Widget {
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
		basic.Text{Content: mark, Style: th.Text.Caption.WithColor(ink)}, widgets.Note(th, label),
	}}
}

func (s *marketPaneState) priceHistory(th *theme.Theme, candles []engine.MarketCandle, today int64) core.Widget {
	sty := styleOf(th)
	legend := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 10, Children: []core.Widget{
		legendItem(th, "■", sty.Market.Rise, "open/close"),
		legendItem(th, "│", sty.Text.Secondary, "low–high"),
		legendItem(th, "●", sty.Market.Average, "average"),
		legendItem(th, "■", sty.Market.Volume, "volume"),
	}}
	title := "Price History · " + s.resource
	if len(candles) == 0 {
		return widgets.Panel(th, icons.Glyph("profiler"), title, legend, widgets.Empty(th, "No player has sold "+s.resource+" in the last "+strconv.Itoa(engine.MarketHistoryDays)+" market days."))
	}
	first := max(0, today-engine.MarketHistoryDays+1)
	chart := candleChart{candles: candles, first: first, days: int(today - first + 1), style: sty}
	lo, hi := chart.priceRange()
	maxVol := 0
	for _, c := range candles {
		maxVol = max(maxVol, c.Volume)
	}
	axis := func(top, bottom string, mid ...string) core.Widget {
		labels := []core.Widget{widgets.Note(th, top)}
		for _, m := range mid {
			labels = append(labels, basic.Expanded{Child: basic.SizedBox{}}, widgets.Note(th, m))
		}
		labels = append(labels, basic.Expanded{Child: basic.SizedBox{}}, widgets.Note(th, bottom))
		return basic.SizedBox{Width: 52, Child: basic.Column{Cross: layout.CrossEnd, Children: labels}}
	}
	days := []core.Widget{basic.SizedBox{Width: 52}}
	for d := chart.first; d < chart.first+int64(chart.days); d++ {
		days = append(days, basic.Expanded{Child: basic.Center{Child: widgets.Note(th, "D"+strconv.FormatInt(d+1, 10))}})
	}
	row := func(flex int, a core.Widget, painter layout.Painter) core.Widget {
		return basic.Expanded{Flex: flex, Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{a, basic.Expanded{Child: control.CustomPaint{Painter: painter}}}}}
	}
	body := basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{
		row(78, axis(formatPrice(hi), formatPrice(lo), formatPrice((lo+hi)/2)), chart),
		row(22, axis(groupDigits(float64(maxVol)), "0"), volumeBars{chart: chart, max: maxVol}),
		basic.Row{Spacing: 6, Children: days},
	}}
	return widgets.Panel(th, icons.Glyph("profiler"), title, legend, basic.Expanded{Child: body})
}

var dealColumns = []int{4, 3, 4, 4, 12, 10}

func (s *marketPaneState) dealList(th *theme.Theme, deals []engine.Transaction, names map[string]string) core.Widget {
	rows := []core.Widget{tableHeader(th, dealColumns, "Tick", "Res", "Qty", "Price", "Seller → Buyer", "Rooms")}
	for _, d := range deals {
		rows = append(rows, core.Keyed(d.ID, tableRow(dealColumns,
			widgets.Note(th, "t"+strconv.FormatInt(d.Time, 10)),
			basic.Row{Size: layout.MainMin, Children: []core.Widget{resourceChip(th, d.ResourceType)}},
			basic.Text{Content: groupDigits(float64(d.Amount)), Style: th.Text.Caption},
			basic.Text{Content: formatPrice(float64(d.Order.Price) / 1000), Style: th.Text.Caption},
			basic.Text{Content: traderName(names, d.Sender) + " → " + traderName(names, d.Recipient), Style: th.Text.Caption},
			widgets.Note(th, d.From+" → "+d.To),
		)))
	}
	if len(deals) == 0 {
		rows = append(rows, widgets.Empty(th, "No deals yet."))
	}
	list := basic.Scroll{Controller: &s.deals, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 6, Children: rows}}
	return widgets.Panel(th, icons.Glyph("pulse"), "Market Deals", widgets.Note(th, "all resources · last "+strconv.Itoa(marketDealsShown)), basic.Expanded{Child: list})
}

// candleChart draws one candle per market day from first, days days wide: a wick from low
// to high, a body from open to close in the rise or fall colour, and a dot at the average.
type candleChart struct {
	candles []engine.MarketCandle
	first   int64
	days    int
	style   *viewerStyle
}

// priceRange is the lowest and highest price the chart shows, with a margin.
func (p candleChart) priceRange() (lo, hi float64) {
	lo, hi = p.candles[0].Low, p.candles[0].High
	for _, c := range p.candles {
		lo, hi = min(lo, c.Low), max(hi, c.High)
	}
	pad := max((hi-lo)*0.08, hi*0.01, 0.001)
	return lo - pad, hi + pad
}

func (p candleChart) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.style
	if sz.W <= 0 || sz.H <= 0 || p.days <= 0 {
		return
	}
	for i := range 5 {
		y := (sz.H - 1) * float32(i) / 4
		c.DrawRect(geom.Rect{Y: y, W: sz.W, H: 1}, paint.Paint{Color: sty.Chart.Grid})
	}
	lo, hi := p.priceRange()
	y := func(v float64) float32 { return sz.H * float32((hi-v)/(hi-lo)) }
	body := p.bodyWidth(sz.W)
	for _, cd := range p.candles {
		x, ok := p.center(cd.Day, sz.W)
		if !ok {
			continue
		}
		ink := sty.Market.Rise
		if cd.Close < cd.Open {
			ink = sty.Market.Fall
		}
		c.DrawRect(geom.Rect{X: x - 0.75, Y: y(cd.High), W: 1.5, H: max(1, y(cd.Low)-y(cd.High))}, paint.Paint{Color: ink})
		top, bottom := y(max(cd.Open, cd.Close)), y(min(cd.Open, cd.Close))
		c.DrawRect(geom.Rect{X: x - body/2, Y: top, W: body, H: max(2, bottom-top)}, paint.Paint{Color: ink})
		c.DrawRRect(geom.RRectAll(geom.Rect{X: x - 2.5, Y: y(cd.Avg) - 2.5, W: 5, H: 5}, 2.5), paint.Paint{Color: sty.Market.Average})
	}
}

// center is the x of day's candle in a chart w wide; ok is false for a day the chart does
// not show.
func (p candleChart) center(day int64, w float32) (float32, bool) {
	i := day - p.first
	if i < 0 || i >= int64(p.days) {
		return 0, false
	}
	slot := w / float32(p.days)
	return slot*float32(i) + slot/2, true
}

func (p candleChart) bodyWidth(w float32) float32 { return max(3, min(w/float32(p.days)*0.5, 18)) }

// volumeBars draws each day's volume under its candle, scaled to max.
type volumeBars struct {
	chart candleChart
	max   int
}

func (p volumeBars) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.chart.style
	if sz.W <= 0 || sz.H <= 0 || p.max <= 0 {
		return
	}
	c.DrawRect(geom.Rect{Y: sz.H - 1, W: sz.W, H: 1}, paint.Paint{Color: sty.Chart.Grid})
	body := p.chart.bodyWidth(sz.W)
	for _, cd := range p.chart.candles {
		if x, ok := p.chart.center(cd.Day, sz.W); ok {
			h := sz.H * float32(cd.Volume) / float32(p.max)
			c.DrawRect(geom.Rect{X: x - body/2, Y: sz.H - h, W: body, H: h}, paint.Paint{Color: sty.Market.Volume})
		}
	}
}

// trendLine draws values as a line scaled to their own range, oldest at the left, over grid
// lines when grid is set.
type trendLine struct {
	values []float32
	line   geom.Color
	grid   geom.Color
}

func (p trendLine) Paint(c *paint.Canvas, sz geom.Size) {
	n := len(p.values)
	if n < 2 || sz.W <= 0 || sz.H <= 0 {
		return
	}
	if p.grid != (geom.Color{}) {
		gridLines(c, sz, p.grid)
	}
	lo, hi := slices.Min(p.values), slices.Max(p.values)
	span := hi - lo
	if span <= 0 {
		span = 1
	}
	var line paint.Path
	for i, v := range p.values {
		x, y := sz.W*float32(i)/float32(n-1), sz.H-2-(sz.H-4)*(v-lo)/span
		if i == 0 {
			line.MoveTo(x, y)
		} else {
			line.LineTo(x, y)
		}
	}
	c.DrawPath(&line, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: p.line}})
}
