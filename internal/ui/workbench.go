package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
)

// The Bot Dev Workbench (SB-4): the Profiler, Logs and Console pages, which
// share the Bots rail and its selection. CPU is the engine's metered Game.cpu
// figure; wall time appears only in the engine timing panel.

var (
	workbenchSpans     = []int{60, 300, 1000}
	defaultWorkbenchSp = 300
)

// bucketLow is where StarterBot stops background planning; the workbench
// flags a bot below it.
const bucketLow = 2000

func (s *viewerState) workbench(th *theme.Theme, page viewerPage) core.Widget {
	sty := styleOf(th)
	span := s.workbenchSpan
	if !slices.Contains(workbenchSpans, span) {
		span = defaultWorkbenchSp
	}
	// One extra tick so the window holds span tick-to-tick intervals.
	m := s.session.localRunner.Metrics(span + 1)
	m.Bots = workbenchBots(s.session.localRunner.Bots(), m.Bots)
	selected := slices.IndexFunc(m.Bots, func(b lua.BotMetrics) bool { return b.Username == s.workbenchBot })
	if selected < 0 {
		selected = 0
	}

	cards := make([]core.Widget, 0, len(m.Bots))
	for i, b := range m.Bots {
		b.Turns = b.Turns[max(0, len(b.Turns)-span):]
		cards = append(cards, s.workbenchBotCard(th, b, i == selected))
	}
	if len(cards) == 0 {
		cards = append(cards, basic.Text{Content: "No bots are loaded.", Style: th.Text.Caption.WithColor(sty.Text.Secondary)})
	}
	left := basic.SizedBox{Width: 240, Child: dashboardPanel(th, icons.Glyph("bots"), "Bots", cards...)}

	var main core.Widget
	noBot := basic.Text{Content: "No bot is loaded.", Style: th.Text.Caption.WithColor(sty.Text.Secondary)}
	switch {
	case page == logsPage && selected < len(m.Bots):
		main = s.workbenchLogs(th, m.Bots[selected].Username)
	case page == logsPage:
		main = dashboardPanel(th, icons.Glyph("logs"), "Logs", noBot)
	case page == consolePage && selected < len(m.Bots):
		bot := m.Bots[selected].Username
		main = s.consoleSplit(s.workbenchConsole(th, bot), s.workbenchMemory(th, bot))
	case page == consolePage:
		main = dashboardPanel(th, icons.Glyph("console"), "Console", noBot)
	default:
		var profiler core.Widget
		if selected < len(m.Bots) {
			b := m.Bots[selected]
			b.Turns = b.Turns[max(0, len(b.Turns)-span):] // the extra tick is only for engine intervals
			profiler = s.workbenchProfiler(th, b, span)
		} else {
			profiler = dashboardPanel(th, icons.Glyph("profiler"), "CPU & Bucket Profiler")
		}
		main = dashboardColumn(basic.Expanded{Flex: 3, Child: profiler}, basic.Expanded{Flex: 2, Child: s.workbenchEngine(th, m.Ticks, span)})
	}
	return basic.Container{Color: sty.Surface.Background, Padding: geom.All(6), Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{left, basic.Expanded{Child: main}}}}
}

// workbenchBots lists every loaded bot, in runner order, with its metrics.
// A bot that has not run a turn since the metrics began (a paused simulation
// after a load, say) is listed with no turns rather than left out.
func workbenchBots(vms []*lua.BotVM, metrics []lua.BotMetrics) []lua.BotMetrics {
	out := make([]lua.BotMetrics, 0, len(vms))
	for _, vm := range vms {
		if vm == nil {
			continue
		}
		b := lua.BotMetrics{Username: vm.Username}
		if i := slices.IndexFunc(metrics, func(m lua.BotMetrics) bool { return m.Username == vm.Username }); i >= 0 {
			b = metrics[i]
		}
		out = append(out, b)
	}
	return out
}

