package ui

import (
	"fmt"
	"strings"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// bannerTraceFrames is how much of a failure's Lua stack the banner shows;
// Copy error and the Logs page have all of it.
const bannerTraceFrames = 4

// failureBanners pins a banner under the top bar for each bot whose turns
// fail: a Lua error, a CPU interrupt or a failed hot reload. A banner stays
// until it is dismissed, and comes back when the bot starts a new run of
// failures (see lua.TurnFailure). It sits at a fixed place in the viewer's
// tree, so what was dismissed survives a page switch.
type failureBanners struct {
	core.StatefulBase
	failures []lua.TurnFailure // one per bot, as BotSummaries lists them
	// warnings are the latest launch's problems (viewerSession.warnings),
	// each shown until dismissed.
	warnings []string
	openLogs func(bot string)
}

func (failureBanners) CreateState() core.State { return &failureBannersState{} }

type failureBannersState struct {
	core.StateOf[failureBanners]
	dismissed map[string]uint64 // bot → the ID of the run its banner was closed on
	// dismissedWarnings are the launch warnings that were closed.
	dismissedWarnings map[string]bool
}

// botFailures lists the runs of failed turns in the summaries.
func botFailures(sums []lua.BotSummary) []lua.TurnFailure {
	var out []lua.TurnFailure
	for _, s := range sums {
		if s.Failure.ID != 0 {
			out = append(out, s.Failure)
		}
	}
	return out
}

func (s *failureBannersState) Build(ctx core.BuildContext) core.Widget {
	var rows []core.Widget
	for _, w := range s.Widget().warnings {
		if !s.dismissedWarnings[w] {
			rows = append(rows, s.warningBanner(ctx, w))
		}
	}
	for _, f := range s.Widget().failures {
		if s.dismissed[f.Entry.Bot] != f.ID {
			rows = append(rows, s.banner(ctx, f))
		}
	}
	if len(rows) == 0 {
		return basic.SizedBox{}
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows}
}

func (s *failureBannersState) banner(ctx core.BuildContext, f lua.TurnFailure) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	bot := f.Entry.Bot
	code := th.Text.Code.WithColor(sty.Danger.Text)

	lines := []core.Widget{
		basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
			basic.Text{Content: bot, Style: th.Text.Control.WithColor(sty.Danger.Text)},
			widgets.Muted(th, failureWhen(f)),
		}},
		basic.Text{Content: f.Entry.Message, Style: code.WithMaxLines(3)},
	}
	lines = append(lines, explainLines(th, f.Entry.Source, f.Entry.Hint)...)
	trace := f.Entry.Trace
	if len(trace) > bannerTraceFrames {
		trace = trace[:bannerTraceFrames]
	}
	for _, frame := range trace {
		lines = append(lines, basic.Padding{Insets: geom.Insets{Left: 16}, Child: basic.Text{Content: frame, Style: code.WithMaxLines(1)}})
	}
	if more := len(f.Entry.Trace) - len(trace); more > 0 {
		lines = append(lines, basic.Padding{Insets: geom.Insets{Left: 16}, Child: widgets.Muted(th, fmt.Sprintf("… %d more frames", more))})
	}

	actions := []core.Widget{
		control.Button{Label: "Copy error", Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: func() {
			ctx.Host().SetClipboardText(failureText(f))
		}},
	}
	if open := s.Widget().openLogs; open != nil {
		actions = append(actions, control.Button{Label: "Logs", Hint: bot, Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: func() { open(bot) }})
	}
	actions = append(actions, widgets.IconButton("Dismiss", "Dismiss until "+bot+" fails again", icons.Glyph("close"), false, func() {
		s.SetState(func() {
			if s.dismissed == nil {
				s.dismissed = map[string]uint64{}
			}
			s.dismissed[bot] = f.ID
		})
	}))

	return basic.Container{
		Color: sty.Danger.Surface, Border: paint.Stroke{Width: 1, Color: sty.Danger.Border}, Padding: geom.Symmetric(12, 6),
		Child: basic.Row{Cross: layout.CrossStart, Spacing: 10, Children: []core.Widget{
			basic.Padding{Insets: geom.Insets{Top: 2}, Child: basic.Icon{Path: icons.Glyph("pulse"), Size: 16, Color: sty.Status.Danger}},
			basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: lines}},
			basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: actions},
		}},
	}
}

// warningBanner shows one launch problem, such as a save that could not be
// read, until it is dismissed.
func (s *failureBannersState) warningBanner(ctx core.BuildContext, msg string) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	return basic.Container{
		Color: sty.Danger.Surface, Border: paint.Stroke{Width: 1, Color: sty.Danger.Border}, Padding: geom.Symmetric(12, 6),
		Child: basic.Row{Cross: layout.CrossStart, Spacing: 10, Children: []core.Widget{
			basic.Padding{Insets: geom.Insets{Top: 2}, Child: basic.Icon{Path: icons.Glyph("pulse"), Size: 16, Color: sty.Status.Warning}},
			basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStart, Spacing: 2, Children: append([]core.Widget{
				basic.Text{Content: "Launch problem", Style: th.Text.Control.WithColor(sty.Status.Warning)},
				basic.Text{Content: msg, Style: th.Text.Code.WithColor(sty.Danger.Text).WithMaxLines(3)},
			}, explainLines(th, "", lua.ExplainError(msg))...)}},
			basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
				control.Button{Label: "Copy", Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: func() {
					ctx.Host().SetClipboardText(msg)
				}},
				widgets.IconButton("Dismiss", "Dismiss this warning", icons.Glyph("close"), false, func() {
					s.SetState(func() {
						if s.dismissedWarnings == nil {
							s.dismissedWarnings = map[string]bool{}
						}
						s.dismissedWarnings[msg] = true
					})
				}),
			}},
		}},
	}
}

// explainLines shows the line of bot code an error came from and what the
// error usually means (lua.ExplainError), whichever of them there is.
func explainLines(th *theme.Theme, source, hint string) []core.Widget {
	sty := styleOf(th)
	var out []core.Widget
	if source != "" {
		out = append(out, basic.Text{Content: source, Style: th.Text.Code.WithColor(sty.Text.Primary).WithMaxLines(1)})
	}
	if hint != "" {
		out = append(out, basic.Text{Content: hint, Style: th.Text.Body.WithColor(sty.Text.Secondary)})
	}
	return out
}

// failureWhen says when the run happened and whether it goes on:
// "failed at t1204", or "failed 37 turns in a row, t1200–t1236 · running again".
func failureWhen(f lua.TurnFailure) string {
	s := fmt.Sprintf("failed at t%d", f.Entry.Tick)
	if f.Count > 1 {
		s = fmt.Sprintf("failed %d turns in a row, t%d–t%d", f.Count, f.FirstTick, f.Entry.Tick)
	}
	if f.Ongoing {
		return s + " · still failing"
	}
	return s + " · running again"
}

// failureText is what Copy error puts on the clipboard: the bot, the tick,
// the message, the failing line and the whole stack, in Lua's traceback layout.
func failureText(f lua.TurnFailure) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s: %s\n", f.Entry.Bot, failureWhen(f), f.Entry.Message)
	if f.Entry.Source != "" {
		b.WriteString(f.Entry.Source + "\n")
	}
	if len(f.Entry.Trace) > 0 {
		b.WriteString("stack traceback:\n")
		for _, frame := range f.Entry.Trace {
			b.WriteString("\t" + frame + "\n")
		}
	}
	return b.String()
}
