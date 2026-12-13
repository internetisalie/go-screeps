package ui

import (
	"reflect"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/style"
)

// wireFactory is a factory making wire (COMMODITIES: 20 a run from 100 silicon, 20 utrium_bar and
// 40 energy, cooldown 8) that holds store and cools until tick 1005.
func wireFactory(store map[string]any) screeps.RoomObject {
	return screeps.RoomObject{
		ID: "f1", Type: "factory", User: "u1", Room: "W9N7", X: 20, Y: 20, Store: store,
		Raw: map[string]any{"product": "wire", "produced": 140.0, "level": 0.0, "cooldownTime": 1005.0},
	}
}

// The factory card reads its product, the cooldown left of the product's, each component held
// against a run's, and the runs the scarcest one allows.
func TestDescribeFactory(t *testing.T) {
	f := describeFactory(wireFactory(map[string]any{"silicon": 350.0, "utrium_bar": 45.0, "energy": 400.0}), 1000)
	if f.product != "wire" || f.cooldown != 5 || f.full != 8 {
		t.Errorf("product %q, cooldown %d of %d; want wire, 5 of 8", f.product, f.cooldown, f.full)
	}
	want := []factoryComponent{{"energy", 400, 40}, {"silicon", 350, 100}, {"utrium_bar", 45, 20}}
	if !reflect.DeepEqual(f.components, want) {
		t.Errorf("components %v, want %v", f.components, want)
	}
	if f.runs != 2 {
		t.Errorf("runs %d, want 2 (utrium_bar's)", f.runs)
	}
	if f := describeFactory(wireFactory(nil), 1005); f.cooldown != 0 || f.runs != 0 {
		t.Errorf("empty and ready: cooldown %d, runs %d", f.cooldown, f.runs)
	}
	idle := describeFactory(screeps.RoomObject{Type: "factory", Raw: map[string]any{"level": 2.0}}, 0)
	if idle.product != "" || idle.level != 2 || idle.components != nil {
		t.Errorf("a factory with no product: %+v", idle)
	}
}

// The deposit card reads its cooldown left, its last, what was taken and when it decays, and the
// creeps beside it by owner.
func TestDescribeDeposit(t *testing.T) {
	dep := screeps.RoomObject{Type: "deposit", X: 10, Y: 10, Raw: map[string]any{
		"depositType": "silicon", "harvested": 4520.0, "lastCooldown": 25.0, "cooldownTime": 1012.0, "decayTime": 50000.0,
	}}
	d := describeDeposit(dep, 1000)
	if d.resource != "silicon" || d.harvested != 4520 || d.last != 25 || d.cooldown != 12 || d.decay != 49000 {
		t.Errorf("deposit %+v", d)
	}
	creep := func(user string, x, y int) screeps.RoomObject {
		return screeps.RoomObject{Type: "creep", User: user, X: x, Y: y}
	}
	objs := []screeps.RoomObject{
		dep, creep("b", 11, 11), creep("a", 9, 10), creep("b", 10, 9), creep("a", 12, 10),
		{Type: "tombstone", User: "a", X: 10, Y: 11},
	}
	want := []depositWorker{{"a", 1}, {"b", 2}}
	if got := depositWorkersOf(dep, objs); !reflect.DeepEqual(got, want) {
		t.Errorf("workers %v, want %v", got, want)
	}
}

// The Factory layer card follows the product back to its components: a deposit resource from the
// highway, a bar from the room's mineral; and on to what the room holds and its terminal sold.
func TestFactoryPipelineOf(t *testing.T) {
	objs := []screeps.RoomObject{
		wireFactory(map[string]any{"silicon": 100.0, "wire": 20.0}),
		{Type: "storage", Store: map[string]any{"silicon": 900.0, "U": 1800.0, "utrium_bar": 40.0}},
		{Type: "terminal", Store: map[string]any{"wire": 60.0}},
		{Type: "container", Store: map[string]any{"U": 5000.0}},
	}
	order := &engine.TransactionOrder{}
	deals := []engine.Transaction{
		{Sender: "u1", From: "W9N7", ResourceType: "wire", Amount: 500, Order: order},
		{Sender: "u1", From: "W9N7", ResourceType: "wire", Amount: 200, Order: order},
		{Sender: "u1", From: "W9N7", ResourceType: "wire", Amount: 999}, // a send
		{Sender: "u2", From: "W9N7", ResourceType: "wire", Amount: 999, Order: order},
		{Sender: "u1", From: "W8N6", ResourceType: "wire", Amount: 999, Order: order},
		{Sender: "u1", From: "W9N7", ResourceType: "silicon", Amount: 999, Order: order},
	}
	p := factoryPipelineOf(objs, 1000, deals)
	if !p.factory || p.product != "wire" || p.perRun != 20 || p.energy != 40 || p.cooldown != 5 || p.cycle != 8 || p.made != 140 {
		t.Errorf("pipeline %+v", p)
	}
	want := []factoryInput{
		{res: "silicon", held: 1000, deposit: true},
		{res: "utrium_bar", held: 40, bar: &factoryStep{mineral: "U", held: 1800, take: 500, makes: 100, cooldown: 20}},
	}
	if !reflect.DeepEqual(p.inputs, want) {
		t.Errorf("inputs %+v %+v, want %+v %+v", p.inputs[0], p.inputs[1], want[0], want[1])
	}
	if p.stock != 80 || !p.market || p.sold != 700 {
		t.Errorf("stock %d, market %v, sold %d; want 80, true, 700", p.stock, p.market, p.sold)
	}
	if remote := factoryPipelineOf(objs, 1000, nil); remote.market || remote.sold != 0 {
		t.Errorf("no deals: market %v, sold %d", remote.market, remote.sold)
	}
	if none := factoryPipelineOf(objs[1:], 1000, deals); none.factory {
		t.Error("a room with no factory has a pipeline")
	}
}

// A resource takes the style's colour, its deposit's for a deposit commodity, its mineral's for a
// bar, and a compound's as the labs show it.
func TestResourceInk(t *testing.T) {
	sty := style.Default
	cases := map[string]string{
		"silicon": "silicon", "wire": "silicon", "switch": "silicon", "cell": "biomass",
		"alloy": "metal", "condensate": "mist", "utrium_bar": "U", "oxidant": "O", "energy": "energy",
	}
	for res, from := range cases {
		if got, want := resourceInkOf(sty, res), sty.Market.Resource[from]; got != want {
			t.Errorf("%s: %v, want %s's %v", res, got, from, want)
		}
	}
	if got := barMineral("ghodium_melt"); got != "G" {
		t.Errorf("ghodium_melt's mineral %q, want G", got)
	}
	if got := barMineral("wire"); got != "" {
		t.Errorf("wire is not a bar, got %q", got)
	}
}

// The Industry filter keeps the labs' events and the factory's; the others keep their own kind.
func TestEventShown(t *testing.T) {
	for _, c := range []struct {
		filter, kind string
		want         bool
	}{{"", "factory", true}, {"lab", "lab", true}, {"lab", "factory", true}, {"trade", "factory", false}, {"factory", "lab", false}} {
		if got := eventShown(c.filter, c.kind); got != c.want {
			t.Errorf("filter %q, event %q: %v, want %v", c.filter, c.kind, got, c.want)
		}
	}
}
