package ui

import (
	"cmp"
	"slices"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/engine"
)

// previewRoom is a room as the New World map draws it: its place in the world, counted from the
// north-west corner, how open it is, and what kind of room it is.
type previewRoom struct {
	col, row        int
	open            float32 // the share of the room's tiles that are not wall, 0 to 1
	highway, keeper bool
}

// worldPreview is the New World map of a whole world: a tile a room, shaded by how open it is,
// highways pale, keeper rooms dotted, the edge outlined, and a pin in each bot's room.
type worldPreview struct {
	cols, rows  int
	west, north int // the world's north-west corner, in room coordinates
	rooms       []previewRoom
}

// previewOf reads w's rooms for the map. A world saved before worlds had bounds is drawn in the
// rectangle its rooms span.
func previewOf(w *engine.World) worldPreview {
	if w == nil {
		return worldPreview{}
	}
	b, ok := mapBounds(w)
	if !ok {
		return worldPreview{}
	}
	p := worldPreview{cols: b.East - b.West + 1, rows: b.South - b.North + 1, west: b.West, north: b.North}
	w.RLock()
	defer w.RUnlock()
	for wy := b.North; wy <= b.South; wy++ {
		for wx := b.West; wx <= b.East; wx++ {
			rn := engine.FormatRoomCoords(wx, wy)
			r := w.Rooms[rn]
			if r == nil {
				continue
			}
			open := 0
			for _, t := range r.Terrain {
				if t&engine.TerrainMaskWall == 0 {
					open++
				}
			}
			pr := previewRoom{col: wx - b.West, row: wy - b.North, highway: w.HighwayRooms && engine.IsHighwayRoom(rn)}
			pr.open = float32(open) / float32(len(r.Terrain))
			for _, e := range r.Entities {
				if e.Type == engine.StructureKeeperLair {
					pr.keeper = true
					break
				}
			}
			p.rooms = append(p.rooms, pr)
		}
	}
	return p
}

// mapBounds is the rectangle of rooms w holds: its bounds, or the one its rooms span.
func mapBounds(w *engine.World) (engine.Bounds, bool) {
	if w.Bounds != nil {
		return *w.Bounds, true
	}
	w.RLock()
	defer w.RUnlock()
	var b engine.Bounds
	ok := false
	for name := range w.Rooms {
		wx, wy, parsed := engine.ParseRoomCoords(name)
		if !parsed {
			continue
		}
		if !ok {
			b, ok = engine.Bounds{West: wx, East: wx, North: wy, South: wy}, true
			continue
		}
		b.West, b.East, b.North, b.South = min(b.West, wx), max(b.East, wx), min(b.North, wy), max(b.South, wy)
	}
	return b, ok
}

// layout is the side of a room's tile and where the map's north-west corner sits, the map
// centred in a square of side size.
func (p worldPreview) layout(size float32) (cell, ox, oy float32) {
	if p.cols == 0 || p.rows == 0 {
		return 0, 0, 0
	}
	cell = size / float32(max(p.cols, p.rows))
	return cell, (size - cell*float32(p.cols)) / 2, (size - cell*float32(p.rows)) / 2
}

// pinPoint is where a pin for room stands on the map, the centre of its tile; false for a room
// outside the world.
func (p worldPreview) pinPoint(room string, size float32) (geom.Offset, bool) {
	wx, wy, ok := engine.ParseRoomCoords(room)
	col, row := wx-p.west, wy-p.north
	if !ok || col < 0 || row < 0 || col >= p.cols || row >= p.rows {
		return geom.Offset{}, false
	}
	cell, ox, oy := p.layout(size)
	return geom.Offset{X: ox + (float32(col)+0.5)*cell, Y: oy + (float32(row)+0.5)*cell}, true
}

// pinRadius is the radius of a pin's head on a map whose tiles are cell wide.
func pinRadius(cell float32) float32 { return min(max(cell*0.45, 5), 9) }

// previewPin is a pin on the map: the room it stands in and its colour.
type previewPin struct {
	room  string
	color geom.Color
}

// worldPreviewPainter draws a worldPreview in a square.
type worldPreviewPainter struct {
	preview worldPreview
	pins    []previewPin
	style   *viewerStyle
}

