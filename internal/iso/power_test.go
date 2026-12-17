package iso

import (
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
)

// The power models' flags: a bank's decay left, a power spawn's power, of their full, and
// whether an observer observes a room.
func TestPowerFlags(t *testing.T) {
	obj := func(typ string, raw map[string]any) screeps.RoomObject {
		return screeps.RoomObject{Type: typ, Raw: raw}
	}
	cases := []struct {
		obj  screeps.RoomObject
		want float32
	}{
		{obj("powerBank", map[string]any{"ticksToDecay": 1250.0}), 0.25},
		{obj("powerBank", map[string]any{"ticksToDecay": 9000.0}), 1},
		{obj("powerBank", nil), 0},
		{obj("powerSpawn", map[string]any{"store": map[string]any{"power": 40.0, "energy": 5000.0}}), 0.4},
		{obj("powerSpawn", map[string]any{"store": map[string]any{"energy": 5000.0}}), 0},
		{obj("observer", map[string]any{"observeRoom": "W3N3"}), 1},
		{obj("observer", map[string]any{"observeRoom": ""}), 0},
		{obj("observer", map[string]any{"lastObserved": "W3N3", "lastObservedAgo": 19.0}), 1},
		{obj("observer", map[string]any{"lastObserved": "W3N3", "lastObservedAgo": 20.0}), 0},
		{obj("tower", map[string]any{"observeRoom": "W3N3"}), 0},
	}
	for i, c := range cases {
		if got := powerFlags(c.obj); got != c.want {
			t.Errorf("case %d (%s): %v, want %v", i, c.obj.Type, got, c.want)
		}
	}
}

// powerFrame is a render frame of snap at zoom 2 recording into a canvas.
func powerFrame(snap *screeps.RoomSnapshot) (*renderFrame, *paint.Canvas) {
	cv := &paint.Canvas{}
	cv.Reset()
	cam := NewCamera()
	cam.Zoom = 2
	f := &renderFrame{p: &Painter{}, cv: cv, cam: &cam, snap: snap, halfW: 20, halfH: 10, cosY: 1, originX: 600, originY: 100}
	return f, cv
}

// opsIn counts the drawing commands in cv's colour c, at any alpha.
func opsIn(cv *paint.Canvas, c geom.Color) int {
	n := 0
	for _, op := range cv.DisplayList().Ops {
		for _, col := range []geom.Color{op.Color, op.BorderColor} {
			if col.R == c.R && col.G == c.G && col.B == c.B && col.A > 0 {
				n++
				break
			}
		}
	}
	return n
}

// A power spawn draws its beam only on a tick it processes power, a power creep its sparks only
// on a tick it uses a power, and an observer its scan only while it observes a room.
func TestDrawPower(t *testing.T) {
	logged := func(action string) map[string]any {
		return map[string]any{"actionLog": map[string]any{action: map[string]any{"x": 1.0, "y": 1.0}}}
	}
	cases := []struct {
		name  string
		obj   screeps.RoomObject
		color geom.Color
		draws bool
	}{
		{"processing spawn", screeps.RoomObject{Type: "powerSpawn", X: 20, Y: 20, Raw: logged("processPower")}, powerColor, true},
		{"idle spawn", screeps.RoomObject{Type: "powerSpawn", X: 20, Y: 20, Raw: map[string]any{}}, powerColor, false},
		{"creep using a power", screeps.RoomObject{Type: "powerCreep", X: 20, Y: 20, Raw: logged("power")}, opsSparkColor, true},
		{"idle creep", screeps.RoomObject{Type: "powerCreep", X: 20, Y: 20, Raw: map[string]any{}}, opsSparkColor, false},
		{"observing", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{"observeRoom": "W3N1"}}, observerScanColor, true},
		{"observing its own room", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{"observeRoom": "W1N1"}}, observerScanColor, false},
		{"idle observer", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{}}, observerScanColor, false},
		{"just observed", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{"lastObserved": "W3N1", "lastObservedAgo": 5.0}}, observerScanColor, true},
		{"nearly faded", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{"lastObserved": "W3N1", "lastObservedAgo": 18.0}}, observerScanColor, true},
		{"observed long ago", screeps.RoomObject{Type: "observer", X: 20, Y: 20, Raw: map[string]any{"lastObserved": "W3N1", "lastObservedAgo": 400.0}}, observerScanColor, false},
	}
	recent := func(action string, tick float64) map[string]any {
		return map[string]any{"recentActions": map[string]any{"tick": tick, "log": map[string]any{action: map[string]any{}}}}
	}
	cases = append(cases, []struct {
		name  string
		obj   screeps.RoomObject
		color geom.Color
		draws bool
	}{
		{"spawn processed the tick before", screeps.RoomObject{Type: "powerSpawn", X: 20, Y: 20, Raw: recent("processPower", 99)}, powerColor, true},
		{"spawn processed long ago", screeps.RoomObject{Type: "powerSpawn", X: 20, Y: 20, Raw: recent("processPower", 60)}, powerColor, false},
		{"creep used a power the tick before", screeps.RoomObject{Type: "powerCreep", X: 20, Y: 20, Raw: recent("power", 99)}, opsSparkColor, true},
		{"creep used a power long ago", screeps.RoomObject{Type: "powerCreep", X: 20, Y: 20, Raw: recent("power", 60)}, opsSparkColor, false},
	}...)
	for _, c := range cases {
		f, cv := powerFrame(&screeps.RoomSnapshot{Room: "W1N1", GameTime: 100, Objects: []screeps.RoomObject{c.obj}})
		f.drawPower()
		if got := opsIn(cv, c.color) > 0; got != c.draws {
			t.Errorf("%s: drew %v, want %v", c.name, got, c.draws)
		}
	}
	f, cv := powerFrame(&screeps.RoomSnapshot{Room: "W1N1", Objects: []screeps.RoomObject{
		{Type: "powerCreep", X: 20, Y: 20, Raw: logged("power")},
	}})
	f.drawPower()
	if n := opsIn(cv, opsSparkColor); n != opsSparks {
		t.Errorf("%d sparks, want %d", n, opsSparks)
	}
}

