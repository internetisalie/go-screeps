package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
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
const bucketLow = 200

// workbenchModel is what the workbench keeps while another page shows: the
// bot picked in the Bots rail, the Profiler's window, and the Logs and
// Console pages. viewerState owns it.
type workbenchModel struct {
	bot     string // the bot picked in the rail; empty selects the first
	span    int    // the Profiler's window in ticks; zero selects the default
	logs    logsModel
	console consoleModel
	// reloading is the bot whose Reload is running; one reload runs at a time.
	reloading string
	// removing is the bot whose removal is running.
	removing string
	// recent is where the recent bot folders are kept.
	recent recentDirs
}

// workbenchPane is the Profiler, Logs or Console page with the Bots rail
// beside it. It is a widget of its own, so picking a bot or a window redraws
// only the workbench. The viewer rebuilds it as ticks arrive.
type workbenchPane struct {
	core.StatefulBase
	model  *workbenchModel
	runner *lua.LocalRunner
	page   viewerPage
	speed  int // the requested speed, an index into localSpeeds
}

func (workbenchPane) CreateState() core.State { return &workbenchPaneState{} }

// workbenchPaneState embeds the model, so the page's methods read its fields
// as their own.
type workbenchPaneState struct {
	core.StateOf[workbenchPane]
	*workbenchModel
}

func (s *workbenchPaneState) InitState()                  { s.workbenchModel = s.Widget().model }
func (s *workbenchPaneState) DidUpdateWidget(core.Widget) { s.workbenchModel = s.Widget().model }

func (s *workbenchPaneState) Build(ctx core.BuildContext) core.Widget {
	return s.workbench(basic.ThemeOf(ctx), s.Widget().page)
}

func (s *workbenchPaneState) workbench(th *theme.Theme, page viewerPage) core.Widget {
	sty := styleOf(th)
	span := s.span
	if !slices.Contains(workbenchSpans, span) {
		span = defaultWorkbenchSp
	}
	// One extra tick so the window holds span tick-to-tick intervals.
	m := s.Widget().runner.Metrics(span + 1)
	m.Bots = workbenchBots(s.Widget().runner.Bots(), npcNames(s.Widget().runner), m.Bots)
	selected := slices.IndexFunc(m.Bots, func(b lua.BotMetrics) bool { return b.Username == s.bot })
	if selected < 0 {
		selected = 0
	}

	vms := map[string]*lua.BotVM{}
	for _, vm := range s.Widget().runner.Bots() {
		vms[vm.Username] = vm
	}
	dbg := s.Widget().runner.DebugStatus()
	cards := make([]core.Widget, 0, len(m.Bots))
	for i, b := range m.Bots {
		b.Turns = b.Turns[max(0, len(b.Turns)-span):]
		vm := vms[b.Username]
		userID := ""
		if vm != nil {
			userID = vm.UserID
		}
		card := s.workbenchBotCard(th, b, userID, i == selected, vm != nil && !b.NPC, dbg)
		if vm != nil && !b.NPC {
			if dir, last := vm.Reloads(); dir {
				card = widgets.Column(card, s.reloadRow(th, b.Username, last))
			}
		}
		cards = append(cards, card)
	}
	if len(cards) == 0 {
		cards = append(cards, widgets.Empty(th, "No bots are loaded."))
	}
	var add core.Widget
	if s.Widget().runner != nil {
		// Inset by a card's border and padding, so that + lines up with the cards' trash cans.
		add = basic.Padding{Insets: geom.Insets{Right: 9}, Child: widgets.IconButton("Add bot", "Add a bot to the match", gicons.Plus(), false, s.addBot)}
	}
	left := basic.SizedBox{Width: 240, Child: widgets.Panel(th, icons.Glyph("bots"), "Bots", add, cards...)}

	main := s.workbenchMain(th, page, m, selected, span)
	return basic.Container{Color: sty.Surface.Background, Padding: geom.All(6), Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{left, basic.Expanded{Child: main}}}}
}

