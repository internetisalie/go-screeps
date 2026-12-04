package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

// botNames are the names a placed bot is offered, as players name themselves. A bot is not
// named after its script: two bots may run the same one, and either may change it.
var botNames = []string{
	"Ashford", "Kestrel", "Morrow", "Tamsin", "Quillon", "Harrow", "Ondine", "Brackwater",
	"Corvid", "Ellery", "Fennick", "Galloway", "Isolde", "Juniper", "Larkspur", "Marlowe",
	"Nettle", "Orrin", "Peregrine", "Rook", "Sable", "Thistle", "Wren", "Yarrow",
}

// freeBotName is the first of botNames no player has.
func freeBotName(taken func(string) bool) string {
	for _, n := range botNames {
		if !taken(n) {
			return n
		}
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("Player %d", i); !taken(n) {
			return n
		}
	}
}

// placeBotForm is the Place bot form on the selection card of an unowned room.
type placeBotForm struct {
	room   string // the room the form is open for; empty when closed
	name   string
	script lua.BotScript
	other  bool   // the script is a directory typed into the form
	dir    string // what the directory field holds
	err    string
	busy   bool
}

// placeBotSection is the selection card's Place bot control, for a local simulation's room
// that has a controller and no owner; nil otherwise.
func (s *worldPaneState) placeBotSection(th *theme.Theme) core.Widget {
	runner := s.session.localRunner
	room := s.snap.Room
	if runner == nil || room == "" || !slices.ContainsFunc(s.snap.Objects, func(o screeps.RoomObject) bool { return o.Type == "controller" }) {
		return nil
	}
	if id, _ := runner.World().RoomOwner(room); id != "" {
		return nil
	}
	f := &s.place
	if f.room != room {
		return basic.Row{Children: []core.Widget{
			basic.Expanded{Child: basic.SizedBox{}},
			commandButton("Place bot…", "Start a new bot in "+room+", which no player owns", nil, control.ButtonNormal, func() {
				s.SetState(func() { s.openPlaceForm(room) })
			}),
		}}
	}
	sty := styleOf(th)
	caption := th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary)
	rows := []core.Widget{
		basic.Container{Color: sty.Surface.Border, Height: 1},
		basic.Text{Content: "Place a bot in " + room, Style: th.Text.Caption.WithWeight(600)},
		field.Input{Value: f.name, Label: "Bot name", OnChange: func(v string) { s.SetState(func() { f.name, f.err = v, "" }) }, OnSubmit: func(string) { s.placeBot() }},
		basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
			basic.Text{Content: "Script", Style: caption},
			basic.Expanded{Child: basic.SizedBox{}},
			basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
				return commandButton(s.placeScriptLabel()+" ▾", "Pick the script the bot runs", nil, control.ButtonNormal, func() {
					overlay.ShowPopupMenu(ctx, geom.Offset{Y: 28}, s.placeScriptMenu())
				})
			}},
		}},
	}
	if f.other {
		rows = append(rows, field.Input{
			Value: f.dir, Label: "Script directory", Placeholder: "~/my-bot",
			OnChange: func(v string) { s.SetState(func() { f.dir, f.err = v, "" }) }, OnSubmit: func(string) { s.placeBot() },
		})
	}
	if f.err != "" {
		rows = append(rows, basic.Text{Content: f.err, Style: caption.WithColor(sty.Status.Danger)})
	}
	place := func() { s.placeBot() }
	if f.busy {
		place = nil
	}
	rows = append(rows, basic.Row{Spacing: 6, Children: []core.Widget{
		basic.Expanded{Child: basic.SizedBox{}},
		control.Button{Label: "Cancel", Size: control.ButtonSmall, OnPress: func() { s.SetState(func() { *f = placeBotForm{} }) }},
		control.Button{Label: "Place", Style: control.ButtonPrimary, Size: control.ButtonSmall, OnPress: place},
	}})
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 6, Children: rows}
}

func (s *worldPaneState) openPlaceForm(room string) {
	runner := s.session.localRunner
	w := runner.World()
	bots := runner.Bots()
	taken := func(name string) bool {
		if slices.ContainsFunc(bots, func(vm *lua.BotVM) bool { return vm.Username == name }) {
			return true
		}
		w.RLock()
		defer w.RUnlock()
		return w.UserByName[name] != ""
	}
	s.place = placeBotForm{room: room, name: freeBotName(taken), script: lua.BotScript{Embedded: embeddedScriptOrder[0]}}
}

func (s *worldPaneState) placeScriptLabel() string {
	if s.place.other {
		return "Other directory"
	}
	return scriptName(shortPath(s.place.script.Label()))
}

func (s *worldPaneState) placeScriptMenu() []overlay.MenuItem {
	f := &s.place
	var items []overlay.MenuItem
	for i, c := range scriptChoices(s.session.localRunner, s.recent, time.Now()) {
		if i == len(embeddedScriptOrder) {
			items = append(items, overlay.MenuItem{Separator: true})
		}
		label := menuLabel(c.label)
		if c.note != "" {
			label += "  ·  " + c.note
		}
		script := c.script
		items = append(items, overlay.MenuItem{Action: interact.Action{
			Label: label, Checkable: true, Checked: !f.other && script.Same(f.script),
			OnInvoke: func() { s.SetState(func() { f.script, f.other, f.err = script, false, "" }) },
		}})
	}
	return append(items, overlay.MenuItem{Separator: true}, overlay.MenuItem{Action: interact.Action{
		Label: "Other directory…", Checkable: true, Checked: f.other,
		OnInvoke: func() { s.SetState(func() { f.other, f.err = true, "" }) },
	}})
}

// placeBot places the form's bot off the UI thread, since it waits for the tick in progress.
func (s *worldPaneState) placeBot() {
	f := &s.place
	runner := s.session.localRunner
	if runner == nil || f.busy || f.room == "" {
		return
	}
	name, room, script := strings.TrimSpace(f.name), f.room, f.script
	if f.other {
		script = lua.BotScript{Dir: expandPath(f.dir)}
		if problem := scriptDirProblem(script.Dir); problem != "" {
			s.SetState(func() { f.err = problem })
			return
		}
	}
	recent, post := s.recent, s.Poster()
	s.SetState(func() { f.busy, f.err = true, "" })
	go func() {
		err := runner.PlaceBot(name, room, script)
		if err == nil && script.Dir != "" {
			recent.use(script.Dir, time.Now())
		}
		post(func() {
			if err != nil {
				s.SetState(func() { f.busy, f.err = false, placeError(err) })
				return
			}
			s.SetState(func() { *f = placeBotForm{} })
			s.update(func() { s.applySnapshot(s.session.provider.Snapshot()) })
			s.signal.Notify()
		})
	}()
}

// placeError is a failed placement for the form, as a sentence.
func placeError(err error) string {
	msg := err.Error()
	if msg == "" {
		return "The bot could not be placed."
	}
	msg = strings.ToUpper(msg[:1]) + msg[1:]
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return msg
}