// An observer's scan is drawn fully while it observes and toward the room it observes, then
// toward its last room, fading over observerScanHold ticks.
func TestObserverScan(t *testing.T) {
	obs := func(raw map[string]any) screeps.RoomObject { return screeps.RoomObject{Type: "observer", Raw: raw} }
	cases := []struct {
		raw  map[string]any
		room string
		fade float32
	}{
		{map[string]any{"observeRoom": "W4N4", "lastObserved": "W3N3", "lastObservedAgo": 1.0}, "W4N4", 1},
		{map[string]any{"lastObserved": "W3N3", "lastObservedAgo": 0.0}, "W3N3", 1},
		{map[string]any{"lastObserved": "W3N3", "lastObservedAgo": 5.0}, "W3N3", 0.75},
		{map[string]any{"lastObserved": "W3N3", "lastObservedAgo": 20.0}, "", 0},
		{map[string]any{"lastObserved": "W3N3"}, "", 0},
		{nil, "", 0},
	}
	for i, c := range cases {
		if room, fade := observerScan(obs(c.raw)); room != c.room || fade != c.fade {
			t.Errorf("case %d: %q at %v, want %q at %v", i, room, fade, c.room, c.fade)
		}
	}
}

// freshActions takes this tick's actions, or the tick before's from the recent actions, with
// the tick they were logged; nothing older.
func TestFreshActions(t *testing.T) {
	log := map[string]any{"produce": map[string]any{}}
	obj := func(raw map[string]any) screeps.RoomObject { return screeps.RoomObject{Raw: raw} }
	if al, tick := freshActions(obj(map[string]any{"actionLog": log}), 100); al == nil || tick != 100 {
		t.Errorf("this tick's: %v at %d", al, tick)
	}
	for recentTick, want := range map[float64]bool{100: true, 99: true, 98: false} {
		al, tick := freshActions(obj(map[string]any{"recentActions": map[string]any{"tick": recentTick, "log": log}}), 100)
		if (al != nil) != want || (want && tick != int64(recentTick)) {
			t.Errorf("recent actions of tick %v at 100: %v at %d, want found %v", recentTick, al, tick, want)
		}
	}
	if al, _ := freshActions(obj(nil), 100); al != nil {
		t.Errorf("no actions: %v", al)
	}
}

// An operated factory shows the OPERATE_FACTORY effect's ticks left of its length, none once it
// has run out; another power's effect is not its.
func TestFactoryOperated(t *testing.T) {
	eff := func(power, end, dur float64) screeps.RoomObject {
		return screeps.RoomObject{Type: "factory", Raw: map[string]any{"effects": []any{
			map[string]any{"effect": power, "power": power, "endTime": end, "duration": dur},
		}}}
	}
	cases := []struct {
		obj        screeps.RoomObject
		left, full int
	}{
		{eff(pwrOperateFactory, 850, 1000), 750, 1000},
		{eff(pwrOperateFactory, 1300, 1000), 1000, 1000},
		{eff(pwrOperateFactory, 100, 1000), 0, 0},
		{eff(pwrOperateFactory, 90, 1000), 0, 0},
		{eff(1, 850, 1000), 0, 0},
		{screeps.RoomObject{Type: "factory", Raw: map[string]any{}}, 0, 0},
	}
	for i, c := range cases {
		if left, full := FactoryOperated(c.obj, 100); left != c.left || full != c.full {
			t.Errorf("case %d: %d of %d, want %d of %d", i, left, full, c.left, c.full)
		}
	}
	if pwrOperateFactory != engine.PwrOperateFactory {
		t.Errorf("pwrOperateFactory %d, engine's %d", pwrOperateFactory, engine.PwrOperateFactory)
	}
}

// A factory is ringed in gold while operated, its ring as far round as the effect has left; an
// idle one draws none.
func TestFactoryOperatedRing(t *testing.T) {
	ring := func(end float64) int {
		obj := screeps.RoomObject{Type: "factory", X: 20, Y: 20, Raw: map[string]any{"level": 1.0, "effects": []any{
			map[string]any{"power": float64(pwrOperateFactory), "endTime": end, "duration": 1000.0},
		}}}
		f, cv := powerFrame(&screeps.RoomSnapshot{Room: "W1N1", GameTime: 100, Objects: []screeps.RoomObject{obj}})
		f.drawPower()
		return opsIn(cv, factoryOperatedColor)
	}
	if none, some := ring(100), ring(350); none != 0 || some == 0 {
		t.Errorf("idle factory drew %d ops, operated one %d; want none, some", none, some)
	}
	for _, c := range []struct {
		fraction float32
		want     int
	}{{1, operatedRingSteps}, {0.25, operatedRingSteps / 4}, {0.001, 1}} {
		if got := arcSteps(c.fraction); got != c.want {
			t.Errorf("%v of the way round: %d segments, want %d", c.fraction, got, c.want)
		}
	}
}
