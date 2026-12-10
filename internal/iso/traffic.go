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

// PingLife is how long an event's tile flashes: at full strength, then fading
// over the last PingFade.
const (
	PingLife = 5 * time.Second
	PingFade = 2 * time.Second
)

// pingRipple is how long each of a ping's two rings takes to spread out to
// pingReach tiles, the second starting pingRipple/3 after the first.
const (
	pingRipple = 1200 * time.Millisecond
	pingReach  = 2.5
)

// Ping flashes an event's tile of the room in view: rings spread from it, its
// outline and a chip with the event's icon above it stay, then fade out, over
// PingLife from Born.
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

// PingIconSize is the side of a ping's icon in its chip at zoom 1; the chip
// grows with the zoom, up to pingMaxScale times.
const (
	PingIconSize = 12
	pingMaxScale = 2.2
)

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
		fade := min(1, float32(PingLife-age)/float32(PingFade))
		for k := range 2 {
			t := float32(age-time.Duration(k)*pingRipple/3) / float32(pingRipple)
			if t <= 0 || t >= 1 {
				continue
			}
			ring := p.Color
			ring.A = 0.9 * (1 - t)
			f.tileDiamond(p.X, p.Y, -pingReach*t)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 2.5, Color: ring}})
		}
		fill, line := p.Color, p.Color
		fill.A, line.A = 0.35*fade, fade
		f.tileDiamond(p.X, p.Y, 0)
		f.cv.DrawPath(&f.path, paint.Paint{Color: fill})
		f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 2.5, Color: line}})
		if p.Icon != nil {
			f.drawPingChip(p, fade)
		}
	}
}

// drawPingChip floats a ping's icon chip just above its tile's top corner, or
// on the viewport's edge nearest the tile when that is off screen.
func (f *renderFrame) drawPingChip(p Ping, fade float32) {
	tx, ty := float32(p.X), float32(p.Y)
	top := float32(math.MaxFloat32)
	var topX float32
	for _, c := range [4][2]float32{{tx - 0.5, ty - 0.5}, {tx + 0.5, ty - 0.5}, {tx + 0.5, ty + 0.5}, {tx - 0.5, ty + 0.5}} {
		if px, py := f.tilePoint(c[0], c[1]); py < top {
			top, topX = py, px
		}
	}
	const pad, gap = 3, 4
	side := float32(PingIconSize + 2*pad)
	box := geom.Rect{X: -side / 2, Y: -gap - side, W: side, H: side}
	sc := min(max(f.cam.Zoom, 1), pingMaxScale)
	surface, ink := p.Surface, p.Color
	surface.A *= fade
	ink.A *= fade
	border := mix(p.Border, p.Color, 0.6)
	border.A = 0.9 * fade
	// An event off screen keeps its chip on the viewport's nearest edge.
	const margin = 6
	half, tall := side/2*sc, (gap+side)*sc
	topX = min(max(topX, margin+half), f.sz.W-margin-half)
	top = min(max(top, margin+tall), f.sz.H-margin)
	f.cv.Save()
	f.cv.Translate(topX, top)
	f.cv.Scale(sc)
	f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Color: surface})
	f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Stroke: &paint.Stroke{Width: 1, Color: border}})
	f.cv.Translate(box.X+pad, box.Y+pad)
	f.cv.DrawPath(p.Icon, paint.Paint{Color: ink})
	f.cv.Restore()
}

// TileTints shades the room in view tile by tile, for any layer that colours
// tiles by what it knows of them: the ground dimmed by Dim and each tile
// filled with its Tint, under the room's objects; then each tile outlined in
// its Outline above them, so a tile under a structure still shows.
// Transparent colours draw nothing.
type TileTints struct {
	Dim           geom.Color
	Tint, Outline [GridSize * GridSize]geom.Color
}

// tintLayers are the painter's TileTints layers that are set, bottom first.
func (f *renderFrame) tintLayers() []*TileTints {
	var out []*TileTints
	for _, t := range []*TileTints{f.p.Reach, f.p.PathCosts} {
		if t != nil {
			out = append(out, t)
		}
	}
	return out
}

// drawTileTints dims the ground and fills the tiles of each TileTints layer.
func (f *renderFrame) drawTileTints() {
	for _, tt := range f.tintLayers() {
		if tt.Dim.A > 0 {
			f.path.Reset()
			for i, c := range [4][2]float32{{-0.5, -0.5}, {GridSize - 0.5, -0.5}, {GridSize - 0.5, GridSize - 0.5}, {-0.5, GridSize - 0.5}} {
				px, py := f.tilePoint(c[0], c[1])
				if i == 0 {
					f.path.MoveTo(px, py)
				} else {
					f.path.LineTo(px, py)
				}
			}
			f.path.Close()
			f.cv.DrawPath(&f.path, paint.Paint{Color: tt.Dim})
		}
		for i, tint := range tt.Tint {
			if tint.A > 0 {
				f.tileDiamond(i%GridSize, i/GridSize, 0.04)
				f.cv.DrawPath(&f.path, paint.Paint{Color: tint})
			}
		}
	}
}

// drawTileOutlines outlines each TileTints layer's tiles above the room's
// objects.
func (f *renderFrame) drawTileOutlines() {
	for _, tt := range f.tintLayers() {
		for i, line := range tt.Outline {
			if line.A > 0 {
				f.tileDiamond(i%GridSize, i/GridSize, 0.06)
				f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: line}})
			}
		}
	}
}
