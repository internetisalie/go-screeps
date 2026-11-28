package ui

import (
	"strings"

	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// iconSpec is an icon path from package icons with the colour of its style role.
type iconSpec struct {
	path  *paint.Path
	color geom.Color
}

// eventIcon looks up the icon of an event kind and its Icon.Event colour.
func eventIcon(th *theme.Theme, kind string) (iconSpec, bool) {
	p, ok := icons.Event(kind)
	if !ok {
		return iconSpec{}, false
	}
	return iconSpec{path: p, color: styleOf(th).Icon.Event[kind]}, true
}

// entityIcon looks up the icon of an entity key and its Icon.Entity colour.
func entityIcon(th *theme.Theme, key string) (iconSpec, bool) {
	p, ok := icons.Entity(key)
	if !ok {
		return iconSpec{}, false
	}
	return iconSpec{path: p, color: styleOf(th).Icon.Entity[key]}, true
}

// entityIconKey resolves a RoomObject to its icons.Entity key (supporting creep role detection).
func entityIconKey(obj screeps.RoomObject) string {
	if obj.Type == "creep" || obj.Type == "powerCreep" {
		low := strings.ToLower(obj.Name)
		for _, role := range creepIconNames {
			for _, alias := range role.aliases {
				if strings.Contains(low, alias) {
					return role.icon
				}
			}
		}
		return "creep"
	}
	if _, ok := icons.Entity(obj.Type); ok {
		return obj.Type
	}
	return "creep"
}

func entityIconWidget(th *theme.Theme, obj screeps.RoomObject, size float32) core.Widget {
	spec, ok := entityIcon(th, entityIconKey(obj))
	if !ok {
		return nil
	}
	return basic.SizedBox{
		Width:  size,
		Height: size,
		Child:  control.CustomPaint{Painter: iconPainter{path: spec.path, color: spec.color}},
	}
}

func entityIconBadge(th *theme.Theme, obj screeps.RoomObject, boxSize, iconSize float32) core.Widget {
	spec, ok := entityIcon(th, entityIconKey(obj))
	if !ok {
		return nil
	}
	bg := spec.color
	bg.A = 0.14
	bd := spec.color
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
					Child:  control.CustomPaint{Painter: iconPainter{path: spec.path, color: spec.color}},
				},
			},
		},
	}
}

// iconPainter fills an icon path from package icons, scaled from its 24-unit
// grid to the box. Stroked icon files are already outlines (icons.paintOf), so
// every icon is a fill, drawn as its file describes.
type iconPainter struct {
	path  *paint.Path
	color geom.Color
}

func (p iconPainter) Paint(c *paint.Canvas, sz geom.Size) {
	if p.path == nil || sz.W <= 0 || sz.H <= 0 {
		return
	}
	scale := min(sz.W, sz.H) / 24.0
	c.Save()
	c.Scale(scale)
	c.DrawPath(p.path, paint.Paint{Color: p.color})
	c.Restore()
}

var creepIconNames = []struct {
	icon    string
	aliases []string
}{
	{"mineralHarvester", []string{"mineral"}},
	{"harvester", []string{"harvester", "miner"}},
	{"hauler", []string{"hauler", "carrier", "transporter"}},
	{"upgrader", []string{"upgrader"}},
	{"pioneer", []string{"pioneer", "remotebuilder"}},
	{"builder", []string{"builder", "repair"}},
	{"dismantler", []string{"dismantler", "siege"}},
	{"healer", []string{"healer", "medic"}},
	{"skirmisher", []string{"skirmisher", "ranger", "archer"}},
	{"defender", []string{"defender", "brawler", "attacker", "guard"}},
	{"claimer", []string{"claimer", "reserver"}},
}
