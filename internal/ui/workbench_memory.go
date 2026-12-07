package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// memoryRefresh is how often the open tables of the Memory tree are read
// again while the simulation runs.
const memoryRefresh = 500 * time.Millisecond

// memoryRoot is the ID of Memory itself, the tree's one root.
const memoryRoot = ""

// memoryTree is the Console page's view of the selected bot's Memory. It
// holds only the tables that are open, read lazily between ticks
// (lua.LocalRunner.ReadMemory), and is keyed by lua.MemoryPath.ID.
type memoryTree struct {
	search string // the search box text, kept so the box shows it again
	bot    string
	// open holds the open tables, and selected and hover the rows picked and
	// under the pointer, when picked and hovering say there are any (Memory
	// itself has the empty ID).
	open             map[string]bool
	selected, hover  string
	picked, hovering bool
	list             collection.ListController
	// viewHeight is the height of the rows' view at the last layout.
	viewHeight float32
	// children lists the child IDs of each table read; a table not read yet
	// has no entry.
	children map[string][]string
	more     map[string]int
	nodes    map[string]lua.MemoryNode
	paths    map[string]lua.MemoryPath
	values   int
	// reading is set while a read runs, again asks for one more after it,
	// and last is when the last one finished.
	reading, again bool
	last           time.Time
	// seek is the path the search box is looking for, once the tables on
	// its way are read.
	seek    lua.MemoryPath
	seeking bool
	query   field.InputController
	status  string
	failed  bool
}

// reset points the tree at bot, with only Memory open.
func (m *memoryTree) reset(bot string) {
	m.bot = bot
	m.open = map[string]bool{memoryRoot: true}
	m.selected, m.picked, m.hovering = "", false, false
	m.children, m.more = map[string][]string{}, map[string]int{}
	m.nodes, m.paths = map[string]lua.MemoryNode{}, map[string]lua.MemoryPath{memoryRoot: nil}
	m.values, m.seeking, m.status, m.failed = 0, false, "", false
}

// showMemory points the tree at bot and goes to path, as if typed in the
// search box. The pane reads Memory when it next mounts or updates.
func (c *consoleModel) showMemory(bot string, path lua.MemoryPath) {
	m := &c.memory
	m.reset(bot)
	m.search = path.Lua()
	m.seek, m.seeking = path, true
	m.last = time.Time{}
}

// openPaths lists the open tables that show: Memory, and each open table
// whose parent shows open.
func (m *memoryTree) openPaths() []lua.MemoryPath {
	out := []lua.MemoryPath{nil}
	var walk func(id string)
	walk = func(id string) {
		for _, c := range m.children[id] {
			if n, ok := m.nodes[c]; ok && n.Kind == lua.MemoryTable && m.open[c] {
				out = append(out, m.paths[c])
				walk(c)
			}
		}
	}
	walk(memoryRoot)
	return out
}

// apply takes in a read of paths, then drops what is no longer open.
func (m *memoryTree) apply(paths []lua.MemoryPath, view lua.MemoryView) {
	m.values = view.Values
	for i, p := range paths {
		id := p.ID()
		l := view.Listings[i]
		if !l.Found {
			delete(m.children, id)
			delete(m.more, id)
			continue
		}
		kids := make([]string, len(l.Nodes))
		for j, n := range l.Nodes {
			cp := append(slices.Clip(p), n.Key)
			kids[j] = cp.ID()
			m.nodes[kids[j]], m.paths[kids[j]] = n, cp
		}
		m.children[id], m.more[id] = kids, l.More
	}
	m.prune()
}

// prune keeps only the open tables and their entries, so a table that
// closes is read afresh when it opens again, and keys gone from Memory do not
// pile up. A table open under a closed one closes too.
func (m *memoryTree) prune() {
	rows := map[string]bool{memoryRoot: true}
	open := map[string]bool{memoryRoot: true}
	var walk func(id string)
	walk = func(id string) {
		for _, c := range m.children[id] {
			rows[c] = true
			if m.open[c] {
				open[c] = true
				walk(c)
			}
		}
	}
	walk(memoryRoot)
	maps.DeleteFunc(m.open, func(id string, _ bool) bool { return !open[id] })
	maps.DeleteFunc(m.children, func(id string, _ []string) bool { return !open[id] })
	maps.DeleteFunc(m.more, func(id string, _ int) bool { return !open[id] })
	maps.DeleteFunc(m.nodes, func(id string, _ lua.MemoryNode) bool { return !rows[id] })
	maps.DeleteFunc(m.paths, func(id string, _ lua.MemoryPath) bool { return !rows[id] })
}