// botHealth picks a bot's status dot: an error in the window, then an
// interrupted turn or a low bucket, then running.
func botHealth(sty *viewerStyle, st lua.TurnStats) (geom.Color, string) {
	switch {
	case st.Turns == 0:
		return sty.Text.Watermark, "no turns yet"
	case st.Failed > 0:
		return sty.Status.Danger, fmt.Sprintf("%d failed turns", st.Failed)
	case st.Interrupted > 0:
		return sty.Status.Warning, fmt.Sprintf("%d interrupted", st.Interrupted)
	case st.Bucket < bucketLow:
		return sty.Status.Warning, "bucket low"
	}
	return sty.Status.Success, "running"
}

func (s *viewerState) workbenchBotCard(th *theme.Theme, b lua.BotMetrics, selected bool) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTurns(b.Turns)
	dot, status := botHealth(sty, st)
	border := sty.Surface.Border
	if selected {
		border = sty.Surface.Focus
	}
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	name := basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Text{Content: "●", Style: th.Text.Caption.WithColor(dot)},
		basic.Expanded{Child: basic.Text{Content: b.Username, Style: th.Text.Caption.WithWeight(600).WithMaxLines(1)}},
		basic.Text{Content: status, Style: caption},
	}}
	body := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: []core.Widget{
		name,
		basic.Text{Content: fmt.Sprintf("CPU %.2f  (%s of limit)", st.Mean, percent(st.Mean, st.Limit)), Style: caption},
		basic.Text{Content: "Bucket " + groupDigits(st.Bucket), Style: caption},
	}}
	return interact.Pressable{Label: b.Username, OnPress: func() { s.SetState(func() { s.workbenchBot = b.Username }) },
		Child: basic.Container{Color: sty.Surface.Card, Padding: geom.All(8), Radius: 6, Border: paint.Stroke{Color: border, Width: 1}, Child: body}}
}

func (s *viewerState) workbenchSpanPicker(th *theme.Theme, span int) core.Widget {
	items := make([]core.Widget, 0, len(workbenchSpans))
	for i, n := range workbenchSpans {
		label := groupDigits(float64(n))
		if i == 0 {
			label += " ticks"
		}
		items = append(items, sbRadioTextItem(label, n == span, func() { s.SetState(func() { s.workbenchSpan = n }) }, th))
	}
	return sbRadioGroup(th, items...)
}

func workbenchPanel(th *theme.Theme, icon *paint.Path, title string, trailing core.Widget, body core.Widget) core.Widget {
	sty := styleOf(th)
	heading := []core.Widget{basic.Icon{Path: icon, Size: 16, Color: sty.Text.Secondary}, basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Title}}}
	if trailing != nil {
		heading = append(heading, trailing)
	}
	return basic.Container{Color: sty.Surface.Panel, Radius: 6, Border: paint.Stroke{Color: sty.Surface.Border, Width: 1}, Padding: geom.All(9),
		Child: dashboardColumn(basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: heading}, basic.Expanded{Child: body})}
}

// statBlock is a large figure with its label above and a note below.
func statBlock(th *theme.Theme, label, value, note string, ink geom.Color) core.Widget {
	sty := styleOf(th)
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: []core.Widget{
		basic.Text{Content: label, Style: th.Text.Caption.WithColor(sty.Text.Secondary)},
		basic.Text{Content: value, Style: th.Text.Title.WithSize(26).WithWeight(700).WithColor(ink)},
		basic.Text{Content: note, Style: th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)},
	}}
}

// statRows lays out label/value pairs as aligned rows.
func statRows(th *theme.Theme, rows ...[2]string) core.Widget {
	sty := styleOf(th)
	children := make([]core.Widget, 0, len(rows))
	for _, r := range rows {
		children = append(children, basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
			basic.SizedBox{Width: 86, Child: basic.Text{Content: r[0], Style: th.Text.Caption.WithColor(sty.Text.Secondary)}},
			basic.Text{Content: r[1], Style: th.Text.Caption.WithColor(sty.Text.Primary)},
		}})
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: children}
}

func chartTitle(th *theme.Theme, title, note string) core.Widget {
	sty := styleOf(th)
	return basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Caption.WithWeight(600)}},
		basic.Text{Content: note, Style: th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)},
	}}
}