// workbenchMain is the page beside the rail for the selected bot.
func (s *workbenchPaneState) workbenchMain(th *theme.Theme, page viewerPage, m lua.Metrics, selected, span int) core.Widget {
	noBot := widgets.Empty(th, "No bot is loaded.")
	switch {
	case page == logsPage && selected < len(m.Bots):
		bot := m.Bots[selected].Username
		return logsPane{model: &s.logs, bot: bot, live: s.Widget().runner.BotLogs(bot)}
	case page == logsPage:
		return widgets.Panel(th, icons.Glyph("logs"), "Logs", nil, noBot)
	case page == consolePage && selected < len(m.Bots) && m.Bots[selected].NPC:
		return widgets.Panel(th, icons.Glyph("console"), "Console", nil, widgets.Empty(th, "NPC scripts have no console."))
	case page == consolePage && selected < len(m.Bots):
		bot := m.Bots[selected].Username
		return consolePane{model: &s.console, runner: s.Widget().runner, bot: bot}
	case page == consolePage:
		return widgets.Panel(th, icons.Glyph("console"), "Console", nil, noBot)
	default:
		var profiler core.Widget
		if selected < len(m.Bots) {
			b := m.Bots[selected]
			b.Turns = b.Turns[max(0, len(b.Turns)-span):] // the extra tick is only for engine intervals
			profiler = s.workbenchProfiler(th, b, span)
		} else {
			profiler = widgets.Panel(th, icons.Glyph("profiler"), "CPU & Bucket Profiler", nil)
		}
		return widgets.Column(basic.Expanded{Flex: 3, Child: profiler}, basic.Expanded{Flex: 2, Child: s.workbenchEngine(th, m.Ticks, span)})
	}
}

// npcRooms says over how many rooms an NPC script's latest tick ran, and its
// limit in each.
func npcRooms(turns []lua.TurnSample) string {
	if len(turns) == 0 || turns[len(turns)-1].Rooms == 0 {
		return "no rooms yet"
	}
	t := turns[len(turns)-1]
	rooms := fmt.Sprintf("%d rooms", t.Rooms)
	if t.Rooms == 1 {
		rooms = "1 room"
	}
	return fmt.Sprintf("%s, limit %s each", rooms, trimFloat(t.Limit/float64(t.Rooms)))
}

// npcNames are the names of the runner's NPC scripts, in its order.
func npcNames(r *lua.LocalRunner) []string {
	var out []string
	for _, n := range r.NPCScripts() {
		out = append(out, n.Name())
	}
	return out
}

// workbenchBots lists every loaded bot, in runner order, then the NPC scripts
// by name, with their metrics. One that has not run a turn since the metrics
// began (a paused simulation after a load, say) is listed with no turns
// rather than left out.
func workbenchBots(vms []*lua.BotVM, npcs []string, metrics []lua.BotMetrics) []lua.BotMetrics {
	out := make([]lua.BotMetrics, 0, len(vms)+len(npcs))
	add := func(b lua.BotMetrics) {
		if i := slices.IndexFunc(metrics, func(m lua.BotMetrics) bool { return m.Username == b.Username && m.NPC == b.NPC }); i >= 0 {
			b = metrics[i]
		}
		out = append(out, b)
	}
	for _, vm := range vms {
		if vm != nil {
			add(lua.BotMetrics{Username: vm.Username})
		}
	}
	for _, name := range npcs {
		add(lua.BotMetrics{Username: name, NPC: true})
	}
	return out
}

