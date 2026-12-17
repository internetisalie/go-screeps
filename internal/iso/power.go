package iso

import (
	"math"
	"strconv"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/screeps"
)

// The power objects' full stores and decay, as the engine's POWER_SPAWN and POWER_BANK constants.
const (
	powerSpawnPowerCapacity = 100
	powerBankDecay          = 5000
)

// powerColor is power's crimson, the power models' glow and their effects' colour.
var powerColor = geom.Hex(0xff2a3d)

// powerFlags is a power model's flags: a power bank's decay left, a power spawn's power, of its
// full store, and 1 while an observer's scan is drawn.
func powerFlags(obj screeps.RoomObject) float32 {
	switch obj.Type {
	case "powerBank":
		return geom.Clamp32(float32(rawFloat(obj.Raw["ticksToDecay"])/powerBankDecay), 0, 1)
	case "powerSpawn":
		st, _ := obj.Raw["store"].(map[string]any)
		return geom.Clamp32(float32(rawFloat(st["power"])/powerSpawnPowerCapacity), 0, 1)
	case "observer":
		if _, fade := observerScan(obj); fade > 0 {
			return 1
		}
	}
	return 0
}

// observerScanHold is how many ticks an observer's scan stays drawn after it observed a room,
// fading out, so a scan of one tick is seen.
const observerScanHold = 20

// observerScan is the room an observer's scan runs toward and how strongly it is drawn: fully
// while it observes the room, then fading over observerScanHold ticks after its last observation.
func observerScan(obj screeps.RoomObject) (string, float32) {
	if room, _ := obj.Raw["observeRoom"].(string); room != "" {
		return room, 1
	}
	last, _ := obj.Raw["lastObserved"].(string)
	ago, ok := obj.Raw["lastObservedAgo"].(float64)
	if last == "" || !ok || ago >= observerScanHold {
		return "", 0
	}
	return last, 1 - float32(ago)/observerScanHold
}

// drawPower draws the power objects' effects in the room in view: a beam rising from a power
// spawn's core with pulses running up while it processes power, golden sparks spiralling up from
// a power creep that used a power this tick and its level on a badge beside it, and pulses
// running from an observer toward the room it observes, fading out after it observed.
func (f *renderFrame) drawPower() {
	for _, o := range f.snap.Objects {
		switch o.Type {
		case "powerSpawn":
			if al, _ := freshActions(o, f.snap.GameTime); al["processPower"] != nil {
				f.drawProcessBeam(o)
			}
		case "powerCreep":
			if al, _ := freshActions(o, f.snap.GameTime); al["power"] != nil {
				f.drawOpsSparks(o)
			}
			f.drawPowerCreepLevel(o)
		case "observer":
			if room, fade := observerScan(o); fade > 0 {
				f.drawObserverScan(o, room, fade)
			}
		}
	}
}

// powerCoreLift is the height of a power spawn's core over its tile, in half tile widths.
const powerCoreLift = 0.62

func (f *renderFrame) drawProcessBeam(o screeps.RoomObject) {
	z := f.cam.Zoom
	x, y := f.tilePoint(float32(o.X), float32(o.Y))
	y1 := y - powerCoreLift*f.halfW
	y2 := y1 - 2.2*f.halfW
	p := &f.path
	p.Reset()
	p.MoveTo(x, y1)
	p.LineTo(x, y2)
	glow := powerColor
	glow.A = 0.28
	f.cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(2), 2.4*z), Color: glow}})
	core := powerColor
	core.A = 0.9
	f.cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(0.8), 0.8*z), Color: core}})
	drawBeamPulses(f.cv, p, x, y1, x, y2, z, f.flowPhase, core)
}

// opsSparks is how many sparks spiral up from a power creep using a power.
const opsSparks = 6

var opsSparkColor = geom.Hex(0xffd54f)

func (f *renderFrame) drawOpsSparks(o screeps.RoomObject) {
	x, y := f.tilePoint(float32(o.X), float32(o.Y))
	r := max(float32(1), 1.1*f.cam.Zoom)
	for k := range opsSparks {
		t := float32(math.Mod(f.flowPhase+float64(k)/opsSparks, 1))
		a := float64(t)*2*math.Pi*1.5 + float64(k)
		rad := (0.25 + 0.1*t) * f.halfW
		sx := x + rad*float32(math.Cos(a))
		sy := y - (0.5+1.6*t)*f.halfW + rad*0.5*float32(math.Sin(a))
		c := opsSparkColor
		c.A = 0.95 * (1 - t)
		drawIsoEllipse(f.cv, &f.path, sx, sy, r, r, c, nil)
	}
}

