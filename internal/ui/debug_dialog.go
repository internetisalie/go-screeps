package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// debugRefresh is how often the debugger dialog reads the session's state.
const debugRefresh = 250 * time.Millisecond

// lastDebugAddr is the IDE address last connected to, offered next time.
var lastDebugAddr = lua.DefaultDebugAddr

// openDebugDialog connects a debugger to bot, or to every bot when bot is "".
func openDebugDialog(ctx core.BuildContext, runner *lua.LocalRunner, bot string) {
	if runner == nil {
		return
	}
	overlay.ShowDialog(ctx, func(close func()) core.Widget { return debugDialog{runner: runner, bot: bot, close: close} })
}

// debugDialog connects the bots' Lua to an IDE's MobDebug listener, or
// disconnects them, and shows how the session stands.
type debugDialog struct {
	core.StatefulBase
	runner *lua.LocalRunner
	bot    string // "" for every bot
	close  func()
}

func (d debugDialog) CreateState() core.State { return &debugDialogState{dialog: d} }

type debugDialogState struct {
	core.StateBase
	dialog  debugDialog
	addr    string
	busy    bool   // connecting or disconnecting: waiting for the tick
	problem string // why the last connect failed
	stop    context.CancelFunc
}

func (d *debugDialogState) InitState() {
	d.addr = lastDebugAddr
	if st := d.dialog.runner.DebugStatus(); st.Active {
		d.addr = st.Addr
	}
	// The session changes off the UI goroutine; read it again while the dialog is open.
	ctx, stop := context.WithCancel(context.Background())
	d.stop = stop
	post := d.Poster()
	go func() {
		t := time.NewTicker(debugRefresh)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				post(func() {
					if ctx.Err() == nil {
						d.SetState(func() {})
					}
				})
			}
		}
	}()
}

func (d *debugDialogState) Dispose() { d.stop() }

func (d *debugDialogState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	st := d.dialog.runner.DebugStatus()
	title := "Connect debugger"
	if d.dialog.bot != "" {
		title += " — " + d.dialog.bot
	}
	body := []core.Widget{
		widgets.DialogHeader(th, icons.Glyph("debug"), title, d.dialog.close),
		field.Input{Label: "IDE address", Value: d.addr, Placeholder: lua.DefaultDebugAddr, OnChange: func(v string) { d.SetState(func() { d.addr = v }) }, OnSubmit: func(string) { d.connect() }},
	}
	if d.dialog.bot == "" {
		body = append(body, basic.Text{Content: attachesAll(len(d.dialog.runner.Bots())), Style: th.Text.Body})
	}
	body = append(body, widgets.Muted(th, d.note()))
	if st.Active {
		body = append(body, debugSessionBanner(th, st))
	}
	if d.problem != "" {
		body = append(body, basic.Text{Content: d.problem, Style: th.Text.Body.WithColor(styleOf(th).Status.Danger)})
	}
	body = append(body, d.actions(st))
	return overlay.Dialog{Width: 520, Content: basic.Column{Cross: layout.CrossStretch, Spacing: 14, Children: body}}
}

// attachesAll says how many bots a debugger for all of them attaches: a count, not their names,
// which the Bots rail already lists and which would not fit once there are many.
func attachesAll(n int) string {
	switch n {
	case 0:
		return "No bots are loaded."
	case 1:
		return "Attaches the one bot."
	}
	return fmt.Sprintf("Attaches all %d bots.", n)
}

func (d *debugDialogState) note() string {
	if d.dialog.bot == "" {
		return "Start your IDE's MobDebug listener first. Bots reload with debug info; Memory is kept."
	}
	return "Start your IDE's MobDebug listener first. " + d.dialog.bot +
		" reloads with debug info; Memory is kept. Other bots aren't debugged."
}

func (d *debugDialogState) actions(st lua.DebugStatus) core.Widget {
	var connect, disconnect func()
	if !d.busy {
		connect, disconnect = d.connect, d.disconnect
	}
	label, dismiss := "Connect", "Cancel"
	if st.Active {
		label, dismiss = "Reconnect", "Close"
	}
	others := []control.Button{{Label: dismiss, OnPress: d.dialog.close}}
	if st.Active {
		others = append(others, control.Button{Label: "Disconnect", OnPress: disconnect})
	}
	return widgets.DialogButtons(basic.ThemeOf(d.Context()), control.Button{Label: label, Icon: icons.Glyph("debug"), OnPress: connect}, others...)
}

// connect starts the session, replacing any; it waits for the tick in
// progress, so it runs off the UI goroutine.
func (d *debugDialogState) connect() {
	addr := strings.TrimSpace(d.addr)
	var bots []string
	if d.dialog.bot != "" {
		bots = []string{d.dialog.bot}
	}
	post := d.Poster()
	d.SetState(func() { d.busy, d.problem = true, "" })
	go func() {
		err := d.dialog.runner.ConnectDebugger(addr, bots)
		post(func() {
			d.SetState(func() {
				d.busy = false
				if err != nil {
					d.problem = err.Error()
					return
				}
				lastDebugAddr = d.dialog.runner.DebugStatus().Addr
			})
		})
	}()
}

func (d *debugDialogState) disconnect() {
	post := d.Poster()
	d.SetState(func() { d.busy, d.problem = true, "" })
	go func() {
		d.dialog.runner.DisconnectDebugger()
		post(func() { d.SetState(func() { d.busy = false }) })
	}()
}

// debugSessionBanner says how the debugger session stands: which bots it
// debugs, and whether the IDE is connected or a bot is stopped.
func debugSessionBanner(th *theme.Theme, st lua.DebugStatus) core.Widget {
	sty := styleOf(th)
	ink, title := sty.Status.Warning, "Waiting for the IDE at "+st.Addr+"…"
	switch {
	case st.Stop != nil:
		title = fmt.Sprintf("%s stopped at %s:%d", st.Stop.Bot, st.Stop.File, st.Stop.Line)
	case st.Connected:
		ink, title = sty.Status.Success, "Connected to the IDE at "+st.Addr
	}
	return widgets.StatusBox(th, ink, title, "Debugging "+strings.Join(st.Bots, ", "))
}

// debugStopBanner sits under the top bar while a bot is stopped in the
// debugger: the tick waits for it, and so do the console and script reloads.
func debugStopBanner(th *theme.Theme, st lua.DebugStatus, disconnect func()) core.Widget {
	if st.Stop == nil {
		return basic.SizedBox{}
	}
	sty := styleOf(th)
	ink := sty.Status.Warning
	msg := fmt.Sprintf("%s stopped at %s:%d. Step or continue in your IDE; the simulation, console and script reloads wait until it runs on.",
		st.Stop.Bot, st.Stop.File, st.Stop.Line)
	return widgets.Banner(ink.WithAlpha(.1), ink.WithAlpha(.6), icons.Glyph("debug"), ink,
		[]core.Widget{basic.Text{Content: msg, Style: th.Text.Body.WithColor(sty.Text.Primary).WithMaxLines(2)}},
		control.Button{Label: "Disconnect", Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: disconnect})
}
