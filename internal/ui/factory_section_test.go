package ui

import (
	"reflect"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/style"

	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// wireFactory is a factory making wire (COMMODITIES: 20 a run from 100 silicon, 20 utrium_bar and
// 40 energy, cooldown 8) that holds store and cools until tick 1005.
func wireFactory(store map[string]any) screeps.RoomObject {
	return screeps.RoomObject{
		ID: "f1", Type: "factory", User: "u1", Room: "W9N7", X: 20, Y: 20, Store: store,
		Raw: map[string]any{"product": "wire", "made": 140.0, "level": 0.0, "cooldownTime": 1005.0},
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
	p := factoryPipelineOf(objs, 1000, "", deals)
	if !p.factory || p.product != "wire" || p.perRun != 20 || p.energy != 40 || p.cooldown != 5 || p.cycle != 8 || p.made != 140 {
		t.Errorf("pipeline %+v", p)
	}
	want := []factoryInput{
		{res: "silicon", held: 1000, need: 100},
		{res: "utrium_bar", held: 40, need: 20, bar: &factoryStep{mineral: "U", held: 1800, take: 500, makes: 100, cooldown: 20}},
	}
	if !reflect.DeepEqual(p.inputs, want) {
		t.Errorf("inputs %+v %+v, want %+v %+v", p.inputs[0], p.inputs[1], want[0], want[1])
	}
	if p.stock != 80 || !p.market || p.sold != 700 {
		t.Errorf("stock %d, market %v, sold %d; want 80, true, 700", p.stock, p.market, p.sold)
	}
	if remote := factoryPipelineOf(objs, 1000, "", nil); remote.market || remote.sold != 0 {
		t.Errorf("no deals: market %v, sold %d", remote.market, remote.sold)
	}
	if none := factoryPipelineOf(objs[1:], 1000, "", deals); none.factory {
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

// The bundled bots keep the factory's chain target in Memory.rooms[room].chain.target.
func TestChainTargetOf(t *testing.T) {
	mem := map[string]any{"chain": map[string]any{"target": "switch", "at": 900.0}}
	if got := chainTargetOf(mem); got != "switch" {
		t.Errorf("target %q, want switch", got)
	}
	for _, m := range []map[string]any{nil, {}, {"chain": "x"}, {"chain": map[string]any{}}} {
		if got := chainTargetOf(m); got != "" {
			t.Errorf("%v: target %q, want none", m, got)
		}
	}
}

// The card leads to the chain's target while the factory makes it or something in its recipes,
// down to the bars, and to what it makes otherwise.
func TestChainHead(t *testing.T) {
	cases := []struct{ target, making, want string }{
		{"switch", "oxidant", "switch"},
		{"switch", "utrium_bar", "switch"},
		{"switch", "wire", "switch"},
		{"transistor", "oxidant", "transistor"},
		{"switch", "", "switch"},
		{"switch", "composite", "composite"},
		{"switch", "U", "U"},
		{"", "wire", "wire"},
		{"nothing", "wire", "wire"},
	}
	for _, c := range cases {
		if got := chainHead(c.target, c.making); got != c.want {
			t.Errorf("target %q making %q: %q, want %q", c.target, c.making, got, c.want)
		}
	}
}

// Toward a levelled target the card shows its level and the operated time left, each input held
// against a run of it, a bar under its mineral, and another commodity under its own parts.
func TestFactoryPipelineToward(t *testing.T) {
	f := screeps.RoomObject{
		ID: "f1", Type: "factory", User: "u1", Room: "W9N7", Store: map[string]any{"oxidant": 20.0},
		Raw: map[string]any{
			"product": "oxidant", "made": 300.0, "level": 1.0, "cooldownTime": 990.0,
			"madeOf":  map[string]any{"oxidant": 300.0, "switch": 12.0},
			"effects": []any{map[string]any{"power": 19.0, "level": 1.0, "endTime": 1742.0, "duration": 1000.0}},
		},
	}
	objs := []screeps.RoomObject{f, {Type: "storage", Store: map[string]any{"wire": 40.0, "utrium_bar": 75.0, "silicon": 1500.0, "U": 1400.0, "O": 3700.0}}}
	p := factoryPipelineOf(objs, 1000, "switch", nil)
	if p.product != "switch" || p.making != "oxidant" || p.level != 1 || p.factoryLevel != 1 || p.made != 12 || p.perRun != 5 {
		t.Errorf("pipeline %+v", p)
	}
	if p.operated != 742 || p.full != 1000 {
		t.Errorf("operated %d of %d, want 742 of 1000", p.operated, p.full)
	}
	want := []factoryInput{
		{res: "oxidant", held: 20, need: 95, bar: &factoryStep{mineral: "O", held: 3700, take: 500, makes: 100, cooldown: 20}},
		{res: "utrium_bar", held: 75, need: 35, bar: &factoryStep{mineral: "U", held: 1400, take: 500, makes: 100, cooldown: 20}},
		{res: "wire", held: 40, need: 40, parts: []factoryPart{{"silicon", 1500}, {"utrium_bar", 75}}},
	}
	if !reflect.DeepEqual(p.inputs, want) {
		t.Errorf("inputs %+v, want %+v", p.inputs, want)
	}
}

// The factory card's product block adds the level with the operated time left once the factory
// has a level, and the chain's target when it is another commodity.
func TestFactorySectionProduct(t *testing.T) {
	f := wireFactory(map[string]any{})
	f.Raw["level"] = 1.0
	f.Raw["effects"] = []any{map[string]any{"power": 19.0, "level": 1.0, "endTime": 1300.0, "duration": 1000.0}}
	d := describeFactory(f, 1000)
	if d.operated != 300 || d.operatedFull != 1000 {
		t.Errorf("operated %d of %d, want 300 of 1000", d.operated, d.operatedFull)
	}
	rows := func(d *factoryDetails) int {
		box, _ := factorySection{f: d, th: viewerTheme().Dark}.product().(basic.Container)
		col, _ := box.Child.(basic.Column)
		return len(col.Children)
	}
	for _, c := range []struct {
		level  int
		target string
		want   int
	}{{0, "", 1}, {1, "", 3}, {1, "wire", 3}, {1, "switch", 5}, {0, "switch", 3}} {
		d.level, d.target = c.level, c.target
		if got := rows(d); got != c.want {
			t.Errorf("level %d, target %q: %d rows, want %d", c.level, c.target, got, c.want)
		}
	}
}
