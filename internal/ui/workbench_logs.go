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

// logFollowButton floats over the bottom of a log scrolled away from its end:
// the usual round jump-to-latest arrow.
func (s *viewerState) logFollowButton(th *theme.Theme, fresh int) core.Widget {
	sty := styleOf(th)
	tip := "Jump to the newest line"
	if fresh > 0 {
		tip = fmt.Sprintf("Jump to the newest line (%d new)", fresh)
	}
	return overlay.Tooltip{Message: tip, Child: interact.Pressable{Label: tip, OnPress: func() {
		s.logsScroll.JumpToEnd()
		s.SetState(func() { s.logsAway, s.logsHeld, s.logsHeldBot = false, nil, "" })
	}, Child: basic.Container{Width: 34, Height: 34, Radius: 17, Color: sty.Surface.Card, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Center{Child: basic.Icon{Path: icons.Glyph("follow"), Size: 18, Color: sty.Text.Primary}}}}}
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

// workbenchLogs is the selected bot's log, newest last: its print() output,
// its errors with their Lua tracebacks, and the engine's reports about it.
func (s *viewerState) workbenchLogs(th *theme.Theme, bot string) core.Widget {
	sty := styleOf(th)
	live := s.session.localRunner.BotLogs(bot)
	entries, fresh := heldLogs(live, s.logsHeld, s.logsAway && s.logsHeldBot == bot)
	shown := filterLogs(entries, s.logsLevel, s.logsQuery.Text(), s.logsCleared[bot])

	rows := make([]core.Widget, 0, max(len(shown), 1))
	if len(shown) == 0 {
		msg := "No log lines yet. The bot's print() output, its errors and the engine's reports about it appear here."
		if len(entries) > 0 {
			msg = "No log lines match."
		}
		rows = append(rows, basic.Text{Content: msg, Style: th.Text.Caption.WithColor(sty.Text.Secondary)})
	}
	for _, e := range shown {
		rows = append(rows, logRow(th, e))
	}
	// The log follows new lines while it is at its end. Scrolled up, it holds
	// still and Follow brings it back.
	body := basic.Scroll{StickToEnd: true, Controller: &s.logsScroll, OnScroll: func(p basic.ScrollPosition) {
		if away := !p.AtEnd(); away != s.logsAway {
			s.SetState(func() {
				s.logsAway, s.logsHeld, s.logsHeldBot = away, nil, ""
				if away {
					s.logsHeld, s.logsHeldBot = entries, bot
				}
			})
		}
	}, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 3, Children: rows}}

	filters := make([]core.Widget, len(logFilters))
	for i, f := range logFilters {
		f := f
		filters[i] = sbRadioTextItem(f.label, s.logsLevel == f.filter, func() { s.SetState(func() { s.logsLevel = f.filter }) }, th)
	}
	var last uint64
	if len(entries) > 0 {
		last = entries[len(entries)-1].Seq
	}
	clear := commandButton("Clear", "Hide the lines logged so far", icons.Glyph("close"), control.ButtonQuiet, func() {
		s.SetState(func() {
			if s.logsCleared == nil {
				s.logsCleared = map[string]uint64{}
			}
			s.logsCleared[bot] = last
		})
	})
	bar := []core.Widget{
		sbRadioGroup(th, filters...),
		basic.Expanded{Child: field.Input{Controller: &s.logsQuery, Label: "Search logs", HideLabel: true, Placeholder: "Search logs…", OnChange: func(string) { s.SetState(func() {}) }}},
	}
	bar = append(bar, clear)
	// The Stack is there whether or not the button is, so the Scroll keeps
	// its place in the tree (and its offset) when the button comes and goes.
	layers := []core.Widget{body}
	if s.logsAway {
		layers = append(layers, basic.PositionedFill{Child: basic.Align{Alignment: layout.AlignBottomCenter,
			Child: basic.Padding{Insets: geom.Insets{Bottom: 12}, Child: s.logFollowButton(th, fresh)}}})
	}
	log := basic.Stack{Fit: layout.StackExpand, Children: layers}
	return workbenchPanel(th, icons.Glyph("logs"), "Logs · "+bot, nil, dashboardColumn(basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: bar}, basic.Expanded{Child: log}))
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
		line = append(line, basic.Container{Padding: geom.Symmetric(6, 1), Radius: 4, Color: sty.Surface.RoomBadge, Border: paint.Stroke{Width: 1, Color: border},
			Child: basic.Text{Content: badge, Style: th.Text.Caption.WithColor(ink)}})
	}
	row := basic.Row{Cross: layout.CrossStart, Spacing: 6, Children: line}
	if len(e.Trace) == 0 {
		return row
	}
	trace := make([]core.Widget, 0, len(e.Trace)+1)
	trace = append(trace, basic.Text{Content: "stack traceback:", Style: code.WithColor(ink)})
	for _, frame := range e.Trace {
		trace = append(trace, basic.Padding{Insets: geom.Insets{Left: 24}, Child: basic.Text{Content: frame, Style: code.WithColor(ink)}})
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 1, Children: []core.Widget{
		row,
		basic.Padding{Insets: geom.Insets{Left: 140}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 1, Children: trace}},
	}}
}
