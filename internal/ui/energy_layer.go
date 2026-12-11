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

// arrowKinds are the flows the Energy layer draws.
var arrowKinds = map[string]bool{engine.FlowHarvest: true, engine.FlowMove: true, engine.FlowUpgrade: true, engine.FlowBuild: true, engine.FlowRepair: true}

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

// energyLedger is the Energy layer's card body: where the room's energy came
// from and went over the window, and where it is now.
type energyLedger struct {
	core.StatelessBase
	room    string
	data    lua.RoomEnergy
	window  int
	objs    []screeps.RoomObject
	setTick func(int)
}

// ledgerSums are a window's energy by flow kind.
func ledgerSums(flows []lua.WindowFlow) map[string]int {
	sums := map[string]int{}
	for _, f := range flows {
		sums[f.Kind] += f.Amount
	}
	return sums
}

// roomEnergyStock is what the room holds now: extensions full of all, and
// energy on the ground.
func roomEnergyStock(objs []screeps.RoomObject) (full, extensions, ground int) {
	for _, o := range objs {
		switch o.Type {
		case "extension":
			extensions++
			used, _ := intField(o.Store, "energy")
			if c := storeCapacity(o, 0); c > 0 && used >= c {
				full++
			}
		case "resource":
			if rt, _ := o.Raw["resourceType"].(string); rt == engine.ResourceEnergy {
				n, _ := intField(o.Raw, "amount")
				ground += n
			}
		}
	}
	return full, extensions, ground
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

func (e energyLedger) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	pal := sty.Energy
	span := max(e.data.Span, 1)
	sums := ledgerSums(e.data.Flows)
	rate := func(kind string) float64 { return float64(sums[kind]) / float64(span) }
	caption := th.Text.Caption
	top := 0.1
	for _, k := range []string{engine.FlowHarvest, engine.FlowUpgrade, engine.FlowSpawn, engine.FlowBuild, engine.FlowRepair, engine.FlowTower} {
		top = max(top, rate(k))
	}
	line := func(label, kind string, c geom.Color) core.Widget {
		r := rate(kind)
		bar := basic.SizedBox{Height: sty.Metrics.GaugeHeight, Child: control.CustomPaint{Painter: gaugeTrack{float32(r / top), c, sty.Gauge.Track}}}
		return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
			basic.SizedBox{Width: ledgerLabelWidth, Child: basic.Text{Content: label, Style: caption.WithColor(sty.Text.Secondary).WithMaxLines(1)}},
			basic.Expanded{Child: bar},
			basic.SizedBox{Width: ledgerValueWidth, Child: basic.Align{Alignment: layout.AlignCenterRight, Child: basic.Text{Content: fmt.Sprintf("%.1f/t", r), Style: caption.WithColor(sty.Text.Primary)}}},
		}}
	}
	var windows []core.Widget
	for _, n := range trafficWindows {
		label := fmt.Sprint(n)
		if n == trafficWindows[len(trafficWindows)-1] {
			label = groupDigits(float64(n)) + " ticks"
		}
		windows = append(windows, widgets.TextSegment(th, label, e.window == n, func() { e.setTick(n) }, widgets.CompactSegment))
	}
	heading := func(s string) core.Widget {
		return basic.Text{Content: s, Style: caption.WithWeight(600).WithColor(sty.Text.Secondary)}
	}
	full, extensions, ground := roomEnergyStock(e.objs)
	rows := []core.Widget{
		widgets.SegmentGroup(th, windows...),
		heading("In"),
		line("harvest", engine.FlowHarvest, pal.Harvest),
		heading("Out"),
		line("upgrade", engine.FlowUpgrade, pal.Upgrade),
		line("spawn", engine.FlowSpawn, pal.Spawn),
		line("build", engine.FlowBuild, pal.Work),
		line("repair", engine.FlowRepair, pal.Work),
		line("towers", engine.FlowTower, pal.Tower),
		widgets.Divider(th),
	}
	stat := func(label, value string, ink geom.Color) core.Widget {
		return basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: basic.Text{Content: label, Style: caption.WithColor(sty.Text.Secondary)}},
			basic.Text{Content: value, Style: caption.WithColor(ink)},
		}}
	}
	if e.data.HasStorage {
		trend := float64(e.data.StorageEnd-e.data.StorageStart) / float64(span)
		value, ink := kilo(e.data.StorageEnd), sty.Text.Primary
		switch {
		case trend > 0:
			value, ink = fmt.Sprintf("%s  ▲ %+.1f/t", value, trend), sty.Status.Success
		case trend < 0:
			value, ink = fmt.Sprintf("%s  ▼ %+.1f/t", value, trend), sty.Status.Danger
		}
		rows = append(rows, stat("Storage", value, ink))
	}
	if extensions > 0 {
		rows = append(rows, stat("Extensions", fmt.Sprintf("%d / %d full", full, extensions), sty.Text.Primary))
	}
	rows = append(rows, stat("On the ground", kilo(ground), sty.Text.Primary))
	if e.data.Span < e.window {
		rows = append(rows, widgets.Muted(th, fmt.Sprintf("%s ticks recorded so far", groupDigits(float64(e.data.Span)))))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space4, Children: rows}
}

// energySummary sums the Energy layer up in its folded card: energy in and
// out per tick over the window.
func energySummary(data lua.RoomEnergy) string {
	span := float64(max(data.Span, 1))
	sums := ledgerSums(data.Flows)
	in := float64(sums[engine.FlowHarvest]) / span
	out := float64(sums[engine.FlowUpgrade]+sums[engine.FlowSpawn]+sums[engine.FlowBuild]+sums[engine.FlowRepair]+sums[engine.FlowTower]) / span
	return fmt.Sprintf("in %.1f/t · out %.1f/t", in, out)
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
	s.painter.Energy = &iso.Energy{
		Fills:  energyFills(s.snap.Objects),
		Arrows: energyArrows(l.energyData.Flows, l.energyData.Span, l.energyData.End, pal, marker),
		Full:   pal.Full, Empty: pal.Empty, Track: pal.Track,
		Surface: sty.Surface.Panel, Border: sty.Surface.Border,
	}
	return energyLedger{room: s.snap.Room, data: l.energyData, window: l.energyWindow(), objs: s.snap.Objects, setTick: func(n int) {
		s.update(func() { l.energyTicks = n; s.refreshLayers(time.Now()) })
		s.persist()
	}}
}
