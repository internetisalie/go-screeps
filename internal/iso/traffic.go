package iso

import (
	"math"
	"time"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// Traffic is the Traffic layer: how many ticks creeps stood on each tile of
// the room in view, tinted from Colors[0] for one tick through Colors[1] to
// Colors[2] at Max, on a square-root scale.
type Traffic struct {
	Counts *[GridSize * GridSize]uint16
	Max    int
	Colors [3]geom.Color
}

// PingLife is how long an event's tile flashes.
const PingLife = 3 * time.Second

// Ping flashes an event's tile of the room in view: its outline and a chip
// with the event's icon above it, fading out over PingLife from Born.
type Ping struct {
	X, Y  int
	Color geom.Color
	// Icon is the event's icon, sized for the chip (PingIconSize) with its
	// origin at the top left.
	Icon *paint.Path
	// Surface and Border are the chip's.
	Surface, Border geom.Color
	Born            time.Time
}

// PingIconSize is the side of a ping's icon in its chip.
const PingIconSize = 12

// tileDiamond sets f.path to a tile's outline, inset by in tiles.
func (f *renderFrame) tileDiamond(x, y int, in float32) {
	tx, ty := float32(x), float32(y)
	e := 0.5 - in
	f.path.Reset()
	for i, c := range [4][2]float32{{tx - e, ty - e}, {tx + e, ty - e}, {tx + e, ty + e}, {tx - e, ty + e}} {
		px, py := f.tilePoint(c[0], c[1])
		if i == 0 {
			f.path.MoveTo(px, py)
		} else {
			f.path.LineTo(px, py)
		}
	}
	f.path.Close()
}

// mix blends a toward b by t in [0, 1].
func mix(a, b geom.Color, t float32) geom.Color {
	return geom.Color{R: a.R + (b.R-a.R)*t, G: a.G + (b.G-a.G)*t, B: a.B + (b.B-a.B)*t, A: a.A + (b.A-a.A)*t}
}

// drawTraffic tints the ground of the room in view by its traffic.
func (f *renderFrame) drawTraffic() {
	t := f.p.Traffic
	if t.Counts == nil || t.Max <= 0 {
		return
	}
	for i, n := range t.Counts {
		if n == 0 {
			continue
		}
		// On a square-root scale: a creep parked all window long sets Max,
		// and the roads should still read apart from one another.
		v := float32(math.Sqrt(min(float64(n)/float64(t.Max), 1)))
		c := mix(t.Colors[0], t.Colors[1], min(v*2, 1))
		if v > 0.5 {
			c = mix(t.Colors[1], t.Colors[2], (v-0.5)*2)
		}
		c.A = 0.2 + 0.45*v
		f.tileDiamond(i%GridSize, i/GridSize, 0.02)
		f.cv.DrawPath(&f.path, paint.Paint{Color: c})
	}
}

// PingsLive reports whether any ping is still fading at now, so the page
// keeps drawing frames.
func PingsLive(pings []Ping, now time.Time) bool {
	for _, p := range pings {
		if now.Sub(p.Born) < PingLife {
			return true
		}
	}
	return false
}

// drawPings flashes the tiles of fresh events, above everything.
func (f *renderFrame) drawPings() {
	now := time.Now()
	for _, p := range f.p.Pings {
		age := now.Sub(p.Born)
		if age >= PingLife || age < 0 {
			continue
		}
		fade := 1 - float32(age)/float32(PingLife)
		fill, line := p.Color, p.Color
		fill.A, line.A = 0.25*fade, 0.95*fade
		f.tileDiamond(p.X, p.Y, 0)
		f.cv.DrawPath(&f.path, paint.Paint{Color: fill})
		f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 2, Color: line}})
		if p.Icon == nil {
			continue
		}
		// The chip floats just above the tile's top corner.
		tx, ty := float32(p.X), float32(p.Y)
		top := float32(1e9)
		var topX float32
		for _, c := range [4][2]float32{{tx - 0.5, ty - 0.5}, {tx + 0.5, ty - 0.5}, {tx + 0.5, ty + 0.5}, {tx - 0.5, ty + 0.5}} {
			if px, py := f.tilePoint(c[0], c[1]); py < top {
				top, topX = py, px
			}
		}
		const pad, gap = 3, 4
		side := float32(PingIconSize + 2*pad)
		box := geom.Rect{X: topX - side/2, Y: top - gap - side, W: side, H: side}
		surface, border, ink := p.Surface, p.Border, p.Color
		surface.A *= fade
		border.A *= fade
		ink.A *= fade
		f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Color: surface})
		border = mix(border, p.Color, 0.6)
		border.A = 0.9 * fade
		f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Stroke: &paint.Stroke{Width: 1, Color: border}})
		f.cv.Save()
		f.cv.Translate(box.X+pad, box.Y+pad)
		f.cv.DrawPath(p.Icon, paint.Paint{Color: ink})
		f.cv.Restore()
	}
}
