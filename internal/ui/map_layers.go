package ui

import (
	"fmt"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// trafficWindows are the tick windows the Traffic legend offers; the middle
// one is the default.
var trafficWindows = []int{100, 300, 1000}

const defaultTrafficTicks = 300

// mapLayers are the Traffic, Event Pings and Energy layers, which only a
// local simulation can show: the runner counts traffic and energy flows and
// keeps the events.
type mapLayers struct {
	traffic      bool
	trafficTicks int
	counts       [roomTiles]uint16
	span, max    int // the ticks counted, and the most any tile got
	pings        bool
	shipments    bool // terminal transfers on the minimap
	energy       bool
	labs         bool // the Labs layer: its card, the room's lab pipelines
	factory      bool // the Factory layer: its card, the room's factory pipeline
	energyTicks  int
	energyRes    string         // the resource the Resources layer shows, "" for energy
	energyData   lua.RoomEnergy // the room in view's energy over the window
	energyRead   energyRead     // what energyData was read for
	fresh        []freshEvent   // events with a tile in the room in view, still fading
	lastEvent    uint64         // the newest event seen, so only later ones ping
	primed       bool           // lastEvent is set: events from before the view opened do not ping
	restores     uint64         // the world's restores when lastEvent was set
}

// energyRead is what the Energy layer's sums were read for: a room, a window
// and the tick they end at.
type energyRead struct {
	room   string
	window int
	tick   int64
}

type freshEvent struct {
	ev   engine.WorldEvent
	born time.Time
}

// ticks is the traffic window in use.
func (l *mapLayers) ticks() int {
	if l.trafficTicks <= 0 {
		return defaultTrafficTicks
	}
	return l.trafficTicks
}

// refreshLayers reads the traffic, the energy flows and the new events
// after a snapshot.
func (s *worldScene) refreshLayers(now time.Time) {
	l := &s.layers
	runner := s.session.localRunner
	if runner == nil {
		l.fresh, l.span, l.max, l.energyData, l.energyRead = nil, 0, 0, lua.RoomEnergy{}, energyRead{}
		return
	}
	if l.energy {
		// Only a new tick, room or window changes the sums.
		if read := (energyRead{s.snap.Room, l.energyWindow(), runner.LastFlowTick()}); read != l.energyRead {
			l.energyData, l.energyRead = runner.EnergyFlows(s.snap.Room, l.energyWindow()), read
		}
	} else {
		l.energyRead = energyRead{}
	}
	if l.traffic {
		l.counts, l.span = runner.Traffic(s.snap.Room, l.ticks())
		l.max = 0
		for _, n := range l.counts {
			l.max = max(l.max, int(n))
		}
	}
	kept := l.fresh[:0]
	for _, f := range l.fresh {
		if now.Sub(f.born) < iso.PingLife && f.ev.Room == s.snap.Room {
			kept = append(kept, f)
		}
	}
	l.fresh = kept
	world := runner.World()
	if r := world.Restores(); r != l.restores {
		// A restored save brings its own events back: none of them is new.
		l.restores, l.lastEvent, l.primed = r, 0, false
	}
	var pinged []engine.WorldEvent
	pinged, l.lastEvent, l.primed = newEvents(world.RecentEvents(0), l.lastEvent, l.primed, s.snap.Room)
	if l.pings {
		for _, ev := range pinged {
			l.fresh = append(l.fresh, freshEvent{ev: ev, born: now})
		}
	}
}

// newEvents picks from events, newest first, those after last with a tile in
// room, and returns the newest ID seen. Before the layer is primed it picks
// none, so events from before the view opened do not ping. A newest ID below
// last means the world was reset; the picking primes again from there.
func newEvents(events []engine.WorldEvent, last uint64, primed bool, room string) (picked []engine.WorldEvent, newest uint64, nowPrimed bool) {
	if len(events) > 0 && events[0].ID < last {
		last, primed = 0, false
	}
	newest = last
	for _, ev := range events {
		if ev.ID <= last {
			break
		}
		newest = max(newest, ev.ID)
		if primed && ev.HasTile && ev.Room == room {
			picked = append(picked, ev)
		}
	}
	return picked, newest, true
}

// paintLayers hands the painter this build's traffic and pings, the pings
// kept to the event feed's filter, and returns the Traffic legend, or nil.
func (s *worldPaneState) paintLayers(th *theme.Theme) core.Widget {
	l := &s.layers
	sty := styleOf(th)
	s.painter.Traffic = iso.Traffic{}
	s.paintReach(sty)
	s.paintPathCosts(sty)
	if l.traffic && s.session.localRunner != nil {
		s.painter.Traffic = iso.Traffic{Counts: &l.counts, Max: l.max, Colors: [3]geom.Color{sty.Traffic.Low, sty.Traffic.Mid, sty.Traffic.High}}
	}
	s.painter.Pings = s.painter.Pings[:0]
	for _, f := range l.fresh {
		if s.eventFilter != "" && f.ev.Kind != s.eventFilter {
			continue
		}
		spec, ok := eventIcon(th, f.ev.Kind)
		if !ok {
			continue
		}
		s.painter.Pings = append(s.painter.Pings, iso.Ping{
			X: f.ev.X, Y: f.ev.Y, Color: spec.color, Icon: spec.path.Scaled(iso.PingIconSize / 24.0),
			Surface: sty.Surface.Panel, Border: sty.Surface.Border, Born: f.born,
		})
	}
	if !l.traffic || s.session.localRunner == nil {
		return nil
	}
	return trafficLegend{layers: l, setTicks: func(n int) {
		s.update(func() { l.trafficTicks = n; s.refreshLayers(time.Now()) })
		s.persist()
	}}
}

// trafficLegend is the Traffic layer's card body: the tick window, chosen here, and the
// scale from no visits to the most any tile had.
type trafficLegend struct {
	core.StatelessBase
	layers   *mapLayers
	setTicks func(int)
}

func (t trafficLegend) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	l := t.layers
	var windows []core.Widget
	for _, n := range trafficWindows {
		label := fmt.Sprint(n)
		if n == trafficWindows[len(trafficWindows)-1] {
			label = groupDigits(float64(n)) + " ticks"
		}
		windows = append(windows, widgets.TextSegment(th, label, l.ticks() == n, func() { t.setTicks(n) }, widgets.CompactSegment))
	}
	scale := basic.SizedBox{Height: sty.Metrics.GaugeHeight, Child: control.CustomPaint{Painter: trafficScale{sty.Traffic.Low, sty.Traffic.Mid, sty.Traffic.High}}}
	top := fmt.Sprintf("%d visits", l.max)
	if l.max == 1 {
		top = "1 visit"
	}
	ends := basic.Row{Children: []core.Widget{widgets.Muted(th, "0"), basic.Expanded{Child: basic.SizedBox{}}, widgets.Muted(th, top)}}
	rows := []core.Widget{
		widgets.SegmentGroup(th, windows...),
		scale,
		ends,
	}
	if l.span < l.ticks() {
		rows = append(rows, widgets.Muted(th, fmt.Sprintf("%s ticks recorded so far", groupDigits(float64(l.span)))))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space6, Children: rows}
}

