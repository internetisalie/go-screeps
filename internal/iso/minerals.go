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

// The mineral's symbol floats above its geode, in half tile widths: how far above the tile's
// centre, how far it bobs, and the radius of the glow behind it.
const (
	mineralBadgeLift = 1.4
	mineralBadgeBob  = 0.06
	mineralBadgeGlow = 0.3
)

// mineralDepletedInk is the symbol of a mineral that is regenerating.
var mineralDepletedInk = geom.RGBA(0.55, 0.6, 0.66, 0.8)

// drawMineralBadges floats each mineral's symbol above its geode, upright and bobbing, in the
// mineral's colour over a soft glow; grey and still while it regenerates.
func (f *renderFrame) drawMineralBadges() {
	if f.cam.Zoom < labBadgeZoom || f.p.HPLabels == nil || f.p.HPLabels.Shaper == nil {
		return
	}
	glowR := mineralBadgeGlow * f.halfW
	for _, o := range f.snap.Objects {
		if o.Type != "mineral" {
			continue
		}
		typ, full := mineralOf(o)
		if typ == "" {
			continue
		}
		cx, cy := f.tilePoint(float32(o.X), float32(o.Y))
		cy -= mineralBadgeLift * f.halfW
		if full {
			cy -= mineralBadgeBob * f.halfW * float32(math.Sin(float64(f.animSec)*2))
		}
		if cx+glowR < 0 || cx-glowR > f.sz.W || cy+glowR < 0 || cy-glowR > f.sz.H {
			continue
		}
		ink := mineralDepletedInk
		if full {
			ink = f.p.resourceColor(typ)
			glow := ink
			glow.A = 0.22
			drawIsoEllipse(f.cv, &f.path, cx, cy, glowR, glowR, glow, nil)
		}
		l := f.p.HPLabels.Get(typ)
		fit := 2.4 * glowR / max(l.Size().H, 1)
		f.cv.Save()
		f.cv.Transform(geom.Affine{A: fit, D: fit, E: cx, F: cy})
		f.cv.DrawText(l, geom.Offset{}, paint.TextAnchor{X: 0.5, Y: 0.5}, ink)
		f.cv.Restore()
	}
}
