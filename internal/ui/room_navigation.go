package ui

import (
	"math"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

type roomEdge struct {
	room, label string
	at          layout.Alignment
}

type roomNavigation struct {
	core.StatelessBase
	room       string
	cam        iso.Camera
	size       geom.Size
	selectRoom func(string)
}

func (n roomNavigation) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	var pills []core.Widget
	for _, edge := range roomEdges(n.room, n.cam, n.size) {
		pill := widgets.Pill(th, nil, edge.label, false, func() { n.selectRoom(edge.room) })
		pills = append(pills, basic.Align{Alignment: edge.at, Child: basic.Container{Padding: geom.All(theme.Space4), Child: pill}})
	}
	return basic.Stack{Children: pills}
}

func compassArrow(sx, sy float32) string {
	ang := math.Atan2(float64(sy), float64(sx)) * 180 / math.Pi
	if ang < 0 {
		ang += 360
	}
	switch {
	case ang < 22.5 || ang >= 337.5:
		return "→"
	case ang < 67.5:
		return "↘"
	case ang < 112.5:
		return "↓"
	case ang < 157.5:
		return "↙"
	case ang < 202.5:
		return "←"
	case ang < 247.5:
		return "↖"
	case ang < 292.5:
		return "↑"
	default:
		return "↗"
	}
}

func roomEdges(room string, cam iso.Camera, sz geom.Size) []roomEdge {
	var edges []roomEdge
	cosY, sinY := cam.YawCosSin()
	for _, dir := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		dx, dy := dir[0], dir[1]
		adj, ok := engine.AdjacentRoomName(room, dx, dy)
		if !ok {
			continue
		}
		// Project unit neighbor direction through camera yaw + isometric basis for compass arrow.
		rx := float32(dx)*cosY - float32(dy)*sinY
		ry := float32(dx)*sinY + float32(dy)*cosY
		sx := (rx - ry) * (iso.BaseW / 2)
		sy := (rx + ry) * (iso.BaseH / 2)

		var ax, ay float32
		if sz.W > 0 && sz.H > 0 {
			// Anchor directly on the corresponding cyan room border midpoint (just outside the edge).
			edgeX := float32(24.5) + float32(dx)*25.5
			edgeY := float32(24.5) + float32(dy)*25.5
			pt := cam.TileToScreen(edgeX, edgeY, sz)
			ax = geom.Clamp32(pt.X/sz.W, 0.03, 0.97)
			ay = geom.Clamp32(pt.Y/sz.H, 0.04, 0.96)
		} else {
			mag := float32(math.Hypot(float64(sx), float64(sy)))
			if mag <= 0 {
				continue
			}
			ax = geom.Clamp32(0.5+(sx/mag)*0.36, 0.04, 0.96)
			ay = geom.Clamp32(0.5+(sy/mag)*0.36, 0.04, 0.96)
		}
		arr := compassArrow(sx, sy)
		label := arr + " " + adj
		if sx > 0 {
			label = adj + " " + arr
		}
		edges = append(edges, roomEdge{room: adj, label: label, at: layout.Alignment{X: ax, Y: ay}})
	}
	return edges
}