// trafficSummary sums the Traffic layer up in its folded card.
func trafficSummary(l *mapLayers) string {
	visits := fmt.Sprintf("max %d visits", l.max)
	if l.max == 1 {
		visits = "max 1 visit"
	}
	return fmt.Sprintf("%s ticks · %s", groupDigits(float64(l.ticks())), visits)
}

// trafficScale paints the Traffic layer's colour scale.
type trafficScale struct{ low, mid, high geom.Color }

func (p trafficScale) Paint(cv *paint.Canvas, sz geom.Size) {
	r := geom.Rect{W: sz.W, H: sz.H}
	cv.DrawRRect(geom.RRectAll(r, sz.H/2), paint.Paint{Gradient: &paint.Gradient{
		Kind: paint.GradientLinear, Start: geom.Offset{}, End: geom.Offset{X: sz.W},
		StopCount: 3,
		Stops:     [paint.MaxGradientStops]paint.GradientStop{{Offset: 0, Color: p.low}, {Offset: 0.5, Color: p.mid}, {Offset: 1, Color: p.high}},
	}})
}

// pingEvent flashes an event's tile again, from the start: the Event Feed
// calls it when the event is opened, so pressing a row shows where it
// happened, paused or not.
func (s *worldScene) pingEvent(ev engine.WorldEvent, now time.Time) {
	if !ev.HasTile || s.session.localRunner == nil {
		return
	}
	l := &s.layers
	kept := l.fresh[:0]
	for _, f := range l.fresh {
		if f.ev.ID != ev.ID {
			kept = append(kept, f)
		}
	}
	kept = append(kept, freshEvent{ev: ev, born: now})
	l.fresh = kept
	if s.wake != nil {
		s.wake()
	}
}
