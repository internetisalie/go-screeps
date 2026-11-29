package lua

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseMemoryPath(t *testing.T) {
	for _, c := range []struct {
		in   string
		want MemoryPath
		ok   bool
	}{
		{"", nil, true},
		{"Memory", nil, true},
		{"rooms.W9N7", MemoryPath{{Name: "rooms"}, {Name: "W9N7"}}, true},
		{" Memory.rooms.W9N7 ", MemoryPath{{Name: "rooms"}, {Name: "W9N7"}}, true},
		{"Memoryx.a", MemoryPath{{Name: "Memoryx"}, {Name: "a"}}, true},
		{`creeps["a b"].role`, MemoryPath{{Name: "creeps"}, {Name: "a b"}, {Name: "role"}}, true},
		{`creeps['a.b']`, MemoryPath{{Name: "creeps"}, {Name: "a.b"}}, true},
		{"list[2]", MemoryPath{{Name: "list"}, {Index: 2, Indexed: true}}, true},
		{"rooms.", MemoryPath{{Name: "rooms"}}, true},
		{"list[2", nil, false},
		{"list[x]", nil, false},
	} {
		got, ok := ParseMemoryPath(c.in)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseMemoryPath(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	p := MemoryPath{{Name: "creeps"}, {Name: "a b"}, {Index: 3, Indexed: true}, {Name: "end"}, {Name: "x1"}}
	if got := p.Lua(); got != `Memory.creeps["a b"][3]["end"].x1` {
		t.Errorf("Lua() = %s", got)
	}
	if back, ok := ParseMemoryPath(p.Lua()); !ok || back.ID() != p.ID() {
		t.Errorf("round trip of %s = %v", p.Lua(), back)
	}
	if got := (MemoryPath{{Index: 1, Indexed: true}}).Lua(); got != "Memory[1]" {
		t.Errorf("index at the root = %s", got)
	}
	if (MemoryPath{{Name: "1"}}).ID() == (MemoryPath{{Index: 1, Indexed: true}}).ID() {
		t.Error(`the key "1" and the index 1 share an ID`)
	}
}

// The tree lists one table at a time, typed and sorted, and follows paths
// through string and integer keys.
func TestReadMemory(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory)
    memory.rooms = {W9N7 = {state = "normal", rcl = 4, energy = 1180.5, safe = true}, W9N8 = {}}
    memory.list = {"a", {deep = 1}, "c"}
    memory.Zeta, memory.alpha = 1, 2
    memory.bad = function() end
    memory.mixed = {"a", "b", x = 1}
    memory.holes = {[1] = "a", [3] = "c"}
end
`)
	runner.StepTick()
	paths := []MemoryPath{nil, {{Name: "rooms"}, {Name: "W9N7"}}, {{Name: "list"}, {Name: "2"}}, {{Name: "nope"}}, {{Name: "alpha"}}, {{Name: "mixed"}}}
	view, err := runner.ReadMemory("Con", paths)
	if err != nil {
		t.Fatal(err)
	}
	if view.Values == 0 {
		t.Error("no value count after a turn")
	}
	if got := listingKeys(view.Listings[0]); !reflect.DeepEqual(got, []string{"alpha", "bad", "creeps", "holes", "list", "mixed", "rooms", "Zeta"}) {
		t.Errorf("root keys = %v", got)
	}
	checkRootListing(t, view.Listings[0])
	checkRoomScalars(t, view.Listings[1])
	if got := listingKeys(view.Listings[2]); !reflect.DeepEqual(got, []string{"deep"}) {
		t.Errorf("list.2 = %v; a digit name finds the integer key", got)
	}
	if view.Listings[3].Found || view.Listings[4].Found {
		t.Errorf("a missing path or a scalar lists as a table: %+v", view.Listings[3:5])
	}
	if got := listingKeys(view.Listings[5]); !reflect.DeepEqual(got, []string{"[1]", "[2]", "x"}) {
		t.Errorf("mixed keys = %v; indexes come first, in order", got)
	}
	if _, err := runner.ReadMemory("Nobody", nil); !errors.Is(err, ErrNoSuchBot) {
		t.Errorf("unknown bot: %v", err)
	}
}

// listingKeys is the keys of l's nodes as path text, in listing order.
func listingKeys(l MemoryListing) []string {
	var out []string
	for _, n := range l.Nodes {
		out = append(out, MemoryPath{n.Key}.String())
	}
	return out
}

// checkRootListing checks the nodes of TestReadMemory's root listing: the
// kind, count and array flag of each table, and the function.
func checkRootListing(t *testing.T, root MemoryListing) {
	t.Helper()
	byKey := map[string]MemoryNode{}
	for _, n := range root.Nodes {
		byKey[n.Key.Name] = n
	}
	if n := byKey["list"]; n.Kind != MemoryTable || !n.Array || n.Count != 3 {
		t.Errorf("list = %+v", n)
	}
	if n := byKey["rooms"]; n.Kind != MemoryTable || n.Array || n.Count != 2 {
		t.Errorf("rooms = %+v", n)
	}
	if n := byKey["holes"]; n.Array || n.Count != 2 {
		t.Errorf("holes = %+v; a table with gaps is not an array", n)
	}
	if n := byKey["mixed"]; n.Array || n.Count != 3 {
		t.Errorf("mixed = %+v", n)
	}
	if n := byKey["bad"]; n.Kind != MemoryOther || n.Value != "function" {
		t.Errorf("bad = %+v", n)
	}
}

// checkRoomScalars checks the scalar previews in TestReadMemory's listing of
// rooms.W9N7: a string, an integer, a fraction and a boolean.
func checkRoomScalars(t *testing.T, l MemoryListing) {
	t.Helper()
	room := map[string]MemoryNode{}
	for _, n := range l.Nodes {
		room[n.Key.Name] = n
	}
	for key, want := range map[string]MemoryNode{
		"state":  {Kind: MemoryString, Value: `"normal"`},
		"rcl":    {Kind: MemoryNumber, Value: "4"},
		"energy": {Kind: MemoryNumber, Value: "1180.5"},
		"safe":   {Kind: MemoryBool, Value: "true"},
	} {
		if got := room[key]; got.Kind != want.Kind || got.Value != want.Value {
			t.Errorf("%s = %+v, want %+v", key, got, want)
		}
	}
}

func TestReadMemoryCapsLongTables(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory)
    memory.big = {}
    for i = 1, 1005 do memory.big[i] = i end
end
`)
	runner.StepTick()
	view, err := runner.ReadMemory("Con", []MemoryPath{{{Name: "big"}}})
	if err != nil {
		t.Fatal(err)
	}
	l := view.Listings[0]
	if len(l.Nodes) != maxMemoryChildren || l.More != 5 || l.Nodes[999].Key.Index != 1000 {
		t.Fatalf("big: %d nodes, %d more, last %+v", len(l.Nodes), l.More, l.Nodes[len(l.Nodes)-1].Key)
	}
}

func TestMemoryJSON(t *testing.T) {
	runner, _ := consoleRunner(t, `
return function(game, memory)
    memory.rooms = {W9N7 = {rcl = 4, plans = {"a", "b"}}}
    memory.f = function() end
end
`)
	runner.StepTick()
	out, err := runner.MemoryJSON("Con", MemoryPath{{Name: "rooms"}, {Name: "W9N7"}})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["rcl"] != 4.0 || len(got["plans"].([]any)) != 2 || !strings.Contains(out, "\n  ") {
		t.Fatalf("JSON = %s (%v)", out, err)
	}
	if out, err := runner.MemoryJSON("Con", MemoryPath{{Name: "rooms"}, {Name: "W9N7"}, {Name: "rcl"}}); err != nil || out != "4" {
		t.Errorf("scalar JSON = %q, %v", out, err)
	}
	if _, err := runner.MemoryJSON("Con", MemoryPath{{Name: "nope"}}); err == nil {
		t.Error("a missing path gave JSON")
	}
	if _, err := runner.MemoryJSON("Con", MemoryPath{{Name: "f"}}); err == nil {
		t.Error("a function gave JSON")
	}
}
