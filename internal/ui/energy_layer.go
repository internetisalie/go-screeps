package ui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/style"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// The Energy layer draws an arrow only for a flow of at least minArrowRate a
// tick, and at most maxArrows of them, the largest; targets of one kind from
// one place within clusterReach tiles of each other share an arrow.
const (
	minArrowRate = 0.05
	maxArrows    = 40
	clusterReach = 3
)

// The ledger's columns: a flow's name, and its rate a tick.
const (
	ledgerLabelWidth = 52
	ledgerValueWidth = 44
)

// energyWindow is the Energy layer's window in use.
func (l *mapLayers) energyWindow() int {
	if l.energyTicks <= 0 {
		return defaultTrafficTicks
	}
	return l.energyTicks
}

// arrowKinds are the flows the Resources layer draws: those of energy, and a mineral's or
// compound's into a reaction and out of a reverse one.
var arrowKinds = map[string]bool{
	engine.FlowHarvest: true, engine.FlowMove: true, engine.FlowUpgrade: true, engine.FlowBuild: true, engine.FlowRepair: true,
	engine.FlowReact: true, engine.FlowProduce: true,
}

// arrowGroup is the flows of one kind from one tile into one type of thing.
type arrowGroup struct {
	kind    string
	from    engine.FlowEnd
	toType  string
	targets []arrowTarget
}

type arrowTarget struct {
	x, y, amount int
	last         int64
}

// markedStarts are the starts an arrow marks with their icon, as they may be
// gone by the time it is drawn.
var markedStarts = map[string]bool{engine.TypeResource: true, engine.TypeTombstone: true, engine.TypeRuin: true}

// energyArrows turns a window of span ticks ending at end into the Energy
// layer's arrows: one for each kind, starting tile and type of target, per
// cluster of those targets, ending at the cluster's centre weighted by the
// energy each took. An arrow fades by how long ago in the window its energy
// last moved; one from a pile, tombstone or ruin carries marker's icon for it.
func energyArrows(flows []lua.WindowFlow, span int, end int64, pal style.Energy, marker func(fromType string) (iconSpec, bool)) []iso.EnergyArrow {
	if span <= 0 {
		return nil
	}
	var arrows []iso.EnergyArrow
	for _, g := range groupFlows(flows) {
		for _, c := range clusterTargets(g.targets) {
			if a, ok := clusterArrow(g, c, span, end, pal, marker); ok {
				arrows = append(arrows, a)
			}
		}
	}
	slices.SortFunc(arrows, func(a, b iso.EnergyArrow) int {
		return cmp.Or(cmp.Compare(b.Rate, a.Rate), cmp.Compare(a.FromX, b.FromX), cmp.Compare(a.FromY, b.FromY), cmp.Compare(a.ToX, b.ToX), cmp.Compare(a.ToY, b.ToY))
	})
	if len(arrows) > maxArrows {
		arrows = arrows[:maxArrows]
	}
	return arrows
}

// groupFlows groups the flows the layer draws by kind, starting tile and type
// of target, leaving out creep ends and energy that stayed on its tile.
func groupFlows(flows []lua.WindowFlow) map[arrowKey]*arrowGroup {
	groups := map[arrowKey]*arrowGroup{}
	for _, f := range flows {
		if !arrowKinds[f.Kind] || f.From.Type == engine.TypeCreep || f.To.Type == engine.TypeCreep || (f.From.X == f.To.X && f.From.Y == f.To.Y) {
			continue
		}
		k := arrowKey{f.Kind, f.From, f.To.Type}
		g := groups[k]
		if g == nil {
			g = &arrowGroup{kind: f.Kind, from: f.From, toType: f.To.Type}
			groups[k] = g
		}
		g.targets = append(g.targets, arrowTarget{f.To.X, f.To.Y, f.Amount, f.Last})
	}
	return groups
}

type arrowKey struct {
	kind   string
	from   engine.FlowEnd
	toType string
}

// clusterArrow is g's arrow into the cluster c, and whether it carries
// enough energy to draw.
func clusterArrow(g *arrowGroup, c []arrowTarget, span int, end int64, pal style.Energy, marker func(fromType string) (iconSpec, bool)) (iso.EnergyArrow, bool) {
	var sum, sx, sy float64
	var last int64
	for _, t := range c {
		sum += float64(t.amount)
		sx += float64(t.x * t.amount)
		sy += float64(t.y * t.amount)
		last = max(last, t.last)
	}
	rate := float32(sum / float64(span))
	if rate < minArrowRate || sum == 0 {
		return iso.EnergyArrow{}, false
	}
	a := iso.EnergyArrow{
		FromX: float32(g.from.X), FromY: float32(g.from.Y),
		ToX: float32(sx / sum), ToY: float32(sy / sum),
		Rate: rate, Color: arrowColor(g.kind, g.from.Type, pal),
		Fade: arrowFade(end-last, span),
	}
	if markedStarts[g.from.Type] && marker != nil {
		if spec, ok := marker(g.from.Type); ok {
			a.Marker, a.MarkerColor = spec.path, spec.color
		}
	}
	return a, true
}