// botProblem is what is wrong with a bot over the window, in the colour to say it in: a failed
// turn, then an interrupted one, then a low bucket. A bot with nothing wrong, or no turns yet,
// has none. An NPC script has no bucket.
func botProblem(sty *viewerStyle, st lua.TurnStats, npc bool) (geom.Color, string) {
	switch {
	case st.Turns == 0:
		return geom.Color{}, ""
	case st.Failed > 0:
		return sty.Status.Danger, plural(st.Failed, "failed turn")
	case st.Interrupted > 0:
		return sty.Status.Warning, fmt.Sprintf("%d interrupted", st.Interrupted)
	case !npc && st.Bucket < bucketLow:
		return sty.Status.Warning, "bucket low"
	}
	return geom.Color{}, ""
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// workbenchBotCard is a bot's card in the rail: its colour (iso.UserColor, or iso.NPCColor for an
// NPC script) and name, what is wrong with it if anything, and its CPU and bucket.
func (s *workbenchPaneState) workbenchBotCard(th *theme.Theme, b lua.BotMetrics, userID string, selected, editable bool, dbg lua.DebugStatus) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTurns(b.Turns)
	ink, status := botProblem(sty, st, b.NPC)
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	if s.removing == b.Username {
		ink, status = sty.Text.Secondary, "removing…"
	}
	// While a bot is stopped in the debugger, the tick waits, and every other bot with it.
	var stoppedAt core.Widget
	switch {
	case dbg.Stop != nil && dbg.Stop.Bot == b.Username:
		ink, status = sty.Status.Warning, "stopped"
		stoppedAt = basic.Text{Content: fmt.Sprintf("%s:%d", dbg.Stop.File, dbg.Stop.Line), Style: caption.WithColor(sty.Text.Primary).WithMaxLines(1)}
	case dbg.Stop != nil:
		ink, status = sty.Text.Secondary, "waiting"
	}
	dot := iso.UserColor(userID)
	if b.NPC {
		dot = iso.NPCColor
	}
	name := basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Text{Content: "●", Style: th.Text.Caption.WithColor(dot)},
		basic.Expanded{Child: basic.Text{Content: b.Username, Style: th.Text.Caption.WithWeight(600).WithMaxLines(1)}},
	}}
	if status != "" {
		name.Children = append(name.Children, basic.Text{Content: status, Style: caption.WithColor(ink)})
	}
	if editable {
		bot := b.Username
		// The buttons sit together, apart from the status, under the rail's + button.
		name.Children = append(name.Children, basic.Padding{Insets: geom.Insets{Left: 4}, Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{
			widgets.IconButton("Debug", "Connect a Lua debugger to "+bot, icons.Glyph("debug"), dbg.Debugs(bot), func() { openDebugDialog(s.Context(), s.Widget().runner, bot) }),
			widgets.IconButton("Change script", "Change the script "+bot+" runs", gicons.Edit(), false, func() { s.changeScript(bot) }),
			widgets.IconButton("Remove bot", "Remove "+bot+" from the match", gicons.Trash(), false, func() { s.confirmRemove(bot) }),
		}}})
	}
	body := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: []core.Widget{
		name,
		basic.Text{Content: fmt.Sprintf("CPU %.2f  (%s of limit)", st.Mean, percent(st.Mean, st.Limit)), Style: caption},
		basic.Text{Content: "Bucket " + groupDigits(st.Bucket), Style: caption},
	}}
	if b.NPC {
		body.Children[1] = basic.Text{Content: fmt.Sprintf("CPU %.2f  (%s)", st.Mean, npcRooms(b.Turns)), Style: caption}
		body.Children[2] = basic.Text{Content: "NPC script · no bucket", Style: caption}
	}
	if stoppedAt != nil {
		body.Children = append([]core.Widget{name, stoppedAt}, body.Children[1:]...)
	}
	return interact.Pressable{
		Label: b.Username, OnPress: func() { s.SetState(func() { s.bot = b.Username }) },
		Child: widgets.Card(th, selected, geom.All(8), body),
	}
}

// reloadRow is a directory bot's last script reload, with a button that reloads it now.
func (s *workbenchPaneState) reloadRow(th *theme.Theme, bot string, last *lua.ReloadStatus) core.Widget {
	sty := styleOf(th)
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	status, tip := "Reloads when a file changes", "No reload since the bot loaded"
	switch {
	case s.reloading == bot:
		status, tip = "Reloading…", "Waiting for the tick to finish"
	case last != nil && last.Script != "":
		status = fmt.Sprintf("Script changed at tick %s", groupDigits(float64(last.Tick)))
		tip = fmt.Sprintf("Now runs %s. Memory was kept.", last.Script)
	case last != nil && last.Err != "":
		status, tip = fmt.Sprintf("Reload failed at tick %s", groupDigits(float64(last.Tick))), last.Err
		caption = caption.WithColor(sty.Status.Danger)
	case last != nil:
		how := "a file changed"
		if last.Forced {
			how = "asked for"
		}
		status = fmt.Sprintf("Reloaded at tick %s", groupDigits(float64(last.Tick)))
		tip = fmt.Sprintf("%d files; %s. Loading took %.1f CPU, %s wall. Memory was kept.",
			last.Files, how, last.CPU, formatMs(last.Wall))
	}
	button := widgets.IconButton("Reload scripts", "Reload "+bot+"'s scripts from disk now, keeping Memory", icons.Glyph("reset"), false, func() { s.reload(bot) })
	return basic.Padding{Insets: geom.Insets{Left: 8, Right: 4}, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Expanded{Child: overlay.Tooltip{Message: tip, Child: basic.Text{Content: status, Style: caption.WithMaxLines(1)}}},
		button,
	}}}
}

