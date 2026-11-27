package ui

import (
	"go-screeps/internal/ui/icons"
	"math"
	"strings"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// Cached vector icon paths (kept stable for gowaku's icon atlas).
var (
	sbIconPlay   = iconPlay()
	sbIconPause  = iconPause()
	sbIconStep   = iconStep()
	sbIconReset  = iconReset()
	sbIconEye    = mustSVGPath("M2 12 C5 6.5 9 4.5 12 4.5 C15 4.5 19 6.5 22 12 C19 17.5 15 19.5 12 19.5 C9 19.5 5 17.5 2 12 Z M12 8.8 C13.8 8.8 15.2 10.2 15.2 12 C15.2 13.8 13.8 15.2 12 15.2 C10.2 15.2 8.8 13.8 8.8 12 C8.8 10.2 10.2 8.8 12 8.8 Z")
	sbIconTarget = mustSVGPath("M12 4.5 C16.1 4.5 19.5 7.9 19.5 12 C19.5 16.1 16.1 19.5 12 19.5 C7.9 19.5 4.5 16.1 4.5 12 C4.5 7.9 7.9 4.5 12 4.5 Z M12 9.5 C13.4 9.5 14.5 10.6 14.5 12 C14.5 13.4 13.4 14.5 12 14.5 C10.6 14.5 9.5 13.4 9.5 12 C9.5 10.6 10.6 9.5 12 9.5 Z M12 2 L12 6 M12 18 L12 22 M2 12 L6 12 M18 12 L22 12")
	sbIconMemory = mustSVGPath("M4.5 6.5 C4.5 4.6 7.9 3.2 12 3.2 C16.1 3.2 19.5 4.6 19.5 6.5 C19.5 8.4 16.1 9.8 12 9.8 C7.9 9.8 4.5 8.4 4.5 6.5 Z M4.5 6.5 L4.5 17.5 C4.5 19.4 7.9 20.8 12 20.8 C16.1 20.8 19.5 19.4 19.5 17.5 L19.5 6.5 M4.5 12 C4.5 13.9 7.9 15.3 12 15.3 C16.1 15.3 19.5 13.9 19.5 12")
)

func mustSVGPath(d string) *paint.Path {
	p, _ := paint.ParseSVGPath(d)
	return p
}

// entityIconKey resolves a RoomObject to its entity_icons.json key (supporting creep role detection).
func entityIconKey(obj screeps.RoomObject) string {
	if obj.Type == "creep" || obj.Type == "powerCreep" {
		low := strings.ToLower(obj.Name)
		switch {
		case strings.Contains(low, "mineral"):
			return "mineralHarvester"
		case strings.Contains(low, "harvester") || strings.Contains(low, "miner"):
			return "harvester"
		case strings.Contains(low, "hauler") || strings.Contains(low, "carrier") || strings.Contains(low, "transporter"):
			return "hauler"
		case strings.Contains(low, "upgrader"):
			return "upgrader"
		case strings.Contains(low, "pioneer") || strings.Contains(low, "remotebuilder"):
			return "pioneer"
		case strings.Contains(low, "builder") || strings.Contains(low, "repair"):
			return "builder"
		case strings.Contains(low, "dismantler") || strings.Contains(low, "siege"):
			return "dismantler"
		case strings.Contains(low, "healer") || strings.Contains(low, "medic"):
			return "healer"
		case strings.Contains(low, "skirmisher") || strings.Contains(low, "ranger") || strings.Contains(low, "archer"):
			return "skirmisher"
		case strings.Contains(low, "defender") || strings.Contains(low, "brawler") || strings.Contains(low, "attacker") || strings.Contains(low, "guard"):
			return "defender"
		case strings.Contains(low, "claimer") || strings.Contains(low, "reserver"):
			return "claimer"
		default:
			return "creep"
		}
	}
	if _, ok := icons.Entity(obj.Type); ok {
		return obj.Type
	}
	return "creep"
}

func entityIconWidget(obj screeps.RoomObject, size float32) core.Widget {
	spec, ok := icons.Entity(entityIconKey(obj))
	if !ok {
		return nil
	}
	return basic.SizedBox{
		Width:  size,
		Height: size,
		Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: spec.Path, color: spec.Color}},
	}
}

func entityIconBadge(obj screeps.RoomObject, boxSize, iconSize float32) core.Widget {
	spec, ok := icons.Entity(entityIconKey(obj))
	if !ok {
		return nil
	}
	bg := spec.Color
	bg.A = 0.14
	bd := spec.Color
	bd.A = 0.45
	return basic.SizedBox{
		Width:  boxSize,
		Height: boxSize,
		Child: basic.Container{
			Color:  bg,
			Radius: 5,
			Border: paint.Stroke{Width: 1, Color: bd},
			Child: basic.Align{
				Alignment: layout.AlignCenter,
				Child: basic.SizedBox{
					Width:  iconSize,
					Height: iconSize,
					Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: spec.Path, color: spec.Color}},
				},
			},
		},
	}
}

