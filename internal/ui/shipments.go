package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"

	"go-screeps/internal/engine"
)

// shipmentWindow is how many ticks back the Shipments layer shows terminal transfers.
const shipmentWindow = 300

// shipment is the total of one resource sent from one room to another in the window, the
// rooms as offsets from the minimap's centre room.
type shipment struct {
	from, to [2]int
	resource string
	amount   int
}

// sectorShipments sums the transactions in the window by route and resource, keeping those
// with an end in the 5×5 sector around center, oldest route first.
func sectorShipments(txs []engine.Transaction, center string) []shipment {
	cx, cy, ok := engine.ParseRoomCoords(center)
	if !ok {
		return nil
	}
	offset := func(room string) ([2]int, bool) {
		x, y, ok := engine.ParseRoomCoords(room)
		return [2]int{x - cx, y - cy}, ok
	}
	inSector := func(o [2]int) bool { return max(abs(o[0]), abs(o[1])) <= 2 }
	var out []shipment
	index := map[shipment]int{}
	for _, tx := range txs {
		from, ok1 := offset(tx.From)
		to, ok2 := offset(tx.To)
		if !ok1 || !ok2 || from == to || !inSector(from) && !inSector(to) {
			continue
		}
		key := shipment{from: from, to: to, resource: tx.ResourceType}
		if i, ok := index[key]; ok {
			out[i].amount += tx.Amount
			continue
		}
		index[key] = len(out)
		key.amount = tx.Amount
		out = append(out, key)
	}
	return out
}

// shipmentPoints are a shipment's ends and the control point of its arc on a 5×5 grid sz big
// with gap between its cells, bowed to the left of its direction so routes both ways do not
// overlap.
func shipmentPoints(s shipment, sz geom.Size, gap float32) (from, ctrl, to geom.Offset) {
	cellW, cellH := (sz.W-4*gap)/5, (sz.H-4*gap)/5
	at := func(o [2]int) geom.Offset {
		return geom.Offset{X: float32(o[0]+2)*(cellW+gap) + cellW/2, Y: float32(o[1]+2)*(cellH+gap) + cellH/2}
	}
	from, to = at(s.from), at(s.to)
	dx, dy := to.X-from.X, to.Y-from.Y
	ctrl = geom.Offset{X: (from.X+to.X)/2 + dy*0.2, Y: (from.Y+to.Y)/2 - dx*0.2}
	return from, ctrl, to
}

// drawShipments draws each shipment as an arc in its resource's colour, a dot at each end.
func (p *minimapPainter) drawShipments(c *paint.Canvas, sz geom.Size) {
	drawShipmentArcs(c, sz, 0, p.shipments, p.style)
}

// drawShipmentArcs draws shipments on a 5×5 grid sz big with gap between its cells: an arc
// each in its resource's colour, from a dot to a ring.
func drawShipmentArcs(c *paint.Canvas, sz geom.Size, gap float32, shipments []shipment, sty *viewerStyle) {
	c.Save()
	defer c.Restore()
	c.ClipRect(geom.Rect{W: sz.W, H: sz.H})
	for _, s := range shipments {
		ink := sty.ResourceColor(s.resource)
		from, ctrl, to := shipmentPoints(s, sz, gap)
		var arc paint.Path
		arc.MoveTo(from.X, from.Y)
		arc.QuadTo(ctrl.X, ctrl.Y, to.X, to.Y)
		c.DrawPath(&arc, mmStroke(1.5, ink))
		c.DrawRRect(geom.RRectAll(geom.Rect{X: from.X - 2.5, Y: from.Y - 2.5, W: 5, H: 5}, 2.5), mmFill(ink))
		c.DrawRRect(geom.RRectAll(geom.Rect{X: to.X - 3.5, Y: to.Y - 3.5, W: 7, H: 7}, 3.5), mmStroke(1.5, ink))
	}
}

// shipmentArcs paints shipments over a 5×5 grid of tiles gap apart, as the Colonies sector
// map's Shipments layer.
type shipmentArcs struct {
	shipments []shipment
	gap       float32
	style     *viewerStyle
}

func (a shipmentArcs) Paint(c *paint.Canvas, sz geom.Size) {
	drawShipmentArcs(c, sz, a.gap, a.shipments, a.style)
}

// shipmentOverlay is the Shipments layer over a 5×5 grid of tiles gap apart: the arcs and their
// tags, sized to the grid.
func shipmentOverlay(th *theme.Theme, shipments []shipment, gap float32) core.Widget {
	return basic.LayoutBuilder{Content: func(_ core.BuildContext, cs layout.Constraints) core.Widget {
		sz := geom.Size{W: cs.MaxW, H: cs.MaxH}
		return basic.Stack{Fit: layout.StackExpand, Children: append([]core.Widget{
			control.CustomPaint{Painter: shipmentArcs{shipments: shipments, gap: gap, style: styleOf(th)}},
		}, shipmentLabels(th, shipments, sz, gap)...)}
	}}
}

// shipmentLabels tag each shipment's arc, at its middle, with its resource and amount; the
// resources of one route stack down from there.
func shipmentLabels(th *theme.Theme, shipments []shipment, sz geom.Size, gap float32) []core.Widget {
	sty := styleOf(th)
	var out []core.Widget
	onRoute := map[[2][2]int]int{}
	for _, s := range shipments {
		from, ctrl, to := shipmentPoints(s, sz, gap)
		route := [2][2]int{s.from, s.to}
		mid := geom.Offset{X: (from.X + 2*ctrl.X + to.X) / 4, Y: (from.Y+2*ctrl.Y+to.Y)/4 + 15*float32(onRoute[route])}
		onRoute[route]++
		ink := sty.ResourceColor(s.resource)
		tag := basic.Container{Color: sty.Map.Background, Radius: 3, Padding: geom.Symmetric(3, 0), Border: paint.Stroke{Width: 1, Color: ink}, Child: basic.Text{
			Content: s.resource + " " + shortAmount(s.amount), Style: th.Text.Caption.WithSize(9).WithColor(ink),
		}}
		out = append(out, basic.Positioned{Left: max(0, min(mid.X-18, sz.W-44)), Top: max(0, min(mid.Y-7, sz.H-14)), Child: basic.Row{Size: layout.MainMin, Children: []core.Widget{tag}}})
	}
	return out
}
