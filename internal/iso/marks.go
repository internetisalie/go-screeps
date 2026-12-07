package iso

import (
	"math"

	"github.com/bankai-tensei/gowaku/paint"
)

// Marks are what the viewer draws for the selection, in tiles of the room in
// view: the selected creep's path ahead, range outlines around the selected
// tile, and a ruler from it. The page sets them while it builds; text labels
// for them are widgets above the map.
type Marks struct {
	// Path is the tiles the selected creep will step on, in order. The last
	// one gets a hollow marker.
	Path [][2]int
	// Rings are ranges outlined around the selected tile: the first solid,
	// the others dashed.
	Rings []int
	// Ruler, when set, is the tile a dashed line runs to from the selected tile.
	Ruler *[2]int
}

const markRGB = 0x4fc3f7 // the selection's cyan

// tilePoint is the screen point of a tile's centre (or any grid point) of the
// room in view.
func (f *renderFrame) tilePoint(gx, gy float32) (float32, float32) {
	rx, ry := rotateYawF(gx, gy, f.cosY, f.sinY)
	return f.originX + (rx-ry)*f.halfW, f.originY + (rx+ry)*f.halfH
}

// dashTo adds a dashed line from (x1, y1) to (x2, y2) to the path, in dashes
// of dash and gaps of gap pixels.
func dashTo(p *paint.Path, x1, y1, x2, y2, dash, gap float32) {
	dx, dy := x2-x1, y2-y1
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length == 0 {
		return
	}
	ux, uy := dx/length, dy/length
	for at := float32(0); at < length; at += dash + gap {
		end := min(at+dash, length)
		p.MoveTo(x1+ux*at, y1+uy*at)
		p.LineTo(x1+ux*end, y1+uy*end)
	}
}

// drawGroundMarks draws the path and range outlines over the ground and
// roads, under the objects.
func (f *renderFrame) drawGroundMarks() {
	m := f.p.Marks
	sel := f.cam.SelectedX >= 0 && f.cam.SelectedX < GridSize && f.cam.SelectedY >= 0 && f.cam.SelectedY < GridSize
	if sel {
		sx, sy := float32(f.cam.SelectedX), float32(f.cam.SelectedY)
		for i, r := range m.Rings {
			e := float32(r) + 0.5
			corners := [4][2]float32{{sx - e, sy - e}, {sx + e, sy - e}, {sx + e, sy + e}, {sx - e, sy + e}}
			f.path.Reset()
			for c := range corners {
				x1, y1 := f.tilePoint(corners[c][0], corners[c][1])
				x2, y2 := f.tilePoint(corners[(c+1)%4][0], corners[(c+1)%4][1])
				if i == 0 {
					if c == 0 {
						f.path.MoveTo(x1, y1)
					}
					f.path.LineTo(x2, y2)
				} else {
					dashTo(&f.path, x1, y1, x2, y2, 4*f.cam.Zoom, 3*f.cam.Zoom)
				}
			}
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1, Color: hexAlpha(markRGB, 0.55)}})
		}
	}
	if len(m.Path) == 0 {
		return
	}
	dot := max(1.8, 0.13*f.halfW)
	for _, t := range m.Path[:len(m.Path)-1] {
		x, y := f.tilePoint(float32(t[0]), float32(t[1]))
		drawIsoEllipse(f.cv, &f.path, x, y, dot, dot*0.6, hexAlpha(markRGB, 0.9), nil)
	}
	end := m.Path[len(m.Path)-1]
	ex, ey := float32(end[0]), float32(end[1])
	f.path.Reset()
	for i, c := range [4][2]float32{{ex - 0.3, ey - 0.3}, {ex + 0.3, ey - 0.3}, {ex + 0.3, ey + 0.3}, {ex - 0.3, ey + 0.3}} {
		x, y := f.tilePoint(c[0], c[1])
		if i == 0 {
			f.path.MoveTo(x, y)
		} else {
			f.path.LineTo(x, y)
		}
	}
	f.path.Close()
	f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: hexAlpha(markRGB, 0.95)}})
}

// drawRuler draws the ruler above everything, so objects on the way do not
// hide it.
func (f *renderFrame) drawRuler() {
	r := f.p.Marks.Ruler
	if r == nil || f.cam.SelectedX < 0 || f.cam.SelectedY < 0 {
		return
	}
	x1, y1 := f.tilePoint(float32(f.cam.SelectedX), float32(f.cam.SelectedY))
	x2, y2 := f.tilePoint(float32(r[0]), float32(r[1]))
	f.path.Reset()
	dashTo(&f.path, x1, y1, x2, y2, 5, 4)
	f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.2, Color: hexAlpha(0xffffff, 0.85)}})
}
