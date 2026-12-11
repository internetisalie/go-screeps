package ui

import (
	"reflect"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
)

func pipeLab(id string, x, y int, store map[string]any, raw map[string]any) screeps.RoomObject {
	if raw == nil {
		raw = map[string]any{}
	}
	return screeps.RoomObject{ID: id, Type: "lab", X: x, Y: y, Store: store, Raw: raw}
}

// reactionLog is an output lab's actionLog for a reaction from the input labs at (10, 10) and
// (11, 10).
func reactionLog() map[string]any {
	return map[string]any{"runReaction": map[string]any{"x": 10.0, "y": 10.0, "x1": 10.0, "y1": 10.0, "x2": 11.0, "y2": 10.0}}
}

func boostedCreep(name string, parts ...string) screeps.RoomObject {
	var body []any
	for _, p := range parts {
		m := map[string]any{"type": "carry"}
		if p != "" {
			m["boost"] = p
		}
		body = append(body, m)
	}
	return screeps.RoomObject{ID: name, Type: "creep", Name: name, Raw: map[string]any{"body": body}}
}

// A reaction is read from the output lab's log: its reagents from the input labs, its rate from
// REACTION_TIME, the soonest cooldown, what the labs and the room hold, and the creeps boosted
// with its product.
func TestPipelinesOf(t *testing.T) {
	objs := []screeps.RoomObject{
		pipeLab("in1", 10, 10, map[string]any{"K": 400.0, "energy": 2000.0}, nil),
		pipeLab("in2", 11, 10, map[string]any{"H": 300.0}, nil),
		pipeLab("out", 10, 11, map[string]any{"KH": 445.0}, map[string]any{"actionLog": reactionLog(), "cooldownTime": 107.0}),
		{ID: "st", Type: "storage", Store: map[string]any{"K": 1000.0, "KH": 425.0, "energy": 9000.0}},
		boostedCreep("hauler_1", "KH", "KH", ""),
		boostedCreep("hauler_2", "KH"),
		boostedCreep("upgrader_3", "GH"),
	}
	p := pipelinesOf(objs, 100)
	if len(p.rows) != 1 {
		t.Fatalf("%d reactions, want 1", len(p.rows))
	}
	checkKH(t, p.rows[0])
	if len(p.boostOnly) != 1 || p.boostOnly[0].compound != "GH" {
		t.Errorf("boosts of compounds not made %+v, want GH", p.boostOnly)
	}
	if got := labSummary(p); got != "K + H → KH · 0.5/t" {
		t.Errorf("summary %q", got)
	}
}

// checkKH checks TestPipelinesOf's KH reaction, its reagents in the order KH spells them.
func checkKH(t *testing.T, r labPipeline) {
	t.Helper()
	boosts := r.boosts
	r.boosts = nil
	want := labPipeline{
		product: "KH", a: "K", b: "H", outputs: 1, rate: 0.5, cooldown: 7, cycle: 10,
		inA: 400, inB: 300, made: 445, stockA: 1400, stockB: 300, stock: 870,
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("reaction %+v, want %+v", r, want)
	}
	wantBoost := labBoostUse{compound: "KH", role: "hauler", part: "carry", creeps: 2, parts: 3, stock: 870}
	if len(boosts) != 1 || boosts[0] != wantBoost || boosts[0].used() != 90 || boosts[0].effect() != "+100% capacity" {
		t.Errorf("KH boosts %+v, want %+v", boosts, wantBoost)
	}
}

// A reaction on a tick the viewer did not see counts from its recentActions, until it is
// labRecent cycles old.
func TestPipelinesFromRecentActions(t *testing.T) {
	recent := func(tick float64) []screeps.RoomObject {
		return []screeps.RoomObject{
			pipeLab("in1", 10, 10, map[string]any{"K": 400.0}, nil),
			pipeLab("in2", 11, 10, map[string]any{"H": 300.0}, nil),
			pipeLab("out", 10, 11, map[string]any{"KH": 5.0}, map[string]any{"recentActions": map[string]any{"tick": tick, "log": reactionLog()}}),
		}
	}
	if p := pipelinesOf(recent(95), 100); len(p.rows) != 1 {
		t.Error("a reaction 5 ticks ago is not running")
	}
	p := pipelinesOf(recent(60), 100)
	if len(p.rows) != 0 {
		t.Error("a reaction 40 ticks ago, 4 cycles, still runs")
	}
	if labSummary(p) != "idle" || labSummary(labPipelines{}) != "no labs" {
		t.Errorf("summaries %q %q", labSummary(p), labSummary(labPipelines{}))
	}
}

// Two output labs making the same product are one row: twice the rate, and the cooldown of the
// one ready soonest.
func TestPipelinesJoinOutputs(t *testing.T) {
	objs := []screeps.RoomObject{
		pipeLab("in1", 10, 10, map[string]any{"K": 400.0}, nil),
		pipeLab("in2", 11, 10, map[string]any{"H": 300.0}, nil),
		pipeLab("out1", 10, 11, map[string]any{"KH": 5.0}, map[string]any{"actionLog": reactionLog(), "cooldownTime": 108.0}),
		pipeLab("out2", 11, 11, map[string]any{"KH": 5.0}, map[string]any{"actionLog": reactionLog(), "cooldownTime": 103.0}),
	}
	p := pipelinesOf(objs, 100)
	if len(p.rows) != 1 || p.rows[0].outputs != 2 || p.rows[0].rate != 1 || p.rows[0].cooldown != 3 || p.rows[0].made != 10 || p.rows[0].inA+p.rows[0].inB != 700 {
		t.Errorf("rows %+v, want one of 2 outputs, 1/t, 3 ticks left, inputs counted once", p.rows)
	}
}

// Reagents read in the order the product's name spells them, whichever input lab holds which.
func TestReagentOrder(t *testing.T) {
	for _, c := range [][4]string{
		{"KH", "H", "K", "K H"},
		{"KH", "K", "H", "K H"},
		{"OH", "H", "O", "O H"},
		{"XGH2O", "GH2O", "X", "X GH2O"},
		{"G", "ZK", "UL", "UL ZK"},
		{"GH2O", "OH", "GH", "GH OH"},
	} {
		a, b := reagentOrder(c[0], c[1], c[2])
		if a+" "+b != c[3] {
			t.Errorf("%s from %s, %s: %s %s, want %s", c[0], c[1], c[2], a, b, c[3])
		}
	}
}

// A lab can be loaded with every base mineral and compound, each once, by tier.
func TestLabLoadGroups(t *testing.T) {
	where := map[string]string{}
	n := 0
	for _, g := range labLoadGroups() {
		for _, res := range g.res {
			if where[res] != "" {
				t.Errorf("%s in %s and %s", res, where[res], g.label)
			}
			where[res] = g.label
			n++
		}
	}
	if n != len(engine.BaseMinerals)+len(engine.ReactionTime) {
		t.Errorf("%d to load, want %d", n, len(engine.BaseMinerals)+len(engine.ReactionTime))
	}
	for res, want := range map[string]string{"X": "Base minerals", "KH": "Tier 1 and intermediates", "G": "Tier 1 and intermediates", "GH2O": "Tier 2", "XGH2O": "Tier 3"} {
		if where[res] != want {
			t.Errorf("%s in %q, want %q", res, where[res], want)
		}
	}
}