func (s *workbenchPaneState) showBotDialog(bot string) {
	runner := s.Widget().runner
	if runner == nil {
		return
	}
	overlay.ShowDialog(s.Context(), func(dismiss func()) core.Widget {
		return botDialog{runner: runner, recent: s.recent, bot: bot, close: dismiss, done: func(picked string) { s.SetState(func() { s.bot = picked }) }}
	})
}

func (s *workbenchPaneState) addBot()                 { s.showBotDialog("") }
func (s *workbenchPaneState) changeScript(bot string) { s.showBotDialog(bot) }

func (s *workbenchPaneState) confirmRemove(bot string) {
	overlay.ShowDialog(s.Context(), func(dismiss func()) core.Widget {
		return removeBotDialog(bot, dismiss, func() { s.removeBot(bot) })
	})
}

// removeBot removes bot off the UI thread, since it waits for the tick in progress.
func (s *workbenchPaneState) removeBot(bot string) {
	runner := s.Widget().runner
	if runner == nil || s.removing != "" {
		return
	}
	post := s.Poster()
	s.SetState(func() { s.removing = bot })
	go func() {
		_ = runner.RemoveBot(bot) // a bot already gone has nothing left to remove
		post(func() {
			s.SetState(func() {
				s.removing = ""
				if s.bot == bot {
					s.bot = ""
				}
			})
		})
	}()
}

// reload reloads bot's scripts off the UI thread, since it waits for the tick in progress.
func (s *workbenchPaneState) reload(bot string) {
	runner := s.Widget().runner
	if runner == nil || s.reloading != "" {
		return
	}
	s.SetState(func() { s.reloading = bot })
	go func() {
		_ = runner.ReloadBot(bot) // the result shows in the row and the bot's log
		gowaku.Post(func() { s.SetState(func() { s.reloading = "" }) })
	}()
}

func (s *workbenchPaneState) workbenchSpanPicker(th *theme.Theme, span int) core.Widget {
	items := make([]core.Widget, 0, len(workbenchSpans))
	for i, n := range workbenchSpans {
		label := groupDigits(float64(n))
		if i == 0 {
			label += " ticks"
		}
		items = append(items, sbRadioTextItem(label, n == span, func() { s.SetState(func() { s.span = n }) }, th))
	}
	return sbRadioGroup(th, items...)
}