// arrowFade is an arrow's Fade when its energy last moved age ticks before
// the end of a window of span: 1 for the last tick, down to iso.ArrowFadeFloor
// for the first.
func arrowFade(age int64, span int) float32 {
	if span <= 1 {
		return 1
	}
	f := geom.Clamp32(float32(age)/float32(span-1), 0, 1)
	return 1 - (1-iso.ArrowFadeFloor)*f
}

// clusterTargets splits targets into clusters, a target joining any cluster
// with one within clusterReach of it.
func clusterTargets(ts []arrowTarget) [][]arrowTarget {
	parent := make([]int, len(ts))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range ts {
		for j := i + 1; j < len(ts); j++ {
			if max(absInt(ts[i].x-ts[j].x), absInt(ts[i].y-ts[j].y)) <= clusterReach {
				parent[find(i)] = find(j)
			}
		}
	}
	byRoot := map[int]int{}
	var out [][]arrowTarget
	for i, t := range ts {
		r := find(i)
		at, ok := byRoot[r]
		if !ok {
			at = len(out)
			byRoot[r] = at
			out = append(out, nil)
		}
		out[at] = append(out[at], t)
	}
	return out
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// arrowColor is an arrow's colour: upgrading, building and repairing by
// what they do, and energy moved by where it came from.
func arrowColor(kind, fromType string, pal style.Energy) geom.Color {
	switch {
	case kind == engine.FlowUpgrade:
		return pal.Upgrade
	case kind == engine.FlowBuild || kind == engine.FlowRepair:
		return pal.Work
	case fromType == engine.TypeSource:
		return pal.Harvest
	case fromType == engine.StructureContainer || fromType == engine.TypeResource || fromType == engine.TypeTombstone || fromType == engine.TypeRuin || fromType == engine.EndExit:
		return pal.Haul
	}
	return pal.Deliver
}

// fillTypes are the stores the Energy layer rings.
var fillTypes = map[string]bool{"extension": true, "spawn": true, "tower": true, "container": true, "link": true}

// energyFills are the rings of the room's energy stores.
func energyFills(objs []screeps.RoomObject) []iso.EnergyFill {
	var out []iso.EnergyFill
	for _, o := range objs {
		if !fillTypes[o.Type] {
			continue
		}
		used, _ := intField(o.Store, "energy")
		out = append(out, iso.EnergyFill{X: o.X, Y: o.Y, Used: used, Cap: storeCapacity(o, 0)})
	}
	return out
}

// energyLedger is the Resources layer's card body for one resource: where the room's res came
// from and went over the window, and where it is now.
type energyLedger struct {
	core.StatelessBase
	room    string
	res     string
	data    lua.RoomEnergy
	window  int
	objs    []screeps.RoomObject
	setTick func(int)
}

// ledgerSums are a window's res by flow kind.
func ledgerSums(flows []lua.WindowFlow, res string) map[string]int {
	sums := map[string]int{}
	for _, f := range flows {
		if f.ResourceType() == res {
			sums[f.Kind] += f.Amount
		}
	}
	return sums
}

// roomEnergyStock is what the room holds now: extensions full of all, and
// energy on the ground.
func roomEnergyStock(objs []screeps.RoomObject) (full, extensions, ground int) {
	for _, o := range objs {
		if o.Type == "extension" {
			extensions++
			used, _ := intField(o.Store, "energy")
			if c := storeCapacity(o, 0); c > 0 && used >= c {
				full++
			}
		}
	}
	return full, extensions, groundOf(objs, engine.ResourceEnergy)
}

// groundOf is the room's res lying on the ground.
func groundOf(objs []screeps.RoomObject, res string) int {
	n := 0
	for _, o := range objs {
		if rt, _ := o.Raw["resourceType"].(string); o.Type == "resource" && rt == res {
			amount, _ := intField(o.Raw, "amount")
			n += amount
		}
	}
	return n
}

// kilo writes n short: 950, 1.4K, 412K, 2.1M.
func kilo(n int) string {
	v := float64(n)
	switch {
	case math.Abs(v) >= 1e6:
		return strconv.FormatFloat(v/1e6, 'f', 1, 64) + "M"
	case math.Abs(v) >= 1e5:
		return strconv.Itoa(n/1000) + "K"
	case math.Abs(v) >= 1e3:
		return strconv.FormatFloat(v/1e3, 'f', 1, 64) + "K"
	}
	return strconv.Itoa(n)
}

// ledgerRow is a row of the ledger's In and Out: a heading when kind is "", else a flow kind's
// rate as a bar.
type ledgerRow struct {
	label, kind string
	ink         geom.Color
}

// ledgerRows are the ledger's In and Out rows for res: energy's by what it went on, and a
// mineral's or compound's by how it came and went, in its colour.
func ledgerRows(res string, pal style.Energy) []ledgerRow {
	if res == engine.ResourceEnergy {
		return []ledgerRow{
			{label: "In"},
			{"harvest", engine.FlowHarvest, pal.Harvest},
			{label: "Out"},
			{"upgrade", engine.FlowUpgrade, pal.Upgrade},
			{"spawn", engine.FlowSpawn, pal.Spawn},
			{"build", engine.FlowBuild, pal.Work},
			{"repair", engine.FlowRepair, pal.Work},
			{"towers", engine.FlowTower, pal.Tower},
		}
	}
	ink := iso.MineralColor(res)
	return []ledgerRow{
		{label: "In"},
		{"mined", engine.FlowHarvest, ink},
		{"bought", engine.FlowBuy, ink},
		{"received", engine.FlowReceive, ink},
		{"reaction", engine.FlowProduce, ink},
		{label: "Out"},
		{"reacted", engine.FlowReact, ink},
		{"sold", engine.FlowSell, ink},
		{"sent", engine.FlowSend, ink},
		{"boosts", engine.FlowBoost, ink},
	}
}

func (e energyLedger) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	span := max(e.data.Span, 1)
	sums := ledgerSums(e.data.Flows, e.res)
	rate := func(kind string) float64 { return float64(sums[kind]) / float64(span) }
	caption := th.Text.Caption
	spec := ledgerRows(e.res, sty.Energy)
	top := 0.1
	for _, r := range spec {
		top = max(top, rate(r.kind))
	}
	var windows []core.Widget
	for _, n := range trafficWindows {
		label := fmt.Sprint(n)
		if n == trafficWindows[len(trafficWindows)-1] {
			label = groupDigits(float64(n)) + " ticks"
		}
		windows = append(windows, widgets.TextSegment(th, label, e.window == n, func() { e.setTick(n) }, widgets.CompactSegment))
	}
	rows := []core.Widget{widgets.SegmentGroup(th, windows...)}
	for _, r := range spec {
		if r.kind == "" {
			rows = append(rows, basic.Text{Content: r.label, Style: caption.WithWeight(600).WithColor(sty.Text.Secondary)})
			continue
		}
		v := rate(r.kind)
		bar := basic.SizedBox{Height: sty.Metrics.GaugeHeight, Child: control.CustomPaint{Painter: gaugeTrack{float32(v / top), r.ink, sty.Gauge.Track}}}
		rows = append(rows, basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
			basic.SizedBox{Width: ledgerLabelWidth, Child: basic.Text{Content: r.label, Style: caption.WithColor(sty.Text.Secondary).WithMaxLines(1)}},
			basic.Expanded{Child: bar},
			basic.SizedBox{Width: ledgerValueWidth, Child: basic.Align{Alignment: layout.AlignCenterRight, Child: basic.Text{Content: fmt.Sprintf("%.1f/t", v), Style: caption.WithColor(sty.Text.Primary)}}},
		}})
	}
	rows = append(rows, widgets.Divider(th))
	for _, st := range e.stock(sty, span) {
		rows = append(rows, basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: basic.Text{Content: st.label, Style: caption.WithColor(sty.Text.Secondary)}},
			basic.Text{Content: st.value, Style: caption.WithColor(st.ink)},
		}})
	}
	if e.data.Span < e.window {
		rows = append(rows, widgets.Muted(th, fmt.Sprintf("%s ticks recorded so far", groupDigits(float64(e.data.Span)))))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space4, Children: rows}
}