func (s *viewerState) workbenchProfiler(th *theme.Theme, b lua.BotMetrics, span int) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTurns(b.Turns)
	cpu := make([]float32, len(b.Turns))
	bucket := make([]float32, len(b.Turns))
	cut := make([]bool, len(b.Turns))
	for i, t := range b.Turns {
		cpu[i], bucket[i], cut[i] = float32(t.CPU), float32(t.Bucket), t.Interrupted
	}
	stats := basic.SizedBox{Width: 230, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
		statBlock(th, "CPU (per tick)", fmt.Sprintf("%.2f", st.Mean), fmt.Sprintf("%s of limit (%s)", percent(st.Mean, st.Limit), trimFloat(st.Limit)), sty.Chart.CPU),
		statRows(th,
			[2]string{"avg", fmt.Sprintf("%.2f CPU", st.Mean)},
			[2]string{"peak", fmt.Sprintf("%.2f CPU", st.Peak)},
			[2]string{"min", fmt.Sprintf("%.2f CPU", st.Min)},
			[2]string{"interrupted", fmt.Sprintf("%d of %d turns", st.Interrupted, st.Turns)},
			[2]string{"wall avg", formatMs(st.WallMean)},
		),
		statBlock(th, "Bucket", groupDigits(st.Bucket), "lowest "+groupDigits(st.BucketMin)+" of "+groupDigits(st.BucketMax), sty.Chart.Bucket),
	}}}
	cpuTop := float32(max(st.Peak, st.Limit) * 1.15)
	charts := dashboardColumn(
		chartTitle(th, "CPU", fmt.Sprintf("limit %s · peak %.2f", trimFloat(st.Limit), st.Peak)),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: cpu, top: cpuTop, ref: float32(st.Limit), marks: cut, style: sty, line: sty.Chart.CPU}}},
		chartTitle(th, "Bucket", "0 – "+groupDigits(st.BucketMax)),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: bucket, top: float32(max(st.BucketMax, 1)), style: sty, line: sty.Chart.Bucket}}},
	)
	body := basic.Row{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{stats, basic.Expanded{Child: charts}}}
	return workbenchPanel(th, icons.Glyph("profiler"), "CPU & Bucket Profiler ("+b.Username+")", s.workbenchSpanPicker(th, span), body)
}

func (s *viewerState) workbenchEngine(th *theme.Theme, ticks []lua.TickSample, span int) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTicks(ticks)
	requested := "requested " + localSpeeds[s.speedIdx].label
	if s.speedIdx < len(localSpeeds)-1 {
		requested = fmt.Sprintf("requested %.0f t/s", 1/localSpeeds[s.speedIdx].period.Seconds())
	}
	if s.session.localRunner.Paused() {
		requested = "paused"
	}
	phases := []struct {
		name string
		d    time.Duration
		ink  geom.Color
	}{
		{"bots (slowest)", st.Bots, sty.Chart.Bots},
		{"world step", st.World, sty.Chart.World},
		{"summaries", st.Summaries, sty.Chart.Summaries},
		{"autosave", st.Autosave, sty.Chart.Autosave},
		{"lock + between", st.Lock + st.Between, sty.Chart.Between},
	}
	bar := stackedBar{track: sty.Gauge.Track}
	legend := make([]core.Widget, 0, len(phases))
	for _, p := range phases {
		bar.parts = append(bar.parts, float32(p.d))
		bar.colors = append(bar.colors, p.ink)
		legend = append(legend, basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
			basic.Text{Content: "■", Style: th.Text.Caption.WithColor(p.ink)},
			basic.SizedBox{Width: 110, Child: basic.Text{Content: p.name, Style: th.Text.Caption.WithColor(sty.Text.Secondary)}},
			basic.Text{Content: fmt.Sprintf("%s  (%s)", formatMs(p.d), percent(float64(p.d), float64(st.Wall))), Style: th.Text.Caption},
		}})
	}

	wall := make([]float32, 0, len(ticks))
	var mean float32
	for i := 1; i < len(ticks); i++ {
		ms := float32(ticks[i].End.Sub(ticks[i-1].End)) / float32(time.Millisecond)
		wall = append(wall, ms)
		mean += ms
	}
	if len(wall) > 0 {
		mean /= float32(len(wall))
	}

	stats := basic.SizedBox{Width: 230, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
		statBlock(th, "Measured", fmt.Sprintf("%.0f t/s", st.TPS), requested, sty.Status.Success),
		statRows(th, [2]string{"wall / tick", formatMs(st.Wall)}, [2]string{"ticks", strconv.Itoa(st.Ticks)}),
	}}}
	right := dashboardColumn(
		chartTitle(th, "Where a tick goes", "mean over the window"),
		basic.SizedBox{Height: 12, Child: control.CustomPaint{Painter: bar}},
		basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 2, Children: legend},
		chartTitle(th, "Wall time per tick", fmt.Sprintf("0 – %.1f ms", 3*mean)),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: wall, top: 3 * mean, style: sty, line: sty.Chart.Bots}}},
	)
	body := basic.Row{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{stats, basic.Expanded{Child: right}}}
	note := basic.Text{Content: fmt.Sprintf("all bots · last %s ticks", groupDigits(float64(span))), Style: th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)}
	return workbenchPanel(th, icons.Glyph("pulse"), "Engine Timing", note, body)
}