// memoryMoreID is the row that counts a long table's unlisted entries.
func memoryMoreID(parent string) string { return parent + "\x00\x03more" }

// memoryRow is a line of the tree: a node, the count of a long table's
// unlisted entries (more), or the line under a table being read (loading).
type memoryRow struct {
	id            string
	depth         int
	more, loading bool
}

// rows flattens the open part of the tree, in order.
func (m *memoryTree) rows() []memoryRow {
	var out []memoryRow
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		out = append(out, memoryRow{id: id, depth: depth})
		if !m.open[id] || !m.hasChildren(id) {
			return
		}
		kids, read := m.children[id]
		if !read {
			out = append(out, memoryRow{id: id, depth: depth + 1, loading: true})
			return
		}
		for _, c := range kids {
			walk(c, depth+1)
		}
		if m.more[id] > 0 {
			out = append(out, memoryRow{id: memoryMoreID(id), depth: depth + 1, more: true})
		}
	}
	walk(memoryRoot, 0)
	return out
}

func (m *memoryTree) hasChildren(id string) bool {
	if id == memoryRoot {
		return true
	}
	n, ok := m.nodes[id]
	return ok && n.Kind == lua.MemoryTable && n.Count > 0
}

// label is a line's plain text, as spans colors it.
func (m *memoryTree) label(r memoryRow) string {
	var b strings.Builder
	for _, sp := range m.spans(r, defaultViewerStyle, text.Style{}) {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func memoryKeyLabel(k lua.MemoryKey) string {
	if k.Indexed {
		return fmt.Sprintf("[%d]", k.Index)
	}
	return k.Name
}

// seekStep follows m.seek through the tables read so far. It opens each
// table on the way, and selects the node once its parent has been read: the
// key itself, or else the first whose name starts with the last step, so
// the tree follows as the path is typed. It reports whether it is done.
func (m *memoryTree) seekStep() bool {
	parent := memoryRoot
	for i, k := range m.seek {
		kids, read := m.children[parent]
		if !read {
			m.open[parent] = true
			return false
		}
		last := i == len(m.seek)-1
		match := ""
		for _, c := range kids {
			if memoryKeyMatches(m.nodes[c].Key, k, false) {
				match = c
				break
			}
		}
		if match == "" && last {
			for _, c := range kids {
				if memoryKeyMatches(m.nodes[c].Key, k, true) {
					match = c
					break
				}
			}
		}
		if match == "" {
			m.status, m.failed = "No key "+m.seek[:i+1].Lua(), true
			return true
		}
		if last {
			m.selected, m.picked = match, true
			return true
		}
		if n := m.nodes[match]; n.Kind != lua.MemoryTable {
			m.status, m.failed = m.paths[match].Lua()+" is not a table", true
			return true
		}
		m.open[parent] = true
		parent = match
	}
	return true
}

// memoryKeyMatches compares a key in Memory with a typed one. A typed name of
// digits matches an index; prefix matches the start of a name, ignoring case.
func memoryKeyMatches(have, want lua.MemoryKey, prefix bool) bool {
	if want.Indexed {
		return have.Indexed && have.Index == want.Index && !prefix
	}
	name := have.Name
	if have.Indexed {
		name = fmt.Sprint(have.Index)
	}
	if prefix {
		return want.Name != "" && strings.HasPrefix(strings.ToLower(name), strings.ToLower(want.Name))
	}
	return name == want.Name && (!have.Indexed || isDigits(want.Name))
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// groupThousands writes n with thousands separators: 12,345.
func groupThousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// readMemory reads the open tables again, off the UI thread. now skips the
// refresh interval: a table just opened, a console command done, a search.
func (c *consoleModel) readMemory(now bool) {
	m := &c.memory
	runner := c.runner
	if runner == nil || m.bot == "" {
		return
	}
	if m.reading {
		m.again = m.again || now
		return
	}
	if !now && time.Since(m.last) < memoryRefresh {
		return
	}
	bot, paths := m.bot, m.openPaths()
	m.reading = true
	go func() {
		view, err := runner.ReadMemory(bot, paths)
		gowaku.Post(func() {
			m.reading, m.last = false, time.Now()
			if m.bot != bot {
				c.readMemory(true)
				return
			}
			c.update(func() {
				if err != nil {
					m.status, m.failed = err.Error(), true
					return
				}
				m.apply(paths, view)
				if m.seeking && m.seekStep() {
					m.seeking = false
				}
			})
			if m.again || m.seeking {
				m.again = false
				c.readMemory(true)
			}
		})
	}()
}

// seekMemory follows the search box: it opens the tables on the way to the
// path typed and selects the key.
func (c *consoleModel) seekMemory(text string) {
	m := &c.memory
	m.search = text
	m.status, m.failed = "", false
	p, ok := lua.ParseMemoryPath(text)
	if !ok {
		m.status, m.failed, m.seeking = "Not a path: "+strings.TrimSpace(text), true, false
		c.update(func() {})
		return
	}
	if len(p) == 0 {
		m.seeking = false
		c.update(func() {})
		return
	}
	m.seek, m.seeking = p, true
	if m.seekStep() {
		m.seeking = false
	}
	c.update(func() {})
	if m.seeking {
		c.readMemory(true)
	}
}

// selectedMemory is the selected node's path, if a node is selected.
func (m *memoryTree) selectedMemory() (lua.MemoryPath, bool) {
	p, ok := m.paths[m.selected]
	return p, ok && m.picked
}

// copyMemoryJSON puts the value at p on the clipboard as JSON.
func (c *consoleModel) copyMemoryJSON(ctx core.BuildContext, p lua.MemoryPath) {
	runner, bot := c.runner, c.memory.bot
	if runner == nil {
		return
	}
	go func() {
		out, err := runner.MemoryJSON(bot, p)
		gowaku.Post(func() {
			c.update(func() {
				if err != nil {
					c.memory.status, c.memory.failed = err.Error(), true
					return
				}
				ctx.Host().SetClipboardText(out)
				c.memory.status, c.memory.failed = fmt.Sprintf("Copied %s (%s bytes of JSON)", p.Lua(), groupThousands(len(out))), false
			})
		})
	}()
}

// insertMemoryPath types the Lua for p into the console input.
func (c *consoleModel) insertMemoryPath(p lua.MemoryPath) {
	c.input.Insert(p.Lua())
	c.input.Focus()
}

// spans is a node's line, colored as code: key, punctuation, value, and a
// table's entry count as a comment.
func (m *memoryTree) spans(r memoryRow, sty *viewerStyle, code text.Style) []text.Span {
	syn := sty.Syntax
	span := func(s string, c geom.Color) text.Span { return text.Span{Text: s, Style: code.WithColor(c)} }
	switch {
	case r.loading:
		return []text.Span{span("Reading…", syn.Comment)}
	case r.more:
		parent, _, _ := strings.Cut(r.id, "\x00\x03")
		return []text.Span{span(fmt.Sprintf("… %d more", m.more[parent]), syn.Comment)}
	case r.id == memoryRoot:
		out := []text.Span{span("Memory", syn.Punctuation)}
		if m.values > 0 {
			out = append(out, span(fmt.Sprintf("  %s values", groupThousands(m.values)), syn.Comment))
		}
		return out
	}
	n := m.nodes[r.id]
	key := span(memoryKeyLabel(n.Key), syn.PropertyKey)
	switch n.Kind {
	case lua.MemoryTable:
		count := fmt.Sprintf("  {%d}", n.Count)
		if n.Array {
			count = fmt.Sprintf("  [%d]", n.Count)
		}
		return []text.Span{key, span(count, syn.Comment)}
	case lua.MemoryString:
		return []text.Span{key, span(": ", syn.Punctuation), span(n.Value, syn.String)}
	case lua.MemoryNumber:
		return []text.Span{key, span(": ", syn.Punctuation), span(n.Value, syn.Number)}
	case lua.MemoryBool:
		return []text.Span{key, span(": ", syn.Punctuation), span(n.Value, syn.Boolean)}
	}
	return []text.Span{key, span(": ", syn.Punctuation), span(n.Value, syn.Comment)}
}

// rowIndex is where the selection is among rows, or -1.
func (m *memoryTree) rowIndex(rows []memoryRow) int {
	if !m.picked {
		return -1
	}
	for i, r := range rows {
		if r.id == m.selected && !r.more && !r.loading {
			return i
		}
	}
	return -1
}

// toggle opens or closes a table, and reports whether it opened.
func (m *memoryTree) toggle(id string) bool {
	if !m.hasChildren(id) {
		return false
	}
	m.open[id] = !m.open[id]
	return m.open[id]
}

// key moves the selection with the keys of a tree: Up and Down, Home and
// End, Right to open a table and then enter it, Left to close it and then go
// to its parent, Enter to open or close. It reports whether it took the key
// and whether a table opened, which then needs reading.
func (m *memoryTree) key(k input.KeyCode) (took, opened bool) {
	rows := m.rows()
	i := m.rowIndex(rows)
	if i < 0 {
		return m.keyUnselected(k), false
	}
	switch k {
	case input.KeyUp:
		m.pickRow(rows, i-1, -1)
	case input.KeyDown:
		m.pickRow(rows, i+1, 1)
	case input.KeyHome:
		m.selected = memoryRoot
	case input.KeyEnd:
		m.pickRow(rows, len(rows)-1, -1)
	case input.KeyRight:
		return true, m.keyRight(rows, i)
	case input.KeyLeft:
		m.keyLeft(rows, i)
	case input.KeyEnter:
		return true, m.toggle(rows[i].id)
	default:
		return false, false
	}
	return true, false
}

// keyUnselected handles a key while no row is selected: a movement key
// selects Memory itself. It reports whether it took the key.
func (m *memoryTree) keyUnselected(k input.KeyCode) bool {
	switch k {
	case input.KeyUp, input.KeyDown, input.KeyHome, input.KeyEnd, input.KeyLeft, input.KeyRight:
		m.selected, m.picked = memoryRoot, true
		return true
	}
	return false
}

// pickRow selects row j, or the nearest node past it going dir, skipping
// the more and reading lines.
func (m *memoryTree) pickRow(rows []memoryRow, j, dir int) {
	for j >= 0 && j < len(rows) && (rows[j].more || rows[j].loading) {
		j += dir
	}
	if j >= 0 && j < len(rows) {
		m.selected, m.picked = rows[j].id, true
	}
}

// keyRight opens the closed table at row i, or enters it when it is open. It
// reports whether a table opened.
func (m *memoryTree) keyRight(rows []memoryRow, i int) bool {
	id := rows[i].id
	switch {
	case m.hasChildren(id) && !m.open[id]:
		return m.toggle(id)
	case m.open[id]:
		m.pickRow(rows, i+1, 1)
	}
	return false
}

// keyLeft closes the open table at row i, or else goes to its parent: the
// nearest row above it that is less deep.
func (m *memoryTree) keyLeft(rows []memoryRow, i int) {
	id := rows[i].id
	if m.open[id] && m.hasChildren(id) {
		m.toggle(id)
		return
	}
	for j := i - 1; j >= 0; j-- {
		if rows[j].depth < rows[i].depth {
			m.selected = rows[j].id
			break
		}
	}
}

// The Memory tree's width: where it starts, and the least either pane takes.
const (
	memoryPaneWidth = 320
	memoryPaneMin   = 220
	consolePaneMin  = 320
)

// consoleSplit puts the Memory tree at the right of the console with a
// divider between them that drags. The tree keeps its width as the window
// resizes, and a double click on the divider puts it back at 320.
func (s *consolePaneState) consoleSplit(console, memory core.Widget) core.Widget {
	c := s.model()
	return basic.LayoutBuilder{Content: func(_ core.BuildContext, cs layout.Constraints) core.Widget {
		width := c.width
		if width <= 0 {
			width = memoryPaneWidth
		}
		return control.SplitPane{
			First:    basic.Padding{Insets: geom.Insets{Right: 3}, Child: console},
			Second:   basic.Padding{Insets: geom.Insets{Left: 3}, Child: memory},
			Pixels:   true,
			Position: cs.MaxW - width, Default: cs.MaxW - memoryPaneWidth,
			MinFirst: consolePaneMin, MinSecond: memoryPaneMin,
			Label: "Console and Memory divider",
			OnChange: func(pos float32) {
				c.update(func() { c.width = cs.MaxW - pos })
			},
		}
	}}
}

// memoryRowHeight is the height of a line of the tree.
const memoryRowHeight = 24

// revealMemory scrolls the selection into view, if it is out of it.
func (m *memoryTree) revealMemory() {
	i := m.rowIndex(m.rows())
	if i < 0 || m.viewHeight <= 0 {
		return
	}
	top, off := float64(i*memoryRowHeight), m.list.Offset()
	switch {
	case top < off:
		m.list.JumpToIndex(i, 0)
	case top+memoryRowHeight > off+float64(m.viewHeight):
		m.list.JumpToIndex(i, 1)
	}
}

// toggleMemory opens or closes a table from the pointer or the keyboard.
func (c *consoleModel) toggleMemory(id string) {
	var opened bool
	c.update(func() { opened = c.memory.toggle(id) })
	if opened {
		c.readMemory(true)
	}
}

func (c *consoleModel) memoryMenu(ctx core.BuildContext, p lua.MemoryPath) []overlay.MenuItem {
	return []overlay.MenuItem{
		{Action: interact.Action{Label: "Copy as JSON", OnInvoke: func() { c.copyMemoryJSON(ctx, p) }}},
		{Action: interact.Action{Label: "Copy path", OnInvoke: func() { ctx.Host().SetClipboardText(p.Lua()) }}},
		{Action: interact.Action{Label: "Insert path in console", OnInvoke: func() { c.insertMemoryPath(p) }}},
	}
}

// workbenchMemory is the Memory tree beside the console: the selected bot's
// Memory, open tables read again twice a second while the simulation runs.
func (s *consolePaneState) workbenchMemory(th *theme.Theme, bot string) core.Widget {
	sty := styleOf(th)
	m := &s.model().memory
	if m.bot != bot || m.open == nil {
		// Start over for this bot after the build, not during it.
		gowaku.Post(func() {
			if m.bot != bot || m.open == nil {
				s.model().update(func() { m.reset(bot) })
				s.model().readMemory(true)
			}
		})
		return widgets.Panel(th, icons.Glyph("memory"), "Memory · "+bot, nil, widgets.Empty(th, "Reading Memory…"))
	}
	rows := m.rows()
	list := basic.LayoutBuilder{Content: func(_ core.BuildContext, c layout.Constraints) core.Widget {
		m.viewHeight = c.MaxH
		return collection.List{
			ItemCount: len(rows), ItemExtent: memoryRowHeight, Controller: &m.list,
			ItemBuilder: func(i int) core.Widget { return core.Keyed(rows[i].id, s.memoryRow(th, rows[i])) },
		}
	}}
	tree := interact.Focus{Enabled: true, OnKey: func(e *core.KeyEvent) bool {
		var took, opened bool
		s.model().update(func() { took, opened = m.key(e.Key) })
		if took {
			m.revealMemory()
		}
		if opened {
			s.model().readMemory(true)
		}
		return took
	}, Child: list}

	search := field.Input{
		Controller: &m.query, Label: "Go to a Memory path", HideLabel: true, Placeholder: "Go to path… (e.g. rooms.W9N7)",
		Value: m.search, OnChange: s.model().seekMemory, OnSubmit: s.model().seekMemory,
	}
	// The status goes below the tree, so the lines do not move under the
	// pointer when it appears.
	body := []core.Widget{search, basic.Expanded{Child: tree}}
	if m.status != "" {
		ink := sty.Text.Secondary
		if m.failed {
			ink = sty.Status.Danger
		}
		body = append(body, basic.Text{Content: m.status, Style: th.Text.Caption.WithColor(ink).WithMaxLines(2)})
	}
	return widgets.Panel(th, icons.Glyph("memory"), "Memory · "+bot, nil, basic.Expanded{Child: widgets.Column(body...)})
}

// memoryRow is one line of the tree. The selected line, and the line under
// the pointer, carry its copy and menu buttons at the right.
func (s *consolePaneState) memoryRow(th *theme.Theme, r memoryRow) core.Widget {
	sty := styleOf(th)
	m := &s.model().memory
	node := !r.more && !r.loading
	selected := node && m.picked && m.selected == r.id
	hovered := node && m.hovering && m.hover == r.id

	chevron := core.Widget(basic.SizedBox{Width: 16, Height: 16})
	if node && m.hasChildren(r.id) {
		glyph := gicons.ChevronRight()
		if m.open[r.id] {
			glyph = gicons.ChevronDown()
		}
		chevron = interact.GestureDetector{
			OnTap: func() { s.model().toggleMemory(r.id) },
			Child: basic.SizedBox{Width: 16, Height: 16, Child: basic.Center{Child: basic.Icon{Path: glyph, Size: 14, Color: sty.Text.Secondary}}},
		}
	}
	line := []core.Widget{
		basic.SizedBox{Width: float32(r.depth) * 14},
		chevron,
		basic.SizedBox{Width: 16, Height: 16, Child: memoryIcon(th, m, r)},
		basic.Expanded{Child: basic.RichText{Spans: m.spans(r, sty, th.Text.Code), Style: th.Text.Code.WithMaxLines(1)}},
	}
	p := m.paths[r.id]
	if selected || hovered {
		line = append(line,
			basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
				return widgets.IconButton("Copy as JSON", "", gicons.Copy(), false, func() { s.model().copyMemoryJSON(ctx, p) })
			}},
			basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
				return widgets.IconButton("More actions", "", gicons.More(), false, func() { overlay.ShowPopupMenu(ctx, geom.Offset{Y: memoryRowHeight}, s.model().memoryMenu(ctx, p)) })
			}},
		)
	}
	ground := widgets.Row(th, selected, hovered, geom.Symmetric(4, 0), basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: line})
	if !node {
		return ground
	}
	id := r.id
	return interact.MouseRegion{
		OnEnter: func() { s.model().update(func() { m.hover, m.hovering = id, true }) },
		OnExit: func() {
			if m.hover == id {
				s.model().update(func() { m.hovering = false })
			}
		},
		Child: basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
			return interact.GestureDetector{
				OnTapDown:   func() { s.model().update(func() { m.selected, m.picked, m.status = id, true, "" }) },
				OnDoubleTap: func() { s.model().toggleMemory(id) },
				OnSecondaryTapAt: func(t layout.Tap) {
					s.model().update(func() { m.selected, m.picked = id, true })
					overlay.ShowPopupMenu(ctx, t.Pos, s.model().memoryMenu(ctx, p))
				},
				Child: ground,
			}
		}},
	}
}

// memoryIcon is a line's type mark: a folder for a table with entries, {}
// for an empty one, # for a number, "" for a string.
func memoryIcon(th *theme.Theme, m *memoryTree, r memoryRow) core.Widget {
	sty := styleOf(th)
	if r.more || r.loading {
		return nil
	}
	if r.id == memoryRoot {
		return basic.Icon{Path: icons.Glyph("memory"), Size: 16, Color: sty.Text.Secondary}
	}
	n := m.nodes[r.id]
	mark := "?"
	switch n.Kind {
	case lua.MemoryTable:
		if n.Count > 0 {
			return basic.Icon{Path: gicons.Folder(), Size: 16, Color: sty.Status.Warning}
		}
		mark = "{}"
	case lua.MemoryNumber:
		mark = "#"
	case lua.MemoryString:
		mark = `""`
	case lua.MemoryBool:
		mark = "01"
	}
	return basic.Center{Child: basic.Text{Content: mark, Style: th.Text.Code.WithSize(11).WithColor(sty.Text.Secondary)}}
}
