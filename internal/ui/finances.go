package ui

import (
	"fmt"
	"math"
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
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// financeDealsShown is how many of a player's deals the Finances page lists.
const financeDealsShown = 30

// playerDeal is one market deal from one player's side.
type playerDeal struct {
	engine.Transaction
	sold   bool // the player sent the resource
	energy int  // the energy the player paid for it: the one who calls deal pays
}

// playerDeals picks user's deals out of deals, newest first as given.
func playerDeals(deals []engine.Transaction, user string) []playerDeal {
	var out []playerDeal
	for _, d := range deals {
		if d.Sender != user && d.Recipient != user {
			continue
		}
		pd := playerDeal{Transaction: d, sold: d.Sender == user}
		// A buy order's owner receives, so the dealer is the seller; a sell order's, the buyer.
		dealer := d.Recipient
		if d.Order.Type == engine.OrderBuy {
			dealer = d.Sender
		}
		if dealer == user {
			dist, _ := engine.RoomLinearDistance(d.From, d.To)
			pd.energy = engine.TerminalEnergyCost(d.Amount, dist)
		}
		out = append(out, pd)
	}
	return out
}

// tradeSums is what a player sold and bought of one resource, and for how many credits.
type tradeSums struct {
	sold, bought               int
	soldCredits, boughtCredits int64 // millicredits
}

// avgPrice is the credits per unit over both directions.
func (t tradeSums) avgPrice() float64 {
	n := t.sold + t.bought
	if n == 0 {
		return 0
	}
	return float64(t.soldCredits+t.boughtCredits) / float64(n) / 1000
}

// sumTrades adds a player's deals up by resource, and the energy they paid.
func sumTrades(deals []playerDeal) (map[string]tradeSums, int) {
	sums := map[string]tradeSums{}
	energy := 0
	for _, d := range deals {
		s := sums[d.ResourceType]
		credits := d.Order.Price * int64(d.Amount)
		if d.sold {
			s.sold += d.Amount
			s.soldCredits += credits
		} else {
			s.bought += d.Amount
			s.boughtCredits += credits
		}
		sums[d.ResourceType] = s
		energy += d.energy
	}
	return sums, energy
}

// resourceOrder lists energy, then the base minerals, then the rest of names by name.
func resourceOrder(names []string) []string {
	out := []string{}
	for _, r := range append([]string{engine.ResourceEnergy}, engine.BaseMinerals...) {
		if slices.Contains(names, r) {
			out = append(out, r)
		}
	}
	var rest []string
	for _, r := range names {
		if !slices.Contains(out, r) {
			rest = append(rest, r)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

// financeUser is the player the Finances page shows: the one picked, else the first bot.
func (s *coloniesPaneState) financeUser(bots []*lua.BotVM) *lua.BotVM {
	for _, b := range bots {
		if b.UserID == s.financePlayer {
			return b
		}
	}
	if len(bots) == 0 {
		return nil
	}
	s.financePlayer = bots[0].UserID
	return bots[0]
}

// financeRail is the Finances page's left column: a card per bot in runner order, with its
// colour, credits, their rate and its rooms; picking one shows its finances.
func (s *coloniesPaneState) financeRail(th *theme.Theme, picked *lua.BotVM, bots []*lua.BotVM, rooms []dashboardRoom) core.Widget {
	sty := styleOf(th)
	runner := s.Widget().runner
	caption := widgets.NoteStyle(th)
	cards := make([]core.Widget, 0, len(bots))
	for _, b := range bots {
		owned := 0
		for _, r := range rooms {
			if r.owner == b.Username {
				owned++
			}
		}
		rate, ticks := runner.CreditRate(b.UserID)
		rateText := basic.Text{Content: "No rate yet", Style: caption}
		if ticks > 0 {
			ink := sty.Status.Success
			if rate < 0 {
				ink = sty.Status.Danger
			}
			rateText = basic.Text{Content: fmt.Sprintf("%+.2f per tick", rate/100000), Style: caption.WithColor(ink)}
		}
		body := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: []core.Widget{
			basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
				basic.Text{Content: "●", Style: th.Text.Caption.WithColor(iso.UserColor(b.UserID))},
				basic.Expanded{Child: basic.Text{Content: b.Username, Style: th.Text.Caption.WithWeight(600).WithMaxLines(1)}},
				basic.Text{Content: plural(owned, "room"), Style: caption},
			}},
			basic.Text{Content: formatCredits(runner.World().Credits(b.UserID)) + " cr", Style: th.Text.Body.WithWeight(600)},
			rateText,
		}}
		id := b.UserID
		cards = append(cards, core.Keyed(b.Username, widgets.PressableCard(th, b.Username, b == picked, geom.All(8),
			func() { s.SetState(func() { s.financePlayer = id }) }, body)))
	}
	if len(cards) == 0 {
		cards = append(cards, widgets.Empty(th, "No bots are loaded."))
	}
	return basic.SizedBox{Width: 240, Child: widgets.Panel(th, icons.Glyph("bots"), "Players", nil, cards...)}
}

// financesOverview is the Finances page (UC-10.10): the room directory, the player's credits
// and trades, and its stock with how it changed.
func (s *coloniesPaneState) financesOverview(th *theme.Theme, bot *lua.BotVM, bots []*lua.BotVM, rooms []dashboardRoom) core.Widget {
	rail := s.financeRail(th, bot, bots, rooms)
	if bot == nil {
		return widgets.Page(th, rail, basic.Expanded{Child: widgets.Empty(th, "No bots.")})
	}
	runner := s.Widget().runner
	history := runner.FinanceHistory(bot.UserID)
	return widgets.Page(th, rail,
		basic.Expanded{Flex: 55, Child: s.financesPanel(th, runner, bot, history)},
		basic.Expanded{Flex: 45, Child: inventoryPanel(th, bot.Username, history, &s.inventoryScroll)},
	)
}

func (s *coloniesPaneState) financesPanel(th *theme.Theme, runner *lua.LocalRunner, bot *lua.BotVM, history []lua.FinanceSample) core.Widget {
	sty := styleOf(th)
	w := runner.World()
	credits := w.Credits(bot.UserID)
	rate, ticks := runner.CreditRate(bot.UserID)
	rateText := widgets.Note(th, "No rate yet")
	if ticks > 0 {
		ink := sty.Status.Success
		if rate < 0 {
			ink = sty.Status.Danger
		}
		rateText = basic.Text{Content: fmt.Sprintf("%+.2f per tick over %d ticks", rate/100000, ticks), Style: th.Text.Body.WithColor(ink)}
	}
	head := widgets.Column(
		basic.Text{Content: formatCredits(credits) + " cr", Style: th.Text.Title.WithWeight(700)},
		rateText,
		creditChart(th, history),
	)
	deals := playerDeals(w.MarketDeals(engine.TransactionHistoryMax), bot.UserID)
	sums, energy := sumTrades(deals)
	content := []core.Widget{
		head,
		tradeTable(th, w, sums),
		widgets.Note(th, fmt.Sprintf("Energy spent on deals: %s · from the last %s", groupDigits(float64(energy)), plural(engine.TransactionHistoryMax, "transaction"))),
		chartTitle(th, "Recent deals", "newest first"),
		dealRows(th, w, deals),
	}
	list := basic.Scroll{Controller: &s.financeScroll, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: content}}
	return widgets.Panel(th, icons.Glyph("wallet"), "Finances · "+bot.Username, nil, basic.Expanded{Child: list})
}

