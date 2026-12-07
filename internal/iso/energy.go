package iso

import (
	"math"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// Energy is the Energy layer of the room in view: a ring around each energy
// store on its tile, filled by how full it is, and arrows on the ground for
// where energy went, each as wide as its rate. The map under it dims.
type Energy struct {
	Fills  []EnergyFill
	Arrows []EnergyArrow
	// Full is a full ring's colour, Empty an empty one's, and Track the ring
	// under the fill.
	Full, Empty, Track geom.Color
	// Surface and Border are the chips' that mark where an arrow from a pile,
	// tombstone or ruin starts.
	Surface, Border geom.Color
}

// EnergyFill is a store on (X, Y) holding Used of Cap energy.
type EnergyFill struct {
	X, Y      int
	Used, Cap int
}

// EnergyArrow is energy going from one point of the room to another at Rate
// a tick. Fade, from ArrowFadeFloor to 1, dims an arrow whose energy last
// moved long ago in the window. Marker, an icon sized like a ping's
// (PingIconSize), marks where it starts in a chip of MarkerColor, for a start
// that may be gone: a pile, tombstone or ruin.
type EnergyArrow struct {
	FromX, FromY, ToX, ToY float32
	Rate                   float32
	Color                  geom.Color
	Fade                   float32
	Marker                 *paint.Path
	MarkerColor            geom.Color
}

// ArrowFadeFloor is how far an arrow whose energy last moved at the start of
// the window fades.
const ArrowFadeFloor = 0.2

// energyDim darkens the map under the Energy layer.
var energyDim = geom.RGBA(0.03, 0.04, 0.06, 0.22)

// ArrowWidth is an arrow's stroke width for rate energy a tick.
func ArrowWidth(rate float32) float32 {
	return min(1.2+1.6*float32(math.Sqrt(float64(max(rate, 0)))), 7)
}

// drawEnergy draws the Energy layer, above the map's objects.
func (f *renderFrame) drawEnergy() {
	e := f.p.Energy
	if e == nil {
		return
	}
	f.cv.DrawRect(geom.Rect{W: f.sz.W, H: f.sz.H}, paint.Paint{Color: energyDim})
	for _, fl := range e.Fills {
		f.drawFillRing(e, fl)
	}
	for _, a := range e.Arrows {
		f.drawEnergyArrow(a)
	}
	for _, a := range e.Arrows {
		if a.Marker != nil {
			f.drawArrowMarker(e, a)
		}
	}
}

// fillRingInset is how far a ring sits inside its tile's edge.
const fillRingInset = 0.08

// drawFillRing outlines a store's tile and fills the outline around from one
// corner by how full the store is; an empty store's tile tints red.
func (f *renderFrame) drawFillRing(e *Energy, fl EnergyFill) {
	w := max(1.5, 0.9*f.cam.Zoom)
	f.tileDiamond(fl.X, fl.Y, fillRingInset)
	if fl.Used <= 0 {
		tint := e.Empty
		tint.A = 0.18
		f.cv.DrawPath(&f.path, paint.Paint{Color: tint})
		f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: w, Color: e.Track}})
		return
	}
	f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: w, Color: e.Track}})
	frac := float32(1)
	if fl.Cap > 0 {
		frac = geom.Clamp32(float32(fl.Used)/float32(fl.Cap), 0, 1)
	}
	tx, ty := float32(fl.X), float32(fl.Y)
	r := 0.5 - float32(fillRingInset)
	corners := [5][2]float32{{tx - r, ty - r}, {tx + r, ty - r}, {tx + r, ty + r}, {tx - r, ty + r}, {tx - r, ty - r}}
	f.path.Reset()
	f.path.MoveTo(f.tilePoint(corners[0][0], corners[0][1]))
	left := frac * 4
	for i := 1; i <= 4 && left > 0; i++ {
		t := min(left, 1)
		a, b := corners[i-1], corners[i]
		f.path.LineTo(f.tilePoint(a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t))
		left -= t
	}
	f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: w + 0.5, Color: e.Full}})
}

// Arrows leave arrowStart tiles from where they start and stop arrowEnd
// short of where they end, and bow out by arrowBow of their length.
const (
	arrowStart = 0.3
	arrowEnd   = 0.5
	arrowBow   = 0.18
)

// drawEnergyArrow draws a curved arrow on the ground with its head at the
// end.
func (f *renderFrame) drawEnergyArrow(a EnergyArrow) {
	dx, dy := a.ToX-a.FromX, a.ToY-a.FromY
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n <= arrowStart+arrowEnd {
		return
	}
	ux, uy := dx/n, dy/n
	x0, y0 := f.tilePoint(a.FromX+ux*arrowStart, a.FromY+uy*arrowStart)
	x1, y1 := f.tilePoint(a.ToX-ux*arrowEnd, a.ToY-uy*arrowEnd)
	sx, sy := x1-x0, y1-y0
	cx, cy := (x0+x1)/2-sy*arrowBow, (y0+y1)/2+sx*arrowBow
	width := ArrowWidth(a.Rate) * min(max(f.cam.Zoom, 0.6), 1.6)
	fade := geom.Clamp32(a.Fade, ArrowFadeFloor, 1)
	col := a.Color
	col.A = 0.9 * fade
	f.path.Reset()
	f.path.MoveTo(x0, y0)
	f.path.QuadTo(cx, cy, x1, y1)
	f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: width, Color: col}})
	// The head points along the curve's last tangent, from the control point.
	hx, hy := x1-cx, y1-cy
	hn := float32(math.Hypot(float64(hx), float64(hy)))
	if hn == 0 {
		return
	}
	hx, hy = hx/hn, hy/hn
	size := 3 + 1.6*width
	f.path.Reset()
	f.path.MoveTo(x1+hx*size*0.6, y1+hy*size*0.6)
	f.path.LineTo(x1-hx*size*0.6-hy*size*0.55, y1-hy*size*0.6+hx*size*0.55)
	f.path.LineTo(x1-hx*size*0.6+hy*size*0.55, y1-hy*size*0.6-hx*size*0.55)
	f.path.Close()
	col.A = fade
	f.cv.DrawPath(&f.path, paint.Paint{Color: col})
}

// drawArrowMarker draws the chip marking where an arrow starts, centred on
// its starting tile, faded with the arrow.
func (f *renderFrame) drawArrowMarker(e *Energy, a EnergyArrow) {
	fade := geom.Clamp32(a.Fade, ArrowFadeFloor, 1)
	x, y := f.tilePoint(a.FromX, a.FromY)
	const pad = 2
	side := float32(PingIconSize + 2*pad)
	box := geom.Rect{X: -side / 2, Y: -side / 2, W: side, H: side}
	surface, border, ink := e.Surface, mix(e.Border, a.MarkerColor, 0.6), a.MarkerColor
	surface.A *= fade
	border.A = 0.9 * fade
	ink.A *= fade
	f.cv.Save()
	f.cv.Translate(x, y)
	f.cv.Scale(min(max(f.cam.Zoom, 0.8), pingMaxScale))
	f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Color: surface})
	f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Stroke: &paint.Stroke{Width: 1, Color: border}})
	f.cv.Translate(box.X+pad, box.Y+pad)
	f.cv.DrawPath(a.Marker, paint.Paint{Color: ink})
	f.cv.Restore()
}