// ledgerStat is a row under the ledger's bars: a label and its value in ink.
type ledgerStat struct {
	label, value string
	ink          geom.Color
}

// stock is where the room's res is now: the storage and its trend over the window, then for
// energy the extensions full, for a mineral or compound the terminal and the labs holding it,
// and what lies on the ground.
func (e energyLedger) stock(sty *viewerStyle, span int) []ledgerStat {
	var out []ledgerStat
	if e.data.HasStorage {
		start, end := e.data.Stored(e.res)
		trend := float64(end-start) / float64(span)
		st := ledgerStat{"Storage", kilo(end), sty.Text.Primary}
		switch {
		case trend > 0:
			st.value, st.ink = fmt.Sprintf("%s  ▲ %+.1f/t", st.value, trend), sty.Status.Success
		case trend < 0:
			st.value, st.ink = fmt.Sprintf("%s  ▼ %+.1f/t", st.value, trend), sty.Status.Danger
		}
		out = append(out, st)
	}
	if e.res == engine.ResourceEnergy {
		if full, extensions, _ := roomEnergyStock(e.objs); extensions > 0 {
			out = append(out, ledgerStat{"Extensions", fmt.Sprintf("%d / %d full", full, extensions), sty.Text.Primary})
		}
	} else {
		terminal, holding, labs := resourceHeld(e.objs, e.res)
		if terminal >= 0 {
			out = append(out, ledgerStat{"Terminal", kilo(terminal), sty.Text.Primary})
		}
		if labs > 0 {
			out = append(out, ledgerStat{"Labs", fmt.Sprintf("%d of %d holding %s", holding, labs, e.res), sty.Text.Primary})
		}
	}
	return append(out, ledgerStat{"On the ground", kilo(groundOf(e.objs, e.res)), sty.Text.Primary})
}