// powerCreepBadgeZoom is the least zoom at which a power creep shows its level.
const powerCreepBadgeZoom = 1.0

var (
	powerCreepBadgeFill = geom.RGBA(0.95, 0.96, 0.98, 0.95)
	powerCreepBadgeInk  = geom.RGBA(0.06, 0.09, 0.14, 1)
)

// drawPowerCreepLevel puts a power creep's level on a small white diamond at its shoulder.
func (f *renderFrame) drawPowerCreepLevel(o screeps.RoomObject) {
	if f.cam.Zoom < powerCreepBadgeZoom || f.p.HPLabels == nil || f.p.HPLabels.Shaper == nil {
		return
	}
	level, ok := o.Raw["level"].(float64)
	if !ok {
		return
	}
	x, y := f.tilePoint(float32(o.X), float32(o.Y))
	if pos, ok := f.p.CreepPos[o.ID]; ok && f.p.CreepPos != nil {
		x, y = f.tilePoint(pos[0], pos[1])
	}
	cx, cy := x+0.34*f.halfW, y-0.95*f.halfW
	s := 0.2 * f.halfW
	p := &f.path
	p.Reset()
	p.MoveTo(cx, cy-s)
	p.LineTo(cx+s, cy)
	p.LineTo(cx, cy+s)
	p.LineTo(cx-s, cy)
	p.Close()
	f.cv.DrawPath(p, paint.Paint{Color: powerCreepBadgeFill})
	l := f.p.HPLabels.Get(strconv.Itoa(int(level)))
	fit := min(1, 1.1*s/max(l.Size().H, 1))
	f.cv.Save()
	f.cv.Transform(geom.Affine{A: fit, D: fit, E: cx, F: cy})
	f.cv.DrawText(l, geom.Offset{}, paint.TextAnchor{X: 0.5, Y: 0.5}, powerCreepBadgeInk)
	f.cv.Restore()
}

var observerScanColor = geom.Hex(0x4fe3ff)

// drawObserverScan draws pulses running from an observer's dish toward the room it observes,
// to the edge of its own room on that bearing, at fade of its full strength.
func (f *renderFrame) drawObserverScan(o screeps.RoomObject, room string, fade float32) {
	hx, hy, ok1 := ParseRoomCoords(f.snap.Room)
	tx, ty, ok2 := ParseRoomCoords(room)
	if !ok1 || !ok2 {
		return
	}
	dx, dy := float64(tx-hx), float64(ty-hy)
	n := math.Hypot(dx, dy)
	if n == 0 {
		return
	}
	dx, dy = dx/n, dy/n
	// How far the bearing runs from the observer to its room's edge, in tiles.
	run := math.Inf(1)
	if dx > 0 {
		run = min(run, (GridSize-1-float64(o.X))/dx)
	} else if dx < 0 {
		run = min(run, float64(o.X)/-dx)
	}
	if dy > 0 {
		run = min(run, (GridSize-1-float64(o.Y))/dy)
	} else if dy < 0 {
		run = min(run, float64(o.Y)/-dy)
	}
	run = max(run, 1)
	x1, y1 := f.tilePoint(float32(o.X), float32(o.Y))
	x2, y2 := f.tilePoint(float32(float64(o.X)+dx*run), float32(float64(o.Y)+dy*run))
	lift := 0.75 * f.halfW
	y1 -= lift
	y2 -= lift
	z := f.cam.Zoom
	p := &f.path
	p.Reset()
	p.MoveTo(x1, y1)
	p.LineTo(x2, y2)
	glow := observerScanColor
	glow.A = 0.14 * fade
	f.cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(1.5), 2.0*z), Color: glow}})
	core := observerScanColor
	core.A = 0.8 * fade
	drawBeamPulses(f.cv, p, x1, y1, x2, y2, z, f.flowPhase, core)
}
