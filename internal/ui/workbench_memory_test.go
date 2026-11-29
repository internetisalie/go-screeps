package ui

import (
	"slices"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/text"

	"go-screeps/internal/lua"
)

func name(s string) lua.MemoryKey { return lua.MemoryKey{Name: s} }
func index(i int64) lua.MemoryKey { return lua.MemoryKey{Index: i, Indexed: true} }

func path(keys ...lua.MemoryKey) lua.MemoryPath { return lua.MemoryPath(keys) }

func table(k lua.MemoryKey, count int) lua.MemoryNode {
	return lua.MemoryNode{Key: k, Kind: lua.MemoryTable, Count: count}
}

// fakeMemory answers reads from a fixed tree, as LocalRunner.ReadMemory would.
var fakeMemory = map[string][]lua.MemoryNode{
	path().ID():                            {table(name("creeps"), 0), table(name("rooms"), 2), {Key: name("tick"), Kind: lua.MemoryNumber, Value: "7"}},
	path(name("rooms")).ID():               {table(name("W9N7"), 1), table(name("W9N8"), 0)},
	path(name("rooms"), name("W9N7")).ID(): {{Key: name("state"), Kind: lua.MemoryString, Value: `"normal"`}},
}

func readFake(m *memoryTree) {
	paths := m.openPaths()
	view := lua.MemoryView{Values: 42, Listings: make([]lua.MemoryListing, len(paths))}
	for i, p := range paths {
		if nodes, ok := fakeMemory[p.ID()]; ok {
			view.Listings[i] = lua.MemoryListing{Nodes: nodes, Found: true}
		}
	}
	m.apply(paths, view)
}

// labels lists the lines under the line with id, one level down.
func labels(m *memoryTree, id string) []string {
	rows := m.rows()
	var out []string
	for i, r := range rows {
		if r.id != id || r.more || r.loading {
			continue
		}
		for _, c := range rows[i+1:] {
			if c.depth <= r.depth {
				break
			}
			if c.depth == r.depth+1 {
				out = append(out, m.label(c))
			}
		}
	}
	return out
}

// The tree reads only open tables, and forgets a table once it closes so it
// is read afresh when it opens again.
func TestMemoryTreeReadsOpenTables(t *testing.T) {
	var m memoryTree
	m.reset("Bot")
	readFake(&m)
	if got := labels(&m, memoryRoot); !slices.Equal(got, []string{"creeps  {0}", "rooms  {2}", "tick: 7"}) {
		t.Fatalf("root = %v", got)
	}
	if got := m.label(memoryRow{id: memoryRoot}); got != "Memory  42 values" {
		t.Errorf("root label = %q", got)
	}
	rooms, w9n7 := path(name("rooms")).ID(), path(name("rooms"), name("W9N7")).ID()
	if m.hasChildren(path(name("creeps")).ID()) || !m.hasChildren(rooms) || m.hasChildren(path(name("tick")).ID()) {
		t.Error("only a table with entries opens")
	}
	if len(m.openPaths()) != 1 {
		t.Fatalf("open paths = %v", m.openPaths())
	}
	m.open[rooms] = true
	if rows := m.rows(); len(rows) != 5 || !rows[3].loading {
		t.Fatalf("an open table not read yet shows a reading line: %+v", rows)
	}
	m.open[w9n7] = true
	readFake(&m)
	readFake(&m) // W9N7 shows only once rooms is read
	if got := labels(&m, w9n7); !slices.Equal(got, []string{`state: "normal"`}) {
		t.Fatalf("W9N7 = %v", got)
	}
	m.toggle(rooms)
	readFake(&m)
	if _, ok := m.children[rooms]; ok {
		t.Error("a closed table kept its entries")
	}
	if _, ok := m.nodes[w9n7]; ok {
		t.Error("a row under a closed table was kept")
	}
	if _, ok := m.nodes[rooms]; !ok {
		t.Error("the closed table's own row went")
	}
	if m.open[w9n7] {
		t.Error("a table under a closed one stayed open")
	}
}

