package ui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/widgets"
)

// The Bot Slot Manager (UC-6.4): from the Bots rail, + adds a bot, a card's pencil changes the
// script its bot runs, and its trash can removes the bot. A bot keeps its name and colour when
// its script changes; the script is what it runs, not who it is.

// The built-in script sets the dialogs offer, by name.
const (
	scriptStarter = "starter"
	scriptRaider  = "raider"
)

// botNames are the names a new bot is offered, as players name themselves. A bot is not named
// after its script: two bots may run the same one, and either may change it.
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

// scriptDirProblem says why dir cannot hold a bot, as a sentence; empty when it can.
func scriptDirProblem(dir string) string {
	if dir == "" {
		return "Choose the folder that holds the bot's main.lua."
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "No folder " + dir + "."
	}
	if _, err := os.Stat(filepath.Join(dir, "main.lua")); err != nil {
		return "No main.lua in " + dir + "."
	}
	return ""
}

// sentence makes an error a sentence for a dialog.
func sentence(err error) string {
	msg := err.Error()
	if msg == "" {
		return "Something went wrong."
	}
	msg = strings.ToUpper(msg[:1]) + msg[1:]
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return msg
}

// botRooms are the rooms whose controller userID owns, sorted.
func botRooms(r *lua.LocalRunner, userID string) []string {
	w := r.World()
	w.RLock()
	defer w.RUnlock()
	var out []string
	for name, room := range w.Rooms {
		if c := room.FindController(); c != nil && c.User == userID {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// freeRooms are the rooms a new bot may start in: a controller that no player owns, sorted.
func freeRooms(r *lua.LocalRunner) []string {
	w := r.World()
	w.RLock()
	defer w.RUnlock()
	var out []string
	for _, name := range slices.Sorted(maps.Keys(w.Rooms)) {
		if c := w.Rooms[name].FindController(); c != nil && c.User == "" {
			out = append(out, name)
		}
	}
	return out
}

// botDialog is the Change Script dialog for bot, or with bot empty the Add Bot dialog.
type botDialog struct {
	core.StatefulBase
	runner *lua.LocalRunner
	recent recentDirs
	bot    string
	close  func()
	// done runs on the UI thread after a change, with the bot changed or added.
	done func(bot string)
}

func (d botDialog) CreateState() core.State { return &botDialogState{} }

type botDialogState struct {
	core.StateOf[botDialog]
	vm      *lua.BotVM    // the bot changed; nil when adding
	current lua.BotScript // what it runs now
	sel     lua.BotScript // the script picked in the list
	chosen  []string      // folders picked with Choose folder, newest first
	typing  bool          // there is no system folder chooser: the folder is typed
	typed   string
	name    string
	room    string
	rooms   []string
	err     string
	busy    bool
}

// scriptListRows is how many scripts the list shows at once.
const (
	scriptListRows   = 6
	scriptListExtent = 30
)

func (s *botDialogState) InitState() {
	d := s.Widget()
	if d.bot == "" {
		s.rooms = freeRooms(d.runner)
		if len(s.rooms) > 0 {
			s.room = s.rooms[0]
		}
		bots := d.runner.Bots()
		w := d.runner.World()
		s.name = freeBotName(func(name string) bool {
			if slices.ContainsFunc(bots, func(vm *lua.BotVM) bool { return vm.Username == name }) {
				return true
			}
			w.RLock()
			defer w.RUnlock()
			return w.UserByName[name] != ""
		})
		return
	}
	for _, vm := range d.runner.Bots() {
		if vm.Username == d.bot {
			s.vm, s.current = vm, vm.Script()
			s.sel = lua.BotScript{Dir: s.current.Dir, Embedded: s.current.Embedded}
		}
	}
}

// scripts are what the list offers: the built-in sets, then the folders picked here, used
// recently, or run by a bot now.
func (s *botDialogState) scripts() []lua.BotScript {
	out := []lua.BotScript{{Embedded: scriptStarter}, {Embedded: scriptRaider}}
	add := func(dir string) {
		if dir != "" && !slices.ContainsFunc(out, func(b lua.BotScript) bool { return b.Dir == dir }) {
			out = append(out, lua.BotScript{Dir: dir})
		}
	}
	for _, dir := range s.chosen {
		add(dir)
	}
	add(s.current.Dir)
	for _, d := range s.Widget().recent.list() {
		add(d.Path)
	}
	for _, vm := range s.Widget().runner.Bots() {
		add(vm.Script().Dir)
	}
	return out
}

func (s *botDialogState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	d := s.Widget()
	caption := th.Text.Caption.WithColor(sty.Text.Secondary)
	var body []core.Widget
	title, verb := "Add Bot", "Add"
	if d.bot != "" {
		title, verb = "Change Script", "Apply"
		where := "no rooms"
		dot := sty.Text.Watermark
		if s.vm != nil {
			if rooms := botRooms(d.runner, s.vm.UserID); len(rooms) > 0 {
				where = "home room " + rooms[0]
			}
			dot = iso.UserColor(s.vm.UserID)
		}
		body = append(body, basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
			basic.Text{Content: "●", Style: th.Text.Body.WithColor(dot)},
			basic.Text{Content: d.bot, Style: th.Text.Body.WithWeight(600)},
			basic.Text{Content: "· " + where, Style: th.Text.Body.WithColor(sty.Text.Secondary)},
		}})
	} else {
		body = append(body, field.Input{Value: s.name, Label: "Name", OnChange: func(v string) { s.SetState(func() { s.name, s.err = v, "" }) }})
		if len(s.rooms) == 0 {
			body = append(body, basic.Text{Content: "Every room with a controller has an owner.", Style: caption})
		} else {
			body = append(body, field.Autocomplete[string]{
				Label: "Start room (unowned)", Value: s.room, Placeholder: "W1N1", Suggestions: s.roomSuggestions,
				OnChange: func(v string) { s.SetState(func() { s.room, s.err = v, "" }) },
				OnSubmit: func(string) {}, // Enter without a suggestion picked adds nothing
			})
			if room := s.startRoom(); room == "" && strings.TrimSpace(s.room) != "" {
				body = append(body, basic.Text{Content: strings.ToUpper(strings.TrimSpace(s.room)) + " is not a free room.", Style: caption.WithColor(sty.Status.Danger)})
			}
		}
	}
	body = append(body, basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Expanded{Child: basic.Text{Content: "Script", Style: th.Text.Caption.WithWeight(600)}},
		widgets.IconButton("Choose folder", "Choose a folder that holds the bot's main.lua", gicons.Folder(), false, s.chooseFolder),
	}}, s.scriptList(th))
	if s.typing {
		body = append(body, field.Input{
			Value: s.typed, Label: "Folder", HideLabel: true, Placeholder: "~/my-bot",
			OnChange: func(v string) { s.SetState(func() { s.typed, s.err = v, "" }) },
			OnSubmit: func(v string) { s.pickFolder(expandPath(v)) },
		})
	}
	if s.err != "" {
		body = append(body, basic.Text{Content: s.err, Style: caption.WithColor(sty.Status.Danger)})
	}
	apply := s.apply
	if !s.canApply() {
		apply = nil
	}
	return overlay.Dialog{
		Title: title, Width: 460,
		Content: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: body},
		Actions: []core.Widget{
			control.Button{Label: "Cancel", OnPress: d.close},
			control.Button{Label: verb, Style: control.ButtonPrimary, OnPress: apply},
		},
	}
}