// creditChart is the player's credits over the samples the runner keeps, with the highest
// and lowest at the left and the first and last tick below.
func creditChart(th *theme.Theme, history []lua.FinanceSample) core.Widget {
	if len(history) < 2 {
		return widgets.Empty(th, "The chart starts after a few ticks.")
	}
	values := make([]float32, len(history))
	for i, h := range history {
		values[i] = float32(h.Credits) / 1000
	}
	lo, hi := slices.Min(values), slices.Max(values)
	low := groupDigits(float64(lo))
	if lo == hi {
		low = "" // a flat line has one value
	}
	axis := basic.SizedBox{Width: 52, Child: basic.Column{Cross: layout.CrossEnd, Children: []core.Widget{
		widgets.Note(th, groupDigits(float64(hi))), basic.Expanded{Child: basic.SizedBox{}}, widgets.Note(th, low),
	}}}
	plot := basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{
		axis, basic.Expanded{Child: control.CustomPaint{Painter: trendLine{values: values, line: styleOf(th).Market.Average, grid: styleOf(th).Chart.Grid}}},
	}}
	ticks := basic.Row{Children: []core.Widget{
		basic.SizedBox{Width: 58},
		widgets.Note(th, "t"+strconv.FormatInt(history[0].Tick, 10)),
		basic.Expanded{Child: basic.SizedBox{}},
		widgets.Note(th, "t"+strconv.FormatInt(history[len(history)-1].Tick, 10)),
	}}
	return widgets.Column(basic.SizedBox{Height: 130, Child: plot}, ticks)
}

