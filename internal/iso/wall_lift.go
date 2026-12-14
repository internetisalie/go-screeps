package iso

import "math"

// wallTopPx is how high the terrain shader draws a natural wall tile's flat top, in pixels at
// zoom: its wallHeightU, (4 + 4·depth + jitter)·zoom, with depth as the texture carries it
// (wallDepth, at least 1) and the jitter its per-tile hash21. 0 off a wall, or off the room.
func wallTopPx(terrain string, x, y int, zoom float32) float32 {
	if x < 0 || x >= GridSize || y < 0 || y >= GridSize || len(terrain) < GridSize*GridSize {
		return 0
	}
	if c := terrain[y*GridSize+x]; c != '1' && c != '3' {
		return 0
	}
	d := float32(max(wallDepth(terrain, x, y), 1))
	jitter := (hash21(float32(x), float32(y)) - 0.5) * 0.9
	return (4 + 4*d + jitter) * zoom
}

// wallLiftAt is wallTopPx at a point between tiles, as a creep passes: blended over the four
// tiles round it, so that it climbs into a tunnel rather than jumping.
func wallLiftAt(terrain string, fx, fy, zoom float32) float32 {
	x0, y0 := float32(math.Floor(float64(fx))), float32(math.Floor(float64(fy)))
	tx, ty := fx-x0, fy-y0
	at := func(dx, dy int) float32 { return wallTopPx(terrain, int(x0)+dx, int(y0)+dy, zoom) }
	top := at(0, 0)*(1-tx) + at(1, 0)*tx
	bottom := at(0, 1)*(1-tx) + at(1, 1)*tx
	return top*(1-ty) + bottom*ty
}

// hash21 is the terrain shader's hash21, in the same float32 steps.
func hash21(px, py float32) float32 {
	px, py = fract32(px*123.34), fract32(py*456.21)
	d := px*(px+45.32) + py*(py+45.32)
	px, py = px+d, py+d
	return fract32(px * py)
}

func fract32(v float32) float32 { return v - float32(math.Floor(float64(v))) }
