package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// logFilter is the Logs page's level filter.
type logFilter uint8

const (
	logAll logFilter = iota
	logInfoOnly
	logWarnOnly
	logErrorOnly
)

var logFilters = []struct {
	filter logFilter
	label  string
}{{logAll, "All"}, {logInfoOnly, "Info"}, {logWarnOnly, "Warn"}, {logErrorOnly, "Error"}}

func (f logFilter) keeps(level lua.LogLevel) bool {
	switch f {
	case logInfoOnly:
		return level == lua.LogInfo
	case logWarnOnly:
		return level == lua.LogWarn
	case logErrorOnly:
		return level == lua.LogError
	}
	return true
}

// filterLogs keeps the entries after cleared (a Seq) that pass the level
// filter and contain query, case-insensitively, in the message, room or
// traceback.
func filterLogs(entries []lua.LogEntry, level logFilter, query string, cleared uint64) []lua.LogEntry {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []lua.LogEntry
	for _, e := range entries {
		if e.Seq <= cleared || !level.keeps(e.Level) {
			continue
		}
		if query != "" && !logMatches(e, query) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func logMatches(e lua.LogEntry, query string) bool {
	if strings.Contains(strings.ToLower(e.Message), query) || strings.Contains(strings.ToLower(e.Room), query) {
		return true
	}
	for _, frame := range e.Trace {
		if strings.Contains(strings.ToLower(frame), query) {
			return true
		}
	}
	return false
}

// heldLogs picks the lines the Logs page shows. Following, it is the live
// log. Held (scrolled away from the end), it is the lines shown when the view
// left the end, so new lines and lines the ring buffer drops do not move what
// is being read; fresh counts the lines logged since.
func heldLogs(live, held []lua.LogEntry, holding bool) (shown []lua.LogEntry, fresh int) {
	if !holding || len(held) == 0 {
		return live, 0
	}
	last := held[len(held)-1].Seq
	for i := len(live) - 1; i >= 0 && live[i].Seq > last; i-- {
		fresh++
	}
	return held, fresh
}

// logBadge is the tag at a log row's right: the room the line is about, or
// SYS for an engine line about no room.
func logBadge(e lua.LogEntry) string {
	if e.Room != "" {
		return e.Room
	}
	if e.System {
		return "SYS"
	}
	return ""
}

// logsModel is what the Logs page keeps while another page shows: the
// filters, the scroll and what Clear hid. viewerState owns it.
type logsModel struct {
	query   field.InputController
	search  string // the search box text, kept so the box shows it again
	level   logFilter
	cleared map[string]uint64 // per bot, the last log Seq Clear hid
	scroll  basic.ScrollController
	away    bool           // the log is scrolled away from its newest line
	held    []lua.LogEntry // while away, the lines shown, so they hold still
	heldBot string         // whose lines held are
}

// logsPane is the selected bot's log, newest last: its print() output, its
// errors with their Lua tracebacks, and the engine's reports about it. It is
// a widget of its own, so filtering, searching and scrolling rebuild only
// the pane; the viewer rebuilds it with fresh lines as ticks arrive.
type logsPane struct {
	core.StatefulBase
	model *logsModel
	bot   string
	live  []lua.LogEntry // the bot's log as the viewer last read it
}

func (logsPane) CreateState() core.State { return &logsPaneState{} }

type logsPaneState struct {
	core.StateOf[logsPane]
}

func (p *logsPaneState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	w := p.Widget()
	m, bot := w.model, w.bot
	entries, fresh := heldLogs(w.live, m.held, m.away && m.heldBot == bot)
	shown := filterLogs(entries, m.level, m.search, m.cleared[bot])

	rows := make([]core.Widget, 0, max(len(shown), 1))
	if len(shown) == 0 {
		msg := "No log lines yet. The bot's print() output, its errors and the engine's reports about it appear here."
		if len(entries) > 0 {
			msg = "No log lines match."
		}
		rows = append(rows, widgets.Muted(th, msg))
	}
	for _, e := range shown {
		rows = append(rows, logRow(th, e))
	}
	// The log follows new lines while it is at its end. Scrolled up, it holds
	// still and Follow brings it back.
	body := basic.Scroll{StickToEnd: true, Controller: &m.scroll, OnScroll: func(pos basic.ScrollPosition) {
		if away := !pos.AtEnd(); away != m.away {
			p.SetState(func() {
				m.away, m.held, m.heldBot = away, nil, ""
				if away {
					m.held, m.heldBot = entries, bot
				}
			})
		}
	}, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 3, Children: rows}}

	filters := make([]core.Widget, len(logFilters))
	for i, f := range logFilters {
		filters[i] = widgets.TextSegment(th, f.label, m.level == f.filter, func() { p.SetState(func() { m.level = f.filter }) }, geom.Insets{})
	}
	var last uint64
	if len(entries) > 0 {
		last = entries[len(entries)-1].Seq
	}
	clear := commandButton("Clear", "Hide the lines logged so far", icons.Glyph("close"), control.ButtonQuiet, func() {
		p.SetState(func() {
			if m.cleared == nil {
				m.cleared = map[string]uint64{}
			}
			m.cleared[bot] = last
		})
	})
	bar := []core.Widget{
		widgets.SegmentGroup(th, filters...),
		basic.Expanded{Child: field.Input{Controller: &m.query, Label: "Search logs", HideLabel: true, Placeholder: "Search logs…", Value: m.search, OnChange: func(v string) { p.SetState(func() { m.search = v }) }}},
		clear,
	}
	// The Stack is there whether or not the button is, so the Scroll keeps
	// its place in the tree (and its offset) when the button comes and goes.
	layers := []core.Widget{body}
	if m.away {
		layers = append(layers, basic.PositionedFill{Child: basic.Align{
			Alignment: layout.AlignBottomCenter,
			Child:     basic.Padding{Insets: geom.Insets{Bottom: 12}, Child: p.followButton(th, fresh)},
		}})
	}
	log := basic.Stack{Fit: layout.StackExpand, Children: layers}
	return widgets.Panel(th, icons.Glyph("logs"), "Logs · "+bot, nil, basic.Expanded{Child: widgets.Column(basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: bar}, basic.Expanded{Child: log})})
}