func TestMemoryTreeLongTable(t *testing.T) {
	var m memoryTree
	m.reset("Bot")
	m.apply([]lua.MemoryPath{nil}, lua.MemoryView{Listings: []lua.MemoryListing{{Nodes: []lua.MemoryNode{table(index(1), 3)}, More: 9, Found: true}}})
	rows := m.rows()
	if got := labels(&m, memoryRoot); len(rows) != 3 || got[0] != "[1]  {3}" || got[1] != "… 9 more" || !rows[2].more {
		t.Fatalf("long table = %v", got)
	}
	if m.hasChildren(rows[2].id) {
		t.Error("the more row opens")
	}
	m.selected, m.picked = rows[1].id, true
	if m.key(input.KeyDown); m.selected != rows[1].id {
		t.Errorf("down onto the more line selected %q", m.selected)
	}
	m.selected = memoryRoot
	if m.key(input.KeyEnd); m.selected != rows[1].id {
		t.Errorf("end past the more line selected %q", m.selected)
	}
	m.nodes[rows[1].id] = lua.MemoryNode{Key: index(1), Kind: lua.MemoryTable, Count: 3, Array: true}
	if got := m.label(rows[1]); got != "[1]  [3]" {
		t.Errorf("array label = %q", got)
	}
}

// The search box opens the tables on the way to a path as they are read,
// and selects the key, or the first key the last step starts.
func TestMemoryTreeSeek(t *testing.T) {
	seek := func(text string) *memoryTree {
		var m memoryTree
		m.reset("Bot")
		readFake(&m)
		m.seek, _ = lua.ParseMemoryPath(text)
		for range 5 {
			if m.seekStep() {
				return &m
			}
			readFake(&m)
		}
		t.Fatalf("seek %q never finished", text)
		return nil
	}
	for _, c := range []struct {
		text, selected, status string
	}{
		{"rooms.W9N7.state", path(name("rooms"), name("W9N7"), name("state")).ID(), ""},
		{"Memory.rooms.w9n8", path(name("rooms"), name("W9N8")).ID(), ""}, // prefix, any case
		{"rooms.W9", path(name("rooms"), name("W9N7")).ID(), ""},
		{"rooms.W1", "", "No key Memory.rooms.W1"},
		{"nope.x", "", "No key Memory.nope"},
		{"tick.x", "", "Memory.tick is not a table"},
	} {
		m := seek(c.text)
		if c.selected != "" && (!m.picked || m.selected != c.selected) {
			t.Errorf("%q selected %q", c.text, m.selected)
		}
		if c.selected == "" && m.picked {
			t.Errorf("%q selected %q", c.text, m.selected)
		}
		if m.status != c.status {
			t.Errorf("%q status = %q, want %q", c.text, m.status, c.status)
		}
		if c.selected != "" && !m.open[path(name("rooms")).ID()] {
			t.Errorf("%q did not open rooms", c.text)
		}
	}
}

func TestMemoryKeyMatches(t *testing.T) {
	for _, c := range []struct {
		have, want lua.MemoryKey
		prefix, ok bool
	}{
		{index(2), name("2"), false, true},
		{index(2), index(2), false, true},
		{name("2"), name("2"), false, true},
		{name("2"), index(2), false, false},
		{index(12), name("1"), true, true},
		{name("W9N7"), name("w9"), true, true},
		{name("W9N7"), name("w9"), false, false},
		{name("W9N7"), name(""), true, false},
	} {
		if got := memoryKeyMatches(c.have, c.want, c.prefix); got != c.ok {
			t.Errorf("memoryKeyMatches(%+v, %+v, %v) = %v", c.have, c.want, c.prefix, got)
		}
	}
	if groupThousands(1234567) != "1,234,567" || groupThousands(999) != "999" {
		t.Error("groupThousands")
	}
}

