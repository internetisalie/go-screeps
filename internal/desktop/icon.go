package desktop

import (
	"image"
	"image/color"
	"math"
)

// IconSizes are the sizes the window is given its icon in; the desktop scales each size it
// wants from the smallest of these at least as large.
var IconSizes = []int{16, 32, 48, 64, 128, 256}

// Icon colours: the home bot's emblem, a blue isometric cube, on a dark tile.
var (
	tile  = color.NRGBA{0x0f, 0x1b, 0x2d, 0xff}
	top   = color.NRGBA{0x7d, 0xd3, 0xfc, 0xff}
	left  = color.NRGBA{0x25, 0x63, 0xeb, 0xff}
	right = color.NRGBA{0x1e, 0x3a, 0x8a, 0xff}
)

// Icon geometry, as fractions of the side.
const (
	margin  = 0.06 // around the tile
	radius  = 0.20 // of the tile's corners
	cube    = 0.32 // from the cube's centre to each of its corners
	samples = 4    // per pixel, each way
)

type point struct{ x, y float64 }

// The cube's faces, each a convex quadrilateral listed clockwise on screen.
var faces = func() []struct {
	quad [4]point
	col  color.NRGBA
} {
	dx, dy := cube*math.Sqrt(3)/2, cube/2
	c := point{0.5, 0.5}
	n, s := point{c.x, c.y - cube}, point{c.x, c.y + cube}
	nw, ne := point{c.x - dx, c.y - dy}, point{c.x + dx, c.y - dy}
	sw, se := point{c.x - dx, c.y + dy}, point{c.x + dx, c.y + dy}
	return []struct {
		quad [4]point
		col  color.NRGBA
	}{
		{[4]point{n, ne, c, nw}, top},
		{[4]point{nw, c, s, sw}, left},
		{[4]point{c, ne, se, s}, right},
	}
}()

// Icon draws the application's icon, size pixels square: a rounded tile with an isometric cube
// on it. Each pixel averages samples×samples points, so the edges are smooth at every size.
func Icon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			var r, g, b, a float64
			for sy := range samples {
				for sx := range samples {
					u := (float64(x) + (float64(sx)+0.5)/samples) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)/samples) / float64(size)
					c := iconAt(u, v)
					w := float64(c.A) / 255
					r += float64(c.R) * w
					g += float64(c.G) * w
					b += float64(c.B) * w
					a += w
				}
			}
			n := float64(samples * samples)
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(math.Round(r / a)), G: uint8(math.Round(g / a)), B: uint8(math.Round(b / a)),
					A: uint8(math.Round(255 * a / n)),
				})
			}
		}
	}
	return img
}

// iconAt is the colour of the icon at (u, v), each from 0 to 1 across the side.
func iconAt(u, v float64) color.NRGBA {
	if !inTile(u, v) {
		return color.NRGBA{}
	}
	for _, f := range faces {
		if inQuad(f.quad, point{u, v}) {
			return f.col
		}
	}
	return tile
}

// inQuad reports whether p is inside the convex quadrilateral q, listed clockwise on screen.
func inQuad(q [4]point, p point) bool {
	for i := range q {
		a, b := q[i], q[(i+1)%4]
		if (b.x-a.x)*(p.y-a.y)-(b.y-a.y)*(p.x-a.x) < 0 {
			return false
		}
	}
	return true
}

// inTile reports whether (u, v) is inside the rounded tile.
func inTile(u, v float64) bool {
	lo, hi := margin, 1-margin
	if u < lo || u > hi || v < lo || v > hi {
		return false
	}
	// Distance into each corner's square; inside the tile unless beyond the corner's arc.
	cx := max(lo+radius-u, u-(hi-radius), 0)
	cy := max(lo+radius-v, v-(hi-radius), 0)
	return cx*cx+cy*cy <= radius*radius
}