// resourceHeld is the terminal's res (-1 for no terminal), and how many of the room's labs hold
// res of how many.
func resourceHeld(objs []screeps.RoomObject, res string) (terminal, holding, labs int) {
	terminal = -1
	for _, o := range objs {
		n, _ := intField(o.Store, res)
		switch o.Type {
		case "terminal":
			terminal = n
		case "lab":
			labs++
			if n > 0 {
				holding++
			}
		}
	}
	return terminal, holding, labs
}

// energySummary sums the Resources layer up in its folded card: res in and out per tick over
// the window.
func energySummary(data lua.RoomEnergy, res string) string {
	span := float64(max(data.Span, 1))
	sums := ledgerSums(data.Flows, res)
	var in, out int
	for _, r := range ledgerRows(res, style.Energy{}) {
		switch r.kind {
		case "":
		case engine.FlowHarvest, engine.FlowBuy, engine.FlowReceive, engine.FlowProduce:
			in += sums[r.kind]
		default:
			out += sums[r.kind]
		}
	}
	prefix := ""
	if res != engine.ResourceEnergy {
		prefix = res + " "
	}
	return fmt.Sprintf("%sin %.1f/t · out %.1f/t", prefix, float64(in)/span, float64(out)/span)
}

// energyLayer hands the painter the Energy layer and returns its ledger, or
// nil when the layer is off.
func (s *worldPaneState) energyLayer(th *theme.Theme) core.Widget {
	l := &s.layers
	s.painter.Energy = nil
	if !l.energy || s.session.localRunner == nil {
		return nil
	}
	sty := styleOf(th)
	pal := sty.Energy
	marker := func(fromType string) (iconSpec, bool) {
		spec, ok := entityIcon(th, fromType)
		if ok {
			spec.path = spec.path.Scaled(iso.PingIconSize / 24.0)
		}
		return spec, ok
	}
	res := l.resource()
	flows := flowsOfResource(l.energyData.Flows, res)
	s.painter.Energy = &iso.Energy{
		Fills:  energyFills(s.snap.Objects),
		Arrows: energyArrows(flows, l.energyData.Span, l.energyData.End, pal, marker),
		Full:   pal.Full, Empty: pal.Empty, Track: pal.Track,
		Surface: sty.Surface.Panel, Border: sty.Surface.Border,
	}
	if res != engine.ResourceEnergy {
		ink := iso.MineralColor(res)
		s.painter.Energy.Fills, s.painter.Energy.Full = resourceFills(s.snap.Objects, res), ink
		for i := range s.painter.Energy.Arrows {
			s.painter.Energy.Arrows[i].Color = ink
		}
	}
	return energyLedger{room: s.snap.Room, res: res, data: l.energyData, window: l.energyWindow(), objs: s.snap.Objects, setTick: func(n int) {
		s.update(func() { l.energyTicks = n; s.refreshLayers(time.Now()) })
		s.persist()
	}}
}
