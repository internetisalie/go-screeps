package iso

import (
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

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
	}
	for _, c := range cases {
		f, cv := powerFrame(&screeps.RoomSnapshot{Room: "W1N1", Objects: []screeps.RoomObject{c.obj}})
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
