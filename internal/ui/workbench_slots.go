package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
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

// The Bot Slot Manager (UC-6.4): a bot card's menu replaces the bot's script or removes the
// bot. A bot keeps its name and colour when its script changes; the script is what it runs,
// not who it is.

// embeddedScriptOrder is the order the menus offer the built-in script sets in.
var embeddedScriptOrder = []string{"starter", "raider"}

// slotStep is the inline step open under a bot card, for what a menu cannot hold.
type slotStep int

const (
	slotNone          slotStep = iota
	slotOtherDir               // a field for a script directory
	slotConfirmRemove          // asks before removing the bot
)

// slotsModel is the Bots rail's script and removal state.
type slotsModel struct {
	bot  string // the bot whose step is open
	step slotStep
	dir  string // what the directory field holds
	err  string // why the directory in the field cannot be used
	// busy is the bot whose replace or removal is running, and what it is doing.
	busy, busyText string
}

// scriptChoice is a script the menus offer: a built-in set or a directory used before.
type scriptChoice struct {
	script lua.BotScript
	label  string // for a menu
	note   string // when a directory was last used
}

// scriptChoices are the built-in sets, then the recent directories and those running bots use.
func scriptChoices(runner *lua.LocalRunner, recent recentDirs, now time.Time) []scriptChoice {
	var out []scriptChoice
	for _, name := range embeddedScriptOrder {
		s := lua.BotScript{Embedded: name}
		out = append(out, scriptChoice{script: s, label: s.Label()})
	}
	seen := map[string]bool{}
	for _, d := range recent.list() {
		seen[d.Path] = true
		out = append(out, scriptChoice{script: lua.BotScript{Dir: d.Path}, label: shortPath(d.Path), note: usedAgo(d.Used, now)})
	}
	if runner != nil {
		for _, vm := range runner.Bots() {
			if dir := vm.Script().Dir; dir != "" && !seen[dir] {
				seen[dir] = true
				out = append(out, scriptChoice{script: lua.BotScript{Dir: dir}, label: shortPath(dir), note: "in use"})
			}
		}
	}
	return out
}

// shortPath writes the home directory as ~.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.Join("~", rel)
		}
	}
	return p
}

// expandPath reads a leading ~ as the home directory.
func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// usedAgo says how long ago a directory was used.
func usedAgo(used, now time.Time) string {
	d := now.Sub(used)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	case d < 48*time.Hour:
		return "yesterday"
	}
	return plural(int(d/(24*time.Hour)), "day") + " ago"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// menuLabel keeps an & in a label from marking a mnemonic.
func menuLabel(s string) string { return strings.ReplaceAll(s, "&", "&&") }

// scriptDirProblem says why dir cannot hold a bot, as a sentence; empty when it can.
func scriptDirProblem(dir string) string {
	if dir == "" {
		return "Enter the directory that holds main.lua."
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "No directory " + dir + "."
	}
	if _, err := os.Stat(filepath.Join(dir, "main.lua")); err != nil {
		return "No main.lua in " + dir + "."
	}
	return ""
}

// botMenuButton opens a bot card's menu.
func (s *workbenchPaneState) botMenuButton(bot string) core.Widget {
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		return widgets.IconButton("Bot actions", bot+": replace its script or remove it", gicons.More(), false, func() {
			overlay.ShowPopupMenu(ctx, geom.Offset{Y: 26}, s.botMenu(bot))
		})
	}}
}

func (s *workbenchPaneState) botMenu(bot string) []overlay.MenuItem {
	runner := s.Widget().runner
	var current lua.BotScript
	for _, vm := range runner.Bots() {
		if vm.Username == bot {
			current = vm.Script()
		}
	}
	var scripts []overlay.MenuItem
	for i, c := range scriptChoices(runner, s.recent, time.Now()) {
		if i == len(embeddedScriptOrder) {
			scripts = append(scripts, overlay.MenuItem{Separator: true})
		}
		label := menuLabel(c.label)
		if c.note != "" {
			label += "  ·  " + c.note
		}
		item := overlay.MenuItem{Action: interact.Action{Label: label, Checkable: true}}
		if c.script.Same(current) {
			item.Action.Checked = true
		} else if s.slots.busy == "" {
			item.Action.OnInvoke = func() { s.replaceScript(bot, c.script) }
		}
		scripts = append(scripts, item)
	}
	scripts = append(scripts, overlay.MenuItem{Separator: true}, overlay.MenuItem{Action: interact.Action{Label: "Other directory…", OnInvoke: func() {
		s.SetState(func() { s.openSlotStep(bot, slotOtherDir) })
	}}})
	return []overlay.MenuItem{
		{Action: interact.Action{Label: "Replace script"}, Items: scripts},
		{Separator: true},
		{Action: interact.Action{Label: "Remove bot…", OnInvoke: func() { s.SetState(func() { s.openSlotStep(bot, slotConfirmRemove) }) }}},
	}
}

func (s *workbenchPaneState) openSlotStep(bot string, step slotStep) {
	s.slots.bot, s.slots.step, s.slots.err, s.slots.dir = bot, step, "", ""
}

func (s *workbenchPaneState) closeSlotStep() {
	s.slots.bot, s.slots.step, s.slots.err = "", slotNone, ""
}

