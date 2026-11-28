package ui

import (
	"strings"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"

	"go-screeps/internal/ui/icons"
)

// consoleKeep is how many console commands the workbench remembers.
const consoleKeep = 100

// consoleEntry is one console command and what it printed or returned.
type consoleEntry struct {
	bot, cmd, out string
	failed        bool
	running       bool
}

// workbenchConsole runs Lua in the selected bot between ticks
// (lua.LocalRunner.EvalConsole), like the Screeps console. The command runs
// off the UI thread: it waits for the tick in progress and may run up to the
// console's one-second cap.
func (s *viewerState) workbenchConsole(th *theme.Theme, bot string) core.Widget {
	sty := styleOf(th)
	code := th.Text.Code
	lines := make([]core.Widget, 0, 2*len(s.console)+1)
	if len(s.console) == 0 {
		lines = append(lines, basic.Text{Content: "Runs Lua in the selected bot between ticks, paused or running. Game and Memory are globals; Memory changes persist into the next turn.", Style: th.Text.Caption.WithColor(sty.Text.Secondary)})
	}
	for _, e := range s.console {
		lines = append(lines, basic.Text{Content: e.bot + "> " + e.cmd, Style: code.WithColor(sty.Text.Secondary)})
		out, ink := e.out, sty.Text.Primary
		switch {
		case e.running:
			out, ink = "…", sty.Text.Secondary
		case e.failed:
			ink = sty.Status.Danger
		}
		if out != "" {
			lines = append(lines, basic.Text{Content: out, Style: code.WithColor(ink)})
		}
	}
	transcript := basic.Scroll{StickToEnd: true, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 2, Children: lines}}

	run := func(cmd string) { s.runConsole(bot, cmd) }
	input := basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Expanded{Child: field.Input{Controller: &s.consoleInput, Label: "Lua console", HideLabel: true, Placeholder: "Game.time", Style: code, OnSubmit: run}},
		commandButton("Run", "Run in "+bot+" (Enter)", icons.Glyph("play"), control.ButtonPrimary, func() { run(s.consoleInput.Text()) }),
	}}
	clear := commandButton("Clear", "Clear the transcript", icons.Glyph("close"), control.ButtonQuiet, func() { s.SetState(func() { s.console = nil }) })
	return workbenchPanel(th, icons.Glyph("console"), "Console · "+bot, clear, dashboardColumn(basic.Expanded{Child: transcript}, input))
}

// runConsole starts cmd in bot and records its result when it returns.
func (s *viewerState) runConsole(bot, cmd string) {
	runner := s.session.localRunner
	if runner == nil {
		return
	}
	entries, ok := consoleBegin(s.console, bot, cmd)
	if !ok {
		return
	}
	cmd = entries[len(entries)-1].cmd
	s.consoleInput.Replace(0, len(s.consoleInput.Text()), "")
	s.SetState(func() { s.console = entries })
	go func() {
		out, err := runner.EvalConsole(bot, cmd)
		gowaku.Post(func() {
			s.SetState(func() { s.console = consoleFinish(s.console, out, err) })
			s.readMemory(true) // the command may have changed Memory
		})
	}()
}

// consoleBegin adds cmd as the running command, keeping the newest
// consoleKeep entries. It refuses a blank command, and any command while one
// is still running: one command runs at a time.
func consoleBegin(entries []consoleEntry, bot, cmd string) ([]consoleEntry, bool) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" || (len(entries) > 0 && entries[len(entries)-1].running) {
		return entries, false
	}
	entries = append(entries, consoleEntry{bot: bot, cmd: cmd, running: true})
	if over := len(entries) - consoleKeep; over > 0 {
		entries = entries[over:]
	}
	return entries, true
}

// consoleFinish settles the running command, which is always the last entry
// since nothing is added while it runs. An error follows any output.
func consoleFinish(entries []consoleEntry, out string, err error) []consoleEntry {
	n := len(entries)
	if n == 0 || !entries[n-1].running {
		return entries
	}
	if err != nil {
		out = strings.TrimSpace(out + "\n" + err.Error())
	}
	e := &entries[n-1]
	e.out, e.failed, e.running = out, err != nil, false
	return entries
}