// startRoom is the free room the room field names, whatever its case, or "".
func (s *botDialogState) startRoom() string {
	room := strings.ToUpper(strings.TrimSpace(s.room))
	if slices.Contains(s.rooms, room) {
		return room
	}
	return ""
}

// roomSuggestions are the free rooms for the room field: all of them while it names one, as when
// it opens; otherwise those that start with the text, then those that contain it.
func (s *botDialogState) roomSuggestions(query string) []string {
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" || slices.Contains(s.rooms, q) {
		return s.rooms
	}
	var starts, contains []string
	for _, r := range s.rooms {
		switch {
		case strings.HasPrefix(r, q):
			starts = append(starts, r)
		case strings.Contains(r, q):
			contains = append(contains, r)
		}
	}
	return append(starts, contains...)
}

// canApply reports whether Apply or Add can run: a script is picked, and for a change it is not
// the one running now; a new bot needs a free room. Nothing runs while one is running.
func (s *botDialogState) canApply() bool {
	switch {
	case s.busy, s.sel == (lua.BotScript{}):
		return false
	case s.Widget().bot == "":
		return s.startRoom() != ""
	}
	return !s.sel.Same(s.current)
}

// scriptList is the scripts to pick from, in a list of fixed height.
func (s *botDialogState) scriptList(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	scripts := s.scripts()
	return basic.Container{
		Height: scriptListRows*scriptListExtent + 8, Radius: sty.Metrics.CardRadius, Padding: geom.All(4),
		Border: paint.Stroke{Color: sty.Surface.Border, Width: 1},
		Child: collection.List{ItemCount: len(scripts), ItemExtent: scriptListExtent, ItemBuilder: func(i int) core.Widget {
			sc := scripts[i]
			icon, label, note := gicons.Document(), sc.Label(), "built-in"
			if sc.Dir != "" {
				icon, label, note = gicons.Folder(), filepath.Base(sc.Dir), shortPath(filepath.Dir(sc.Dir))
			}
			if sc.Same(s.current) && s.vm != nil {
				note = "running now"
			}
			selected := sc.Same(s.sel)
			return interact.Pressable{
				Label:   label,
				OnPress: func() { s.SetState(func() { s.sel, s.err = sc, "" }) },
				Child: widgets.Row(th, selected, false, geom.Symmetric(8, 0), basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
					basic.Icon{Path: icon, Size: 16, Color: sty.Text.Secondary},
					basic.Text{Content: label, Style: th.Text.Body.WithMaxLines(1)},
					basic.Expanded{Child: basic.Text{Content: note, Style: th.Text.Caption.WithColor(sty.Text.Secondary).WithMaxLines(1)}},
				}}),
			}
		}},
	}
}