func (p *worldPreviewPainter) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.style
	side := min(sz.W, sz.H)
	c.DrawRect(geom.Rect{W: sz.W, H: sz.H}, mmFill(sty.Map.Background))
	cell, ox, oy := p.preview.layout(side)
	if cell == 0 {
		return
	}
	gap := float32(0)
	if cell >= 5 {
		gap = 1
	}
	for _, r := range p.preview.rooms {
		x, y := ox+float32(r.col)*cell, oy+float32(r.row)*cell
		tile := geom.Rect{X: x + gap/2, Y: y + gap/2, W: cell - gap, H: cell - gap}
		if r.highway {
			c.DrawRect(tile, mmFill(sty.Map.Highway))
		} else {
			// An open room is the closed room's shade washed with the open one.
			c.DrawRect(tile, mmFill(sty.Map.ClosedRoom))
			c.DrawRect(tile, mmFill(sty.Map.OpenRoom.WithAlpha(min(max((r.open-0.55)/0.35, 0), 1))))
		}
		if r.keeper {
			d := max(cell*0.32, 2)
			c.DrawRRect(geom.RRectAll(geom.Rect{X: x + (cell-d)/2, Y: y + (cell-d)/2, W: d, H: d}, d/2), mmFill(sty.Map.Keeper))
		}
	}
	w, h := cell*float32(p.preview.cols), cell*float32(p.preview.rows)
	c.DrawRect(geom.Rect{X: ox, Y: oy, W: w, H: h}, mmStroke(2, sty.Map.WorldEdge))
	var path paint.Path
	for _, pin := range p.pins {
		if at, ok := p.preview.pinPoint(pin.room, side); ok {
			drawPin(c, &path, at, pinRadius(cell), pin.color, sty.Map.Background)
		}
	}
}

// drawPin draws a location pin whose point is at tip: a round head of radius r above a point,
// in fill, with a hole in the head and an outline in ink.
func drawPin(c *paint.Canvas, p *paint.Path, tip geom.Offset, r float32, fill, ink geom.Color) {
	const k = 0.5523 // a quarter circle's control-point distance, as a share of its radius
	x, y := tip.X, tip.Y
	cy := y - 2.2*r
	p.Reset()
	p.MoveTo(x, y)
	p.CubeTo(x-0.4*r, y-0.9*r, x-r, y-1.6*r, x-r, cy)
	p.CubeTo(x-r, cy-k*r, x-k*r, cy-r, x, cy-r)
	p.CubeTo(x+k*r, cy-r, x+r, cy-k*r, x+r, cy)
	p.CubeTo(x+r, y-1.6*r, x+0.4*r, y-0.9*r, x, y)
	p.Close()
	c.DrawPath(p, paint.Paint{Color: fill})
	c.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: ink}})
	hole := 0.38 * r
	c.DrawRRect(geom.RRectAll(geom.Rect{X: x - hole, Y: cy - hole, W: 2 * hole, H: 2 * hole}, hole), paint.Paint{Color: ink})
}

// pinLabel is a bot's name beside its pin: on the pin's right, or on its left near the map's
// right edge.
type pinLabel struct {
	name  string
	ink   geom.Color
	at    geom.Offset // the pin's point
	right bool
	top   float32
}

// pinLabelHeight is the room a pin's label takes down the map, so labels on one side never overlap.
const pinLabelHeight = 18

// spreadPinLabels sets each label's top level with its pin's head, then moves labels on the same
// side down until none overlaps the one above it.
func spreadPinLabels(labels []pinLabel, r float32) []pinLabel {
	out := slices.Clone(labels)
	for i := range out {
		out[i].top = out[i].at.Y - 2.2*r - pinLabelHeight/2
	}
	slices.SortStableFunc(out, func(a, b pinLabel) int { return cmp.Compare(a.top, b.top) })
	for i := range out {
		for j := range i {
			if out[j].right == out[i].right && out[i].top < out[j].top+pinLabelHeight {
				out[i].top = out[j].top + pinLabelHeight
			}
		}
	}
	return out
}
