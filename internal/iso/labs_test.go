package iso

import (
	"testing"
	"time"

	"go-screeps/internal/screeps"
)

// A compound takes the colour of its first mineral other than hydrogen, oxygen and the
// catalyst; a base mineral its own.
func TestMineralColor(t *testing.T) {
	for res, want := range map[string]string{"H": "H", "K": "K", "KH": "K", "OH": "O", "XUH2O": "U", "ZK": "Z", "XGHO2": "G", "X": "X", "G": "G"} {
		if got := MineralColor(res); got != mineralColors[rune(want[0])] {
			t.Errorf("%s: %v, want %s's", res, got, want)
		}
	}
	if MineralColor("") != labEmpty || MineralColor("energy") != labEmpty {
		t.Error("no mineral is not the empty colour")
	}
}

func labObject(id string, x, y int, store map[string]any, raw map[string]any) screeps.RoomObject {
	r := map[string]any{"store": store}
	for k, v := range raw {
		r[k] = v
	}
	return screeps.RoomObject{ID: id, Type: "lab", X: x, Y: y, Raw: r}
}

// The drum fills with the mineral, not the energy, up to LAB_MINERAL_CAPACITY.
func TestLabFill(t *testing.T) {
	if f := labFill(labObject("a", 1, 1, map[string]any{"energy": 2000.0, "KH": 750.0}, nil)); f != 0.25 {
		t.Errorf("fill %v, want 0.25", f)
	}
	if f := labFill(labObject("a", 1, 1, map[string]any{"energy": 2000.0}, nil)); f != 0 {
		t.Errorf("energy alone fills %v", f)
	}
}

// A reaction read from the lab's actionLog is kept, and drawn, until the lab's cooldown ends.
func TestLabReactions(t *testing.T) {
	al := map[string]any{"runReaction": map[string]any{"x": 29.0, "y": 21.0, "x1": 29.0, "y1": 21.0, "x2": 30.0, "y2": 22.0}}
	out := labObject("out", 29, 20, map[string]any{"KH": 415.0}, map[string]any{"actionLog": al, "cooldownTime": 105.0})
	r, ok := labReactionOf("W1N1", out)
	want := labReaction{room: "W1N1", x: 29, y: 20, x1: 29, y1: 21, x2: 30, y2: 22, until: 105}
	if !ok || r != want {
		t.Fatalf("reaction %+v %v, want %+v", r, ok, want)
	}
	if _, ok := labReactionOf("W1N1", labObject("out", 29, 20, nil, nil)); ok {
		t.Error("a reaction from a lab that ran none")
	}

	p := &Painter{}
	step := func(tick int64, objs ...screeps.RoomObject) {
		p.liveReactions(&screeps.RoomSnapshot{Room: "W1N1", GameTime: tick, Objects: objs})
	}
	in1 := labObject("in1", 29, 21, map[string]any{"H": 100.0}, nil)
	in2 := labObject("in2", 30, 22, map[string]any{"K": 100.0}, nil)
	step(100, out, in1, in2)
	quiet := labObject("out", 29, 20, map[string]any{"KH": 415.0}, map[string]any{"cooldownTime": 105.0})
	step(103, quiet, in1, in2)
	if _, ok := p.labReactions["out"]; !ok {
		t.Error("the reaction went before the cooldown ended")
	}
	step(106, quiet, in1, in2)
	if _, ok := p.labReactions["out"]; ok {
		t.Error("the reaction stayed after the cooldown ended")
	}
}

// Beam pulses move on with FlowRate and hold still at zero, as while paused.
func TestAdvanceFlow(t *testing.T) {
	p := &Painter{FlowRate: 0.5}
	at := time.Unix(100, 0)
	p.advanceFlow(at)
	if got := p.advanceFlow(at.Add(time.Second)); got != 0.5 {
		t.Errorf("phase %v after a second at 0.5, want 0.5", got)
	}
	p.FlowRate = 0
	if got := p.advanceFlow(at.Add(1500 * time.Millisecond)); got != 0.5 {
		t.Errorf("phase %v while paused, want 0.5", got)
	}
}