// sparkline draws one value per tick as a filled area, oldest at the left.
// Values above top are clipped to the top edge. A positive ref draws a
// horizontal reference line; marks flag ticks with a vertical bar.
type sparkline struct {
	values []float32
	top    float32
	ref    float32
	marks  []bool
	style  *viewerStyle
	line   geom.Color
}

func (p sparkline) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.style
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	for i := range 3 {
		y := min(sz.H*float32(i)/2, sz.H-1)
		c.DrawRect(geom.Rect{Y: y, W: sz.W, H: 1}, paint.Paint{Color: sty.Chart.Grid})
	}
	n := len(p.values)
	if n < 2 || p.top <= 0 {
		return
	}
	x := func(i int) float32 { return sz.W * float32(i) / float32(n-1) }
	y := func(v float32) float32 { return sz.H - sz.H*geom.Clamp32(v/p.top, 0, 1) }
	for i, m := range p.marks {
		if m {
			c.DrawRect(geom.Rect{X: x(i) - 1, W: 2, H: sz.H}, paint.Paint{Color: sty.Chart.Interrupt})
		}
	}
	var area, line paint.Path
	area.MoveTo(0, sz.H)
	for i, v := range p.values {
		area.LineTo(x(i), y(v))
		if i == 0 {
			line.MoveTo(x(i), y(v))
		} else {
			line.LineTo(x(i), y(v))
		}
	}
	area.LineTo(sz.W, sz.H)
	area.Close()
	c.DrawPath(&area, paint.Paint{Color: theme.Over(sty.Surface.Panel, p.line, .28)})
	c.DrawPath(&line, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: p.line}})
	if p.ref > 0 {
		c.DrawRect(geom.Rect{Y: y(p.ref) - 0.5, W: sz.W, H: 1}, paint.Paint{Color: sty.Chart.Limit})
	}
}

// stackedBar splits its width among parts in proportion.
type stackedBar struct {
	parts  []float32
	colors []geom.Color
	track  geom.Color
}

func (b stackedBar) Paint(c *paint.Canvas, sz geom.Size) {
	c.DrawRRect(geom.RRectAll(geom.Rect{W: sz.W, H: sz.H}, 3), paint.Paint{Color: b.track})
	var total float32
	for _, v := range b.parts {
		total += v
	}
	if total <= 0 {
		return
	}
	x := float32(0)
	for i, v := range b.parts {
		w := sz.W * v / total
		if w > 0 {
			c.DrawRect(geom.Rect{X: x, W: w, H: sz.H}, paint.Paint{Color: b.colors[i]})
		}
		x += w
	}
}

func percent(v, of float64) string {
	if of <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100*v/of)
}

func formatMs(d time.Duration) string {
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond))
}

// trimFloat prints 2 as "2" and 2.5 as "2.5".
func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// groupDigits rounds v and separates thousands: 9985.4 -> "9,985".
func groupDigits(v float64) string {
	s := strconv.FormatInt(int64(math.Round(v)), 10)
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