// slotStepRow is the step open under bot's card, or nil.
func (s *workbenchPaneState) slotStepRow(th *theme.Theme, bot string) core.Widget {
	if s.slots.bot != bot || s.slots.step == slotNone {
		return nil
	}
	sty := styleOf(th)
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	cancel := control.Button{Label: "Cancel", Size: control.ButtonSmall, OnPress: func() { s.SetState(s.closeSlotStep) }}
	var body []core.Widget
	switch s.slots.step {
	case slotOtherDir:
		submit := func(string) { s.replaceFromField(bot) }
		body = append(body, field.Input{
			Value: s.slots.dir, Label: "Script directory", Placeholder: "~/my-bot", OnSubmit: submit,
			OnChange: func(dir string) { s.SetState(func() { s.slots.dir, s.slots.err = dir, "" }) },
		})
		if s.slots.err != "" {
			body = append(body, basic.Text{Content: s.slots.err, Style: caption.WithColor(sty.Status.Danger)})
		}
		body = append(body, basic.Row{Spacing: 6, Children: []core.Widget{
			basic.Expanded{Child: basic.SizedBox{}},
			cancel,
			control.Button{Label: "Replace", Style: control.ButtonPrimary, Size: control.ButtonSmall, OnPress: func() { submit("") }},
		}})
	case slotConfirmRemove:
		body = append(body,
			basic.Text{Content: fmt.Sprintf("Remove %s? Its rooms become ruins.", bot), Style: th.Text.Caption},
			basic.Row{Spacing: 6, Children: []core.Widget{
				basic.Expanded{Child: basic.SizedBox{}},
				cancel,
				control.Button{Label: "Remove", Style: control.ButtonDanger, Size: control.ButtonSmall, OnPress: func() { s.removeBot(bot) }},
			}})
	}
	return basic.Padding{Insets: geom.Insets{Left: 8, Right: 4, Top: 2, Bottom: 4}, Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 6, Children: body}}
}

// scriptRow is what the last replace or reload of bot's script did, and for a directory bot a
// button that reloads it now. It is nil for a bot whose script has not changed and that has no
// directory to reload from.
func (s *workbenchPaneState) scriptRow(th *theme.Theme, bot string, dir bool, last *lua.ReloadStatus) core.Widget {
	sty := styleOf(th)
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	var status, tip string
	switch {
	case s.slots.busy == bot:
		status, tip = s.slots.busyText, "Waiting for the tick to finish"
	case s.reloading == bot:
		status, tip = "Reloading…", "Waiting for the tick to finish"
	case last != nil && last.Script != "" && last.Err != "":
		status, tip = fmt.Sprintf("Replacing with %s failed at tick %s", scriptName(last.Script), groupDigits(float64(last.Tick))), last.Err
		caption = caption.WithColor(sty.Status.Danger)
	case last != nil && last.Script != "":
		status = fmt.Sprintf("Replaced with %s at tick %s", scriptName(last.Script), groupDigits(float64(last.Tick)))
		tip = last.Script + ". Memory was kept."
	case !dir:
		return nil
	case last != nil && last.Err != "":
		status, tip = fmt.Sprintf("Reload failed at tick %s", groupDigits(float64(last.Tick))), last.Err
		caption = caption.WithColor(sty.Status.Danger)
	case last != nil:
		how := "a file changed"
		if last.Forced {
			how = "asked for"
		}
		status = fmt.Sprintf("Reloaded at tick %s", groupDigits(float64(last.Tick)))
		tip = fmt.Sprintf("%d files; %s. Memory was kept.", last.Files, how)
	default:
		status, tip = "Reloads when a file changes", "No reload since the bot loaded"
	}
	row := []core.Widget{basic.Expanded{Child: overlay.Tooltip{Message: tip, Child: basic.Text{Content: status, Style: caption.WithMaxLines(1)}}}}
	if dir {
		row = append(row, widgets.IconButton("Reload scripts", "Reload "+bot+"'s scripts from disk now, keeping Memory", icons.Glyph("reset"), false, func() { s.reload(bot) }))
	}
	return basic.Padding{Insets: geom.Insets{Left: 8, Right: 4}, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: row}}
}

// scriptName is a script's label short enough for a row: a directory's last element.
func scriptName(label string) string {
	if strings.ContainsRune(label, filepath.Separator) {
		return filepath.Base(label)
	}
	return label
}

func (s *workbenchPaneState) replaceFromField(bot string) {
	dir := expandPath(s.slots.dir)
	if problem := scriptDirProblem(dir); problem != "" {
		s.SetState(func() { s.slots.err = problem })
		return
	}
	s.replaceScript(bot, lua.BotScript{Dir: dir})
}

// replaceScript gives bot a new script off the UI thread, since it waits for the tick in
// progress. The result shows in the bot's script row and log.
func (s *workbenchPaneState) replaceScript(bot string, script lua.BotScript) {
	runner := s.Widget().runner
	if runner == nil || s.slots.busy != "" {
		return
	}
	recent := s.recent
	post := s.Poster()
	s.SetState(func() {
		s.closeSlotStep()
		s.slots.busy, s.slots.busyText = bot, "Replacing with "+scriptName(script.Label())+"…"
	})
	go func() {
		if runner.ReplaceBotScript(bot, script) == nil && script.Dir != "" {
			recent.use(script.Dir, time.Now())
		}
		post(func() { s.SetState(func() { s.slots.busy = "" }) })
	}()
}

// removeBot removes bot off the UI thread. Its card goes with it.
func (s *workbenchPaneState) removeBot(bot string) {
	runner := s.Widget().runner
	if runner == nil || s.slots.busy != "" {
		return
	}
	post := s.Poster()
	s.SetState(func() {
		s.closeSlotStep()
		s.slots.busy, s.slots.busyText = bot, "Removing…"
	})
	go func() {
		_ = runner.RemoveBot(bot) // a bot already gone has nothing left to remove
		post(func() {
			s.SetState(func() {
				s.slots.busy = ""
				if s.bot == bot {
					s.bot = ""
				}
			})
		})
	}()
}