var tradeColumns = []int{3, 4, 4, 4, 4}

// tradeTable is what the player sold and bought of each resource, the average price it got,
// and the market's average for the day.
func tradeTable(th *theme.Theme, w *engine.World, sums map[string]tradeSums) core.Widget {
	rows := []core.Widget{tableHeader(th, tradeColumns, "Resource", "Sold", "Bought", "Avg price got", "Day avg")}
	names := make([]string, 0, len(sums))
	for r := range sums {
		names = append(names, r)
	}
	amount := func(n int) core.Widget {
		if n == 0 {
			return widgets.Note(th, "—")
		}
		return basic.Text{Content: groupDigits(float64(n)), Style: th.Text.Caption}
	}
	for _, r := range resourceOrder(names) {
		t := sums[r]
		day := widgets.Note(th, "—")
		if c := w.MarketCandles(r); len(c) > 0 {
			day = basic.Text{Content: formatPrice(c[len(c)-1].Avg), Style: th.Text.Caption}
		}
		rows = append(rows, core.Keyed(r, tableRow(tradeColumns,
			basic.Row{Size: layout.MainMin, Children: []core.Widget{resourceChip(th, r)}},
			amount(t.sold), amount(t.bought),
			basic.Text{Content: formatPrice(t.avgPrice()), Style: th.Text.Caption},
			day,
		)))
	}
	if len(sums) == 0 {
		rows = append(rows, widgets.Empty(th, "No deals yet."))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 5, Children: rows}
}

var playerDealColumns = []int{3, 3, 3, 3, 3, 4, 3}

// dealRows is a table of the player's latest deals, each price against the resource's average
// the market day before: the going price when it dealt. The deal's own day is no measure, as
// its average takes in the deal itself, and against the NPCs it is often that day's only trade.
func dealRows(th *theme.Theme, w *engine.World, deals []playerDeal) core.Widget {
	sty := styleOf(th)
	dayAvg := map[string]map[int64]float64{}
	rows := []core.Widget{tableHeader(th, playerDealColumns, "Tick", "Deal", "Resource", "Amount", "Price", "vs day before", "Energy")}
	for _, d := range deals[:min(len(deals), financeDealsShown)] {
		days, ok := dayAvg[d.ResourceType]
		if !ok {
			days = map[int64]float64{}
			for _, c := range w.MarketCandles(d.ResourceType) {
				days[c.Day] = c.Avg
			}
			dayAvg[d.ResourceType] = days
		}
		verb, ink := "bought", sty.Market.Buy
		if d.sold {
			verb, ink = "sold", sty.Market.Sell
		}
		price := float64(d.Order.Price) / 1000
		vs := widgets.Note(th, "—")
		if avg := days[d.Time/engine.MarketDayTicks-1]; avg > 0 {
			vs = basic.Text{Content: signedPercent(100 * (price - avg) / avg), Style: th.Text.Caption.WithColor(dealInk(sty, d.sold, price, avg))}
		}
		energy := widgets.Note(th, "—")
		if d.energy > 0 {
			energy = basic.Text{Content: groupDigits(float64(d.energy)), Style: th.Text.Caption}
		}
		rows = append(rows, core.Keyed(d.ID, tableRow(playerDealColumns,
			widgets.Note(th, "t"+strconv.FormatInt(d.Time, 10)),
			basic.Text{Content: verb, Style: th.Text.Caption.WithColor(ink)},
			basic.Row{Size: layout.MainMin, Children: []core.Widget{resourceChip(th, d.ResourceType)}},
			basic.Text{Content: groupDigits(float64(d.Amount)), Style: th.Text.Caption},
			basic.Text{Content: formatPrice(price), Style: th.Text.Caption},
			vs,
			energy,
		)))
	}
	if len(deals) == 0 {
		rows = append(rows, widgets.Empty(th, "No deals yet."))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 5, Children: rows}
}