// statBlock is a large figure with its label above and a note below.
func statBlock(th *theme.Theme, label, value, note string, ink geom.Color) core.Widget {
	sty := styleOf(th)
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: []core.Widget{
		widgets.Muted(th, label),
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
			basic.SizedBox{Width: 86, Child: widgets.Muted(th, r[0])},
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

// workbenchProfiler charts a bot's CPU, bucket and allocation, and gives the
// size of its Memory; an NPC script's, its CPU and allocation, a tick of every
// room it ran in against their summed limits.
func (s *workbenchPaneState) workbenchProfiler(th *theme.Theme, b lua.BotMetrics, span int) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTurns(b.Turns)
	cpu := make([]float32, len(b.Turns))
	bucket := make([]float32, len(b.Turns))
	alloc := make([]float32, len(b.Turns))
	cut := make([]bool, len(b.Turns))
	for i, t := range b.Turns {
		cpu[i], bucket[i], alloc[i], cut[i] = float32(t.CPU), float32(t.Bucket), float32(t.Alloc), t.Interrupted
	}
	figures := []core.Widget{
		statBlock(th, "CPU (per tick)", fmt.Sprintf("%.2f", st.Mean), fmt.Sprintf("%s of limit (%s)", percent(st.Mean, st.Limit), trimFloat(st.Limit)), sty.Chart.CPU),
		statRows(th,
			[2]string{"avg", fmt.Sprintf("%.2f CPU", st.Mean)},
			[2]string{"peak", fmt.Sprintf("%.2f CPU", st.Peak)},
			[2]string{"min", fmt.Sprintf("%.2f CPU", st.Min)},
			[2]string{"interrupted", fmt.Sprintf("%d of %d turns", st.Interrupted, st.Turns)},
			[2]string{"wall avg", formatMs(st.WallMean)},
		),
	}
	cpuTop, ref, note := float32(max(st.Peak, st.Limit)*1.15), float32(st.Limit), fmt.Sprintf("limit %s · peak %.2f", trimFloat(st.Limit), st.Peak)
	title := "CPU & Bucket Profiler (" + b.Username + ")"
	if b.NPC {
		// Its limit is far above what it uses: scale to the peak.
		cpuTop, ref, note = float32(max(st.Peak, 0.01)*1.15), 0, fmt.Sprintf("peak %.2f", st.Peak)
		title = "CPU Profiler (" + b.Username + ", NPC script)"
		figures[0] = statBlock(th, "CPU (per tick)", fmt.Sprintf("%.2f", st.Mean), npcRooms(b.Turns), sty.Chart.CPU)
	}
	charts := []core.Widget{
		chartTitle(th, "CPU", note),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: cpu, top: cpuTop, ref: ref, marks: cut, style: sty, line: sty.Chart.CPU}}},
	}
	if !b.NPC {
		figures = append(figures, statBlock(th, "Bucket", groupDigits(st.Bucket), "lowest "+groupDigits(st.BucketMin)+" of "+groupDigits(st.BucketMax), sty.Chart.Bucket))
		charts = append(charts,
			chartTitle(th, "Bucket", "0 – "+groupDigits(st.BucketMax)),
			basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: bucket, top: float32(max(st.BucketMax, 1)), style: sty, line: sty.Chart.Bucket}}},
		)
	}
	if !b.NPC {
		figures = append(figures, statBlock(th, "Memory", formatBytes(float64(st.Memory)), "as saved, JSON", sty.Chart.Memory))
	}
	charts = append(charts,
		chartTitle(th, "Allocated per turn", "avg "+formatBytes(st.AllocMean)+" · peak "+formatBytes(st.AllocPeak)+" · turn limit "+formatBytes(lua.TurnMemoryLimit)),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: alloc, top: float32(max(st.AllocPeak, 1) * 1.15), style: sty, line: sty.Chart.Memory}}},
	)
	// The figures scroll when the panel is shorter than they are.
	stats := basic.SizedBox{Width: 230, Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: figures}}}
	body := basic.Row{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{stats, basic.Expanded{Child: widgets.Column(charts...)}}}
	return widgets.Panel(th, icons.Glyph("profiler"), title, s.workbenchSpanPicker(th, span), basic.Expanded{Child: body})
}

func (s *workbenchPaneState) workbenchEngine(th *theme.Theme, ticks []lua.TickSample, span int) core.Widget {
	sty := styleOf(th)
	st := lua.SummarizeTicks(ticks)
	requested := "requested " + localSpeeds[s.Widget().speed].label
	if s.Widget().speed < len(localSpeeds)-1 {
		requested = fmt.Sprintf("requested %.0f t/s", 1/localSpeeds[s.Widget().speed].period.Seconds())
	}
	if s.Widget().runner.Paused() {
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
			basic.SizedBox{Width: 110, Child: widgets.Muted(th, p.name)},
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
	right := widgets.Column(
		chartTitle(th, "Where a tick goes", "mean over the window"),
		basic.SizedBox{Height: 12, Child: control.CustomPaint{Painter: bar}},
		basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 2, Children: legend},
		chartTitle(th, "Wall time per tick", fmt.Sprintf("0 – %.1f ms", 3*mean)),
		basic.Expanded{Child: control.CustomPaint{Painter: sparkline{values: wall, top: 3 * mean, style: sty, line: sty.Chart.Bots}}},
	)
	body := basic.Row{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{stats, basic.Expanded{Child: right}}}
	note := basic.Text{Content: fmt.Sprintf("all bots · last %s ticks", groupDigits(float64(span))), Style: th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)}
	return widgets.Panel(th, icons.Glyph("pulse"), "Engine Timing", note, basic.Expanded{Child: body})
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
// formatBytes is a byte count in B, KiB or MiB.
func formatBytes(v float64) string {
	switch {
	case v >= 1<<20:
		return fmt.Sprintf("%.1f MiB", v/(1<<20))
	case v >= 1<<10:
		return fmt.Sprintf("%.1f KiB", v/(1<<10))
	default:
		return fmt.Sprintf("%.0f B", max(v, 0))
	}
}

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
