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

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// consoleKeep is how many console commands the workbench remembers.
const consoleKeep = 100

// consoleEntry is one console command and what it printed or returned.
type consoleEntry struct {
	bot, cmd, out string
	failed        bool
	running       bool
}

// consoleModel is what the Console page keeps while another page shows: the
// transcript, the command being typed, the Memory tree and the divider
// between them. viewerState owns it. It also runs commands and reads Memory,
// off the UI thread; their results land here whether or not the page is
// showing, and the pane on screen, if any, draws them.
type consoleModel struct {
	runner  *lua.LocalRunner
	entries []consoleEntry // the transcript, oldest first
	input   field.InputController
	draft   string     // the command being typed
	memory  memoryTree // the bot's Memory, beside the console
	width   float32    // the Memory tree's width, once its divider is dragged
	pane    *consolePaneState
}

// update changes the model and redraws the pane showing it, if one is.
func (c *consoleModel) update(fn func()) {
	if c.pane != nil && c.pane.Mounted() {
		c.pane.SetState(fn)
		return
	}
	fn()
}

// consolePane is the Console page: the selected bot's console beside its
// Memory tree. It is a widget of its own, so typing, the tree and the
// divider redraw only the page. The viewer rebuilds it as ticks arrive,
// which is when the open Memory tables are read again.
type consolePane struct {
	core.StatefulBase
	model  *consoleModel
	runner *lua.LocalRunner
	bot    string
}

func (consolePane) CreateState() core.State { return &consolePaneState{} }

type consolePaneState struct {
	core.StateOf[consolePane]
}

func (s *consolePaneState) model() *consoleModel { return s.Widget().model }

func (s *consolePaneState) InitState() {
	c := s.model()
	c.pane, c.runner = s, s.Widget().runner
	c.readMemory(false) // the tree may have been pointed somewhere while hidden
}

func (s *consolePaneState) DidUpdateWidget(core.Widget) {
	c := s.model()
	c.pane, c.runner = s, s.Widget().runner
	c.readMemory(false)
}

func (s *consolePaneState) Dispose() {
	if c := s.model(); c.pane == s {
		c.pane = nil
	}
}

func (s *consolePaneState) Build(ctx core.BuildContext) core.Widget {
	th, bot := basic.ThemeOf(ctx), s.Widget().bot
	return s.consoleSplit(s.console(th, bot), s.workbenchMemory(th, bot))
}

// console runs Lua in the selected bot between ticks
// (lua.LocalRunner.EvalConsole), like the Screeps console. The command runs
// off the UI thread: it waits for the tick in progress and may run up to the
// console's one-second cap.
func (s *consolePaneState) console(th *theme.Theme, bot string) core.Widget {
	sty := styleOf(th)
	c := s.model()
	code := th.Text.Code
	lines := make([]core.Widget, 0, 2*len(c.entries)+1)
	if len(c.entries) == 0 {
		lines = append(lines, widgets.Muted(th, "Runs Lua in the selected bot between ticks, paused or running. Game and Memory are globals; Memory changes persist into the next turn."))
	}
	for _, e := range c.entries {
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

	run := func(cmd string) { c.runConsole(bot, cmd) }
	input := basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Expanded{Child: field.Input{
			Controller: &c.input, Label: "Lua console", HideLabel: true, Placeholder: "Game.time", Style: code,
			Value: c.draft, OnChange: func(v string) { c.update(func() { c.draft = v }) }, OnSubmit: run,
		}},
		commandButton("Run", "Run in "+bot+" (Enter)", icons.Glyph("play"), control.ButtonPrimary, func() { run(c.draft) }),
	}}
	clear := commandButton("Clear", "Clear the transcript", icons.Glyph("close"), control.ButtonQuiet, func() { c.update(func() { c.entries = nil }) })
	return widgets.Panel(th, icons.Glyph("console"), "Console · "+bot, clear, basic.Expanded{Child: widgets.Column(basic.Expanded{Child: transcript}, input)})
}

// runConsole starts cmd in bot and records its result when it returns.
func (c *consoleModel) runConsole(bot, cmd string) {
	runner := c.runner
	if runner == nil {
		return
	}
	entries, ok := consoleBegin(c.entries, bot, cmd)
	if !ok {
		return
	}
	cmd = entries[len(entries)-1].cmd
	c.update(func() { c.entries, c.draft = entries, "" })
	go func() {
		out, err := runner.EvalConsole(bot, cmd)
		gowaku.Post(func() {
			c.update(func() { c.entries = consoleFinish(c.entries, out, err) })
			c.readMemory(true) // the command may have changed Memory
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