// signedPercent is a change in percent to one decimal, with no sign on one that rounds to zero.
func signedPercent(p float64) string {
	if math.Abs(p) < 0.05 {
		return "0.0%"
	}
	return fmt.Sprintf("%+.1f%%", p)
}

// dealInk is green for a deal that did better than the going price (sold above it, bought below
// it), red for worse, and plain within 0.05%.
func dealInk(sty *viewerStyle, sold bool, price, avg float64) geom.Color {
	diff := price - avg
	if !sold {
		diff = -diff
	}
	switch {
	case math.Abs(diff/avg) < 0.0005:
		return sty.Text.Secondary
	case diff > 0:
		return sty.Status.Success
	}
	return sty.Status.Danger
}

// inventoryChangeTicks is how far back the inventory's change looks.
const inventoryChangeTicks = 1000

// inventoryPanel is what the player holds of each resource, the change over the last
// inventoryChangeTicks ticks, and a trend over the samples.
func inventoryPanel(th *theme.Theme, player string, history []lua.FinanceSample, scroll *basic.ScrollController) core.Widget {
	sty := styleOf(th)
	title := "Empire Inventory · " + player
	if len(history) == 0 {
		return widgets.Panel(th, icons.Glyph("colonies"), title, nil, widgets.Empty(th, "The inventory shows after a few ticks."))
	}
	last := history[len(history)-1]
	then := history[0]
	for _, h := range history {
		if last.Tick-h.Tick <= inventoryChangeTicks {
			then = h
			break
		}
	}
	var names []string
	for r := range last.Stock {
		names = append(names, r)
	}
	rows := []core.Widget{}
	for _, r := range resourceOrder(names) {
		values := make([]float32, len(history))
		for i, h := range history {
			values[i] = float32(h.Stock[r])
		}
		d := last.Stock[r] - then.Stock[r]
		ink, change := sty.Text.Secondary, "0"
		switch {
		case d > 0:
			ink, change = sty.Market.Rise, "▲ +"+groupDigits(float64(d))
		case d < 0:
			ink, change = sty.Market.Fall, "▼ −"+groupDigits(float64(-d))
		}
		body := basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
			basic.Expanded{Flex: 3, Child: basic.Row{Size: layout.MainMin, Children: []core.Widget{resourceChip(th, r)}}},
			basic.Expanded{Flex: 4, Child: basic.Text{Content: groupDigits(float64(last.Stock[r])), Style: th.Text.Body.WithWeight(600)}},
			basic.Expanded{Flex: 4, Child: basic.Text{Content: change, Style: th.Text.Caption.WithColor(ink)}},
			basic.SizedBox{Width: 96, Height: 26, Child: control.CustomPaint{Painter: trendLine{values: values, line: ink}}},
		}}
		rows = append(rows, core.Keyed(r, widgets.Card(th, false, geom.Symmetric(10, 6), body)))
	}
	if len(rows) == 0 {
		rows = append(rows, widgets.Empty(th, player+" holds nothing."))
	}
	rows = append(rows, widgets.Note(th, "Change over the last "+groupDigits(inventoryChangeTicks)+" ticks."))
	return widgets.Panel(th, icons.Glyph("colonies"), title, nil, basic.Expanded{Child: basic.Scroll{Controller: scroll, Child: widgets.Column(rows...)}})
}

// gridLines draws four horizontal grid lines across a chart sz big.
func gridLines(c *paint.Canvas, sz geom.Size, ink geom.Color) {
	for i := range 4 {
		y := (sz.H - 1) * float32(i) / 3
		c.DrawRect(geom.Rect{Y: y, W: sz.W, H: 1}, paint.Paint{Color: ink})
	}
}