// followButton floats over the bottom of a log scrolled away from its end:
// the usual round jump-to-latest arrow.
func (p *logsPaneState) followButton(th *theme.Theme, fresh int) core.Widget {
	sty := styleOf(th)
	m := p.Widget().model
	tip := "Jump to the newest line"
	if fresh > 0 {
		tip = fmt.Sprintf("Jump to the newest line (%d new)", fresh)
	}
	return overlay.Tooltip{Message: tip, Child: interact.Pressable{Label: tip, OnPress: func() {
		m.scroll.JumpToEnd()
		p.SetState(func() { m.away, m.held, m.heldBot = false, nil, "" })
	}, Child: basic.Container{
		Width: 34, Height: 34, Radius: 17, Color: sty.Surface.Card, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Center{Child: basic.Icon{Path: icons.Glyph("follow"), Size: 18, Color: sty.Text.Primary}},
	}}}
}

// logRow is one entry: tick, level, message and room badge, with an error's
// traceback indented below.
func logRow(th *theme.Theme, e lua.LogEntry) core.Widget {
	sty := styleOf(th)
	code := th.Text.Code
	ink := sty.Text.Primary
	switch {
	case e.Level == lua.LogError:
		ink = sty.Status.Danger
	case e.Level == lua.LogWarn:
		ink = sty.Status.Warning
	case e.System:
		ink = sty.Text.Secondary
	}
	line := []core.Widget{
		basic.SizedBox{Width: 64, Child: basic.Text{Content: "t" + strconv.FormatInt(e.Tick, 10), Style: code.WithColor(sty.Text.Secondary)}},
		basic.SizedBox{Width: 64, Child: basic.Text{Content: "[" + e.Level.String() + "]", Style: code.WithColor(ink)}},
		basic.Expanded{Child: basic.Text{Content: e.Message, Style: code.WithColor(ink)}},
	}
	if badge := logBadge(e); badge != "" {
		border := sty.Surface.Border
		if e.Level == lua.LogError {
			border = sty.Status.Danger
		}
		line = append(line, widgets.Tag(th, badge, ink, border))
	}
	row := basic.Row{Cross: layout.CrossStart, Spacing: 6, Children: line}
	explain := explainLines(th, e.Source, e.Hint)
	if len(e.Trace) == 0 && len(explain) == 0 {
		return row
	}
	trace := make([]core.Widget, 0, len(e.Trace)+len(explain)+1)
	trace = append(trace, explain...)
	if len(e.Trace) > 0 {
		trace = append(trace, basic.Text{Content: "stack traceback:", Style: code.WithColor(ink)})
	}
	for _, frame := range e.Trace {
		trace = append(trace, basic.Padding{Insets: geom.Insets{Left: 24}, Child: basic.Text{Content: frame, Style: code.WithColor(ink)}})
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 1, Children: []core.Widget{
		row,
		basic.Padding{Insets: geom.Insets{Left: 140}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 1, Children: trace}},
	}}
}
