package iso

import (
	"math"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/screeps"
)

// mineralOf is a mineral's type and whether it holds any: one regenerating after it ran dry
// holds none. A snapshot without mineralAmount, as a server may send, counts as holding some.
func mineralOf(obj screeps.RoomObject) (string, bool) {
	typ, _ := obj.Raw["mineralType"].(string)
	amount, ok := obj.Raw["mineralAmount"].(float64)
	return typ, !ok || amount > 0
}

// The mineral's symbol floats above its geode on a badge, in half tile widths: how far above
// the tile's centre and how far it bobs. The badge's radius is a share of the half tile width,
// kept between a least and a greatest size in pixels so that the symbol stays legible zoomed
// out and modest zoomed in.
const (
	mineralBadgeLift  = 1.4
	mineralBadgeBob   = 0.05
	mineralBadgeShare = 0.3
	mineralBadgeMin   = 8
	mineralBadgeMax   = 15
	// mineralCapHeight is the label font's capital height, as a share of its size: every
	// mineral's symbol is capitals.
	mineralCapHeight = 0.72
	// mineralBadgeZoom is the least zoom at which minerals show their symbol.
	mineralBadgeZoom = 0.8
)

// mineralDepletedInk rings the symbol of a mineral that is regenerating.
var mineralDepletedInk = geom.RGBA(0.55, 0.6, 0.66, 0.9)

// drawMineralBadges floats each mineral's symbol above its geode, upright and bobbing: light
// on a dark disc ringed in the mineral's colour over a soft glow; ringed grey and still while it
// regenerates.
func (f *renderFrame) drawMineralBadges() {
	if f.cam.Zoom < mineralBadgeZoom || f.p.HPLabels == nil || f.p.HPLabels.Shaper == nil {
		return
	}
	r := geom.Clamp32(mineralBadgeShare*f.halfW, mineralBadgeMin, mineralBadgeMax)
	for _, o := range f.snap.Objects {
		if o.Type != "mineral" {
			continue
		}
		typ, full := mineralOf(o)
		if typ == "" {
			continue
		}
		cx, cy := f.tilePoint(float32(o.X), float32(o.Y))
		cy -= mineralBadgeLift*f.halfW + r*0.5
		if full {
			cy -= mineralBadgeBob * f.halfW * float32(math.Sin(float64(f.animSec)*2))
		}
		if cx+2*r < 0 || cx-2*r > f.sz.W || cy+2*r < 0 || cy-2*r > f.sz.H {
			continue
		}
		ring := mineralDepletedInk
		if full {
			ring = f.p.resourceColor(typ)
			glow := ring
			glow.A = 0.25
			drawIsoEllipse(f.cv, &f.path, cx, cy, r*1.45, r*1.45, glow, nil)
		}
		drawIsoEllipse(f.cv, &f.path, cx, cy, r, r, labBadgeFill, &paint.Stroke{Width: max(1.5, r*0.16), Color: ring})
		l := f.p.HPLabels.Get(typ)
		fit := 2.3 * r / max(l.Size().H, 1)
		f.cv.Save()
		f.cv.Transform(geom.Affine{A: fit, D: fit, E: cx, F: cy})
		// Centre the capital's height, not the line box, on the disc: the box's room for
		// descenders would set the symbol low.
		capMid := mineralCapHeight * f.p.HPLabels.Style.Size / 2
		f.cv.DrawText(l, geom.Offset{Y: capMid}, paint.TextAnchor{X: 0.5, Baseline: true}, labBadgeInk)
		f.cv.Restore()
	}
}