// pickFolder adds dir to the list and selects it.
func (s *botDialogState) pickFolder(dir string) {
	if dir == "" {
		return
	}
	s.SetState(func() {
		s.chosen = append([]string{dir}, slices.DeleteFunc(s.chosen, func(d string) bool { return d == dir })...)
		s.sel, s.err = lua.BotScript{Dir: dir}, ""
	})
}

func (s *botDialogState) chooseFolder() {
	if s.typing {
		s.pickFolder(expandPath(s.typed))
		return
	}
	gowaku.ShowFileDialog(s.Context(), gowaku.FileDialog{Title: "Choose the bot's folder", Directory: true, Folder: s.sel.Dir}, func(paths []string, err error) {
		if !s.Mounted() {
			return
		}
		switch {
		case errors.Is(err, gowaku.ErrNoFileDialog):
			s.SetState(func() { s.typing = true })
		case err != nil:
			s.SetState(func() { s.err = sentence(err) })
		case len(paths) > 0:
			s.pickFolder(paths[0])
		}
	})
}

// apply changes the bot's script, or adds the bot, off the UI thread, since it waits for the
// tick in progress. The dialog stays open with the error if it fails.
func (s *botDialogState) apply() {
	d := s.Widget()
	script := s.sel
	if script.Dir != "" {
		if problem := scriptDirProblem(script.Dir); problem != "" {
			s.SetState(func() { s.err = problem })
			return
		}
	}
	name, room, post := strings.TrimSpace(s.name), s.startRoom(), s.Poster()
	s.SetState(func() { s.busy, s.err = true, "" })
	go func() {
		var err error
		if d.bot != "" {
			err = d.runner.ReplaceBotScript(d.bot, script)
		} else {
			err = d.runner.PlaceBot(name, room, script)
		}
		if err == nil && script.Dir != "" {
			d.recent.use(script.Dir, time.Now())
		}
		post(func() {
			if err != nil {
				s.SetState(func() { s.busy, s.err = false, sentence(err) })
				return
			}
			d.close()
			if d.done != nil {
				if d.bot != "" {
					name = d.bot
				}
				d.done(name)
			}
		})
	}()
}

// removeBotDialog asks before removing bot. Cancel holds the keyboard, so a stray Enter or Space
// keeps the bot.
func removeBotDialog(bot string, dismiss, remove func()) core.Widget {
	return overlay.Dialog{
		Title:   "Remove " + bot + "?",
		Message: "Its creeps die and its rooms become ruins. This can't be undone.",
		Actions: []core.Widget{
			focusFirst{Child: control.Button{Label: "Cancel", OnPress: dismiss}},
			control.Button{Label: "Remove", Style: control.ButtonDanger, OnPress: func() { dismiss(); remove() }},
		},
	}
}

// focusFirst gives the keyboard to the first control in Child when it is first laid out. A dialog
// lets a focus taken inside it during its first layout stand over its own (gowaku ADR 0126);
// control.Button has no Autofocus of its own.
type focusFirst struct{ Child core.Widget }

// Key implements core.Widget.
func (focusFirst) Key() core.Key { return nil }

// CreateRenderObject implements core.RenderWidget.
func (focusFirst) CreateRenderObject() core.RenderObject { return &renderFocusFirst{} }

// UpdateRenderObject implements core.RenderWidget.
func (focusFirst) UpdateRenderObject(core.RenderObject) {}

// ChildWidget implements core.SingleChildWidget.
func (f focusFirst) ChildWidget() core.Widget { return f.Child }

type renderFocusFirst struct {
	layout.RenderProxy
	done bool
}

// Layout implements core.RenderObject.
func (r *renderFocusFirst) Layout(c layout.Constraints) geom.Size {
	sz := r.RenderProxy.Layout(c)
	if !r.done {
		r.done = true
		if t := firstFocusable(r); t != nil {
			t.(interface{ RequestFocus() }).RequestFocus()
		}
	}
	return sz
}

// firstFocusable is the first object at or below ro, depth first, that takes the keyboard.
func firstFocusable(ro core.RenderObject) core.FocusTarget {
	if t, ok := ro.(core.FocusTarget); ok && t.CanFocus() {
		return t
	}
	for i := range ro.ChildCount() {
		if t := firstFocusable(ro.ChildAt(i)); t != nil {
			return t
		}
	}
	return nil
}