type strokedEventIconPainter struct {
	path  *paint.Path
	color geom.Color
}

func (p strokedEventIconPainter) Paint(c *paint.Canvas, sz geom.Size) {
	if p.path == nil || sz.W <= 0 || sz.H <= 0 {
		return
	}
	scale := min(sz.W, sz.H) / 24.0
	c.Save()
	c.Scale(scale)
	c.DrawPath(p.path, paint.Paint{
		Stroke: &paint.Stroke{Width: 2.1, Color: p.color},
	})
	c.Restore()
}

func iconPlay() *paint.Path {
	p := &paint.Path{}
	p.MoveTo(8, 5)
	p.LineTo(19, 12)
	p.LineTo(8, 19)
	p.Close()
	return p
}

func iconPause() *paint.Path {
	p := &paint.Path{}
	p.MoveTo(6, 5)
	p.LineTo(10, 5)
	p.LineTo(10, 19)
	p.LineTo(6, 19)
	p.Close()
	p.MoveTo(14, 5)
	p.LineTo(18, 5)
	p.LineTo(18, 19)
	p.LineTo(14, 19)
	p.Close()
	return p
}

func iconStep() *paint.Path {
	p := &paint.Path{}
	p.MoveTo(5, 6)
	p.LineTo(14, 12)
	p.LineTo(5, 18)
	p.Close()
	p.MoveTo(16, 6)
	p.LineTo(19, 6)
	p.LineTo(19, 18)
	p.LineTo(16, 18)
	p.Close()
	return p
}

func iconReset() *paint.Path {
	// Circular counter-clockwise refresh arrow on a 24x24 grid.
	p := &paint.Path{}
	const (
		cx, cy = 12.0, 12.0
		rOut   = 7.5
		rIn    = 5.2
		steps  = 16
	)
	startDeg := 145.0
	endDeg := 420.0
	for i := 0; i <= steps; i++ {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rOut*math.Cos(ang))
		y := float32(cy + rOut*math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	for i := steps; i >= 0; i-- {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rIn*math.Cos(ang))
		y := float32(cy + rIn*math.Sin(ang))
		p.LineTo(x, y)
	}
	p.Close()
	// Arrowhead pointing down-left at ~145 deg
	p.MoveTo(3.5, 11.5)
	p.LineTo(9.5, 11.5)
	p.LineTo(5.5, 16.8)
	p.Close()
	return p
}

func iconRotateLeft() *paint.Path {
	// 90-degree CCW arc with arrowhead on top-left.
	p := &paint.Path{}
	const (
		cx, cy = 12.0, 13.0
		rOut   = 7.0
		rIn    = 4.8
		steps  = 12
	)
	startDeg := -90.0
	endDeg := 135.0
	for i := 0; i <= steps; i++ {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rOut*math.Cos(ang))
		y := float32(cy + rOut*math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	for i := steps; i >= 0; i-- {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rIn*math.Cos(ang))
		y := float32(cy + rIn*math.Sin(ang))
		p.LineTo(x, y)
	}
	p.Close()
	// Left-pointing arrowhead at top (12, 6)
	p.MoveTo(7.5, 6.0)
	p.LineTo(12.5, 2.8)
	p.LineTo(12.5, 9.2)
	p.Close()
	return p
}

func iconRotateRight() *paint.Path {
	// 90-degree CW arc with arrowhead on top-right.
	p := &paint.Path{}
	const (
		cx, cy = 12.0, 13.0
		rOut   = 7.0
		rIn    = 4.8
		steps  = 12
	)
	startDeg := 45.0
	endDeg := 270.0
	for i := 0; i <= steps; i++ {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rOut*math.Cos(ang))
		y := float32(cy + rOut*math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	for i := steps; i >= 0; i-- {
		ang := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180
		x := float32(cx + rIn*math.Cos(ang))
		y := float32(cy + rIn*math.Sin(ang))
		p.LineTo(x, y)
	}
	p.Close()
	// Right-pointing arrowhead at top (12, 6)
	p.MoveTo(16.5, 6.0)
	p.LineTo(11.5, 2.8)
	p.LineTo(11.5, 9.2)
	p.Close()
	return p
}

func iconFitView() *paint.Path {
	// Four corner brackets (fit-to-screen).
	p := &paint.Path{}
	addRect := func(x, y, w, h float32) {
		p.MoveTo(x, y)
		p.LineTo(x+w, y)
		p.LineTo(x+w, y+h)
		p.LineTo(x, y+h)
		p.Close()
	}
	// Top-left
	addRect(4, 4, 6, 2)
	addRect(4, 4, 2, 6)
	// Top-right
	addRect(14, 4, 6, 2)
	addRect(18, 4, 2, 6)
	// Bottom-left
	addRect(4, 18, 6, 2)
	addRect(4, 14, 2, 6)
	// Bottom-right
	addRect(14, 18, 6, 2)
	addRect(18, 14, 2, 6)
	return p
}
