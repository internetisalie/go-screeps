package iso

import (
	"strconv"
	"time"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// A structure of the room in view that is repaired or hit shows its hits for
// HPLinger after the last change, then fades over hpFade: a bar, green while
// repaired and red while hit, or for a wall or rampart, whose hits run to
// millions, a figure with an arrow. Each hit also floats its damage up from
// the structure over hitLife, at most maxHitNumbers at once.
const (
	HPLinger      = 2 * time.Second
	hpFade        = 500 * time.Millisecond
	hitLife       = 1200 * time.Millisecond
	hitRise       = 18 // pixels a damage number rises over hitLife
	maxHitNumbers = 12
	// massReach is rangedMassAttack's range.
	massReach = 3
)

// hpWatch follows the hits of the structures of the room in view from tick to
// tick.
type hpWatch struct {
	room    string
	tick    int64
	hits    map[string]int // by structure ID, as of tick
	marks   map[string]hpMark
	numbers []hitNumber
}

// hpMark is a structure's last change of hits: when, and whether it was hit.
type hpMark struct {
	at  time.Time
	hit bool
}

// hitNumber is the damage a structure on (x, y) took in a tick.
type hitNumber struct {
	x, y, amount int
	born         time.Time
}

// hasStructureHits reports whether obj is a structure with hits.
func hasStructureHits(o screeps.RoomObject) bool {
	return o.HitsMax > 0 && o.Type != "creep" && o.Type != "powerCreep"
}

// isHitsFigure reports whether a structure of typ shows its hits as a figure
// rather than a bar.
func isHitsFigure(typ string) bool {
	return typ == "constructedWall" || typ == "rampart"
}

// attacks are the tiles attacked or dismantled in a tick, and the centres of
// its mass attacks.
type attacks struct {
	tiles map[[2]int]bool
	mass  [][2]int
}

// attacksIn are the attacks of snap's tick, from its objects' action logs.
func attacksIn(snap *screeps.RoomSnapshot) attacks {
	a := attacks{tiles: map[[2]int]bool{}}
	for _, o := range snap.Objects {
		al, _ := o.Raw["actionLog"].(map[string]any)
		for key, raw := range al {
			m, _ := raw.(map[string]any)
			x, okX := m["x"].(float64)
			y, okY := m["y"].(float64)
			if !okX || !okY {
				continue
			}
			switch key {
			case "attack", "rangedAttack", "dismantle":
				a.tiles[[2]int{int(x), int(y)}] = true
			case "rangedMassAttack":
				a.mass = append(a.mass, [2]int{int(x), int(y)})
			}
		}
	}
	return a
}

// reach reports whether an attack reached (x, y).
func (a attacks) reach(x, y int) bool {
	if a.tiles[[2]int{x, y}] {
		return true
	}
	for _, c := range a.mass {
		if max(abs(c[0]-x), abs(c[1]-y)) <= massReach {
			return true
		}
	}
	return false
}

// observe takes snap, the room in view, at now: a structure whose hits rose
// since the last tick was repaired, and one whose hits fell where something
// attacked was hit. A fall with no attack is decay, and shows nothing.
func (w *hpWatch) observe(snap *screeps.RoomSnapshot, now time.Time) {
	if snap.Room != w.room || snap.GameTime < w.tick {
		*w = hpWatch{room: snap.Room, marks: map[string]hpMark{}}
	}
	if w.hits != nil && snap.GameTime == w.tick {
		return
	}
	first := w.hits == nil
	w.tick = snap.GameTime
	attacked := attacksIn(snap)
	seen := make(map[string]int, len(w.hits))
	for _, o := range snap.Objects {
		if !hasStructureHits(o) {
			continue
		}
		seen[o.ID] = o.Hits
		prev, ok := w.hits[o.ID]
		switch {
		case first || !ok || prev == o.Hits:
		case o.Hits > prev:
			w.marks[o.ID] = hpMark{at: now}
		case attacked.reach(o.X, o.Y):
			w.marks[o.ID] = hpMark{at: now, hit: true}
			w.addNumber(hitNumber{x: o.X, y: o.Y, amount: prev - o.Hits, born: now})
		}
	}
	w.hits = seen
	for id, m := range w.marks {
		if _, ok := seen[id]; !ok || now.Sub(m.at) >= HPLinger+hpFade {
			delete(w.marks, id)
		}
	}
}

// addNumber adds n, dropping expired numbers and, past maxHitNumbers, the
// oldest.
func (w *hpWatch) addNumber(n hitNumber) {
	live := w.numbers[:0]
	for _, old := range w.numbers {
		if n.born.Sub(old.born) < hitLife {
			live = append(live, old)
		}
	}
	if len(live) >= maxHitNumbers {
		live = append(live[:0], live[len(live)-maxHitNumbers+1:]...)
	}
	live = append(live, n)
	w.numbers = live
}

// live reports whether a bar, figure or number is still showing at now.
func (w *hpWatch) live(now time.Time) bool {
	for _, m := range w.marks {
		if now.Sub(m.at) < HPLinger+hpFade {
			return true
		}
	}
	for _, n := range w.numbers {
		if now.Sub(n.born) < hitLife {
			return true
		}
	}
	return false
}

// HPLive reports whether a structure's hits are still showing at now, so the
// page keeps drawing frames.
func (p *Painter) HPLive(now time.Time) bool { return !p.HideHPBars && p.hp.live(now) }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// hitsFigure writes hits, or damage, short: 950, 38K, 4.2M.
func hitsFigure(hits int) string {
	switch {
	case hits >= 1_000_000:
		return strconv.FormatFloat(float64(hits)/1e6, 'f', 1, 64) + "M"
	case hits >= 10_000:
		return strconv.Itoa(hits/1000) + "K"
	}
	return strconv.Itoa(hits)
}

var (
	hpRepairColor = geom.Hex(0x66bb6a)
	hpLowColor    = geom.Hex(0xffb74d)
	hpHitColor    = geom.Hex(0xef5350)
	hpTrack       = geom.Hex(0x1a2228)
	hpPill        = geom.RGBA(0.06, 0.08, 0.10, 0.85)
)

// drawStructureHP draws the bars, figures and damage numbers of the room in
// view's structures that were repaired or hit lately.
func (f *renderFrame) drawStructureHP() {
	now := time.Now()
	f.p.hp.observe(f.snap, now)
	if f.p.HideHPBars || !f.p.hp.live(now) {
		return
	}
	tops := f.tileTops()
	for _, o := range f.snap.Objects {
		m, ok := f.p.hp.marks[o.ID]
		if !ok || !hasStructureHits(o) {
			continue
		}
		age := now.Sub(m.at)
		if age >= HPLinger+hpFade {
			continue
		}
		fade := min(1, float32(HPLinger+hpFade-age)/float32(hpFade))
		col := hpRepairColor
		if m.hit {
			col = hpHitColor
		}
		cx, cy := f.tilePoint(float32(o.X), float32(o.Y))
		top := cy - tops[[2]int{o.X, o.Y}] - 5*f.cam.Zoom
		if isHitsFigure(o.Type) && f.p.HPLabels != nil && f.p.HPLabels.Shaper != nil {
			f.drawHitsFigure(o.Hits, m.hit, cx, top, col, fade)
			continue
		}
		ratio := geom.Clamp32(float32(o.Hits)/float32(o.HitsMax), 0, 1)
		if !m.hit && ratio < 0.35 {
			col = hpLowColor
		}
		barW, barH := f.halfW*1.1, max(float32(2), 2.5*f.cam.Zoom)
		track := hpTrack
		track.A *= fade
		col.A *= fade
		f.cv.DrawRect(geom.Rect{X: cx - barW/2, Y: top, W: barW, H: barH}, paint.Paint{Color: track})
		f.cv.DrawRect(geom.Rect{X: cx - barW/2, Y: top, W: barW * ratio, H: barH}, paint.Paint{Color: col})
	}
	f.drawHitNumbers(now, tops)
}

// tileTops are how far above its centre each tile of the room in view with a bar, figure or
// number reaches as drawn, the stack of objects on it or the tile itself, for those to clear it.
func (f *renderFrame) tileTops() map[[2]int]float32 {
	tops := map[[2]int]float32{}
	for _, o := range f.snap.Objects {
		if _, ok := f.p.hp.marks[o.ID]; ok {
			tops[[2]int{o.X, o.Y}] = 0
		}
	}
	for _, n := range f.p.hp.numbers {
		tops[[2]int{n.x, n.y}] = 0
	}
	for t := range tops {
		top, _ := stackTop(tileObjects(f.snap, t[0], t[1]), f.cam.Zoom)
		tops[t] = max(top, f.halfH) // over a rampart or road, clear of the tile
	}
	return tops
}

// drawHitsFigure draws a wall's or rampart's hits in a pill centred on cx with
// its bottom at bottom, and an arrow up for repair or down for a hit.
func (f *renderFrame) drawHitsFigure(hits int, hit bool, cx, bottom float32, col geom.Color, fade float32) {
	l := f.p.HPLabels.Get(hitsFigure(hits))
	sz := l.Size()
	const pad, arrow, gap = 4, 6, 3
	w := sz.W + gap + arrow + 2*pad
	box := geom.Rect{X: cx - w/2, Y: bottom - sz.H - 2, W: w, H: sz.H + 2}
	pill := hpPill
	pill.A *= fade
	col.A *= fade
	f.cv.DrawRRect(geom.RRectAll(box, 3), paint.Paint{Color: pill})
	f.cv.DrawText(l, geom.Offset{X: box.X + pad, Y: box.Y + box.H/2}, paint.TextAnchor{X: 0, Y: 0.5}, col)
	ax, ay := box.X+pad+sz.W+gap+arrow/2, box.Y+box.H/2
	f.path.Reset()
	if hit {
		f.path.MoveTo(ax-arrow/2, ay-arrow/3)
		f.path.LineTo(ax+arrow/2, ay-arrow/3)
		f.path.LineTo(ax, ay+arrow/2)
	} else {
		f.path.MoveTo(ax-arrow/2, ay+arrow/3)
		f.path.LineTo(ax+arrow/2, ay+arrow/3)
		f.path.LineTo(ax, ay-arrow/2)
	}
	f.path.Close()
	f.cv.DrawPath(&f.path, paint.Paint{Color: col})
}

// drawHitNumbers floats each hit's damage up from above its structure,
// fading over the second half of hitLife.
func (f *renderFrame) drawHitNumbers(now time.Time, tops map[[2]int]float32) {
	if f.p.HPLabels == nil || f.p.HPLabels.Shaper == nil {
		return
	}
	for _, n := range f.p.hp.numbers {
		age := now.Sub(n.born)
		if age < 0 || age >= hitLife {
			continue
		}
		t := float32(age) / float32(hitLife)
		col := hpHitColor
		col.A = min(1, 2*(1-t))
		cx, cy := f.tilePoint(float32(n.x), float32(n.y))
		y := cy - tops[[2]int{n.x, n.y}] - 12*f.cam.Zoom - 6 - hitRise*t
		f.cv.DrawText(f.p.HPLabels.Get("−"+hitsFigure(n.amount)), geom.Offset{X: cx, Y: y}, paint.TextAnchor{X: 0.5, Y: 1}, col)
	}
}
