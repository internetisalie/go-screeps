package iso

import (
	"math"
	"strings"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// labCapacity is LAB_MINERAL_CAPACITY: a lab's drum is full at this much mineral.
const labCapacity = 3000

// mineralColors are the base minerals' colours, as the viewer's resource palette has them.
var mineralColors = map[rune]geom.Color{
	'H': geom.Hex(0xd1d5db), 'O': geom.Hex(0x60a5fa), 'U': geom.Hex(0x50d7f9), 'L': geom.Hex(0x00f4a2),
	'K': geom.Hex(0x9370ff), 'Z': geom.Hex(0xf2d28b), 'X': geom.Hex(0xff7b7b), 'G': geom.Hex(0xf5f5f5),
}

// labEmpty is the colour of an empty lab's rim.
var labEmpty = geom.Hex(0x78909c)

// MineralColor is a lab mineral's colour: a base mineral's own, and a compound's that of its
// first mineral other than hydrogen, oxygen and the catalyst, so KH is K's, XUH2O U's and OH O's.
func MineralColor(res string) geom.Color {
	if len(res) == 1 {
		if c, ok := mineralColors[rune(res[0])]; ok {
			return c
		}
		return labEmpty
	}
	for _, r := range res {
		if c, ok := mineralColors[r]; ok && !strings.ContainsRune("HOX", r) {
			return c
		}
	}
	for _, r := range res {
		if c, ok := mineralColors[r]; ok && r != 'X' {
			return c
		}
	}
	return labEmpty
}

// labContents is the mineral a lab holds and how much, or "" and 0.
func labContents(obj screeps.RoomObject) (string, int) {
	st, _ := obj.Raw["store"].(map[string]any)
	for res, v := range st {
		if n, _ := v.(float64); res != "energy" && n > 0 {
			return res, int(n)
		}
	}
	return "", 0
}

// labFill is the fraction of its drum a lab's mineral fills: the lab shader's flags.
func labFill(obj screeps.RoomObject) float32 {
	_, n := labContents(obj)
	return geom.Clamp32(float32(n)/labCapacity, 0, 1)
}

// labReaction is a reaction a lab ran, drawn until its cooldown ends so that a lab reacting
// again as soon as it may shows a steady flow: from the reagent labs at (x1, y1) and (x2, y2)
// into the lab at (x, y), or out of it for a reverse reaction.
type labReaction struct {
	room           string
	x, y           int
	x1, y1, x2, y2 int
	reverse        bool
	until          int64
}

// labReactionOf reads the reaction a lab logged this tick, if it ran one.
func labReactionOf(room string, obj screeps.RoomObject) (labReaction, bool) {
	al, _ := obj.Raw["actionLog"].(map[string]any)
	for key, reverse := range map[string]bool{"runReaction": false, "reverseReaction": true} {
		t, ok := al[key].(map[string]any)
		if !ok {
			continue
		}
		x1, ok1 := t["x1"].(float64)
		y1, ok2 := t["y1"].(float64)
		x2, ok3 := t["x2"].(float64)
		y2, ok4 := t["y2"].(float64)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		until, _ := obj.Raw["cooldownTime"].(float64)
		return labReaction{room: room, x: obj.X, y: obj.Y, x1: int(x1), y1: int(y1), x2: int(x2), y2: int(y2), reverse: reverse, until: int64(until)}, true
	}
	return labReaction{}, false
}

// labBeamLift is how far above a lab's tile, in half tile widths, its beams meet the drum.
const labBeamLift = 0.5

// liveReactions notes the reactions labs in snap logged this tick and returns those still running,
// each with the labs it joins, dropping those whose cooldown has ended or whose lab is gone.
func (p *Painter) liveReactions(snap *screeps.RoomSnapshot) ([]labReaction, map[[2]int]screeps.RoomObject) {
	if p.labReactions == nil {
		p.labReactions = map[string]labReaction{}
	}
	labs := map[[2]int]screeps.RoomObject{}
	for _, o := range snap.Objects {
		if o.Type != "lab" {
			continue
		}
		labs[[2]int{o.X, o.Y}] = o
		if r, ok := labReactionOf(snap.Room, o); ok {
			p.labReactions[o.ID] = r
		}
	}
	var live []labReaction
	for id, r := range p.labReactions {
		out, ok := labs[[2]int{r.x, r.y}]
		if r.room != snap.Room || !ok || out.ID != id || snap.GameTime > r.until {
			delete(p.labReactions, id)
			continue
		}
		live = append(live, r)
	}
	return live, labs
}

// drawReactions draws each reaction in the room in view as beams between the labs, in each
// reagent's colour, with pulses running the way the minerals go.
func (f *renderFrame) drawReactions() {
	live, labs := f.p.liveReactions(f.snap)
	for _, r := range live {
		product, _ := labContents(labs[[2]int{r.x, r.y}])
		for _, in := range [2][2]int{{r.x1, r.y1}, {r.x2, r.y2}} {
			res, _ := labContents(labs[in])
			if res == "" {
				res = product
			}
			from, to := in, [2]int{r.x, r.y}
			if r.reverse {
				from, to = to, from
			}
			f.drawReactionBeam(from, to, MineralColor(res))
		}
	}
}

// drawReactionBeam draws a beam from one lab's drum to another's, with two pulses on it.
func (f *renderFrame) drawReactionBeam(from, to [2]int, col geom.Color) {
	z := f.cam.Zoom
	lift := labBeamLift * f.halfW
	x1, y1 := f.tilePoint(float32(from[0]), float32(from[1]))
	x2, y2 := f.tilePoint(float32(to[0]), float32(to[1]))
	y1, y2 = y1-lift, y2-lift
	p := &f.path
	p.Reset()
	p.MoveTo(x1, y1)
	p.LineTo(x2, y2)
	glow := col
	glow.A = 0.28
	f.cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(2), 2.4*z), Color: glow}})
	core := col
	core.A = 0.9
	f.cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(0.8), 0.8*z), Color: core}})
	for k := range 2 {
		t := float32(math.Mod(float64(f.animSec)*0.8+float64(k)*0.5, 1))
		px, py := x1+(x2-x1)*t, y1+(y2-y1)*t
		r := max(float32(1), 1.1*z)
		drawIsoEllipse(f.cv, p, px, py, r, r, core, nil)
	}
}

