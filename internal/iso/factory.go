package iso

import (
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// factoryColor is an idle factory's press head: one that has made nothing yet.
var factoryColor = geom.Hex(0xab47bc)

// resourceColor is res's colour as the page shows it, or MineralColor's when the page set none.
func (p *Painter) resourceColor(res string) geom.Color {
	if p.ResourceColor != nil {
		return p.ResourceColor(res)
	}
	return MineralColor(res)
}

// cooldownLeft is the part of a factory's or deposit's cooldown still to run: of its product's
// for a factory, of its last for a deposit, 0 when it is ready.
func cooldownLeft(obj screeps.RoomObject) float32 {
	left := rawFloat(obj.Raw["cooldown"])
	full := rawFloat(obj.Raw["productCooldown"])
	if obj.Type == "deposit" {
		full = rawFloat(obj.Raw["lastCooldown"])
	}
	if left <= 0 || full <= 0 {
		return 0
	}
	return geom.Clamp32(float32(left/full), 0, 1)
}

// factoryRun is a factory's last run, drawn until its cooldown ends so that a factory working
// steadily shows a steady flow: its product, and when the run began, by the frame's clock, for
// the puff from its chimney.
type factoryRun struct {
	room    string
	x, y    int
	product string
	tick    int64
	until   int64
	began   float32
}

// liveRuns notes the runs factories in snap logged this tick and returns those still running,
// dropping those whose cooldown has ended or whose factory is gone.
func (p *Painter) liveRuns(snap *screeps.RoomSnapshot, now float32) []factoryRun {
	if p.factoryRuns == nil {
		p.factoryRuns = map[string]factoryRun{}
	}
	seen := map[string]bool{}
	for _, o := range snap.Objects {
		if o.Type != "factory" {
			continue
		}
		seen[o.ID] = true
		al, tick := freshActions(o, snap.GameTime)
		if al["produce"] == nil {
			continue
		}
		product, _ := o.Raw["product"].(string)
		if prev, ok := p.factoryRuns[o.ID]; ok && prev.tick == tick {
			continue
		}
		until := snap.GameTime + int64(rawFloat(o.Raw["cooldown"]))
		p.factoryRuns[o.ID] = factoryRun{room: snap.Room, x: o.X, y: o.Y, product: product, tick: tick, until: until, began: now}
	}
	var live []factoryRun
	for id, r := range p.factoryRuns {
		if r.room != snap.Room || !seen[id] || snap.GameTime > r.until {
			delete(p.factoryRuns, id)
			continue
		}
		live = append(live, r)
	}
	return live
}

// factoryFeeds are the structures a factory draws its components from.
var factoryFeeds = map[string]bool{"storage": true, "terminal": true}

// drawProduction draws each run of a factory in the room in view as beams from its owner's
// storage and terminal into it, in its product's colour with pulses running in, and a puff
// from its chimney as the run begins.
func (f *renderFrame) drawProduction() {
	live := f.p.liveRuns(f.snap, f.animSec)
	if len(live) == 0 {
		return
	}
	for _, r := range live {
		col := f.p.resourceColor(r.product)
		for _, o := range f.snap.Objects {
			if factoryFeeds[o.Type] {
				f.drawReactionBeam([2]int{o.X, o.Y}, [2]int{r.x, r.y}, col)
			}
		}
		f.drawPuff(r, col)
	}
}

// puffSeconds is how long a factory's puff takes to rise and fade.
const puffSeconds = 1.4

// drawPuff draws the puff that rises from a factory's chimney as a run begins: a ring that
// grows and fades as it rises.
func (f *renderFrame) drawPuff(r factoryRun, col geom.Color) {
	age := (f.animSec - r.began) / puffSeconds
	if age < 0 || age >= 1 {
		return
	}
	cx, cy := f.tilePoint(float32(r.x)-0.15, float32(r.y)-0.12)
	cy -= (1.0 + 0.6*age) * f.halfW
	rad := (0.08 + 0.18*age) * f.halfW
	fill := mixColor(col, geom.RGBA(1, 1, 1, 1), 0.5)
	fill.A = 0.55 * (1 - age)
	drawIsoEllipse(f.cv, &f.path, cx, cy, rad, rad*0.8, fill, nil)
	ring := col
	ring.A = 0.8 * (1 - age)
	drawIsoEllipse(f.cv, &f.path, cx, cy, rad, rad*0.8, geom.Color{}, &paint.Stroke{Width: max(float32(1), 0.9*f.cam.Zoom), Color: ring})
}

// pwrOperateFactory is PWR_OPERATE_FACTORY, the power whose effect a factory shows.
const pwrOperateFactory = 19

// FactoryOperated is the OPERATE_FACTORY effect on a factory at tick now: the ticks it has
// left and the ticks it lasts, both 0 when it is not operated.
func FactoryOperated(obj screeps.RoomObject, now int64) (left, full int) {
	list, _ := obj.Raw["effects"].([]any)
	for _, e := range list {
		m, _ := e.(map[string]any)
		if rawFloat(m["power"]) != pwrOperateFactory {
			continue
		}
		end, dur := int64(rawFloat(m["endTime"])), int(rawFloat(m["duration"]))
		if end <= now || dur <= 0 {
			return 0, 0
		}
		return int(min(end-now, int64(dur))), dur
	}
	return 0, 0
}