// The keys of a tree: Up and Down move, Right opens and then enters, Left
// closes and then goes to the parent, Enter opens and closes.
func TestMemoryTreeKeys(t *testing.T) {
	var m memoryTree
	m.reset("Bot")
	readFake(&m)
	rooms := path(name("rooms")).ID()
	press := func(k input.KeyCode) bool { t.Helper(); return pressMemoryKey(t, &m, k) }
	press(input.KeyDown) // nothing selected: Memory
	if !m.picked || m.selected != memoryRoot {
		t.Fatalf("first key selected %q", m.selected)
	}
	press(input.KeyDown)
	press(input.KeyDown)
	wantSelected(t, &m, rooms, "down twice = %q")
	if !press(input.KeyRight) || !m.open[rooms] {
		t.Fatal("right did not open rooms")
	}
	press(input.KeyRight)
	wantSelected(t, &m, path(name("rooms"), name("W9N7")).ID(), "right on an open table = %q")
	press(input.KeyLeft)
	if m.selected != rooms || !m.open[rooms] {
		t.Fatalf("left on a closed table goes to its parent: %q", m.selected)
	}
	press(input.KeyDown)
	press(input.KeyDown)
	wantSelected(t, &m, path(name("rooms"), name("W9N8")).ID(), "down twice from rooms = %q")
	press(input.KeyLeft) // from W9N8, below its sibling W9N7
	wantSelected(t, &m, rooms, "left goes to the parent, past siblings: %q")
	press(input.KeyLeft)
	if m.open[rooms] || m.selected != rooms {
		t.Fatal("left on an open table closes it")
	}
	press(input.KeyEnd)
	wantSelected(t, &m, path(name("tick")).ID(), "end = %q")
	press(input.KeyUp)
	wantSelected(t, &m, rooms, "up = %q")
	if !press(input.KeyEnter) || !m.open[rooms] {
		t.Fatal("enter did not open rooms")
	}
	press(input.KeyHome)
	wantSelected(t, &m, memoryRoot, "home = %q")
	if took, _ := m.key(input.KeyA); took {
		t.Error("a letter was taken")
	}
}

// pressMemoryKey sends k to the tree, which must take it, and reads the
// fake Memory again when a table opened. It reports whether one did.
func pressMemoryKey(t *testing.T, m *memoryTree, k input.KeyCode) bool {
	t.Helper()
	took, opened := m.key(k)
	if !took {
		t.Fatalf("key %v not taken", k)
	}
	if opened {
		readFake(m)
	}
	return opened
}

// wantSelected stops the test unless the tree's selection is want; format
// takes the selection as its one argument.
func wantSelected(t *testing.T, m *memoryTree, want, format string) {
	t.Helper()
	if m.selected != want {
		t.Fatalf(format, m.selected)
	}
}

// Lines are colored as code: keys, punctuation, values by type, and table
// counts as comments.
func TestMemoryTreeSpans(t *testing.T) {
	var m memoryTree
	m.reset("Bot")
	readFake(&m)
	m.open[path(name("rooms")).ID()] = true
	readFake(&m)
	m.open[path(name("rooms"), name("W9N7")).ID()] = true
	readFake(&m)
	syn := defaultViewerStyle.Syntax
	colors := func(id string) []geom.Color {
		var out []geom.Color
		for _, sp := range m.spans(memoryRow{id: id}, defaultViewerStyle, text.Style{}) {
			out = append(out, sp.Style.Color)
		}
		return out
	}
	for _, c := range []struct {
		id   string
		want []geom.Color
	}{
		{path(name("rooms"), name("W9N7"), name("state")).ID(), []geom.Color{syn.PropertyKey, syn.Punctuation, syn.String}},
		{path(name("tick")).ID(), []geom.Color{syn.PropertyKey, syn.Punctuation, syn.Number}},
		{path(name("rooms")).ID(), []geom.Color{syn.PropertyKey, syn.Comment}},
	} {
		if got := colors(c.id); !slices.Equal(got, c.want) {
			t.Errorf("%q colors = %v, want %v", c.id, got, c.want)
		}
	}
	m.nodes["b"] = lua.MemoryNode{Key: name("ok"), Kind: lua.MemoryBool, Value: "true"}
	if got := colors("b"); !slices.Equal(got, []geom.Color{syn.PropertyKey, syn.Punctuation, syn.Boolean}) {
		t.Errorf("bool colors = %v", got)
	}
}