// labBadgeZoom is the least zoom at which labs show their mineral's symbol.
const labBadgeZoom = 1.5

// The lab's lid, in half tile widths: how far above the tile's centre it is on screen, and the
// radius of the face inside the rim ring the shader draws in the mineral's colour.
const (
	labLidLift = 0.82
	labLidFace = 0.25
)

// drawLabBadges writes on the lid of each lab in the room in view that holds a mineral its
// symbol, lying flat inside the rim ring: the lid's face and the text are squashed as the
// ground is.
func (f *renderFrame) drawLabBadges() {
	if f.cam.Zoom < labBadgeZoom || f.p.HPLabels == nil || f.p.HPLabels.Shaper == nil {
		return
	}
	squash := f.halfH / f.halfW
	face := labLidFace * f.halfW
	for _, o := range f.snap.Objects {
		if o.Type != "lab" {
			continue
		}
		res, _ := labContents(o)
		if res == "" {
			continue
		}
		cx, cy := f.tilePoint(float32(o.X), float32(o.Y))
		cy -= labLidLift * f.halfW
		if cx+face < 0 || cx-face > f.sz.W || cy+face < 0 || cy-face > f.sz.H {
			continue
		}
		drawIsoEllipse(f.cv, &f.path, cx, cy, face, face*squash, labBadgeFill, nil)
		l := f.p.HPLabels.Get(res)
		fit := min(1, 1.7*face/max(l.Size().W, 1))
		f.cv.Save()
		f.cv.Transform(geom.Affine{A: fit, D: fit * squash, E: cx, F: cy})
		f.cv.DrawText(l, geom.Offset{}, paint.TextAnchor{X: 0.5, Y: 0.5}, labBadgeInk)
		f.cv.Restore()
	}
}

var (
	labBadgeFill = geom.RGBA(0.06, 0.09, 0.14, 0.92)
	labBadgeInk  = geom.RGBA(0.93, 0.95, 0.98, 1)
)
