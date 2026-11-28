package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// creepMemory is the top level of one creep's Memory entry, as the selection
// card last read it. It is read only while the card's Memory section is
// open, off the UI thread, as the Console's Memory tree reads.
type creepMemory struct {
	id      string           // the creep read
	nodes   []lua.MemoryNode // its entry's fields, when found
	found   bool             // the entry exists and is a table
	read    bool             // id has been read at least once
	reading bool
	last    time.Time
}

// creepMemoryPath is where a creep's Memory lives: Memory.creeps[name], or
// Memory.powerCreeps[name] for a power creep.
func creepMemoryPath(obj screeps.RoomObject) lua.MemoryPath {
	table := "creeps"
	if obj.Type == "powerCreep" {
		table = "powerCreeps"
	}
	return lua.MemoryPath{{Name: table}, {Name: obj.Name}}
}

// openCreep is the creep whose Memory section is open, if it is the entity
// the selection card shows, and the bot that owns it.
func (s *worldPaneState) openCreep() (screeps.RoomObject, string, bool) {
	if s.openMemoryID == "" || s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		return screeps.RoomObject{}, "", false
	}
	stack := selectionStack(s)
	i := s.selectedStackIdx
	if i < 0 || i >= len(stack) {
		i = 0
	}
	if len(stack) == 0 || stack[i].ID != s.openMemoryID {
		return screeps.RoomObject{}, "", false
	}
	obj := stack[i]
	return obj, s.snap.Users[obj.User], true
}

// readCreepMemory reads the open creep's Memory entry again, at most twice a
// second unless now. It reads nothing while no section is open.
func (s *worldPaneState) readCreepMemory(now bool) {
	runner := s.session.localRunner
	obj, bot, ok := s.openCreep()
	m := &s.creepMemory
	if runner == nil || !ok || bot == "" || m.reading {
		return
	}
	if m.id == obj.ID && !now && time.Since(m.last) < memoryRefresh {
		return
	}
	id, path, post := obj.ID, creepMemoryPath(obj), s.Poster()
	m.reading = true
	go func() {
		view, err := runner.ReadMemory(bot, []lua.MemoryPath{path})
		post(func() {
			s.SetState(func() {
				m.reading, m.last = false, time.Now()
				m.id, m.read, m.found, m.nodes = id, true, false, nil
				if err == nil && len(view.Listings) == 1 && view.Listings[0].Found {
					m.found, m.nodes = true, view.Listings[0].Nodes
				}
			})
		})
	}()
}

// creepMemorySection is the selection card's view of a creep's Memory entry:
// its top-level fields, with nested tables summarised. The whole entry is
// one press away in the Console's Memory tree.
type creepMemorySection struct {
	core.StatelessBase
	path        lua.MemoryPath
	memory      *creepMemory // nil until read for this creep
	open        bool
	toggle      func()
	openConsole func()
	th          *theme.Theme
}

// creepMemoryFirst are the fields listed ahead of the rest, in this order.
var creepMemoryFirst = []string{"role", "room", "targetRoom"}

func (c creepMemorySection) Build(core.BuildContext) core.Widget {
	sty := styleOf(c.th)
	style := c.th.Text.Caption.WithSize(10.5).WithMaxLines(1)
	icon := basic.SizedBox{Width: theme.Space12, Height: theme.Space12, Child: control.CustomPaint{Painter: iconPainter{path: icons.Glyph("memory"), color: sty.Status.Info}}}
	var trailing core.Widget
	if c.open && c.memory != nil && c.memory.found {
		trailing = basic.Text{Content: fieldCount(len(c.memory.nodes)), Style: style.WithColor(sty.Text.Secondary)}
	}
	header := []core.Widget{
		basic.Expanded{Child: overlay.Tooltip{Message: c.path.Lua(), Child: disclosureHeader{
			title: "Memory", leading: icon, expanded: c.open, toggle: c.toggle, style: style.WithColor(sty.Text.Primary), trailing: trailing,
		}}},
		widgets.IconButton("Open in Console", "Open "+c.path.Lua()+" in the Console", icons.Glyph("console"), false, c.openConsole),
	}
	children := []core.Widget{basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space8, Children: header}}
	if c.open {
		children = append(children, c.fields(style))
	}
	return widgets.Box(c.th, sty.Surface.Properties, sty.Surface.Border, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: children})
}

func fieldCount(n int) string {
	if n == 1 {
		return "1 field"
	}
	return fmt.Sprintf("%d fields", n)
}

const memoryFieldHeight = 18

// fields lists the entry's fields, five lines tall and scrolling past that.
func (c creepMemorySection) fields(style text.Style) core.Widget {
	sty := styleOf(c.th)
	note := func(s string) core.Widget { return basic.Text{Content: s, Style: style.WithColor(sty.Text.Secondary)} }
	switch {
	case c.memory == nil:
		return note("Reading Memory…")
	case !c.memory.found:
		return note("No memory entry")
	case len(c.memory.nodes) == 0:
		return note("No fields")
	}
	nodes := slices.Clone(c.memory.nodes)
	rank := func(n lua.MemoryNode) int {
		if i := slices.Index(creepMemoryFirst, n.Key.Name); i >= 0 && !n.Key.Indexed {
			return i
		}
		return len(creepMemoryFirst)
	}
	slices.SortStableFunc(nodes, func(a, b lua.MemoryNode) int { return rank(a) - rank(b) })
	var rows []core.Widget
	for _, n := range nodes {
		rows = append(rows, memoryField{key: memoryKeyLabel(n.Key), value: memoryValueLabel(n), style: style})
	}
	content := basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows}
	return basic.SizedBox{Height: float32(min(len(rows), 5)) * memoryFieldHeight, Child: basic.Scroll{Child: content}}
}

// memoryValueLabel shows a scalar as its preview, a string without its
// quotes, and a table by its size.
func memoryValueLabel(n lua.MemoryNode) string {
	switch n.Kind {
	case lua.MemoryTable:
		if n.Array {
			return fmt.Sprintf("[%d]", n.Count)
		}
		return fmt.Sprintf("{%s}", fieldCount(n.Count))
	case lua.MemoryString:
		return strings.TrimSuffix(strings.TrimPrefix(n.Value, `"`), `"`)
	}
	return n.Value
}

type memoryField struct {
	core.StatelessBase
	key, value string
	style      text.Style
}

func (r memoryField) Build(ctx core.BuildContext) core.Widget {
	sty := styleOf(basic.ThemeOf(ctx))
	cell := func(s string, col geom.Color) core.Widget {
		return overlay.Tooltip{Message: s, Child: basic.Text{Content: s, Style: r.style.WithColor(col)}}
	}
	key := basic.SizedBox{Width: 92, Child: cell(r.key, sty.Text.Secondary)}
	value := basic.Expanded{Child: cell(r.value, sty.Text.Primary)}
	return basic.SizedBox{Height: memoryFieldHeight, Child: basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space6, Children: []core.Widget{key, value}}}
}
